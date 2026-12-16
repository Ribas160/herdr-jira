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
	sortWidth      = 60
	sortLabelWidth = 11
	sortCurrent    = "● "
	sortOther      = "○ "
	sortPrevArrow  = "‹ "
	sortNextArrow  = " ›"
)

type sortState struct {
	cursor  int
	reverse map[filter.SortField]bool
}

func (m *Model) openSort() tea.Cmd {
	if !m.connected() {
		return nil
	}

	current := m.filter.Sort
	m.sorting = &sortState{
		cursor:  max(slices.Index(filter.SortFields(), current.Field), 0),
		reverse: map[filter.SortField]bool{current.Field: current.Reverse},
	}

	return nil
}

func (m *Model) handleSortKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.pickerCancel):
		m.sorting = nil
	case key.Matches(msg, m.keys.pickerApply):
		return m.applySort()
	case key.Matches(msg, m.keys.sortDirection):
		field := m.sortCursorField()
		m.sorting.reverse[field] = !m.sorting.reverse[field]
	case key.Matches(msg, m.keys.sortUp):
		m.moveSortCursor(-1)
	case key.Matches(msg, m.keys.sortDown):
		m.moveSortCursor(1)
	}

	return nil
}

func (m *Model) sortCursorField() filter.SortField {
	return filter.SortFields()[m.sorting.cursor]
}

func (m *Model) moveSortCursor(delta int) {
	last := len(filter.SortFields()) - 1
	m.sorting.cursor = max(min(m.sorting.cursor+delta, last), 0)
}

func (m *Model) applySort() tea.Cmd {
	field := m.sortCursorField()
	next := filter.Sort{Field: field, Reverse: m.sorting.reverse[field]}
	m.sorting = nil

	if next == m.filter.Sort {
		return nil
	}

	m.filter.Sort = next

	return m.reload()
}

func (m *Model) renderSort() string {
	width := min(sortWidth, m.width)
	inner := max(width-pickerFrameWidth, 1)
	fields := filter.SortFields()
	lines := make([]string, 0, len(fields)+3)

	for i, field := range fields {
		lines = append(lines, m.sortLine(field, i == m.sorting.cursor, inner))
	}

	lines = append(lines, "", m.dividerLine(inner), m.styles.blue.Render(m.keys.sortBoxHints()))

	return m.styles.titledBox(sortTitle, strings.Join(lines, "\n"), width)
}

func (m *Model) sortLine(field filter.SortField, focused bool, width int) string {
	marker := m.styles.dim.Render(filterFormNoCursor)
	radio := m.styles.dim.Render(sortOther)
	label := m.styles.text.Render(adf.PadRight(field.Label(), sortLabelWidth))
	order := filter.Sort{Field: field, Reverse: m.sorting.reverse[field]}.Direction()
	value := m.styles.subtext.Render("  " + order)

	if field == m.filter.Sort.Field {
		radio = m.styles.blue.Render(sortCurrent)
	}

	if focused {
		marker = m.styles.blue.Render(filterFormCursor)
		label = m.styles.text.Bold(true).Render(adf.PadRight(field.Label(), sortLabelWidth))
		value = m.styles.blue.Render(sortPrevArrow) + m.styles.text.Render(order) + m.styles.blue.Render(sortNextArrow)
	}

	return lipgloss.NewStyle().MaxWidth(width).Render(marker + radio + label + value)
}

func (m *Model) sortHintLine() string {
	return renderHints(m.styles, m.keys.sortHints())
}
