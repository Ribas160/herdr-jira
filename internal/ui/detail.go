package ui

import (
	"context"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	detailGap  = "  "
	tabGap     = " "
	tabPadding = " "
)

type section int

const (
	sectionDescription section = iota
	sectionComments
	sectionAttachments
)

type detailState struct {
	key              string
	row              jira.Issue
	section          section
	mode             images.Mode
	err              error
	commentsErr      error
	scroll           int
	focus            int
	comment          int
	commentScroll    int
	commentFocus     int
	attachment       int
	attachmentScroll int
	fromLink         bool
	fromPane         string
}

type detailResult struct {
	key    string
	detail jira.Detail
}

type commentsResult struct {
	key      string
	comments jira.Comments
}

type detailTab struct {
	section section
	label   string
	count   string
}

func (m *Model) openSelected() tea.Cmd {
	row, ok := m.selectedTicket()

	if !ok {
		return nil
	}

	return m.openDetail(row)
}

func (m *Model) openDetail(row jira.Issue) tea.Cmd {
	m.dropTicketCaches()
	m.screen = screenDetail
	m.detail = &detailState{key: row.Key, row: row, mode: m.session.Images}

	return m.loadDetail()
}

func (m *Model) closeDetail() {
	m.dropTicketCaches()
	m.screen = screenList
	m.detail = nil
}

func (m *Model) dropTicketCaches() {
	m.requests.cancelPrefix(slotImage)
	m.inline = map[string]inlineImage{}
	m.adfRenders = map[string]renderedADF{}
}

func (m *Model) refetchDetail() tea.Cmd {
	m.dropFailedInlineImages()
	delete(m.details, m.detail.key)
	delete(m.comments, m.detail.key)
	m.detail.err = nil
	m.detail.commentsErr = nil
	m.detail.comment, m.detail.commentScroll, m.detail.commentFocus = 0, 0, 0

	return m.loadDetail()
}

func (m *Model) loadDetail() tea.Cmd {
	ticketKey := m.detail.key
	cmds := []tea.Cmd{m.loadInlineImages()}

	if _, fresh := m.cachedDetail(m.detail.row); !fresh && m.previewReady() {
		delete(m.comments, ticketKey)
		cmds = append(cmds, m.fetchDetail(ticketKey))
	}

	if _, cached := m.comments[ticketKey]; !cached {
		cmds = append(cmds, m.fetchComments(ticketKey))
	}

	return tea.Batch(append(cmds, m.spinner.Tick)...)
}

func (m *Model) fetchWaitingDetail() tea.Cmd {
	if m.detail == nil || !m.previewReady() || m.requests.busy(slotDetail) {
		return nil
	}

	if _, fresh := m.cachedDetail(m.detail.row); fresh {
		return nil
	}

	return m.fetchDetail(m.detail.key)
}

func (m *Model) fetchDetail(ticketKey string) tea.Cmd {
	client, sprintField := m.session.Client, m.sprintField.value
	fetch := func(ctx context.Context) (detailResult, error) {
		detail, err := client.Issue(ctx, ticketKey, sprintField)

		return detailResult{key: ticketKey, detail: detail}, err
	}

	return issue(m.requests, slotDetail, fetch)
}

func (m *Model) fetchComments(ticketKey string) tea.Cmd {
	client := m.session.Client
	fetch := func(ctx context.Context) (commentsResult, error) {
		comments, err := client.Comments(ctx, ticketKey)

		return commentsResult{key: ticketKey, comments: comments}, err
	}

	return issue(m.requests, slotComments, fetch)
}

func (m *Model) handleDetail(res response[detailResult]) tea.Cmd {
	if res.err == nil {
		m.details[res.value.key] = res.value.detail
	}

	if !m.showsDetail(res.value.key) {
		return nil
	}

	m.detail.err = res.err

	return m.loadInlineImages()
}

func (m *Model) handleComments(res response[commentsResult]) tea.Cmd {
	if res.err == nil {
		m.comments[res.value.key] = res.value.comments
	}

	if m.detail == nil || m.detail.key != res.value.key {
		return nil
	}

	m.detail.commentsErr = res.err
	m.clampSelectedComment()

	return m.loadInlineImages()
}

func (m *Model) showsDetail(ticketKey string) bool {
	return m.screen == screenDetail && m.detail != nil && m.detail.key == ticketKey
}

func (m *Model) shownDetail() (jira.Detail, bool) {
	if m.detail == nil || m.detail.err != nil {
		return jira.Detail{}, false
	}

	detail, ok := m.details[m.detail.key]

	return detail, ok
}

func (m *Model) handleDetailKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.back):
		m.closeDetail()
	case key.Matches(msg, m.keys.refresh):
		return m.refetchDetail()
	case key.Matches(msg, m.keys.description):
		m.detail.section = sectionDescription
	case key.Matches(msg, m.keys.commentsTab):
		m.detail.section = sectionComments
	case key.Matches(msg, m.keys.filesTab):
		m.detail.section = sectionAttachments
	case key.Matches(msg, m.keys.up):
		m.moveInSection(-1)
	case key.Matches(msg, m.keys.down):
		m.moveInSection(1)
	case key.Matches(msg, m.keys.nextImage):
		m.focusNextInSection()
	case key.Matches(msg, m.keys.openImage):
		return m.openInSection()
	case key.Matches(msg, m.keys.status):
		return m.openTransitions(m.detail.key, m.currentStatus())
	case key.Matches(msg, m.keys.browser):
		return m.openDetailInBrowser()
	case key.Matches(msg, m.keys.copyURL):
		return m.copyTicketURL(m.detail.key)
	}

	return nil
}

