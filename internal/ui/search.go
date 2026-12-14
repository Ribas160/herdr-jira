package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const (
	searchDelay       = 300 * time.Millisecond
	searchPrompt      = "/ "
	searchPlaceholder = "search key, summary or description…"
	searchTextHint    = "summary · description"
	searchKeyHint     = "exact key · summary · description"
	searchProjectHint = "project · summary · description"
	searchTypeHint    = "type search"
	searchHintMargin  = 2
	keyOutsideText    = " may exist outside these filters: they always apply"
	projectTickets    = " tickets"
)

type searchDueMsg struct {
	seq int
}

func newSearchInput(palette theme.Palette) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = searchPlaceholder
	input.SetStyles(searchInputStyles(palette))

	return input
}

func searchInputStyles(palette theme.Palette) textinput.Styles {
	text, placeholder := fg(palette.Text), fg(palette.Dim)

	return textinput.Styles{
		Focused: textinput.StyleState{
			Text:        text.Background(palette.Selection),
			Placeholder: placeholder.Background(palette.Selection),
		},
		Blurred: textinput.StyleState{Text: text, Placeholder: placeholder},
		Cursor:  textinput.CursorStyle{Color: palette.Text, Shape: tea.CursorBlock},
	}
}

func searchInputWidth(width int) int {
	return max(width-lipgloss.Width(searchPrompt)-lipgloss.Width(searchKeyHint)-searchHintMargin-1, 1)
}

func (m *Model) searchFocused() bool {
	return m.search.Focused()
}

func (m *Model) focusSearch() tea.Cmd {
	m.search.CursorEnd()

	return m.search.Focus()
}

func (m *Model) handleSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.searchClear):
		m.search.Blur()

		return m.setSearchText("")
	case key.Matches(msg, m.keys.searchKeep, m.keys.searchList):
		m.search.Blur()

		return m.applySearch(m.search.Value())
	}

	return m.updateSearchInput(msg)
}

func (m *Model) updateSearchInput(msg tea.Msg) tea.Cmd {
	before := m.search.Value()
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)

	if m.search.Value() == before {
		return cmd
	}

	m.searchSeq++
	seq := m.searchSeq

	return tea.Batch(cmd, m.after(searchDelay, func(time.Time) tea.Msg {
		return searchDueMsg{seq: seq}
	}))
}

func (m *Model) handleSearchDue(msg searchDueMsg) tea.Cmd {
	if msg.seq != m.searchSeq {
		return nil
	}

	return m.applySearch(m.search.Value())
}

func (m *Model) setSearchText(text string) tea.Cmd {
	m.search.SetValue(text)

	return m.applySearch(text)
}

func (m *Model) applySearch(text string) tea.Cmd {
	m.searchSeq++

	changed := strings.TrimSpace(text) != strings.TrimSpace(m.filter.Text)
	m.filter.Text = text

	if !changed {
		return nil
	}

	return m.reload()
}

func (m *Model) reload() tea.Cmd {
	m.list.restart()
	m.total = source[int]{}

	return m.refresh()
}

func (m *Model) searchLine() string {
	hint := searchHint(m.filter, m.search.Value())

	if !m.searchFocused() {
		return m.spread(m.styles.blue.Render(searchPrompt)+m.search.View(), renderIfAny(m.styles.dim, hint))
	}

	bg := m.styles.palette.Selection
	left := m.styles.blue.Background(bg).Render(searchPrompt) + m.search.View()
	right := renderIfAny(m.styles.dim.Background(bg), hint)
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)

	return left + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gap)) + right
}

func searchHint(f filter.Filter, text string) string {
	f.Text = text
	_, project := f.TextProject()

	switch {
	case strings.TrimSpace(text) == "":
		return ""
	case filter.IsKey(text):
		return searchKeyHint
	case project:
		return searchProjectHint
	}

	return searchTextHint
}

func (m *Model) searchHintLine() string {
	return m.styles.dim.Render(searchTypeHint+dotSeparator) + renderHints(m.styles, m.keys.searchHints())
}

func (m *Model) keyOutsideLine() (string, bool) {
	text := strings.TrimSpace(m.filter.Text)

	if filter.IsKey(text) {
		return strings.ToUpper(text) + keyOutsideText, true
	}

	if project, ok := m.filter.TextProject(); ok {
		return project + projectTickets + keyOutsideText, true
	}

	return "", false
}

func renderIfAny(style lipgloss.Style, text string) string {
	if text == "" {
		return ""
	}

	return style.Render(text)
}
