package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/config"
	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const (
	testSite  = "acme.atlassian.net"
	testEmail = "alice@example.com"
)

var startTime = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

type searchCall struct {
	ctx       context.Context
	jql       string
	pageToken string
	limit     int
}

type fakeJira struct {
	me          jira.User
	meErr       error
	pages       []jira.Page
	searchErr   error
	retryWait   time.Duration
	count       int
	countErr    error
	projects    []jira.Project
	projectsErr error
	statuses    []jira.Status
	statusesErr error
	sprintField string
	fieldsErr   error
	details     map[string]jira.Detail
	issueErr    error
	people      map[string][]jira.User
	peopleErr   error
	comments    map[string]jira.Comments
	commentsErr error
	files       map[string][]byte
	downloads   []string
	searches    []searchCall
	counts      []string
	issues      []issueCall
	peopleCalls []string
	transitions map[string][]jira.Transition
	transErr    error
	moveErrs    []error
	moves       []moveCall
	calls       []string
}

type moveCall struct {
	key     string
	id      string
	values  []jira.FieldValue
	comment string
}

type issueCall struct {
	key         string
	sprintField string
}

func (f *fakeJira) Myself(context.Context) (jira.User, error) {
	f.calls = append(f.calls, "myself")

	return f.me, f.meErr
}

func (f *fakeJira) Search(ctx context.Context, jql, pageToken string, limit int) (jira.Page, error) {
	f.calls = append(f.calls, "search")
	f.searches = append(f.searches, searchCall{ctx: ctx, jql: jql, pageToken: pageToken, limit: limit})

	if f.retryWait > 0 {
		jira.AnnounceRetry(ctx, f.retryWait)
	}

	if f.searchErr != nil || len(f.pages) == 0 {
		return jira.Page{}, f.searchErr
	}

	page := f.pages[0]

	if len(f.pages) > 1 {
		f.pages = f.pages[1:]
	}

	return page, nil
}

func (f *fakeJira) Count(_ context.Context, where string) (int, error) {
	f.calls = append(f.calls, "count")
	f.counts = append(f.counts, where)

	return f.count, f.countErr
}

func (f *fakeJira) Projects(context.Context) ([]jira.Project, error) {
	f.calls = append(f.calls, "projects")

	return f.projects, f.projectsErr
}

func (f *fakeJira) Statuses(context.Context) ([]jira.Status, error) {
	f.calls = append(f.calls, "statuses")

	return f.statuses, f.statusesErr
}

func (f *fakeJira) SprintField(context.Context) (string, error) {
	f.calls = append(f.calls, "fields")

	return f.sprintField, f.fieldsErr
}

func (f *fakeJira) Issue(_ context.Context, key, sprintField string) (jira.Detail, error) {
	f.calls = append(f.calls, "issue")
	f.issues = append(f.issues, issueCall{key: key, sprintField: sprintField})

	if f.issueErr != nil {
		return jira.Detail{}, f.issueErr
	}

	return f.details[key], nil
}

func (f *fakeJira) Comments(_ context.Context, key string) (jira.Comments, error) {
	f.calls = append(f.calls, "comments")

	return f.comments[key], f.commentsErr
}

func (f *fakeJira) Download(_ context.Context, attachmentID string, dst io.Writer, _ int64) error {
	f.calls = append(f.calls, "download")
	f.downloads = append(f.downloads, attachmentID)
	data, ok := f.files[attachmentID]

	if !ok {
		return jira.ErrNotFound
	}

	_, err := dst.Write(data)

	return err
}

func (f *fakeJira) SearchUsers(_ context.Context, text string) ([]jira.User, error) {
	f.calls = append(f.calls, "people")
	f.peopleCalls = append(f.peopleCalls, text)

	return f.people[text], f.peopleErr
}

func (f *fakeJira) Transitions(_ context.Context, key string) ([]jira.Transition, error) {
	f.calls = append(f.calls, "transitions")

	return f.transitions[key], f.transErr
}

func (f *fakeJira) DoTransition(_ context.Context, key, id string, values []jira.FieldValue, comment string) error {
	f.calls = append(f.calls, "move")
	f.moves = append(f.moves, moveCall{key: key, id: id, values: values, comment: comment})

	if len(f.moveErrs) == 0 {
		return nil
	}

	err := f.moveErrs[0]
	f.moveErrs = f.moveErrs[1:]

	return err
}

