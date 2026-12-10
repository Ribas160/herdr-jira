package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
)

const (
	noEntry          = -1
	peopleFailedText = "✗ Couldn't search people: "
)

var pickerTitles = map[pickerKind]string{
	pickerAssignee: "Assignee",
	pickerProject:  "Project",
	pickerStatus:   "Status",
}

var pickerGroupTitles = map[pickerKind]string{
	pickerAssignee: peopleGroupTitle,
	pickerProject:  projectGroupTitle,
	pickerStatus:   statusGroupTitle,
}

func (m *Model) renderPicker() string {
	width := min(pickerWidth, m.width)
	inner := max(width-pickerFrameWidth, 1)
	lines := []string{m.pickerSearchLine(inner), ""}
	lines = append(lines, m.pickerRows(inner)...)
	lines = append(lines,
		"",
		m.styles.dim.Render(adf.Truncate(m.pickerNote(), inner)),
		m.dividerLine(inner),
		m.styles.blue.Render(m.keys.pickerBoxHints()),
	)

	return m.styles.titledBox(pickerTitles[m.picker.kind], strings.Join(lines, "\n"), width)
}

func (m *Model) pickerSearchLine(width int) string {
	p := m.picker
	line := m.styles.dim.Render(pickerSearchPrompt)

	if p.kind == pickerAssignee && p.query.Value() == "" {
		line += m.styles.dim.Render(peopleSearchHint)
	}

	return lipgloss.NewStyle().MaxWidth(width).Render(line + p.query.View())
}

func (m *Model) pickerRows(width int) []string {
	lines := m.pickerLines(width)
	visible := m.pickerRowsVisible()
	cursorLine := lineOfEntry(lines, m.picker.cursor)
	start := max(min(cursorLine-visible/2, len(lines)-visible), 0)
	end := min(start+visible, len(lines))
	rows := make([]string, 0, end-start)

	for _, line := range lines[start:end] {
		rows = append(rows, line.text)
	}

	return rows
}

func lineOfEntry(lines []pickerLine, entry int) int {
	return max(slices.IndexFunc(lines, func(line pickerLine) bool { return line.entry == entry }), 0)
}

func (m *Model) pickerRowsVisible() int {
	return max(min(pickerMaxRows, m.bodyHeight()-pickerChromeLines-pickerFixedLines), 1)
}

func (m *Model) pickerLines(width int) []pickerLine {
	chosen, rest := m.chosenEntries(), m.restEntries()
	var lines []pickerLine

	if len(chosen) > 0 {
		lines = append(lines, m.groupLine(selectedGroupTitle))
		lines = append(lines, m.entryLines(chosen, 0, true, width)...)
	}

	lines = append(lines, m.groupLine(pickerGroupTitles[m.picker.kind]))
	lines = append(lines, m.entryLines(rest, len(chosen), false, width)...)

	if notice := m.pickerNotice(width); notice != "" {
		lines = append(lines, pickerLine{text: notice, entry: noEntry})
	}

	return lines
}

func (m *Model) groupLine(title string) pickerLine {
	return pickerLine{text: m.styles.dim.Bold(true).Render(title), entry: noEntry}
}

func (m *Model) entryLines(entries []pickerEntry, first int, checked bool, width int) []pickerLine {
	lines := make([]pickerLine, 0, len(entries))

	for i, entry := range entries {
		index := first + i
		lines = append(lines, pickerLine{text: m.entryRow(entry, checked, index == m.picker.cursor, width), entry: index})
	}

	return lines
}

func (m *Model) entryRow(entry pickerEntry, checked, selected bool, width int) string {
	painter := rowPainter{selected: selected, background: m.styles.palette.Selection}
	check := segment{text: "[ ]", width: pickerCheckWidth, style: m.styles.dim}

	if checked {
		check = segment{text: "[x]", width: pickerCheckWidth, style: m.styles.green}
	}

	segments := []segment{check}
	labelWidth := pickerLabelWidth

	if entry.note == "" {
		labelWidth = width - pickerCheckWidth
	}

	if entry.dotted {
		segments = append(segments, segment{text: "●", width: pickerDotWidth, style: m.styles.category(entry.category)})
		labelWidth -= pickerDotWidth
	}

	segments = append(segments, segment{text: entry.label, width: labelWidth, style: m.styles.text})

	if entry.note != "" {
		segments = append(segments, segment{text: entry.note, width: max(width-pickerCheckWidth-pickerLabelWidth, 0), style: m.styles.dim})
	}

	return painter.line(segments...)
}

func (m *Model) pickerNotice(width int) string {
	switch m.picker.kind {
	case pickerAssignee:
		return m.peopleNotice(width)
	case pickerProject:
		return m.sourceNotice(m.projects.loaded, m.projects.err, "projects", width)
	}

	return m.sourceNotice(m.statuses.loaded, m.statuses.err, "statuses", width)
}

func (m *Model) peopleNotice(width int) string {
	if !m.peopleAnswered() {
		return ""
	}

	switch {
	case m.picker.peopleErr != nil:
		return m.styles.errText.Render(adf.Truncate(peopleFailedText+errorReason(m.picker.peopleErr, m.session.Site), width))
	case len(m.picker.found.users) == 0:
		return m.styles.dim.Render(adf.Truncate(noPeopleText, width))
	}

	return ""
}

func (m *Model) sourceNotice(loaded bool, err error, what string, width int) string {
	switch {
	case err != nil:
		return m.styles.errText.Render(adf.Truncate(couldNotLoadText+what+": "+errorReason(err, m.session.Site), width))
	case !loaded:
		return m.styles.dim.Render("loading " + what + "…")
	}

	return ""
}

func (m *Model) pickerNote() string {
	chosen := m.chosenEntries()

	switch m.picker.kind {
	case pickerAssignee:
		return pickNote(len(chosen) == 0, anyAssigneeNote, defaultAssigneeNote)
	case pickerProject:
		return pickNote(len(chosen) == 0, defaultProjectsNote, allProjectsNote)
	}

	if !m.picker.custom {
		return defaultStatusNote
	}

	return pickNote(len(chosen) == 0, anyStatusNote, customStatusNote)
}

func pickNote(empty bool, whenEmpty, otherwise string) string {
	if empty {
		return whenEmpty
	}

	return otherwise
}

func (m *Model) pickerHintLine() string {
	return m.styles.dim.Render(pickerTypeHint+dotSeparator) + renderHints(m.styles, m.keys.pickerHints())
}
