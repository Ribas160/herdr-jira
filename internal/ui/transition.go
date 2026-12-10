package ui

import (
	"context"
	"errors"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	hiddenByFilterText = " · hidden by the status filter"
	moveFailedText     = "✗ Couldn't change the status of "
	browseSlotPrefix   = "browse:"
)

type transitionState struct {
	key      string
	from     jira.Status
	items    []jira.Transition
	loaded   bool
	loadErr  error
	cursor   int
	applying bool
	err      error
	form     *transitionForm
}

type transitionsResult struct {
	key   string
	items []jira.Transition
}

type moveResult struct {
	key        string
	transition jira.Transition
	values     []jira.FieldValue
}

type ticketOpenResult struct {
	key string
}

func (m *Model) openTransitionsForSelected() tea.Cmd {
	row, ok := m.selectedTicket()

	if !ok {
		return nil
	}

	return m.openTransitions(row.Key, row.Status)
}

func (m *Model) openTransitions(ticketKey string, from jira.Status) tea.Cmd {
	if !m.connected() {
		return nil
	}

	m.transition = &transitionState{key: ticketKey, from: from}
	client := m.session.Client
	load := func(ctx context.Context) (transitionsResult, error) {
		items, err := client.Transitions(ctx, ticketKey)

		return transitionsResult{key: ticketKey, items: items}, err
	}

	return tea.Batch(issue(m.requests, slotMoves, load), m.spinner.Tick)
}

func (m *Model) closeTransition() {
	m.requests.cancel(slotMoves)
	m.transition = nil
}

func (m *Model) showsTransition(ticketKey string) bool {
	return m.transition != nil && m.transition.key == ticketKey
}

func (m *Model) handleTransitions(res response[transitionsResult]) {
	if !m.showsTransition(res.value.key) {
		return
	}

	t := m.transition
	t.loadErr = res.err
	t.items = res.value.items
	t.loaded = res.err == nil
}

func (m *Model) handleTransitionKey(msg tea.KeyPressMsg) tea.Cmd {
	t := m.transition

	if t.applying {
		return nil
	}

	if t.form != nil {
		return m.handleFormKey(msg)
	}

	switch {
	case key.Matches(msg, m.keys.pickerCancel):
		m.closeTransition()
	case key.Matches(msg, m.keys.up):
		t.move(-1)
	case key.Matches(msg, m.keys.down):
		t.move(1)
	case key.Matches(msg, m.keys.pickerApply):
		return m.chooseTransition()
	}

	return nil
}

func (t *transitionState) move(delta int) {
	if len(t.items) == 0 {
		return
	}

	t.cursor = min(max(t.cursor+delta, 0), len(t.items)-1)
	t.err = nil
}

func (t *transitionState) selected() (jira.Transition, bool) {
	if t.cursor < 0 || t.cursor >= len(t.items) {
		return jira.Transition{}, false
	}

	return t.items[t.cursor], true
}

func (m *Model) chooseTransition() tea.Cmd {
	t := m.transition
	tr, ok := t.selected()

	if !ok {
		return nil
	}

	switch {
	case len(jiraOnlyFields(tr)) > 0:
		m.closeTransition()

		return m.openTicketInBrowser(t.key)
	case len(formFields(tr)) > 0:
		return m.openForm(tr)
	}

	return m.applyTransition(tr, nil, "")
}

func formFields(tr jira.Transition) []jira.Field {
	var fields []jira.Field

	for _, field := range tr.Fields {
		if field.NeedsValue() {
			fields = append(fields, field)
		}
	}

	return fields
}

func jiraOnlyFields(tr jira.Transition) []jira.Field {
	var fields []jira.Field

	for _, field := range formFields(tr) {
		if field.Kind == jira.FieldUnsupported {
			fields = append(fields, field)
		}
	}

	return fields
}