type fakeConnector struct {
	client   *fakeJira
	errs     []error
	attempts int
	images   images.Mode
}

func (c *fakeConnector) connect(context.Context) (Session, error) {
	c.attempts++
	session := Session{Site: testSite, Email: testEmail, Images: images.Preview}

	if c.images != "" {
		session.Images = c.images
	}

	if len(c.errs) > 0 {
		err := c.errs[0]
		c.errs = c.errs[1:]

		if errors.Is(err, config.ErrNotConfigured) {
			return Session{}, err
		}

		return session, err
	}

	session.Client = c.client

	return session, nil
}

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.now = c.now.Add(d)
}

type scheduledMsg struct {
	after time.Duration
	msg   tea.Msg
}

type harness struct {
	t         *testing.T
	model     *Model
	client    *fakeJira
	connector *fakeConnector
	clock     *fakeClock
	opener    *fakeOpener
	pending   []tea.Msg
}

func newHarness(t *testing.T, client *fakeJira, connectErrs ...error) *harness {
	t.Helper()

	return newHarnessWithWarnings(t, client, nil, connectErrs...)
}

func newHarnessWithWarnings(t *testing.T, client *fakeJira, warnings []error, connectErrs ...error) *harness {
	t.Helper()

	h := &harness{
		t:         t,
		client:    client,
		connector: &fakeConnector{client: client, errs: connectErrs},
		clock:     &fakeClock{now: startTime},
		opener:    &fakeOpener{},
	}
	h.model = New(Config{
		Connect:    h.connector.connect,
		ConfigPath: configPathPlaceholder,
		Palette:    theme.Mocha(),
		Opener:     h.opener,
		Platform:   "darwin",
		Cache:      images.NewCache(t.TempDir()),
		Warnings:   warnings,
		Now:        h.clock.Now,
	})
	h.model.after = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg {
			return scheduledMsg{after: d, msg: fn(h.clock.now.Add(d))}
		}
	}
	h.model.Update(tea.WindowSizeMsg{Width: 140, Height: 40})

	return h
}

func (h *harness) send(msg tea.Msg) []tea.Msg {
	h.t.Helper()
	_, cmd := h.model.Update(msg)

	return runCmd(cmd)
}

func (h *harness) press(text string) []tea.Msg {
	return h.send(keyPress(text))
}

func (h *harness) deliver(msgs []tea.Msg) []tea.Msg {
	var next []tea.Msg

	for _, msg := range msgs {
		if scheduled, ok := msg.(scheduledMsg); ok {
			h.pending = append(h.pending, scheduled.msg)

			continue
		}

		next = append(next, h.send(msg)...)
	}

	return next
}

func (h *harness) settle(msgs []tea.Msg) {
	for len(msgs) > 0 {
		msgs = h.deliver(msgs)
	}
}

func (h *harness) start() {
	h.settle(runCmd(h.model.Init()))
}

func (h *harness) startLoaded() {
	h.t.Helper()
	h.start()

	if !h.model.list.loaded {
		h.t.Fatalf("list not loaded after startup: failure %v", h.model.failure)
	}
}

func runCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var msgs []tea.Msg

		for _, inner := range msg {
			msgs = append(msgs, runCmd(inner)...)
		}

		return msgs
	case spinner.TickMsg:
		return nil
	case nil:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

func keyPress(text string) tea.KeyPressMsg {
	switch text {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+r":
		return tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}
	case "ctrl+s":
		return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	}

	r := []rune(text)[0]

	return tea.KeyPressMsg{Code: r, Text: text}
}

func ticket(key string) jira.Issue {
	return jira.Issue{
		Key:     key,
		Summary: "summary of " + key,
		Status:  jira.Status{Name: "To Do", Category: jira.CategoryTodo},
		Updated: startTime.Add(-time.Hour),
	}
}

func tickets(prefix string, from, count int) []jira.Issue {
	issues := make([]jira.Issue, 0, count)

	for i := range count {
		issues = append(issues, ticket(fmt.Sprintf("%s-%d", prefix, from+i)))
	}

	return issues
}

func pageOf(token string, issues ...jira.Issue) jira.Page {
	return jira.Page{Issues: issues, NextPageToken: token}
}

func loadedClient(pages ...jira.Page) *fakeJira {
	return &fakeJira{me: jira.User{AccountID: "acc-1", DisplayName: "Alice M"}, pages: pages, count: 5}
}

