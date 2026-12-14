package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/opener"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const (
	refreshInterval = 60 * time.Second
	moreFailedText  = couldNotLoadText + "more tickets: "
)

type screen int

const (
	screenList screen = iota
	screenSetup
	screenDetail
	screenViewer
	screenRunning
)

type Jira interface {
	Myself(ctx context.Context) (jira.User, error)
	Search(ctx context.Context, jql, pageToken string, limit int) (jira.Page, error)
	Count(ctx context.Context, where string) (int, error)
	Projects(ctx context.Context) ([]jira.Project, error)
	Statuses(ctx context.Context) ([]jira.Status, error)
	SprintField(ctx context.Context) (string, error)
	Issue(ctx context.Context, key, sprintField string) (jira.Detail, error)
	Comments(ctx context.Context, key string) (jira.Comments, error)
	Download(ctx context.Context, attachmentID string, dst io.Writer, limit int64) error
	SearchUsers(ctx context.Context, text string) ([]jira.User, error)
	Transitions(ctx context.Context, key string) ([]jira.Transition, error)
	DoTransition(ctx context.Context, key, id string, values []jira.FieldValue, comment string) error
}

type Session struct {
	Client Jira
	Site   string
	Email  string
	Images images.Mode
}

type ConnectFunc func(ctx context.Context) (Session, error)

type Config struct {
	Connect        ConnectFunc
	ConfigPath     string
	Binary         string
	Palette        theme.Palette
	Opener         opener.Opener
	Platform       string
	Cache          images.Cache
	Warnings       []error
	Now            func() time.Time
	AlreadyRunning bool
	Link           LinkRequest
	Links          <-chan LinkRequest
}

type Model struct {
	connect    ConnectFunc
	configPath string
	binary     string
	styles     styles
	keys       keyMap
	opener     opener.Opener
	platform   string
	previewApp previewTexts
	cache      images.Cache
	now        func() time.Time
	after      func(time.Duration, func(time.Time) tea.Msg) tea.Cmd
	requests   *requestTracker
	rateLimit  *rateLimitWatch
	spinner    spinner.Model
	links      <-chan LinkRequest

	width       int
	height      int
	screen      screen
	session     Session
	failure     error
	me          jira.User
	toast       toast
	filter      filter.Filter
	list        listState
	total       source[int]
	projects    source[[]jira.Project]
	statuses    source[[]jira.Status]
	sprintField source[string]
	details     map[string]jira.Detail
	comments    map[string]jira.Comments
	inline      map[string]inlineImage
	adfRenders  map[string]renderedADF
	cellSize    cellSize
	detail      *detailState
	viewer      *viewerState
	preview     previewState
	search      textinput.Model
	searchSeq   int
	helpOpen    bool
	picker      *pickerState
	filterForm  *filterFormState
	transition  *transitionState
	pendingLink *LinkRequest
}

func New(cfg Config) *Model {
	preview := previewTextsFor(cfg.Platform)
	m := &Model{
		connect:    cfg.Connect,
		configPath: cfg.ConfigPath,
		binary:     cfg.Binary,
		styles:     newStyles(cfg.Palette),
		keys:       defaultKeys(preview.key),
		opener:     cfg.Opener,
		platform:   cfg.Platform,
		previewApp: preview,
		cache:      cfg.Cache,
		now:        cfg.Now,
		after:      tea.Tick,
		rateLimit:  &rateLimitWatch{},
		filter:     filter.Default(),
		details:    map[string]jira.Detail{},
		comments:   map[string]jira.Comments{},
		inline:     map[string]inlineImage{},
		adfRenders: map[string]renderedADF{},
		search:     newSearchInput(cfg.Palette),
		toast:      warningToast(cfg.Warnings),
		links:      cfg.Links,
	}

	m.requests = newRequestTracker(jira.WithRetryNotice(context.Background(), m.noteRateLimit))
	m.spinner = spinner.New(spinner.WithSpinner(spinner.MiniDot), spinner.WithStyle(m.styles.accent))

	if m.now == nil {
		m.now = time.Now
	}

	if cfg.AlreadyRunning {
		m.screen = screenRunning
	}

	m.followLink(cfg.Link)

	return m
}

func (m *Model) Init() tea.Cmd {
	if m.screen == screenRunning {
		return nil
	}

	return tea.Batch(m.startConnect(), m.clockTick(), m.waitForLink())
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if res, ok := msg.(trackedResponse); ok && !m.requests.finish(res.requestID()) {
		return m, nil
	}

	cmd := m.dispatch(msg)

	if m.screen == screenList {
		m.list.keepVisible(rowsVisible(m.listAreaHeight()))
	}

	return m, tea.Batch(cmd, m.followSelection())
}

