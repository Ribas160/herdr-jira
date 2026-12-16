package ui

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	loadMoreMargin      = 5
	rowLines            = 2
	countLines          = 1
	rowIndent           = " "
	rowIndentWidth      = len(rowIndent)
	bulletColumnWidth   = 2
	keyColumnWidth      = 10
	statusColumnWidth   = 12
	priorityColumnWidth = 11
	updatedColumnWidth  = 4
	columnGap           = 1
	rowTrailWidth       = 1
	countsColumnWidth   = statusColumnWidth + columnGap + priorityColumnWidth + columnGap + updatedColumnWidth
	rowFixedWidth       = rowIndentWidth + bulletColumnWidth + keyColumnWidth + columnGap + columnGap + countsColumnWidth + rowTrailWidth
)

type listState struct {
	issues        []jira.Issue
	nextPageToken string
	loaded        bool
	selected      int
	offset        int
	updatedAt     time.Time
	attemptedAt   time.Time
	refreshErr    error
	replacing     bool
}

func (l listState) selectedIssue() (jira.Issue, bool) {
	if l.selected < 0 || l.selected >= len(l.issues) {
		return jira.Issue{}, false
	}

	return l.issues[l.selected], true
}

func (l listState) refreshTarget() refreshTarget {
	if l.replacing {
		return refreshTarget{}
	}

	selected, _ := l.selectedIssue()

	return refreshTarget{rows: len(l.issues), keep: selected.Key}
}

func (l *listState) restart() {
	l.nextPageToken = ""
	l.replacing = true
}

func (l *listState) apply(page jira.Page) {
	if l.replacing {
		l.replace(page)

		return
	}

	previous, hadSelection := l.selectedIssue()
	l.issues = slices.Clone(page.Issues)
	l.nextPageToken = page.NextPageToken
	l.loaded = true
	l.selected = l.indexAfterReload(previous.Key, hadSelection)
}

func (l *listState) replace(page jira.Page) {
	l.issues = slices.Clone(page.Issues)
	l.nextPageToken = page.NextPageToken
	l.loaded = true
	l.replacing = false
	l.selected = 0
	l.offset = 0
}

func (l *listState) appendPage(page jira.Page) {
	for _, fresh := range page.Issues {
		index := indexOfKey(l.issues, fresh.Key)

		if index >= 0 {
			l.issues[index] = fresh

			continue
		}

		l.issues = append(l.issues, fresh)
	}

	l.nextPageToken = page.NextPageToken
}

func (l listState) indexAfterReload(key string, hadSelection bool) int {
	if hadSelection {
		if index := indexOfKey(l.issues, key); index >= 0 {
			return index
		}
	}

	return min(l.selected, max(len(l.issues)-1, 0))
}

func (l *listState) move(delta int) {
	if len(l.issues) == 0 {
		return
	}

	l.selected = min(max(l.selected+delta, 0), len(l.issues)-1)
}

func (l *listState) keepVisible(visible int) {
	if l.selected < l.offset {
		l.offset = l.selected
	}

	if l.selected >= l.offset+visible {
		l.offset = l.selected - visible + 1
	}

	l.offset = min(max(l.offset, 0), max(len(l.issues)-visible, 0))
}

func (l listState) window(visible int) (int, int) {
	start := min(max(l.offset, 0), len(l.issues))

	return start, min(start+visible, len(l.issues))
}

func (l listState) nearEnd() bool {
	return l.nextPageToken != "" && l.selected >= len(l.issues)-loadMoreMargin
}

func indexOfKey(issues []jira.Issue, key string) int {
	return slices.IndexFunc(issues, func(issue jira.Issue) bool {
		return issue.Key == key
	})
}

type segment struct {
	text  string
	width int
	style lipgloss.Style
	right bool
}

type rowPainter struct {
	selected   bool
	background color.Color
}

func (p rowPainter) line(segments ...segment) string {
	var line strings.Builder

	for _, seg := range segments {
		style := seg.style

		if p.selected {
			style = style.Background(p.background)
		}

		text := adf.Truncate(seg.text, seg.width)

		if seg.right {
			text = padLeft(text, seg.width)
		}

		line.WriteString(style.Render(adf.PadRight(text, seg.width)))
	}

	return line.String()
}

func gap(width int) segment {
	return segment{text: "", width: width}
}

func rowsVisible(height int) int {
	return max((height-countLines)/rowLines, 1)
}