func (m *Model) applyTransition(tr jira.Transition, values []jira.FieldValue, comment string) tea.Cmd {
	t := m.transition
	t.applying = true
	t.err = nil
	client, ticketKey := m.session.Client, t.key
	move := func(ctx context.Context) (moveResult, error) {
		err := client.DoTransition(ctx, ticketKey, tr.ID, values, comment)

		return moveResult{key: ticketKey, transition: tr, values: values}, err
	}

	return tea.Batch(issue(m.requests, slotMove, move), m.spinner.Tick)
}

func (m *Model) handleMove(res response[moveResult]) tea.Cmd {
	ticketKey := res.value.key

	if res.err != nil {
		m.moveFailed(ticketKey, res.err)

		return nil
	}

	if m.showsTransition(ticketKey) {
		m.closeTransition()
	}

	to := res.value.transition.To
	m.toast = toast{text: m.moveToast(res.value), kind: toastSuccess}
	m.markMoved(ticketKey, to)

	return m.reloadMoved(ticketKey)
}

func (m *Model) moveFailed(ticketKey string, err error) {
	if !m.showsTransition(ticketKey) {
		m.toast = toast{text: moveFailedText + ticketKey + ": " + errorReason(err, m.session.Site), kind: toastError}

		return
	}

	m.transition.applying = false
	m.transition.err = err
}

func (m *Model) moveToast(result moveResult) string {
	tr := result.transition
	parts := []string{"✓ " + result.key + " → " + tr.To.Name}

	for _, value := range result.values {
		if label, ok := choiceLabel(tr, value); ok {
			parts = append(parts, label)
		}
	}

	text := strings.Join(parts, dotSeparator)

	if hiddenByStatusFilter(m.filter.Statuses, tr.To) {
		text += hiddenByFilterText
	}

	return text
}

func choiceLabel(tr jira.Transition, value jira.FieldValue) (string, bool) {
	if value.Kind != jira.FieldChoice {
		return "", false
	}

	index := slices.IndexFunc(tr.Fields, func(field jira.Field) bool { return field.Key == value.Key })

	if index < 0 {
		return "", false
	}

	field := tr.Fields[index]

	for _, option := range field.Allowed {
		if option.ID == value.Value {
			return strings.ToLower(field.Name) + " " + option.Label, true
		}
	}

	return "", false
}

func hiddenByStatusFilter(statuses []string, to jira.Status) bool {
	if statuses == nil {
		return to.Category == jira.CategoryDone
	}

	return len(statuses) > 0 && !slices.Contains(statuses, to.Name)
}

func (m *Model) markMoved(ticketKey string, to jira.Status) {
	if index := indexOfKey(m.list.issues, ticketKey); index >= 0 {
		m.list.issues[index].Status = to
	}

	if m.detail != nil && m.detail.key == ticketKey {
		m.detail.row.Status = to
	}
}

func (m *Model) reloadMoved(ticketKey string) tea.Cmd {
	delete(m.details, ticketKey)
	m.preview.wantedKey = ""
	cmds := []tea.Cmd{m.refresh()}

	if m.showsDetail(ticketKey) {
		cmds = append(cmds, m.loadDetail())
	}

	return tea.Batch(cmds...)
}

func (m *Model) ticketURL(ticketKey string) string {
	return jira.SiteURL(m.session.Site, "/browse/"+ticketKey)
}

func (m *Model) openTicketInBrowser(ticketKey string) tea.Cmd {
	browser, url := m.opener, m.ticketURL(ticketKey)
	open := func(context.Context) (ticketOpenResult, error) {
		return ticketOpenResult{key: ticketKey}, browser.Browser(url)
	}

	return issue(m.requests, slotOpen+slot(browseSlotPrefix+ticketKey), open)
}

func (m *Model) handleTicketOpen(res response[ticketOpenResult]) {
	if errors.Is(res.err, context.Canceled) {
		return
	}

	if res.err != nil {
		m.toast = toast{text: couldNotOpenText + res.value.key + ": " + errorReason(res.err, m.session.Site), kind: toastError}

		return
	}

	m.toast = toast{text: adf.ExternalIcon + res.value.key + openedBrowser}
}
