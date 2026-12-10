package ui

import (
	"errors"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	transitionTitle       = "Change status · "
	transitionCursorWidth = 2
	transitionNameWidth   = 19
	transitionArrowGap    = 2
	transitionTargetWidth = 14
	asksForNote           = "asks for "
	needsJiraNote         = "needs fields in Jira ↗"
	commentLabel          = "Comment"
	commentHint           = " optional · posted with the status change"
	loadingTransitions    = " Loading transitions…"
	noTransitionsText     = "No transitions available from this status"
	applyingText          = " Changing the status…"
)

var fieldTypeLabels = map[string]string{
	"option-with-child": "cascading select",
	"datetime":          "date and time",
	"string":            "text",
	"option":            "select",
}

var arrayItemLabels = map[string]string{
	"option":    "multi-select",
	"string":    "labels",
	"user":      "users",
	"version":   "versions",
	"component": "components",
}

func (m *Model) renderTransition() string {
	t := m.transition
	width := min(pickerWidth, m.width)
	inner := max(width-pickerFrameWidth, 1)

	if t.form != nil {
		return m.styles.titledBox(t.form.transition.Name+dotSeparator+t.key, m.renderForm(inner), width)
	}

	lines := []string{m.styles.dim.Render("now ") + m.statusText(t.from)}
	lines = append(lines, m.transitionBody(inner)...)
	lines = append(lines, "", m.dividerLine(inner), m.styles.blue.Render(m.keys.transitionBoxHints()))

	return m.styles.titledBox(transitionTitle+t.key, strings.Join(lines, "\n"), width)
}

func (m *Model) transitionBody(width int) []string {
	t := m.transition

	switch {
	case t.loadErr != nil:
		return m.errorLines([]string{"Couldn't load transitions: " + errorReason(t.loadErr, m.session.Site)}, width)
	case !t.loaded:
		return []string{m.spinnerText(loadingTransitions)}
	case len(t.items) == 0:
		return []string{m.styles.dim.Render(noTransitionsText)}
	}

	lines := make([]string, 0, len(t.items)+4)

	for i, tr := range t.items {
		lines = append(lines, m.transitionRow(tr, i == t.cursor, width))
	}

	if tr, ok := t.selected(); ok && len(jiraOnlyFields(tr)) > 0 {
		lines = append(lines, "")
		lines = append(lines, m.needsBrowserBox(tr, width)...)
	}

	return append(lines, m.transitionFooter(width)...)
}

func (m *Model) transitionRow(tr jira.Transition, selected bool, width int) string {
	painter := rowPainter{selected: selected, background: m.styles.palette.Selection}
	cursor := ""

	if selected {
		cursor = "▸"
	}

	note, noteStyle := m.transitionNote(tr)
	used := transitionCursorWidth + transitionNameWidth + transitionArrowGap + 1 + transitionArrowGap + transitionTargetWidth

	return painter.line(
		segment{text: cursor, width: transitionCursorWidth, style: m.styles.blue},
		segment{text: tr.Name, width: transitionNameWidth, style: m.styles.text},
		gap(transitionArrowGap),
		segment{text: "→", width: 1, style: m.styles.dim},
		gap(transitionArrowGap),
		segment{text: statusLabel(tr.To), width: transitionTargetWidth, style: m.styles.category(tr.To.Category)},
		segment{text: note, width: max(width-used, 0), style: noteStyle},
	)
}

func (m *Model) transitionNote(tr jira.Transition) (string, lipgloss.Style) {
	if len(jiraOnlyFields(tr)) > 0 {
		return needsJiraNote, m.styles.dim
	}

	fields := formFields(tr)

	if len(fields) == 0 {
		return "", m.styles.dim
	}

	return asksForNote + strings.Join(fieldNames(fields), ", "), m.styles.yellow
}

func fieldNames(fields []jira.Field) []string {
	names := make([]string, 0, len(fields))

	for _, field := range fields {
		names = append(names, field.Name)
	}

	return names
}

func (m *Model) needsBrowserBox(tr jira.Transition, width int) []string {
	fields := jiraOnlyFields(tr)
	described := make([]string, 0, len(fields))

	for _, field := range fields {
		described = append(described, field.Name+" ("+fieldTypeLabel(field.Schema)+")")
	}

	text := tr.Name + " needs fields only Jira can edit: " + strings.Join(described, ", ") + "."
	link := m.styles.blue.Background(m.styles.palette.ErrorBg)
	var lines []string

	for _, line := range wrapLines(text, width-2) {
		lines = append(lines, m.styles.banner.Render(adf.PadRight(" "+line, width)))
	}

	return append(lines, link.Render(adf.PadRight(" enter opens "+m.transition.key+" in the browser", width)))
}

