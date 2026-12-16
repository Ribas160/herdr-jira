package ui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/filter"
)

const (
	sortTitle      = "Sort"
	sortWidth      = 64
	sortLabelWidth = 11
	sortCurrent    = "✓"
	sortNote       = "enter on the current sort reverses it"
)

type sortState struct {
	cursor int
}

func (m *Model) openSort() tea.Cmd {
	if !m.connected() {
		return nil
	}

	m.sorting = &sortState{cursor: max(slices.Index(filter.SortFields(), m.filter.Sort.Field), 0)}

	return nil
}

func (m *Model) handleSortKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.pickerCancel):
		m.sorting = nil
	case key.Matches(msg, m.keys.sortApply):
		return m.applySort()
	case key.Matches(msg, m.keys.up):
		m.moveSortCursor(-1)
	case key.Matches(msg, m.keys.down):
		m.moveSortCursor(1)
	}

	return nil
}

func (m *Model) moveSortCursor(delta int) {
	last := len(filter.SortFields()) - 1
	m.sorting.cursor = max(min(m.sorting.cursor+delta, last), 0)
}

func (m *Model) applySort() tea.Cmd {
	field := filter.SortFields()[m.sorting.cursor]
	m.sorting = nil

	if field == m.filter.Sort.Field {
		m.filter.Sort = m.filter.Sort.Toggled()
	} else {
		m.filter.Sort = filter.Sort{Field: field}
	}

	return m.reload()
}

func (m *Model) renderSort() string {
	width := min(sortWidth, m.width)
	inner := max(width-pickerFrameWidth, 1)
	fields := filter.SortFields()
	lines := make([]string, 0, len(fields)+5)

	for i, field := range fields {
		lines = append(lines, m.sortLine(field, i == m.sorting.cursor, inner))
	}

	lines = append(lines,
		"",
		m.styles.dim.Render(adf.Truncate(sortNote, inner)),
		m.dividerLine(inner),
		m.styles.blue.Render(m.keys.sortBoxHints()),
	)

	return m.styles.titledBox(sortTitle, strings.Join(lines, "\n"), width)
}

func (m *Model) sortLine(field filter.SortField, focused bool, width int) string {
	current := field == m.filter.Sort.Field
	marker := m.styles.dim.Render(filterFormNoCursor)
	label := m.styles.dim.Render(adf.PadRight(field.Label(), sortLabelWidth))
	text := filter.Sort{Field: field}.Text()
	textStyle := m.styles.dim

	if focused {
		marker = m.styles.blue.Render(filterFormCursor)
		label = m.styles.text.Bold(true).Render(adf.PadRight(field.Label(), sortLabelWidth))
	}

	check := ""

	if current {
		text, textStyle = m.filter.Sort.Text(), m.styles.text
		check = m.styles.green.Render(sortCurrent)
	}

	lead := marker + label
	textWidth := max(width-lipgloss.Width(lead)-lipgloss.Width(check)-filterFormPickGap, 1)
	body := textStyle.Render(adf.Truncate(text, textWidth))
	gap := max(width-lipgloss.Width(lead)-lipgloss.Width(body)-lipgloss.Width(check), 0)

	return lead + body + strings.Repeat(" ", gap) + check
}

func (m *Model) sortHintLine() string {
	return renderHints(m.styles, m.keys.sortHints())
}
