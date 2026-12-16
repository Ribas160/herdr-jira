package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
)

const (
	helpTitle      = "Keys"
	helpWidth      = 80
	helpKeyWidth   = 8
	helpColumnGap  = 4
	helpColumnSize = 35
	typeKey        = "type"
)

type helpEntry struct {
	key  string
	desc string
}

type helpGroup struct {
	title   string
	entries []helpEntry
}

func helpColumns(k keyMap) [][]helpGroup {
	return [][]helpGroup{
		{
			{title: "List", entries: []helpEntry{
				helpFor(k.up, "move"),
				helpFor(k.open, "open ticket"),
				helpFor(k.search, "search"),
				helpFor(k.openFilters, "filters form"),
				helpFor(k.sort, "sort"),
				helpFor(k.status, "change status"),
				helpFor(k.browser, "open in browser"),
				helpFor(k.copyURL, "copy ticket url"),
				helpFor(k.refresh, "refresh"),
				helpFor(k.help, "keys"),
				helpFor(k.quit, "close"),
			}},
			{title: "Search", entries: []helpEntry{
				{typeKey, "search text or key"},
				helpFor(k.searchKeep, "keep text, back to list"),
				helpFor(k.searchList, "back to list"),
				helpFor(k.searchClear, "clear search"),
			}},
			{title: "Filters form and pickers", entries: []helpEntry{
				{typeKey, "search / filter entries"},
				helpFor(k.pickerUp, "field / move"),
				{k.pickerToggle.Help().Key, "pick / toggle"},
				helpFor(k.pickerApply, "apply"),
				helpFor(k.pickerReset, "reset to default"),
				helpFor(k.pickerCancel, "cancel"),
			}},
		},
		{
			{title: "Detail", entries: []helpEntry{
				helpFor(k.sections, "section"),
				helpFor(k.scroll, "scroll"),
				helpFor(k.nextImage, "next image"),
				helpFor(k.openImage, "open image"),
				helpFor(k.status, "change status"),
				helpFor(k.browser, "open in browser"),
				helpFor(k.copyURL, "copy ticket url"),
				helpFor(k.refresh, "refresh"),
				helpFor(k.back, "back to list"),
			}},
			{title: "Viewer", entries: []helpEntry{
				helpFor(k.previousImage, "previous / next image"),
				helpFor(k.previewImage, k.previewImage.Help().Desc),
				helpFor(k.browser, "open in browser"),
				helpFor(k.back, "back"),
			}},
			{title: "Sort", entries: []helpEntry{
				helpFor(k.pickerUp, "move"),
				helpFor(k.pickerApply, "sort by it · again reverses"),
				helpFor(k.pickerCancel, "cancel"),
			}},
			{title: "Status change", entries: []helpEntry{
				helpFor(k.formOption, "move / option"),
				helpFor(k.pickerApply, "apply transition"),
				helpFor(k.formField, "next field"),
				helpFor(k.formChoose, "choose option"),
				helpFor(k.formApply, "apply with fields"),
				helpFor(k.back, "back / cancel"),
			}},
		},
	}
}

func helpFor(binding key.Binding, desc string) helpEntry {
	return helpEntry{key: binding.Help().Key, desc: desc}
}

func (m *Model) handleHelpKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, m.keys.closeHelp) {
		m.helpOpen = false
	}

	return nil
}

func (m *Model) renderHelp() string {
	groupedColumns := helpColumns(m.keys)
	columns := make([]string, 0, len(groupedColumns))

	for i, groups := range groupedColumns {
		if i > 0 {
			columns = append(columns, strings.Repeat(" ", helpColumnGap))
		}

		columns = append(columns, m.renderHelpColumn(groups))
	}

	body := lipgloss.JoinHorizontal(lipgloss.Top, columns...)
	content := body + "\n\n" + m.styles.blue.Render(hintText(m.keys.closeHelp))

	return m.styles.titledBox(helpTitle, content, min(helpWidth, m.width))
}

func (m *Model) renderHelpColumn(groups []helpGroup) string {
	var lines []string

	for i, group := range groups {
		if i > 0 {
			lines = append(lines, "")
		}

		lines = append(lines, m.styles.dim.Bold(true).Render(group.title))

		for _, entry := range group.entries {
			lines = append(lines, m.styles.blue.Render(adf.PadRight(entry.key, helpKeyWidth))+m.styles.text.Render(entry.desc))
		}
	}

	return lipgloss.NewStyle().Width(helpColumnSize).Render(strings.Join(lines, "\n"))
}