func (m *Model) dispatch(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.search.SetWidth(searchInputWidth(m.width))
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	case LinkRequest:
		return m.handleLink(msg)
	case tea.PasteMsg:
		return m.handlePaste(msg)
	case searchDueMsg:
		return m.handleSearchDue(msg)
	case response[Session]:
		return m.handleConnect(msg)
	case response[jira.User]:
		return m.handleMe(msg)
	case response[jira.Page]:
		return m.handlePage(msg)
	case response[previewResult]:
		m.handlePreview(msg)
	case response[detailResult]:
		return m.handleDetail(msg)
	case response[commentsResult]:
		return m.handleComments(msg)
	case response[inlineResult]:
		m.handleInline(msg)
	case response[openResult]:
		m.handleOpen(msg)
	case response[transitionsResult]:
		m.handleTransitions(msg)
	case response[moveResult]:
		return m.handleMove(msg)
	case response[ticketOpenResult]:
		m.handleTicketOpen(msg)
	case tea.ImageSupportMsg:
		m.cellSize = cellSize{width: msg.CellWidth, height: msg.CellHeight}
	case previewDueMsg:
		return m.handlePreviewDue(msg)
	case peopleDueMsg:
		return m.handlePeopleDue(msg)
	case response[peopleResult]:
		m.handlePeople(msg)
	case response[int]:
		m.total.apply(msg)
	case response[[]jira.Project]:
		return m.handleProjects(msg)
	case response[[]jira.Status]:
		m.statuses.apply(msg)
	case response[string]:
		m.sprintField.apply(msg)

		return m.fetchWaitingDetail()
	case clockTickMsg:
		return m.handleClock()
	case spinner.TickMsg:
		return m.handleSpinner(msg)
	}

	return nil
}

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	m.toast = toast{}

	if m.screen == screenRunning {
		return m.quit()
	}

	if m.searchFocused() && !key.Matches(msg, m.keys.forceQuit) {
		return m.handleSearchKey(msg)
	}

	if m.picker != nil && !key.Matches(msg, m.keys.forceQuit) {
		return m.handlePickerKey(msg)
	}

	if m.filterForm != nil && !key.Matches(msg, m.keys.forceQuit) {
		return m.handleFilterFormKey(msg)
	}

	if m.transition != nil && !key.Matches(msg, m.keys.forceQuit) {
		return m.handleTransitionKey(msg)
	}

	if key.Matches(msg, m.keys.quit, m.keys.forceQuit) {
		return m.quit()
	}

	if m.screen == screenSetup {
		return m.handleSetupKey(msg)
	}

	if m.helpOpen {
		return m.handleHelpKey(msg)
	}

	if m.screen == screenViewer {
		return m.handleViewerKey(msg)
	}

	if m.screen == screenDetail {
		return m.handleDetailKey(msg)
	}

	return m.handleListKey(msg)
}

func (m *Model) handlePaste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case m.searchFocused():
		return m.updateSearchInput(msg)
	case m.picker != nil:
		return m.updatePickerQuery(msg)
	case m.filterForm != nil && m.filterForm.onSearch():
		return m.updateFilterFormSearch(msg)
	case m.transition != nil && m.transition.form != nil:
		return m.updateFormInput(msg)
	}

	return nil
}

func (m *Model) handleSetupKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, m.keys.retry) {
		return m.startConnect()
	}

	return nil
}

func (m *Model) handleListKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.refresh):
		return m.refresh()
	case key.Matches(msg, m.keys.up):
		m.list.move(-1)
	case key.Matches(msg, m.keys.down):
		m.list.move(1)

		return m.maybeLoadMore()
	case key.Matches(msg, m.keys.open):
		return m.openSelected()
	case key.Matches(msg, m.keys.help):
		m.helpOpen = true
	case key.Matches(msg, m.keys.search):
		return m.focusSearch()
	case key.Matches(msg, m.keys.clearSearch):
		return m.setSearchText("")
	case key.Matches(msg, m.keys.openFilters):
		return m.openFilterForm()
	case key.Matches(msg, m.keys.assignee):
		return m.openPicker(pickerAssignee)
	case key.Matches(msg, m.keys.project):
		return m.openPicker(pickerProject)
	case key.Matches(msg, m.keys.statuses):
		return m.openPicker(pickerStatus)
	case key.Matches(msg, m.keys.status):
		return m.openTransitionsForSelected()
	case key.Matches(msg, m.keys.browser):
		return m.openSelectedInBrowser()
	case key.Matches(msg, m.keys.copyURL):
		return m.copySelectedURL()
	}

	return nil
}

func (m *Model) quit() tea.Cmd {
	m.requests.cancelAll()

	return tea.Quit
}

func (m *Model) connected() bool {
	return m.session.Client != nil && m.me.AccountID != ""
}

func (m *Model) startConnect() tea.Cmd {
	m.closeScreens()
	m.screen = screenList
	m.failure = nil
	m.session = Session{}
	m.me = jira.User{}
	m.list = listState{}
	m.details = map[string]jira.Detail{}
	m.comments = map[string]jira.Comments{}
	m.preview = previewState{}
	m.rateLimit.set(time.Time{})

	return tea.Batch(issue(m.requests, slotConnect, m.connect), m.spinner.Tick)
}