func countMsgs[T any](msgs []tea.Msg) int {
	count := 0

	for _, msg := range msgs {
		if _, ok := msg.(T); ok {
			count++
		}
	}

	return count
}

func hasMsg[T any](msgs []tea.Msg) bool {
	return countMsgs[T](msgs) > 0
}

func viewText(m *Model) string {
	return stripANSI(m.View().Content)
}

func requireContains(t *testing.T, text string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Fatalf("view does not contain %q:\n%s", want, text)
		}
	}
}

func selectedKey(m *Model) string {
	issue, _ := m.list.selectedIssue()

	return issue.Key
}

func TestNotConfiguredShowsSetupScreen(t *testing.T) {
	h := newHarness(t, loadedClient(), config.ErrNotConfigured)
	h.start()

	if h.model.screen != screenSetup {
		t.Fatalf("screen %v, want setup", h.model.screen)
	}

	requireContains(t, viewText(h.model),
		"✗ not configured",
		"Jira site not configured",
		"herdr-jira takes the site and email from acli jira auth status, or from its",
		configPathPlaceholder,
		`site = "acme.atlassian.net"`,
		`email = "<your Atlassian email>"`,
		"Log in with acli jira auth login or create the file, then press r here:",
		"r retry · q close",
	)

	if len(h.client.calls) != 0 {
		t.Fatalf("jira called without settings: %v", h.client.calls)
	}
}

func TestNoTokenShowsTokenScreen(t *testing.T) {
	h := newHarness(t, loadedClient(), jira.ErrNoToken)
	h.start()

	if h.model.screen != screenSetup {
		t.Fatalf("screen %v, want setup", h.model.screen)
	}

	requireContains(t, viewText(h.model),
		"✗ no token",
		"Jira token not found",
		"Store it from any shell pane, then press r here:",
		"reads your Atlassian API token from the system keyring (service",
		"<plugin dir>/bin/herdr-jira --email "+testEmail+" login",
		"Create a classic token at id.atlassian.com/manage-profile/security/api-tokens",
	)
}

func TestLoginCommandUsesBinaryPath(t *testing.T) {
	tests := []struct {
		name   string
		binary string
		want   string
	}{
		{name: "placeholder", binary: "", want: "<plugin dir>/bin/herdr-jira --email " + testEmail + " login"},
		{name: "plain path", binary: "/opt/herdr-jira/bin/herdr-jira", want: "/opt/herdr-jira/bin/herdr-jira --email " + testEmail + " login"},
		{name: "path with a space", binary: "/opt/my plugins/herdr-jira", want: `"/opt/my plugins/herdr-jira" --email ` + testEmail + " login"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, loadedClient(), jira.ErrNoToken)
			h.model.binary = tt.binary
			h.start()

			requireContains(t, viewText(h.model), tt.want)
		})
	}
}

func TestUnauthorizedShowsRejectedScreen(t *testing.T) {
	client := loadedClient()
	client.meErr = &jira.APIError{Status: 401}
	h := newHarness(t, client)
	h.start()

	if h.model.screen != screenSetup {
		t.Fatalf("screen %v, want setup", h.model.screen)
	}

	requireContains(t, viewText(h.model),
		"✗ token rejected",
		"Can't reach Jira",
		"Token rejected for acme.atlassian.net (401 Unauthorized).",
		"<plugin dir>/bin/herdr-jira --email "+testEmail+" login",
		"Create a classic token at id.atlassian.com/manage-profile/security/api-tokens",
	)

	if len(h.client.searches) != 0 {
		t.Fatalf("searched after a rejected token: %d", len(h.client.searches))
	}
}

func TestSetupErrorsOfOtherKinds(t *testing.T) {
	tests := []struct {
		name       string
		connectErr error
		meErr      error
		want       []string
	}{
		{
			name:  "timeout",
			meErr: jira.ErrTimeout,
			want:  []string{"✗ can't reach Jira", "Can't reach Jira", "Jira did not answer within 15s (acme.atlassian.net).", "Press r to retry."},
		},
		{
			name:  "rate limited",
			meErr: &jira.APIError{Status: 429},
			want:  []string{"Jira rate limit (429 Too Many Requests) on acme.atlassian.net."},
		},
		{
			name:       "keyring failure",
			connectErr: errors.New("read jira token from the system keyring: locked"),
			want:       []string{"✗ setup failed", "Can't start herdr-jira", "read jira token from the system keyring: locked"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := loadedClient()
			client.meErr = tt.meErr
			var errs []error

			if tt.connectErr != nil {
				errs = append(errs, tt.connectErr)
			}

			h := newHarness(t, client, errs...)
			h.start()

			requireContains(t, viewText(h.model), tt.want...)
		})
	}
}

