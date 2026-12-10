package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const (
	textAreaRows       = 3
	commentPlaceholder = "Add a comment…"
	noChoice           = -1
	inputBorderWidth   = 2
)

type transitionForm struct {
	transition jira.Transition
	fields     []formField
	comment    textarea.Model
	focus      int
	checked    bool
}

type formField struct {
	field  jira.Field
	cursor int
	chosen int
	text   textinput.Model
	area   textarea.Model
}

func newFormTextArea(palette theme.Palette, placeholder string) textarea.Model {
	area := textarea.New()
	area.Prompt = ""
	area.Placeholder = placeholder
	area.ShowLineNumbers = false
	area.SetHeight(textAreaRows)
	area.SetStyles(formTextAreaStyles(palette))

	return area
}

func newFormTextInput(palette theme.Palette) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	text := fg(palette.Text).Background(palette.Mantle)
	input.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: text},
		Blurred: textinput.StyleState{Text: text},
		Cursor:  textinput.CursorStyle{Color: palette.Text, Shape: tea.CursorBlock},
	})

	return input
}

func formTextAreaStyles(palette theme.Palette) textarea.Styles {
	text := fg(palette.Text).Background(palette.Mantle)
	state := textarea.StyleState{
		Base:        text,
		Text:        text,
		CursorLine:  text,
		EndOfBuffer: text,
		Placeholder: fg(palette.Dim).Background(palette.Mantle),
	}

	return textarea.Styles{
		Focused: state,
		Blurred: state,
		Cursor:  textarea.CursorStyle{Color: palette.Text, Shape: tea.CursorBlock},
	}
}

func (m *Model) openForm(tr jira.Transition) tea.Cmd {
	width := m.formInputWidth()
	form := &transitionForm{transition: tr, comment: newFormTextArea(m.styles.palette, commentPlaceholder)}
	form.comment.SetWidth(width)

	for _, field := range formFields(tr) {
		form.fields = append(form.fields, m.newFormField(field, width))
	}

	m.transition.form = form
	m.transition.err = nil

	return m.focusFormInput()
}

func (m *Model) newFormField(field jira.Field, width int) formField {
	entry := formField{field: field, chosen: noChoice}

	switch field.Kind {
	case jira.FieldText:
		entry.text = newFormTextInput(m.styles.palette)
		entry.text.SetWidth(width)
	case jira.FieldRichText:
		entry.area = newFormTextArea(m.styles.palette, "")
		entry.area.SetWidth(width)
	}

	return entry
}

func (m *Model) formInputWidth() int {
	return max(min(pickerWidth, m.width)-pickerFrameWidth-inputBorderWidth, 1)
}

func (m *Model) handleFormKey(msg tea.KeyPressMsg) tea.Cmd {
	form := m.transition.form

	switch {
	case key.Matches(msg, m.keys.back):
		m.transition.form = nil
		m.transition.err = nil

		return nil
	case key.Matches(msg, m.keys.formApply):
		return m.submitForm()
	case key.Matches(msg, m.keys.formField):
		form.focus = (form.focus + 1) % (len(form.fields) + 1)

		return m.focusFormInput()
	}

	if field := form.focusedField(); field != nil && field.field.Kind == jira.FieldChoice {
		field.handleChoiceKey(msg, m.keys)

		return nil
	}

	return m.updateFormInput(msg)
}

func (f *transitionForm) focusedField() *formField {
	if f.focus >= len(f.fields) {
		return nil
	}

	return &f.fields[f.focus]
}

func (f *formField) handleChoiceKey(msg tea.KeyPressMsg, keys keyMap) {
	last := len(f.field.Allowed) - 1

	switch {
	case key.Matches(msg, keys.pickerUp):
		f.cursor = max(f.cursor-1, 0)
	case key.Matches(msg, keys.pickerDown):
		f.cursor = min(f.cursor+1, last)
	case key.Matches(msg, keys.formChoose):
		f.chosen = f.cursor
	}
}

func (m *Model) focusFormInput() tea.Cmd {
	form := m.transition.form
	form.comment.Blur()

	for i := range form.fields {
		form.fields[i].text.Blur()
		form.fields[i].area.Blur()
	}

	field := form.focusedField()

	switch {
	case field == nil:
		return form.comment.Focus()
	case field.field.Kind == jira.FieldText:
		return field.text.Focus()
	case field.field.Kind == jira.FieldRichText:
		return field.area.Focus()
	}

	return nil
}

func (m *Model) updateFormInput(msg tea.Msg) tea.Cmd {
	form := m.transition.form
	field := form.focusedField()
	var cmd tea.Cmd

	switch {
	case field == nil:
		form.comment, cmd = form.comment.Update(msg)
	case field.field.Kind == jira.FieldText:
		field.text, cmd = field.text.Update(msg)
	case field.field.Kind == jira.FieldRichText:
		field.area, cmd = field.area.Update(msg)
	}

	return cmd
}

func (m *Model) submitForm() tea.Cmd {
	form := m.transition.form

	if form.missingValues() {
		form.checked = true

		return nil
	}

	return m.applyTransition(form.transition, form.values(), form.comment.Value())
}

func (f *transitionForm) missingValues() bool {
	for _, field := range f.fields {
		if field.missing() {
			return true
		}
	}

	return false
}

func (f formField) missing() bool {
	if f.field.Kind == jira.FieldChoice {
		return f.chosen == noChoice
	}

	return strings.TrimSpace(f.value()) == ""
}

func (f formField) value() string {
	switch f.field.Kind {
	case jira.FieldChoice:
		if f.chosen == noChoice {
			return ""
		}

		return f.field.Allowed[f.chosen].ID
	case jira.FieldText:
		return f.text.Value()
	}

	return f.area.Value()
}

func (f *transitionForm) values() []jira.FieldValue {
	values := make([]jira.FieldValue, 0, len(f.fields))

	for _, field := range f.fields {
		values = append(values, jira.FieldValue{Key: field.field.Key, Kind: field.field.Kind, Value: field.value()})
	}

	return values
}