func (m *Model) moveInSection(delta int) {
	switch m.detail.section {
	case sectionDescription:
		m.scrollDescription(delta)
	case sectionComments:
		m.moveComment(delta)
	case sectionAttachments:
		m.moveAttachment(delta)
	}
}

func (m *Model) focusNextInSection() {
	switch m.detail.section {
	case sectionDescription:
		m.focusNextImage()
	case sectionComments:
		m.focusNextCommentImage()
	}
}

func (m *Model) openInSection() tea.Cmd {
	switch m.detail.section {
	case sectionDescription:
		return m.openDescriptionImage()
	case sectionComments:
		return m.openCommentImage()
	}

	return m.openAttachment()
}

func (m *Model) currentHeader() (jira.Issue, []string) {
	if detail, ok := m.shownDetail(); ok {
		return detail.Issue, detail.Labels
	}

	return m.detail.row, nil
}

func (m *Model) currentStatus() jira.Status {
	header, _ := m.currentHeader()

	return header.Status
}

func (m *Model) renderDetailHeader() string {
	header, labels := m.currentHeader()
	lines := []string{m.detailTitleLine(header), m.detailMetaLine(header, labels), m.detailTabs(), m.dividerLine(m.width)}

	if m.detail.fromLink {
		lines = append([]string{m.renderBreadcrumb()}, lines...)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) detailTitleLine(header jira.Issue) string {
	lead := m.styles.dim.Render(header.Key) + detailGap

	if header.Status.Name != "" {
		lead = m.statusText(header.Status) + detailGap + lead
	}

	right := m.styles.dim.Render("updated " + m.ageText(header.Updated))
	room := m.width - lipgloss.Width(lead) - lipgloss.Width(right) - 1
	title := m.styles.text.Bold(true).Render(adf.Truncate(header.Summary, room))

	return m.spread(lead+title, right)
}

func (m *Model) detailMetaLine(header jira.Issue, labels []string) string {
	parts := make([]string, 0, 6)

	if header.Type.Name != "" {
		parts = append(parts, m.styles.dim.Render(header.Type.Name))
	}

	if priority, style := m.styles.priority(header.Priority); priority != "" {
		parts = append(parts, style.Render(priority))
	}

	if project := projectLabel(header.Project); project != "" {
		parts = append(parts, m.styles.dim.Render(project))
	}

	parts = append(parts, m.styles.dim.Render("assignee "+userName(header.Assignee, unassignedText)))

	if header.Reporter != nil {
		parts = append(parts, m.styles.dim.Render("reporter "+header.Reporter.DisplayName))
	}

	if len(labels) > 0 {
		parts = append(parts, m.styles.dim.Render("labels ")+m.styles.teal.Render(strings.Join(labels, " ")))
	}

	line := strings.Join(parts, m.styles.dim.Render(dotSeparator))

	return lipgloss.NewStyle().MaxWidth(m.width).Render(line)
}

func (m *Model) detailTabs() string {
	tabs := m.tabList()
	parts := make([]string, 0, len(tabs))

	for _, tab := range tabs {
		parts = append(parts, m.renderTab(tab, tab.section == m.detail.section))
	}

	return strings.Join(parts, tabGap)
}

func (m *Model) tabList() []detailTab {
	commentCount, attachmentCount := "", ""

	if detail, ok := m.shownDetail(); ok {
		commentCount = strconv.Itoa(m.commentCount())
		attachmentCount = strconv.Itoa(len(detail.Attachments))
	}

	return []detailTab{
		{section: sectionDescription, label: "1 Description"},
		{section: sectionComments, label: "2 Comments", count: commentCount},
		{section: sectionAttachments, label: "3 Attachments", count: attachmentCount},
	}
}

func (m *Model) commentCount() int {
	if comments, ok := m.comments[m.detail.key]; ok {
		return comments.Total
	}

	return m.detail.row.CommentCount
}

func (m *Model) renderTab(tab detailTab, active bool) string {
	label, count := m.styles.subtext, m.styles.dim

	if active {
		background := m.styles.palette.Selection
		label = m.styles.blue.Bold(true).Background(background)
		count = m.styles.dim.Background(background)
	}

	if tab.count == "" {
		return label.Render(tabPadding + tab.label + tabPadding)
	}

	return label.Render(tabPadding+tab.label+" ") + count.Render(tab.count+tabPadding)
}

func (m *Model) renderDetailBody(height int) string {
	detail, ok := m.shownDetail()

	switch {
	case m.detail.err != nil:
		return m.renderDetailError()
	case !ok:
		return m.spinnerText(loadingText + m.detail.key + "…")
	case m.detail.section == sectionComments:
		return m.renderComments(detail, height)
	case m.detail.section == sectionAttachments:
		return m.renderAttachments(detail, height)
	}

	return m.renderDescription(detail, height)
}

func (m *Model) renderDetailError() string {
	text := couldNotLoadText + m.detail.key + ": " + errorReason(m.detail.err, m.session.Site) + "."

	return m.errorBanner(text)
}

func (m *Model) detailHintLine() string {
	return renderBackHints(m.styles, m.keys.back, m.keys.detailHints())
}

func (m *Model) ageText(t time.Time) string {
	if t.IsZero() {
		return missingValue
	}

	return relativeAge(m.now().Sub(t))
}