func TestFirstListFailureShowsSetupScreen(t *testing.T) {
	client := loadedClient()
	client.searchErr = jira.ErrNetwork
	h := newHarness(t, client)
	h.start()

	if h.model.screen != screenSetup {
		t.Fatalf("screen %v, want setup", h.model.screen)
	}

	requireContains(t, viewText(h.model), "Jira is unreachable (acme.atlassian.net).")
}

func TestSetupRetryReconnects(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))), jira.ErrNoToken)
	h.start()

	if msgs := h.press("x"); len(msgs) != 0 || h.connector.attempts != 1 {
		t.Fatalf("other keys must not retry: msgs %v attempts %d", msgs, h.connector.attempts)
	}

	h.settle(h.press("r"))

	if h.connector.attempts != 2 {
		t.Fatalf("connect attempts %d, want 2", h.connector.attempts)
	}

	if h.model.screen != screenList || !h.model.list.loaded {
		t.Fatalf("screen %v loaded %v, want the loaded list", h.model.screen, h.model.list.loaded)
	}
}

func TestMyselfSuccessStartsParallelRequests(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1")))
	client.projects = []jira.Project{{Key: "SHOP", Name: "Shop"}}
	client.statuses = []jira.Status{{Name: "To Do"}}
	client.sprintField = "customfield_10020"
	h := newHarness(t, client)

	connected := h.deliver(runCmd(h.model.Init()))

	if !hasMsg[response[jira.User]](connected) {
		t.Fatalf("connect did not request myself: %v", connected)
	}

	parallel := h.deliver(connected)

	if countMsgs[response[jira.Page]](parallel) != 1 || countMsgs[response[int]](parallel) != 1 ||
		countMsgs[response[[]jira.Project]](parallel) != 1 || countMsgs[response[[]jira.Status]](parallel) != 1 ||
		countMsgs[response[string]](parallel) != 1 {
		t.Fatalf("myself success did not start list, count, projects, statuses and fields: %#v", parallel)
	}

	h.settle(parallel)
	want := filter.Default()

	if search := client.searches[0]; search.jql != want.JQL() || search.pageToken != "" || search.limit != jira.DefaultPageSize {
		t.Fatalf("search %+v, want default JQL, first page, %d rows", search, jira.DefaultPageSize)
	}

	if len(client.counts) != 1 || client.counts[0] != want.Where() {
		t.Fatalf("counts %q, want %q", client.counts, want.Where())
	}

	m := h.model

	if m.me.DisplayName != "Alice M" || !m.total.loaded || m.total.value != 5 {
		t.Fatalf("me %+v total %+v", m.me, m.total)
	}

	if len(m.projects.value) != 1 || len(m.statuses.value) != 1 || m.sprintField.value != "customfield_10020" {
		t.Fatalf("sources not stored: %+v %+v %+v", m.projects, m.statuses, m.sprintField)
	}

	requireContains(t, viewText(m), "Jira  acme.atlassian.net · Alice M", "SHOP-1", "↻ updated 0s ago · every 60s")
}

func TestLoadingViewNamesFilter(t *testing.T) {
	h := newHarness(t, loadedClient())
	runCmd(h.model.Init())

	requireContains(t, viewText(h.model), "loading…", "Loading tickets · assignee me · project all · status not done")
}

func TestStaleListResponseDropped(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1")), pageOf("", ticket("BILL-1")), pageOf("", ticket("PAY-1")))
	h := newHarness(t, client)
	h.startLoaded()

	first := h.press("r")
	second := h.press("r")

	if err := client.searches[1].ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("first refresh context not cancelled: %v", err)
	}

	h.deliver(first)

	if selectedKey(h.model) != "SHOP-1" {
		t.Fatalf("stale response applied: %v", h.model.list.issues)
	}

	h.deliver(second)

	if selectedKey(h.model) != "PAY-1" {
		t.Fatalf("latest response not applied: %v", h.model.list.issues)
	}
}

