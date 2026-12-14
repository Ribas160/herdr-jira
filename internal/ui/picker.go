package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const (
	pickerWidth         = 80
	pickerFrameWidth    = 6
	pickerChromeLines   = 4
	pickerFixedLines    = 6
	pickerMaxRows       = 16
	pickerCheckWidth    = 4
	pickerDotWidth      = 2
	pickerLabelWidth    = 33
	peopleDelay         = 250 * time.Millisecond
	pickerSearchPrompt  = "search "
	pickerTypeHint      = "type search"
	selectedGroupTitle  = "SELECTED"
	peopleGroupTitle    = "PEOPLE · type to search all users"
	projectGroupTitle   = "ALL PROJECTS"
	statusGroupTitle    = "ALL STATUSES"
	peopleSearchHint    = "type a name to find people"
	meNote              = "you"
	unassignedNote      = "assignee is empty"
	noPeopleText        = "No people found · searching people needs the Browse users permission"
	anyAssigneeNote     = "Nothing selected = any assignee"
	defaultAssigneeNote = "Default: Me · ctrl+r restores it"
	allProjectsNote     = "Nothing selected = all projects"
	defaultProjectsNote = allProjectsNote + " (default)"
	defaultStatusNote   = "Default: every status outside the Done category (new statuses included)"
	customStatusNote    = "Custom selection · ctrl+r back to not done"
	anyStatusNote       = "Nothing selected = any status"
	meEntryID           = "me"
	unassignedEntryID   = "unassigned"
	userEntryPrefix     = "user:"
)

type pickerKind int

const (
	pickerAssignee pickerKind = iota
	pickerProject
	pickerStatus
)

type pickerEntry struct {
	id       string
	label    string
	note     string
	person   filter.Person
	category jira.Category
	dotted   bool
}

type peopleResult struct {
	query string
	users []jira.User
}

type pickerState struct {
	kind      pickerKind
	query     textinput.Model
	chosen    []pickerEntry
	custom    bool
	cursor    int
	peopleSeq int
	found     peopleResult
	peopleErr error
	searched  bool
	fromForm  bool
}

type peopleDueMsg struct {
	seq int
}

type pickerLine struct {
	text  string
	entry int
}

func newPickerInput(palette theme.Palette) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	text := fg(palette.Text)
	input.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: text},
		Blurred: textinput.StyleState{Text: text},
		Cursor:  textinput.CursorStyle{Color: palette.Text, Shape: tea.CursorBlock},
	})

	return input
}

func (m *Model) openPicker(kind pickerKind) tea.Cmd {
	if !m.connected() {
		return nil
	}

	return m.openPickerFor(kind, m.filter, false)
}

func (m *Model) openPickerFor(kind pickerKind, base filter.Filter, fromForm bool) tea.Cmd {
	p := &pickerState{kind: kind, query: newPickerInput(m.styles.palette), fromForm: fromForm}
	p.chosen, p.custom = m.chosenFrom(base, kind)
	m.picker = p

	return tea.Batch(p.query.Focus(), m.retrySource(kind))
}

func (m *Model) closePicker() {
	m.requests.cancel(slotPeople)
	m.picker = nil
}

func (m *Model) retrySource(kind pickerKind) tea.Cmd {
	client := m.session.Client

	switch {
	case kind == pickerProject && m.projects.err != nil && !m.requests.busy(slotProjects):
		return issue(m.requests, slotProjects, client.Projects)
	case kind == pickerStatus && m.statuses.err != nil && !m.requests.busy(slotStatuses):
		return issue(m.requests, slotStatuses, client.Statuses)
	}

	return nil
}

func (m *Model) chosenFrom(base filter.Filter, kind pickerKind) ([]pickerEntry, bool) {
	switch kind {
	case pickerAssignee:
		return m.personEntries(base.Assignees), true
	case pickerProject:
		return m.projectEntries(base.Projects), true
	}

	if base.Statuses == nil {
		return nil, false
	}

	return m.statusEntries(base.Statuses), true
}