func (m *Model) handleConnect(res response[Session]) tea.Cmd {
	m.session = res.value

	if res.err != nil {
		m.session.Client = nil
		m.fail(res.err)

		return nil
	}

	return issue(m.requests, slotMe, m.session.Client.Myself)
}

func (m *Model) handleMe(res response[jira.User]) tea.Cmd {
	if res.err != nil {
		m.fail(res.err)

		return nil
	}

	m.me = res.value

	return tea.Batch(m.refresh(), m.startSources(), m.openPendingLink())
}

func (m *Model) fail(err error) {
	m.closeScreens()
	m.failure = err
	m.screen = screenSetup
}

func (m *Model) closeScreens() {
	m.requests.cancelAll()
	m.closeOverlays()
	m.detail = nil
	m.inline = map[string]inlineImage{}
}

func (m *Model) closeOverlays() {
	m.helpOpen = false
	m.picker = nil
	m.filterForm = nil
	m.transition = nil
	m.viewer = nil
	m.search.Blur()
}

func (m *Model) handleProjects(res response[[]jira.Project]) tea.Cmd {
	m.projects.apply(res)

	if res.err != nil {
		return nil
	}

	before := m.filter.JQL()
	m.filter.KnownProjects = projectKeys(res.value)

	if m.filterForm != nil {
		m.filterForm.draft.KnownProjects = m.filter.KnownProjects
	}

	if m.filter.JQL() == before {
		return nil
	}

	return m.reload()
}

func projectKeys(projects []jira.Project) []string {
	keys := make([]string, 0, len(projects))

	for _, project := range projects {
		keys = append(keys, strings.ToUpper(project.Key))
	}

	return keys
}

func (m *Model) startSources() tea.Cmd {
	client := m.session.Client

	return tea.Batch(
		issue(m.requests, slotProjects, client.Projects),
		issue(m.requests, slotStatuses, client.Statuses),
		issue(m.requests, slotFields, client.SprintField),
	)
}

func (m *Model) refresh() tea.Cmd {
	if !m.connected() {
		return nil
	}

	m.requests.cancel(slotMore)
	m.list.attemptedAt = m.now()
	client := m.session.Client
	jql, where, target := m.filter.JQL(), m.filter.Where(), m.list.refreshTarget()
	search := func(ctx context.Context) (jira.Page, error) {
		return searchWindow(ctx, client, jql, target)
	}
	count := func(ctx context.Context) (int, error) {
		return client.Count(ctx, where)
	}

	return tea.Batch(issue(m.requests, slotList, search), issue(m.requests, slotCount, count), m.spinner.Tick)
}

func (m *Model) maybeLoadMore() tea.Cmd {
	if !m.list.nearEnd() || m.requests.busy(slotList) || m.requests.busy(slotMore) {
		return nil
	}

	client := m.session.Client
	jql, token := m.filter.JQL(), m.list.nextPageToken
	more := func(ctx context.Context) (jira.Page, error) {
		return client.Search(ctx, jql, token, jira.DefaultPageSize)
	}

	return tea.Batch(issue(m.requests, slotMore, more), m.spinner.Tick)
}

func (m *Model) handlePage(res response[jira.Page]) tea.Cmd {
	if res.slot == slotMore {
		m.handleMore(res)

		return nil
	}

	m.rateLimit.set(time.Time{})

	if res.err != nil {
		m.recordListError(res.err)

		return nil
	}

	m.list.apply(res.value)
	m.list.updatedAt = m.now()
	m.list.refreshErr = nil

	return nil
}

func (m *Model) handleMore(res response[jira.Page]) {
	if res.err != nil {
		m.toast = toast{text: moreFailedText + errorReason(res.err, m.session.Site), kind: toastError}

		return
	}

	m.list.appendPage(res.value)
}

func (m *Model) recordListError(err error) {
	if m.list.loaded && !errors.Is(err, jira.ErrUnauthorized) {
		m.list.refreshErr = err

		return
	}

	m.fail(err)
}

func (m *Model) handleClock() tea.Cmd {
	if !m.refreshDue() {
		return m.clockTick()
	}

	return tea.Batch(m.clockTick(), m.refresh())
}

func (m *Model) refreshDue() bool {
	if m.screen != screenList || !m.connected() || !m.list.loaded || m.requests.busy(slotList) {
		return false
	}

	return m.now().Sub(m.list.attemptedAt) >= refreshInterval
}

func (m *Model) handleSpinner(msg spinner.TickMsg) tea.Cmd {
	if !m.requests.anyBusy() {
		return nil
	}

	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)

	return cmd
}

func warningToast(warnings []error) toast {
	if len(warnings) == 0 {
		return toast{}
	}

	texts := make([]string, 0, len(warnings))

	for _, warning := range warnings {
		texts = append(texts, warning.Error())
	}

	return toast{text: "✗ " + strings.Join(texts, "; "), kind: toastError}
}