func TestRefreshKeepsSelectionByKey(t *testing.T) {
	client := loadedClient(
		pageOf("", ticket("SHOP-1"), ticket("SHOP-2"), ticket("SHOP-3")),
		pageOf("", ticket("SHOP-9"), ticket("SHOP-3"), ticket("SHOP-1"), ticket("SHOP-2")),
	)
	h := newHarness(t, client)
	h.startLoaded()
	h.press("down")

	h.settle(h.press("r"))

	if selectedKey(h.model) != "SHOP-2" || h.model.list.selected != 3 {
		t.Fatalf("selected %q at %d, want SHOP-2 at 3", selectedKey(h.model), h.model.list.selected)
	}
}

func TestSelectionFallsBackWhenTicketLeaves(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1"), ticket("SHOP-2"), ticket("SHOP-3")), pageOf("", ticket("SHOP-1")))
	h := newHarness(t, client)
	h.startLoaded()
	h.press("down")
	h.press("down")

	h.settle(h.press("r"))

	if selectedKey(h.model) != "SHOP-1" {
		t.Fatalf("selected %q, want the last row SHOP-1", selectedKey(h.model))
	}
}

func TestSelectionStaysInBounds(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"), ticket("SHOP-2"))))
	h.startLoaded()

	h.press("up")

	if h.model.list.selected != 0 {
		t.Fatalf("selected %d after up at the top", h.model.list.selected)
	}

	h.press("down")
	h.press("down")

	if h.model.list.selected != 1 {
		t.Fatalf("selected %d after moving past the end", h.model.list.selected)
	}
}

func TestLoadMoreAppendsNextPage(t *testing.T) {
	client := loadedClient(pageOf("page-2", tickets("SHOP", 1, 6)...), pageOf("", tickets("SHOP", 7, 3)...))
	h := newHarness(t, client)
	h.startLoaded()

	if msgs := h.press("down"); countMsgs[response[jira.Page]](msgs) != 1 {
		t.Fatalf("down near the end started %d list requests, want 1", countMsgs[response[jira.Page]](msgs))
	} else {
		h.settle(msgs)
	}

	more := client.searches[1]

	if more.pageToken != "page-2" || more.limit != jira.DefaultPageSize || more.jql != filter.Default().JQL() {
		t.Fatalf("load more %+v", more)
	}

	if len(h.model.list.issues) != 9 || selectedKey(h.model) != "SHOP-2" || h.model.list.nextPageToken != "" {
		t.Fatalf("after load more: %d rows, selected %q, token %q", len(h.model.list.issues), selectedKey(h.model), h.model.list.nextPageToken)
	}

	if msgs := h.press("down"); hasMsg[response[jira.Page]](msgs) {
		t.Fatalf("load more without a next page: %v", msgs)
	}
}

func TestLoadMoreFailureShowsToast(t *testing.T) {
	client := loadedClient(pageOf("page-2", tickets("SHOP", 1, 3)...))
	h := newHarness(t, client)
	h.startLoaded()
	client.searchErr = jira.ErrTimeout

	h.settle(h.press("down"))

	requireContains(t, viewText(h.model), "✗ Couldn't load more tickets: Jira did not answer within 15s (acme.atlassian.net)")

	if len(h.model.list.issues) != 3 {
		t.Fatalf("rows changed after a failed load more: %d", len(h.model.list.issues))
	}
}

