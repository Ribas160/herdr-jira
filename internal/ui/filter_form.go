package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const (
	filterFormTitle      = "Filters"
	filterFormWidth      = 72
	filterFormLabelWidth = 10
	filterFormPickGap    = 2
	filterSearchLimit    = 100
	filterFormCursor     = "▸ "
	filterFormNoCursor   = "  "
	noSearchText         = "none"
)

type filterFormRow int

const (
	filterRowAssignee filterFormRow = iota
	filterRowProject
	filterRowStatus
	filterRowSearch
)

var filterRowLabels = []string{"Assignee", "Project", "Status", "Search"}

var filterRowPickers = map[filterFormRow]pickerKind{
	filterRowAssignee: pickerAssignee,
	filterRowProject:  pickerProject,
	filterRowStatus:   pickerStatus,
}

type filterFormState struct {
	draft  filter.Filter
	cursor filterFormRow
	search textinput.Model
}

func (f *filterFormState) onSearch() bool {
	return f.cursor == filterRowSearch
}

func newFilterSearchInput(palette theme.Palette, text string) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.CharLimit = filterSearchLimit
	input.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: fg(palette.Text)},
		Blurred: textinput.StyleState{Text: fg(palette.Text)},
		Cursor:  textinput.CursorStyle{Color: palette.Text, Shape: tea.CursorBlock},
	})
	input.SetValue(text)

	return input
}

func (m *Model) openFilterForm() tea.Cmd {
	if !m.connected() {
		return nil
	}

	search := newFilterSearchInput(m.styles.palette, strings.TrimSpace(m.filter.Text))
	m.filterForm = &filterFormState{draft: m.filter, search: search}

	return nil
}

func (m *Model) handleFilterFormKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.pickerCancel):
		m.filterForm = nil
	case key.Matches(msg, m.keys.pickerApply):
		return m.applyFilterForm()
	case key.Matches(msg, m.keys.pickerReset):
		m.resetFilterForm()
	case key.Matches(msg, m.keys.filterUp):
		return m.moveFilterForm(-1)
	case key.Matches(msg, m.keys.filterDown):
		return m.moveFilterForm(1)
	case m.filterForm.onSearch():
		return m.updateFilterFormSearch(msg)
	case key.Matches(msg, m.keys.filterPick):
		return m.openFormPicker()
	}

	return nil
}

func (m *Model) moveFilterForm(delta int) tea.Cmd {
	form := m.filterForm
	form.cursor = max(min(form.cursor+filterFormRow(delta), filterRowSearch), filterRowAssignee)

	if form.onSearch() {
		form.search.CursorEnd()

		return form.search.Focus()
	}

	form.search.Blur()

	return nil
}

func (m *Model) updateFilterFormSearch(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	m.filterForm.search, cmd = m.filterForm.search.Update(msg)

	return cmd
}

func (m *Model) openFormPicker() tea.Cmd {
	kind, ok := filterRowPickers[m.filterForm.cursor]

	if !ok {
		return nil
	}

	return m.openPicker(kind, m.filterForm.draft)
}

func (m *Model) resetFilterForm() {
	form := m.filterForm
	form.draft = filter.Default()
	form.draft.KnownProjects = m.filter.KnownProjects
	form.draft.Sort = m.filter.Sort
	form.search.SetValue("")
}

func (m *Model) applyFilterForm() tea.Cmd {
	next := m.filterForm.draft
	next.Text = strings.TrimSpace(m.filterForm.search.Value())
	m.filterForm = nil
	m.search.SetValue(next.Text)
	m.searchSeq++
	changed := next.JQL() != m.filter.JQL()
	m.filter = next

	if !changed {
		return nil
	}

	return m.reload()
}

func (m *Model) renderFilterForm() string {
	width := min(filterFormWidth, m.width)
	inner := max(width-pickerFrameWidth, 1)
	lines := make([]string, 0, len(filterRowLabels)+3)

	for row := range filterRowLabels {
		lines = append(lines, m.filterFormLine(filterFormRow(row), inner))
	}

	lines = append(lines, "", m.dividerLine(inner), m.styles.blue.Render(m.keys.pickerBoxHints()))

	return m.styles.titledBox(filterFormTitle, strings.Join(lines, "\n"), width)
}

func (m *Model) filterFormLine(row filterFormRow, width int) string {
	form := m.filterForm
	focused := row == form.cursor
	marker := m.styles.dim.Render(filterFormNoCursor)
	label := m.styles.dim.Render(adf.PadRight(filterRowLabels[row], filterFormLabelWidth))

	if focused {
		marker = m.styles.blue.Render(filterFormCursor)
		label = m.styles.text.Bold(true).Render(adf.PadRight(filterRowLabels[row], filterFormLabelWidth))
	}

	lead := marker + label
	valueWidth := max(width-lipgloss.Width(lead), 1)

	if row == filterRowSearch && focused {
		form.search.SetWidth(max(valueWidth-1, 1))

		return lead + form.search.View()
	}

	pick := ""

	if focused {
		pick = m.styles.blue.Render(m.keys.filterPick.Help().Key) + m.styles.dim.Render(" "+m.keys.filterPick.Help().Desc)
		valueWidth = max(valueWidth-lipgloss.Width(pick)-filterFormPickGap, 1)
	}

	value := m.styles.text.Render(adf.Truncate(m.filterFormValue(row), valueWidth))
	gap := max(width-lipgloss.Width(lead)-lipgloss.Width(value)-lipgloss.Width(pick), 0)

	return lead + value + strings.Repeat(" ", gap) + pick
}

func (m *Model) filterFormValue(row filterFormRow) string {
	form := m.filterForm

	if row == filterRowSearch {
		text := strings.TrimSpace(form.search.Value())

		if text == "" {
			return noSearchText
		}

		return "“" + text + "”"
	}

	return form.draft.Summary()[row].Value
}

func (m *Model) filterFormHintLine() string {
	if m.filterForm.onSearch() {
		return m.styles.dim.Render(searchTypeHint+dotSeparator) + renderHints(m.styles, m.keys.filterSearchHints())
	}

	return renderHints(m.styles, m.keys.filterFormHints())
}
