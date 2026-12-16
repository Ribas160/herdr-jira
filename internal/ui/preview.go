package ui

import (
	"context"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	previewWidth       = 50
	previewChrome      = 2
	previewGap         = 1
	previewMinWidth    = 110
	previewLabelWidth  = 10
	previewDelay       = 300 * time.Millisecond
	excerptMaxLines    = 6
	noDescriptionText  = "No description"
	loadingExcerptText = "loading description…"
	failedExcerptText  = "✗ Couldn't load the description"
)

type previewState struct {
	seq           int
	wantedKey     string
	wantedUpdated time.Time
	failedKey     string
}

type previewDueMsg struct {
	seq int
	key string
}

type previewResult struct {
	key    string
	detail jira.Detail
}

type gridRow struct {
	label string
	value string
	style lipgloss.Style
}

func (m *Model) showPreview() bool {
	return m.width >= previewMinWidth
}

func (m *Model) previewReady() bool {
	return m.sprintField.loaded || m.sprintField.err != nil
}

func (m *Model) cachedDetail(issue jira.Issue) (jira.Detail, bool) {
	detail, ok := m.details[issue.Key]

	return detail, ok && !detail.Updated.Before(issue.Updated)
}

func (m *Model) followSelection() tea.Cmd {
	issue, ok := m.list.selectedIssue()

	if !ok || m.screen != screenList || !m.showPreview() || !m.previewReady() {
		return nil
	}

	if issue.Key == m.preview.wantedKey && issue.Updated.Equal(m.preview.wantedUpdated) {
		return nil
	}

	m.preview.wantedKey, m.preview.wantedUpdated = issue.Key, issue.Updated
	m.preview.seq++

	if _, cached := m.cachedDetail(issue); cached {
		return nil
	}

	seq, key := m.preview.seq, issue.Key

	return m.after(previewDelay, func(time.Time) tea.Msg {
		return previewDueMsg{seq: seq, key: key}
	})
}

func (m *Model) handlePreviewDue(msg previewDueMsg) tea.Cmd {
	if msg.seq != m.preview.seq || !m.connected() {
		return nil
	}

	client, key, sprintField := m.session.Client, msg.key, m.sprintField.value
	fetch := func(ctx context.Context) (previewResult, error) {
		detail, err := client.Issue(ctx, key, sprintField)

		return previewResult{key: key, detail: detail}, err
	}

	return issue(m.requests, slotPreview, fetch)
}

func (m *Model) handlePreview(res response[previewResult]) {
	if res.err != nil {
		m.preview.failedKey = res.value.key

		return
	}

	m.details[res.value.key] = res.value.detail

	if m.preview.failedKey == res.value.key {
		m.preview.failedKey = ""
	}
}

func (m *Model) renderPreview(height int) string {
	issue, ok := m.list.selectedIssue()
	width := previewWidth - previewChrome
	contentHeight := max(height-countLines, 0)
	var lines []string

	if ok {
		lines = m.previewLines(issue, width, contentHeight)
	}

	content := lipgloss.NewStyle().Width(width).Height(contentHeight).MaxHeight(contentHeight).Render(strings.Join(lines, "\n"))
	hint := m.styles.blue.Render(adf.Truncate(m.keys.previewHint(), width))

	return m.styles.preview.Render(content + "\n" + adf.PadRight(hint, width))
}

func (m *Model) previewLines(issue jira.Issue, width, height int) []string {
	status := adf.Truncate(statusLabel(issue.Status), width-lipgloss.Width(issue.Key+titleGap))
	lines := []string{m.styles.dim.Render(issue.Key) + titleGap + m.styles.category(issue.Status.Category).Render(status)}
	lines = append(lines, strings.Split(m.styles.text.Bold(true).Width(width).Render(issue.Summary), "\n")...)

	for _, row := range m.previewGrid(issue) {
		label := m.styles.dim.Render(adf.PadRight(row.label, previewLabelWidth))
		lines = append(lines, label+row.style.Render(adf.Truncate(row.value, width-previewLabelWidth)))
	}

	return append(lines, m.excerptLines(issue, width, height-len(lines))...)
}

func (m *Model) previewGrid(issue jira.Issue) []gridRow {
	priority, priorityStyle := m.priorityValue(issue.Priority)

	return []gridRow{
		{label: "Type", value: valueOr(issue.Type.Name), style: m.styles.text},
		{label: "Priority", value: priority, style: priorityStyle},
		{label: "Project", value: valueOr(projectLabel(issue.Project)), style: m.styles.text},
		{label: "Assignee", value: userName(issue.Assignee, unassignedText), style: m.styles.text},
		{label: "Reporter", value: userName(issue.Reporter, missingValue), style: m.styles.text},
		m.sortDateRow(issue),
	}
}

func (m *Model) sortDateRow(issue jira.Issue) gridRow {
	switch m.filter.Sort.Field {
	case filter.SortCreated:
		return gridRow{label: "Created", value: m.ageText(issue.Created), style: m.styles.text}
	case filter.SortDue:
		value, style := m.dueLongText(issue.Due)

		return gridRow{label: "Due", value: value, style: style}
	}

	return gridRow{label: "Updated", value: relativeAge(m.now().Sub(issue.Updated)), style: m.styles.text}
}

func (m *Model) excerptLines(issue jira.Issue, width, room int) []string {
	if room <= 0 {
		return nil
	}

	detail, ok := m.cachedDetail(issue)

	switch {
	case !ok && m.preview.failedKey == issue.Key:
		return []string{m.styles.dim.Render(adf.Truncate(failedExcerptText, width))}
	case !ok:
		return []string{m.styles.dim.Render(adf.Truncate(loadingExcerptText, width))}
	}

	text := adf.PlainText(detail.Description)

	if text == "" {
		return []string{m.styles.dim.Render(noDescriptionText)}
	}

	return styledLines(m.styles.subtext, excerpt(text, width, min(room, excerptMaxLines)))
}

func (m *Model) priorityValue(priority *jira.Priority) (string, lipgloss.Style) {
	text, style := m.styles.priority(priority)

	if text == "" {
		return missingValue, style
	}

	return text, style
}

func excerpt(text string, width, maxLines int) []string {
	lines := strings.Split(lipgloss.Wrap(text, width, ""), "\n")

	if len(lines) <= maxLines {
		return lines
	}

	lines = lines[:maxLines]
	lines[maxLines-1] = adf.Truncate(lines[maxLines-1], width-1) + "…"

	return lines
}

func valueOr(value string) string {
	if value == "" {
		return missingValue
	}

	return value
}

func relativeAge(d time.Duration) string {
	const day = 24 * time.Hour

	d = max(d, 0)

	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return countText(int(d/time.Minute), "minute") + " ago"
	case d < day:
		return countText(int(d/time.Hour), "hour") + " ago"
	case d < 7*day:
		return countText(int(d/day), "day") + " ago"
	case d < 30*day:
		return countText(int(d/(7*day)), "week") + " ago"
	case d < 365*day:
		return countText(int(d/(30*day)), "month") + " ago"
	}

	return countText(int(d/(365*day)), "year") + " ago"
}