func TestClockRefreshKeepsEveryLoadedRowAndSelection(t *testing.T) {
	refreshed := append([]jira.Issue{ticket("SHOP-151")}, tickets("SHOP", 1, 99)...)
	refreshed[1].Summary = "fresh summary"
	client := loadedClient(
		pageOf("page-2", tickets("SHOP", 1, 50)...),
		pageOf("page-3", tickets("SHOP", 51, 50)...),
		pageOf("page-4", tickets("SHOP", 101, 50)...),
		pageOf("r-2", refreshed...),
		pageOf("r-3", tickets("SHOP", 100, 50)...),
	)
	h := newHarness(t, client)
	h.startLoaded()

	for range 119 {
		h.settle(h.press("down"))
	}

	if len(h.model.list.issues) != 150 || selectedKey(h.model) != "SHOP-120" {
		t.Fatalf("after loading more: %d rows, selected %q", len(h.model.list.issues), selectedKey(h.model))
	}

	searches := len(client.searches)
	h.clock.advance(2 * refreshInterval)
	h.settle(h.send(clockTickMsg{}))
	calls := client.searches[searches:]

	if len(calls) != 2 || calls[0].pageToken != "" || calls[0].limit != jira.MaxPageSize || calls[1].pageToken != "r-2" || calls[1].limit != jira.DefaultPageSize {
		t.Fatalf("refresh searches %+v, want 100 rows then the next 50", calls)
	}

	list := h.model.list

	if len(list.issues) != 150 || selectedKey(h.model) != "SHOP-120" || list.selected != 120 {
		t.Fatalf("after refresh: %d rows, selected %q at %d, want SHOP-120 at 120", len(list.issues), selectedKey(h.model), list.selected)
	}

	if list.issues[0].Key != "SHOP-151" || list.issues[1].Summary != "fresh summary" || list.nextPageToken != "r-3" {
		t.Fatalf("after refresh: first %q, second %q, token %q", list.issues[0].Key, list.issues[1].Summary, list.nextPageToken)
	}
}

func TestSearchWindowFetchesThroughSelectedRow(t *testing.T) {
	client := loadedClient(pageOf("r-2", tickets("SHOP", 7, 3)...), pageOf("", tickets("SHOP", 1, 3)...))

	page, err := searchWindow(context.Background(), client, "jql", refreshTarget{rows: 3, keep: "SHOP-3"})

	if err != nil || len(page.Issues) != 6 || indexOfKey(page.Issues, "SHOP-3") != 5 || page.NextPageToken != "" {
		t.Fatalf("window %d rows, SHOP-3 at %d, token %q, err %v", len(page.Issues), indexOfKey(page.Issues, "SHOP-3"), page.NextPageToken, err)
	}

	if len(client.searches) != 2 || client.searches[1].pageToken != "r-2" {
		t.Fatalf("searches %+v, want a second page for the selected row", client.searches)
	}
}

func TestSearchWindowStopsLookingForSelectedRow(t *testing.T) {
	client := loadedClient(
		pageOf("r-2", tickets("BILL", 1, 50)...),
		pageOf("r-3", tickets("BILL", 51, 50)...),
		pageOf("r-4", tickets("BILL", 101, 50)...),
		pageOf("r-5", tickets("BILL", 151, 50)...),
	)

	page, err := searchWindow(context.Background(), client, "jql", refreshTarget{rows: 3, keep: "SHOP-3"})

	if err != nil || len(client.searches) != 3 || len(page.Issues) != 150 || page.NextPageToken != "r-4" {
		t.Fatalf("%d searches, %d rows, token %q, err %v", len(client.searches), len(page.Issues), page.NextPageToken, err)
	}
}

func TestSearchWindowStopsOnRepeatedPage(t *testing.T) {
	client := loadedClient(pageOf("r-2", tickets("SHOP", 1, 3)...))

	page, err := searchWindow(context.Background(), client, "jql", refreshTarget{rows: 10})

	if err != nil || len(client.searches) != 2 || len(page.Issues) != 3 {
		t.Fatalf("%d searches, %d rows, err %v", len(client.searches), len(page.Issues), err)
	}
}

func TestSearchWindowError(t *testing.T) {
	client := loadedClient()
	client.searchErr = jira.ErrTimeout

	if _, err := searchWindow(context.Background(), client, "jql", refreshTarget{rows: 120}); !errors.Is(err, jira.ErrTimeout) {
		t.Fatalf("err %v, want the timeout", err)
	}
}