func (m *Model) renderList(width, height int) string {
	start, end := m.list.window(rowsVisible(height))
	rows := make([]string, 0, end-start)

	for i := start; i < end; i++ {
		rows = append(rows, m.renderRow(m.list.issues[i], i == m.list.selected, width))
	}

	rowsHeight := max(height-countLines, 0)
	block := lipgloss.NewStyle().Height(rowsHeight).MaxHeight(rowsHeight).Render(strings.Join(rows, "\n"))

	return block + "\n" + m.renderCountLine(width)
}

func (m *Model) renderRow(issue jira.Issue, selected bool, width int) string {
	painter := rowPainter{selected: selected, background: m.styles.palette.Selection}
	titleWidth := max(width-rowFixedWidth, 1)
	category := m.styles.category(issue.Status.Category)
	priority, priorityStyle := m.styles.priority(issue.Priority)
	title := m.styles.text.Bold(selected)

	first := painter.line(
		gap(rowIndentWidth),
		segment{text: "●", width: bulletColumnWidth, style: category},
		segment{text: issue.Key, width: keyColumnWidth, style: m.styles.dim},
		gap(columnGap),
		segment{text: issue.Summary, width: titleWidth, style: title},
		gap(columnGap),
		segment{text: issue.Status.Name, width: statusColumnWidth, style: category},
		gap(columnGap),
		segment{text: priority, width: priorityColumnWidth, style: priorityStyle},
		gap(columnGap),
		m.dateSegment(issue),
		gap(rowTrailWidth),
	)
	second := painter.line(
		gap(rowIndentWidth+bulletColumnWidth+keyColumnWidth+columnGap),
		segment{text: issueMeta(issue), width: titleWidth, style: m.styles.dim},
		gap(columnGap),
		segment{text: countsText(issue), width: countsColumnWidth, style: m.styles.dim},
		gap(rowTrailWidth),
	)

	return first + "\n" + second
}

func (m *Model) dateSegment(issue jira.Issue) segment {
	text, style := shortAge(m.now().Sub(issue.Updated)), m.styles.dim

	switch m.filter.Sort.Field {
	case filter.SortCreated:
		text = shortAge(m.now().Sub(issue.Created))
	case filter.SortDue:
		text, style = m.dueText(issue.Due)
	}

	return segment{text: text, width: updatedColumnWidth, style: style, right: true}
}

func (m *Model) dueText(due time.Time) (string, lipgloss.Style) {
	if due.IsZero() {
		return missingValue, m.styles.dim
	}

	days := m.daysUntil(due)

	if days < 0 {
		return fmt.Sprintf("-%dd", -days), m.styles.errText
	}

	return fmt.Sprintf("%dd", days), m.styles.dim
}

func (m *Model) dueLongText(due time.Time) (string, lipgloss.Style) {
	if due.IsZero() {
		return missingValue, m.styles.text
	}

	switch days := m.daysUntil(due); {
	case days < 0:
		return countText(-days, "day") + " late", m.styles.errText
	case days == 0:
		return "today", m.styles.text
	default:
		return "in " + countText(days, "day"), m.styles.text
	}
}

// Calendar days in the due date's own zone, so a date is never a day off around midnight.
func (m *Model) daysUntil(due time.Time) int {
	now := m.now().In(due.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, due.Location())

	return int(math.Round(due.Sub(today).Hours() / 24))
}

func issueMeta(issue jira.Issue) string {
	project := projectLabel(issue.Project)

	return joinNonEmpty(dotSeparator, issue.Type.Name, project, userName(issue.Assignee, unassignedText))
}

func countsText(issue jira.Issue) string {
	return fmt.Sprintf("✎ %-3d ▣ %d", issue.CommentCount, issue.AttachmentCount)
}

func (m *Model) renderCountLine(width int) string {
	text := fmt.Sprintf("showing %d", len(m.list.issues))

	if m.total.loaded {
		text += fmt.Sprintf(" of ~%d", m.total.value)
	}

	text += dotSeparator + m.filter.Sort.Text()

	if m.requests.busy(slotMore) {
		text += dotSeparator + m.spinner.View() + " loading more"
	}

	return m.styles.dim.Render(adf.Truncate(rowIndent+text, width))
}

func padLeft(text string, width int) string {
	return strings.Repeat(" ", max(width-lipgloss.Width(text), 0)) + text
}