func (m *Model) handlePickerKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.pickerCancel):
		m.closePicker()
	case key.Matches(msg, m.keys.pickerApply):
		return m.applyPicker()
	case key.Matches(msg, m.keys.pickerReset):
		m.resetPicker()
	case key.Matches(msg, m.keys.pickerToggle):
		m.togglePickerEntry()
	case key.Matches(msg, m.keys.pickerUp):
		m.movePickerCursor(-1)
	case key.Matches(msg, m.keys.pickerDown):
		m.movePickerCursor(1)
	default:
		return m.updatePickerQuery(msg)
	}

	return nil
}

func (m *Model) applyPicker() tea.Cmd {
	if m.picker.fromForm {
		m.filterForm.draft = m.pickedFrom(m.filterForm.draft)
		m.closePicker()

		return nil
	}

	next := m.pickedFrom(m.filter)
	m.closePicker()
	changed := next.JQL() != m.filter.JQL()
	m.filter = next

	if !changed {
		return nil
	}

	return m.reload()
}

func (m *Model) pickedFrom(base filter.Filter) filter.Filter {
	next := base
	chosen := m.chosenEntries()

	switch m.picker.kind {
	case pickerAssignee:
		next.Assignees = entryPeople(chosen)
	case pickerProject:
		next.Projects = entryIDs(chosen)
	case pickerStatus:
		next.Statuses = nil

		if m.picker.custom {
			next.Statuses = entryIDs(chosen)
		}
	}

	return next
}

func (m *Model) resetPicker() {
	p := m.picker
	p.chosen, p.custom, p.cursor = nil, false, 0

	if p.kind == pickerAssignee {
		p.chosen = []pickerEntry{m.meEntry()}
	}
}

func (m *Model) togglePickerEntry() {
	p := m.picker
	entries := m.pickerEntries()

	if p.cursor < 0 || p.cursor >= len(entries) {
		return
	}

	entry := entries[p.cursor]
	chosen := slices.Clone(m.chosenEntries())

	p.chosen = toggledEntries(chosen, entry)
	p.custom = true

	if i := indexOfEntry(m.pickerEntries(), entry.id); i >= 0 {
		p.cursor = i
	}

	m.clampPickerCursor()
}

func toggledEntries(chosen []pickerEntry, entry pickerEntry) []pickerEntry {
	if i := indexOfEntry(chosen, entry.id); i >= 0 {
		return slices.Delete(chosen, i, i+1)
	}

	return append(chosen, entry)
}

func (m *Model) movePickerCursor(delta int) {
	m.picker.moveCursor(delta, len(m.pickerEntries()))
}

func (m *Model) clampPickerCursor() {
	m.picker.clampCursor(len(m.pickerEntries()))
}

func (p *pickerState) moveCursor(delta, count int) {
	p.cursor += delta
	p.clampCursor(count)
}

func (p *pickerState) clampCursor(count int) {
	p.cursor = max(min(p.cursor, count-1), 0)
}

func (m *Model) updatePickerQuery(msg tea.Msg) tea.Cmd {
	p := m.picker
	before := p.query.Value()
	var cmd tea.Cmd
	p.query, cmd = p.query.Update(msg)

	if p.query.Value() == before {
		return cmd
	}

	p.cursor = len(m.chosenEntries())
	m.clampPickerCursor()

	return tea.Batch(cmd, m.schedulePeopleSearch())
}

func (m *Model) schedulePeopleSearch() tea.Cmd {
	p := m.picker

	if p.kind != pickerAssignee {
		return nil
	}

	p.peopleSeq++
	m.requests.cancel(slotPeople)

	if m.pickerQuery() == "" {
		return nil
	}

	seq := p.peopleSeq

	return m.after(peopleDelay, func(time.Time) tea.Msg {
		return peopleDueMsg{seq: seq}
	})
}