func TestRefreshPageSize(t *testing.T) {
	tests := []struct {
		missing int
		want    int
	}{
		{missing: -10, want: jira.DefaultPageSize},
		{missing: 0, want: jira.DefaultPageSize},
		{missing: 12, want: jira.DefaultPageSize},
		{missing: 80, want: 80},
		{missing: 150, want: jira.MaxPageSize},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.missing), func(t *testing.T) {
			if got := refreshPageSize(tt.missing); got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRefreshTarget(t *testing.T) {
	list := listState{issues: tickets("SHOP", 1, 120), selected: 7}

	if got := list.refreshTarget(); got != (refreshTarget{rows: 120, keep: "SHOP-8"}) {
		t.Fatalf("loaded list target %+v", got)
	}

	list.restart()

	if got := list.refreshTarget(); got != (refreshTarget{}) {
		t.Fatalf("new filter target %+v, want one page", got)
	}
}

func TestRefreshFailureKeepsList(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1"), ticket("SHOP-2")))
	h := newHarness(t, client)
	h.startLoaded()
	h.clock.advance(3 * time.Minute)
	client.searchErr = jira.ErrTimeout

	h.settle(h.press("r"))

	if h.model.screen != screenList || len(h.model.list.issues) != 2 {
		t.Fatalf("screen %v rows %d, want the list kept", h.model.screen, len(h.model.list.issues))
	}

	requireContains(t, viewText(h.model),
		"✗ refresh failed · data from 3m ago",
		"✗ Refresh failed: Jira did not answer within 15s (acme.atlassian.net). Showing the list from 3 min ago.",
		"r retry",
		"SHOP-2",
	)

	client.searchErr = nil
	client.pages = []jira.Page{pageOf("", ticket("SHOP-1"))}
	h.settle(h.press("r"))

	if h.model.list.refreshErr != nil || strings.Contains(viewText(h.model), "Refresh failed") {
		t.Fatalf("banner kept after a successful refresh: %v", h.model.list.refreshErr)
	}
}

func TestRefreshUnauthorizedShowsTokenScreen(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1")))
	h := newHarness(t, client)
	h.startLoaded()
	client.searchErr = &jira.APIError{Status: 401}

	h.settle(h.press("r"))

	if h.model.screen != screenSetup {
		t.Fatalf("screen %v after a 401 refresh, want the setup screen", h.model.screen)
	}

	requireContains(t, viewText(h.model), "Token rejected for acme.atlassian.net (401 Unauthorized).")
}

func TestClockTickSchedulesRefresh(t *testing.T) {
	client := loadedClient(pageOf("", ticket("SHOP-1")))
	h := newHarness(t, client)
	h.startLoaded()
	searches := len(client.searches)

	h.clock.advance(59 * time.Second)
	msgs := h.send(clockTickMsg{})

	if len(client.searches) != searches || len(msgs) != 1 || !hasMsg[scheduledMsg](msgs) {
		t.Fatalf("early tick: %d searches, msgs %v, want only the next tick", len(client.searches)-searches, msgs)
	}

	if next := msgs[0].(scheduledMsg); next.after != clockInterval {
		t.Fatalf("next tick after %v, want %v", next.after, clockInterval)
	}

	requireContains(t, viewText(h.model), "↻ updated 59s ago · every 60s")

	h.clock.advance(time.Second)
	msgs = h.send(clockTickMsg{})

	if !hasMsg[scheduledMsg](msgs) || !hasMsg[response[jira.Page]](msgs) || !hasMsg[response[int]](msgs) {
		t.Fatalf("due tick did not refresh list and count: %v", msgs)
	}

	if search := client.searches[len(client.searches)-1]; search.pageToken != "" || search.jql != filter.Default().JQL() {
		t.Fatalf("refresh search %+v", search)
	}

	if busy := h.send(clockTickMsg{}); hasMsg[response[jira.Page]](busy) {
		t.Fatal("refresh started while one is in flight")
	}
}

func TestClockTickSkipsSetupScreen(t *testing.T) {
	h := newHarness(t, loadedClient(), jira.ErrNoToken)
	h.start()
	h.clock.advance(2 * refreshInterval)

	if msgs := h.send(clockTickMsg{}); len(msgs) != 1 || !hasMsg[scheduledMsg](msgs) || h.connector.attempts != 1 {
		t.Fatalf("tick on the setup screen: msgs %v attempts %d", msgs, h.connector.attempts)
	}
}

func TestQuitCancelsRequests(t *testing.T) {
	for _, quitKey := range []string{"q", "ctrl+c"} {
		t.Run(quitKey, func(t *testing.T) {
			client := loadedClient(pageOf("", ticket("SHOP-1")))
			h := newHarness(t, client)
			h.startLoaded()
			h.press("r")
			inflight := client.searches[len(client.searches)-1].ctx

			msgs := h.press(quitKey)

			if !hasMsg[tea.QuitMsg](msgs) {
				t.Fatalf("quit key returned %v", msgs)
			}

			if !errors.Is(inflight.Err(), context.Canceled) || h.model.requests.anyBusy() {
				t.Fatalf("requests still active after quit: %v", inflight.Err())
			}
		})
	}
}

func TestQuitFromSetupScreen(t *testing.T) {
	h := newHarness(t, loadedClient(), config.ErrNotConfigured)
	h.start()

	if msgs := h.press("q"); !hasMsg[tea.QuitMsg](msgs) {
		t.Fatalf("q on the setup screen returned %v", msgs)
	}
}

func TestWarningsShownUntilKey(t *testing.T) {
	warnings := []error{errors.New("parse herdr config: bad toml"), errors.New("read image cache: denied")}
	h := newHarnessWithWarnings(t, loadedClient(pageOf("", ticket("SHOP-1"), ticket("SHOP-2"))), warnings)
	h.startLoaded()

	requireContains(t, viewText(h.model), "✗ parse herdr config: bad toml; read image cache: denied")

	h.press("down")

	if strings.Contains(viewText(h.model), "bad toml") {
		t.Fatal("warning toast kept after a key")
	}
}

func TestListHints(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	h.startLoaded()

	requireContains(t, viewText(h.model), "↑↓ move · enter open · / search · f filters · s sort · t status · o browser · y copy url · r refresh · ? help · q close")
}

func TestEmptyListState(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("")))
	h.startLoaded()

	requireContains(t, viewText(h.model), "No tickets", "Nothing matches: assignee me · project all · status not done")
}