func fieldTypeLabel(schema jira.Schema) string {
	if schema.Type == "array" {
		return arrayLabel(schema.Items)
	}

	if label, ok := fieldTypeLabels[schema.Type]; ok {
		return label
	}

	if schema.Type == "" {
		return "unknown"
	}

	return strings.ReplaceAll(schema.Type, "-", " ")
}

func arrayLabel(items string) string {
	if label, ok := arrayItemLabels[items]; ok {
		return label
	}

	return "list"
}

func wrapLines(text string, width int) []string {
	lines := strings.Split(lipgloss.Wrap(text, max(width, 1), ""), "\n")

	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}

	return lines
}

func (m *Model) transitionFooter(width int) []string {
	t := m.transition

	switch {
	case t.applying:
		return []string{"", m.spinnerText(applyingText)}
	case t.err != nil:
		return append([]string{""}, m.errorLines(m.errorTexts(t.err), width)...)
	}

	return nil
}

func (m *Model) errorLines(texts []string, width int) []string {
	var lines []string

	for _, text := range texts {
		for _, line := range wrapLines("✗ "+text, width) {
			lines = append(lines, m.styles.errText.Render(line))
		}
	}

	return lines
}

func (m *Model) errorTexts(err error) []string {
	var apiErr *jira.APIError

	if !errors.As(err, &apiErr) || len(apiErr.Messages)+len(apiErr.FieldErrors) == 0 {
		return []string{errorReason(err, m.session.Site)}
	}

	return apiErr.Details(m.fieldName)
}

func (m *Model) fieldName(fieldKey string) string {
	t := m.transition
	fields := t.transitionFields()
	index := slices.IndexFunc(fields, func(field jira.Field) bool { return field.Key == fieldKey })

	if index < 0 {
		return fieldKey
	}

	return fields[index].Name
}

func (t *transitionState) transitionFields() []jira.Field {
	if t.form != nil {
		return t.form.transition.Fields
	}

	tr, _ := t.selected()

	return tr.Fields
}

func (m *Model) renderForm(width int) string {
	form := m.transition.form
	tr := form.transition
	lines := []string{m.statusText(m.transition.from) + m.styles.dim.Render(" → ") + m.statusText(tr.To), ""}

	for i, field := range form.fields {
		lines = append(lines, m.renderFormField(field, i == form.focus, form.checked)...)
		lines = append(lines, "")
	}

	lines = append(lines, m.styles.text.Render(commentLabel)+m.styles.dim.Render(commentHint), m.inputBox(form.comment.View()))
	lines = append(lines, m.transitionFooter(width)...)
	lines = append(lines,
		"",
		m.dividerLine(width),
		m.styles.blue.Render(m.keys.formBoxActions())+m.styles.dim.Render(m.keys.formBoxExtra()),
	)

	return strings.Join(lines, "\n")
}

func (m *Model) renderFormField(field formField, focused, checked bool) []string {
	lines := []string{m.styles.text.Render(field.field.Name) + m.styles.errText.Render(" *")}

	switch field.field.Kind {
	case jira.FieldChoice:
		lines = append(lines, m.choiceRows(field, focused)...)
	case jira.FieldText:
		lines = append(lines, m.inputBox(field.text.View()))
	case jira.FieldRichText:
		lines = append(lines, m.inputBox(field.area.View()))
	}

	if checked && field.missing() {
		lines = append(lines, m.styles.errText.Render(validationText(field.field)))
	}

	return lines
}

func validationText(field jira.Field) string {
	name := strings.ToLower(field.Name)

	if field.Kind == jira.FieldChoice {
		return "Pick a " + name
	}

	return "Fill in " + name
}

func (m *Model) choiceRows(field formField, focused bool) []string {
	width := m.formInputWidth() + inputBorderWidth
	rows := make([]string, 0, len(field.field.Allowed))

	for i, option := range field.field.Allowed {
		painter := rowPainter{selected: focused && i == field.cursor, background: m.styles.palette.Selection}
		radio := segment{text: "( )", width: pickerCheckWidth, style: m.styles.dim}

		if i == field.chosen {
			radio = segment{text: "(•)", width: pickerCheckWidth, style: m.styles.green}
		}

		rows = append(rows, painter.line(radio, segment{text: option.Label, width: width - pickerCheckWidth, style: m.styles.text}))
	}

	return rows
}

func (m *Model) inputBox(content string) string {
	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(m.styles.palette.Border).
		Background(m.styles.palette.Mantle).
		Width(m.formInputWidth() + inputBorderWidth).
		Render(content)
}

func (m *Model) transitionHintLine() string {
	if m.transition.form != nil {
		return renderHints(m.styles, m.keys.formHints())
	}

	return renderHints(m.styles, m.keys.transitionHints())
}