func (m *Model) handlePeopleDue(msg peopleDueMsg) tea.Cmd {
	if m.picker == nil || m.picker.kind != pickerAssignee || msg.seq != m.picker.peopleSeq {
		return nil
	}

	client, query := m.session.Client, m.pickerQuery()
	search := func(ctx context.Context) (peopleResult, error) {
		users, err := client.SearchUsers(ctx, query)

		return peopleResult{query: query, users: users}, err
	}

	return issue(m.requests, slotPeople, search)
}

func (m *Model) handlePeople(res response[peopleResult]) {
	if m.picker == nil || m.picker.kind != pickerAssignee {
		return
	}

	m.picker.found = res.value
	m.picker.peopleErr = res.err
	m.picker.searched = true
	m.clampPickerCursor()
}

func (m *Model) pickerQuery() string {
	return strings.TrimSpace(m.picker.query.Value())
}

func (m *Model) peopleAnswered() bool {
	p := m.picker

	return p.searched && p.found.query == m.pickerQuery() && m.pickerQuery() != ""
}

func (m *Model) pickerEntries() []pickerEntry {
	return append(slices.Clone(m.chosenEntries()), m.restEntries()...)
}

func (m *Model) chosenEntries() []pickerEntry {
	p := m.picker

	if p.kind == pickerStatus && !p.custom {
		return m.defaultStatusEntries()
	}

	return p.chosen
}

func (m *Model) restEntries() []pickerEntry {
	var candidates []pickerEntry

	switch m.picker.kind {
	case pickerAssignee:
		candidates = m.assigneeCandidates()
	case pickerProject:
		candidates = matchingEntries(m.allProjectEntries(), m.pickerQuery())
	case pickerStatus:
		candidates = matchingEntries(m.allStatusEntries(), m.pickerQuery())
	}

	chosen := m.chosenEntries()

	return slices.DeleteFunc(candidates, func(entry pickerEntry) bool {
		return indexOfEntry(chosen, entry.id) >= 0
	})
}

func (m *Model) assigneeCandidates() []pickerEntry {
	entries := []pickerEntry{m.meEntry(), personEntry(filter.Unassigned(), unassignedText, unassignedNote)}

	return append(entries, m.userEntries(m.candidatePeople())...)
}

func (m *Model) candidatePeople() []jira.User {
	switch {
	case m.pickerQuery() == "":
		return m.knownPeople()
	case m.peopleAnswered():
		return m.picker.found.users
	}

	return matchingPeople(m.knownPeople(), m.pickerQuery())
}

func (m *Model) knownPeople() []jira.User {
	var people []jira.User

	for _, issue := range m.list.issues {
		for _, user := range []*jira.User{issue.Assignee, issue.Reporter} {
			if user != nil && indexOfUser(people, user.AccountID) < 0 {
				people = append(people, *user)
			}
		}
	}

	slices.SortFunc(people, func(a, b jira.User) int {
		return strings.Compare(a.DisplayName, b.DisplayName)
	})

	return people
}

func (m *Model) userEntries(users []jira.User) []pickerEntry {
	entries := make([]pickerEntry, 0, len(users))

	for _, user := range users {
		if user.AccountID == m.me.AccountID {
			continue
		}

		entries = append(entries, personEntry(filter.User(user.AccountID, user.DisplayName), user.DisplayName, ""))
	}

	return entries
}

func (m *Model) meEntry() pickerEntry {
	return personEntry(filter.Me(), "Me · "+m.me.DisplayName, meNote)
}

func (m *Model) personEntries(people []filter.Person) []pickerEntry {
	entries := make([]pickerEntry, 0, len(people))

	for _, person := range people {
		switch person.Kind {
		case filter.PersonMe:
			entries = append(entries, m.meEntry())
		case filter.PersonUnassigned:
			entries = append(entries, personEntry(person, unassignedText, unassignedNote))
		default:
			entries = append(entries, personEntry(person, person.Name, ""))
		}
	}

	return entries
}