func TestSpinnerTicksOnlyWhileBusy(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", ticket("SHOP-1"))))
	h.startLoaded()

	if cmd := h.model.handleSpinner(spinner.TickMsg{}); cmd != nil {
		t.Fatal("spinner kept ticking while idle")
	}

	h.press("r")

	if cmd := h.model.handleSpinner(h.model.spinner.Tick().(spinner.TickMsg)); cmd == nil {
		t.Fatal("spinner stopped while a request is in flight")
	}
}

func TestADFStylesFromPalette(t *testing.T) {
	palette := theme.Mocha()
	palette.Mauve = theme.Mocha().Red
	s := newStyles(palette)

	if s.adf.Heading.GetForeground() != palette.Red || !s.adf.Heading.GetBold() {
		t.Fatalf("heading style %v, want the palette's mauve slot in bold", s.adf.Heading.GetForeground())
	}

	if s.adf.CodeBlock.GetBackground() != palette.Mantle || s.adf.Card.GetBackground() != palette.Selection {
		t.Fatal("code block or card background not taken from the palette")
	}
}

func TestAges(t *testing.T) {
	tests := []struct {
		d         time.Duration
		wantShort string
		wantLong  string
	}{
		{d: -time.Second, wantShort: "0s", wantLong: "0 s"},
		{d: 12 * time.Second, wantShort: "12s", wantLong: "12 s"},
		{d: 3 * time.Minute, wantShort: "3m", wantLong: "3 min"},
		{d: 5 * time.Hour, wantShort: "5h", wantLong: "5 h"},
		{d: 50 * time.Hour, wantShort: "2d", wantLong: "2 d"},
	}

	for _, tt := range tests {
		t.Run(tt.d.String(), func(t *testing.T) {
			if got := shortAge(tt.d); got != tt.wantShort {
				t.Fatalf("shortAge %q, want %q", got, tt.wantShort)
			}

			if got := longAge(tt.d); got != tt.wantLong {
				t.Fatalf("longAge %q, want %q", got, tt.wantLong)
			}
		})
	}
}

func TestProgramShowsSetupScreenAndQuits(t *testing.T) {
	connector := &fakeConnector{errs: []error{jira.ErrNoToken}}
	model := New(Config{Connect: connector.connect, Palette: theme.Mocha(), Now: func() time.Time { return startTime }})
	tm := teatest.NewTestModel(t, model,
		teatest.WithInitialTermSize(140, 40),
		teatest.WithProgramOptions(tea.WithImageProtocol(tea.ImageProtocolKitty)),
	)

	teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
		return bytes.Contains(out, []byte("Jira token not found"))
	}, teatest.WithDuration(5*time.Second))

	tm.Send(keyPress("q"))
	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(5*time.Second)).(*Model)

	if !ok {
		t.Fatal("final model is not *Model")
	}

	if final.screen != screenSetup || final.width != 140 || connector.attempts != 1 {
		t.Fatalf("final screen %v width %d attempts %d", final.screen, final.width, connector.attempts)
	}
}