func personEntry(person filter.Person, label, note string) pickerEntry {
	return pickerEntry{id: personID(person), label: label, note: note, person: person}
}

func personID(person filter.Person) string {
	switch person.Kind {
	case filter.PersonMe:
		return meEntryID
	case filter.PersonUnassigned:
		return unassignedEntryID
	}

	return userEntryPrefix + person.AccountID
}

func (m *Model) allProjectEntries() []pickerEntry {
	entries := make([]pickerEntry, 0, len(m.projects.value))

	for _, project := range m.projects.value {
		entries = append(entries, projectEntry(project))
	}

	return entries
}

func (m *Model) projectEntries(keys []string) []pickerEntry {
	entries := make([]pickerEntry, 0, len(keys))

	for _, projectKey := range keys {
		project := jira.Project{Key: projectKey}

		if i := slices.IndexFunc(m.projects.value, func(p jira.Project) bool { return p.Key == projectKey }); i >= 0 {
			project = m.projects.value[i]
		}

		entries = append(entries, projectEntry(project))
	}

	return entries
}

func projectEntry(project jira.Project) pickerEntry {
	return pickerEntry{id: project.Key, label: strings.TrimSpace(project.Key + "  " + project.Name)}
}

func (m *Model) allStatusEntries() []pickerEntry {
	entries := make([]pickerEntry, 0, len(m.statuses.value))

	for _, status := range m.statuses.value {
		entries = append(entries, statusEntry(status))
	}

	return entries
}

func (m *Model) defaultStatusEntries() []pickerEntry {
	var entries []pickerEntry

	for _, status := range m.statuses.value {
		if status.Category != jira.CategoryDone {
			entries = append(entries, statusEntry(status))
		}
	}

	return entries
}

func (m *Model) statusEntries(names []string) []pickerEntry {
	entries := make([]pickerEntry, 0, len(names))

	for _, name := range names {
		status := jira.Status{Name: name}

		if i := slices.IndexFunc(m.statuses.value, func(s jira.Status) bool { return s.Name == name }); i >= 0 {
			status = m.statuses.value[i]
		}

		entries = append(entries, statusEntry(status))
	}

	return entries
}

func statusEntry(status jira.Status) pickerEntry {
	return pickerEntry{
		id:       status.Name,
		label:    status.Name,
		note:     categoryName(status.Category) + " category",
		category: status.Category,
		dotted:   true,
	}
}

func categoryName(category jira.Category) string {
	switch category {
	case jira.CategoryProgress:
		return "In Progress"
	case jira.CategoryDone:
		return "Done"
	}

	return "To Do"
}

func matchingEntries(entries []pickerEntry, query string) []pickerEntry {
	return slices.DeleteFunc(entries, func(entry pickerEntry) bool {
		return !containsFold(entry.label, query)
	})
}

func matchingPeople(people []jira.User, query string) []jira.User {
	return slices.DeleteFunc(people, func(user jira.User) bool {
		return !containsFold(user.DisplayName, query)
	})
}

func containsFold(text, query string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(query))
}

func indexOfEntry(entries []pickerEntry, id string) int {
	return slices.IndexFunc(entries, func(entry pickerEntry) bool { return entry.id == id })
}

func indexOfUser(users []jira.User, accountID string) int {
	return slices.IndexFunc(users, func(user jira.User) bool { return user.AccountID == accountID })
}

func entryPeople(entries []pickerEntry) []filter.Person {
	people := make([]filter.Person, 0, len(entries))

	for _, entry := range entries {
		people = append(people, entry.person)
	}

	return people
}

func entryIDs(entries []pickerEntry) []string {
	ids := make([]string, 0, len(entries))

	for _, entry := range entries {
		ids = append(ids, entry.id)
	}

	return ids
}
