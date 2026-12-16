package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

var (
	sampleProjects = []jira.Project{shopProject, billProject, payProject, opsProject}
	sampleStatuses = []jira.Status{
		{Name: "To Do", Category: jira.CategoryTodo},
		{Name: "Blocked", Category: jira.CategoryTodo},
		{Name: "In Progress", Category: jira.CategoryProgress},
		{Name: "In Review", Category: jira.CategoryProgress},
		{Name: "QA", Category: jira.CategoryProgress},
		{Name: "Done", Category: jira.CategoryDone},
		{Name: "Cancelled", Category: jira.CategoryDone},
	}
)

func pickerClient() *fakeJira {
	client := sampleClient(sampleRows)
	client.projects = sampleProjects
	client.statuses = sampleStatuses
	client.people = map[string][]jira.User{}

	return client
}

func newPickerHarness(t *testing.T, client *fakeJira) *harness {
	t.Helper()
	h := newSizedHarness(t, client, 140, 40)
	h.startLoaded()
	h.firePreview()

	return h
}

func (h *harness) openFormPicker(kind pickerKind) []tea.Msg {
	h.t.Helper()

	if h.model.filterForm == nil {
		h.press("f")
	}

	for range filterRowSearch {
		h.press("up")
	}

	h.toFilterRow(filterFormRow(kind))

	return h.press("space")
}

func (h *harness) applyThroughForm() {
	h.t.Helper()
	h.settle(h.press("enter"))
	h.settle(h.press("enter"))
}

func (h *harness) takePeopleDue() []peopleDueMsg {
	h.t.Helper()
	due := pendingOf[peopleDueMsg](h.pending)
	h.pending = nil

	return due
}

func (h *harness) firePeople() {
	h.t.Helper()
	due := h.takePeopleDue()

	if len(due) == 0 {
		h.t.Fatal("no people search scheduled")
	}

	h.settle(h.send(due[len(due)-1]))
}

func requireNotContains(t *testing.T, text string, unwanted ...string) {
	t.Helper()

	for _, word := range unwanted {
		if strings.Contains(text, word) {
			t.Fatalf("view contains %q:\n%s", word, text)
		}
	}
}

func TestPickerGolden(t *testing.T) {
	tests := []struct {
		name    string
		actions func(h *harness)
	}{
		{name: "assignee", actions: func(h *harness) { h.openFormPicker(pickerAssignee) }},
		{name: "project", actions: func(h *harness) { h.openFormPicker(pickerProject) }},
		{name: "status", actions: func(h *harness) { h.openFormPicker(pickerStatus) }},
		{name: "status_toggled", actions: func(h *harness) {
			h.openFormPicker(pickerStatus)
			h.press("space")
		}},
		{name: "people_without_permission", actions: func(h *harness) {
			h.openFormPicker(pickerAssignee)
			h.typeText("dan")
			h.firePeople()
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newPickerHarness(t, pickerClient())

			tt.actions(h)

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestAssigneePickerShowsDesignTexts(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerAssignee)
	text := viewText(h.model)

	requireContains(t, text,
		"╭─ Assignee ",
		"search type a name to find people",
		"SELECTED",
		"[x] Me · Alice M                     you",
		"PEOPLE · type to search all users",
		"[ ] Unassigned                       assignee is empty",
		"[ ] Bob K",
		"[ ] Carol N",
		"[ ] Dave L",
		defaultAssigneeNote,
		"enter apply   esc cancel   ctrl+r reset",
	)

	if footer := lastLine(text); footer != "type search · ↑↓ move · space toggle · enter apply · ctrl+r reset · esc cancel" {
		t.Fatalf("footer %q", footer)
	}
}

func TestProjectPickerShowsDesignTexts(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerProject)
	text := viewText(h.model)

	requireContains(t, text, "╭─ Project ", "ALL PROJECTS", "[ ] SHOP  Shop", "[ ] OPS  Operations", defaultProjectsNote)
	requireNotContains(t, text, selectedGroupTitle, peopleSearchHint)
}

func TestStatusPickerShowsDefaultAsChecked(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerStatus)
	text := viewText(h.model)

	requireContains(t, text,
		"╭─ Status ",
		"[x] ● To Do                          To Do category",
		"[x] ● QA                             In Progress category",
		"ALL STATUSES",
		"[ ] ● Done                           Done category",
		"[ ] ● Cancelled",
		defaultStatusNote,
	)
}

func TestPickerKeysDoNotReachTheList(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerProject)
	h.typeText("qjr")

	if h.model.picker == nil || h.model.picker.query.Value() != "qjr" {
		t.Fatalf("picker keys q, j, r did not type into the search: %+v", h.model.picker)
	}

	if h.model.list.selected != 0 {
		t.Fatal("picker keys moved the list")
	}
}

func TestPickerToggleAndApplyRefetches(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.openFormPicker(pickerProject)
	h.press("down")
	h.press("space")

	requireContains(t, viewText(h.model), "SELECTED", "[x] BILL  Billing", allProjectsNote)

	h.applyThroughForm()

	if h.model.picker != nil || h.model.filterForm != nil {
		t.Fatal("enter did not close the picker and the form")
	}

	if !slices.Equal(h.model.filter.Projects, []string{"BILL"}) {
		t.Fatalf("projects %v, want [BILL]", h.model.filter.Projects)
	}

	if len(client.searches) != searches+1 {
		t.Fatalf("apply issued %d searches, want 1", len(client.searches)-searches)
	}

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `project in ("BILL")`) {
		t.Fatalf("JQL %q has no project clause", jql)
	}

	requireContains(t, viewText(h.model), "project BILL")
}

func TestPickerToggleOffMovesEntryBack(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerAssignee)
	h.press("space")

	requireContains(t, viewText(h.model), "[ ] Me · Alice M", anyAssigneeNote)
	requireNotContains(t, viewText(h.model), selectedGroupTitle)

	if h.model.picker.cursor != 0 {
		t.Fatalf("cursor %d, want it to follow the entry to 0", h.model.picker.cursor)
	}
}

func TestPickerApplyWithoutChangeDoesNotRefetch(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.openFormPicker(pickerAssignee)
	h.settle(h.press("enter"))

	if len(client.searches) != searches {
		t.Fatal("apply without a change refetched")
	}
}

func TestPickerCancelRestores(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.openFormPicker(pickerStatus)
	h.press("space")
	h.press("down")
	h.press("space")
	h.settle(h.press("esc"))

	if h.model.picker != nil {
		t.Fatal("esc did not close the picker")
	}

	if h.model.filter.Statuses != nil || len(client.searches) != searches {
		t.Fatalf("cancel changed the filter %v or refetched", h.model.filter.Statuses)
	}

	h.openFormPicker(pickerStatus)

	requireContains(t, viewText(h.model), defaultStatusNote)
}

func TestPickerReset(t *testing.T) {
	tests := []struct {
		name  string
		kind  pickerKind
		check func(t *testing.T, f filter.Filter)
		note  string
	}{
		{name: "assignee", kind: pickerAssignee, note: defaultAssigneeNote, check: func(t *testing.T, f filter.Filter) {
			if len(f.Assignees) != 1 || f.Assignees[0].Kind != filter.PersonMe {
				t.Fatalf("assignees %v, want [me]", f.Assignees)
			}
		}},
		{name: "project", kind: pickerProject, note: defaultProjectsNote, check: func(t *testing.T, f filter.Filter) {
			if len(f.Projects) != 0 {
				t.Fatalf("projects %v, want none", f.Projects)
			}
		}},
		{name: "status", kind: pickerStatus, note: defaultStatusNote, check: func(t *testing.T, f filter.Filter) {
			if f.Statuses != nil {
				t.Fatalf("statuses %v, want the default", f.Statuses)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := pickerClient()
			h := newPickerHarness(t, client)
			searches := len(client.searches)

			h.openFormPicker(tt.kind)
			h.press("space")
			h.press("down")
			h.press("space")
			h.press("ctrl+r")

			requireContains(t, viewText(h.model), tt.note)

			h.applyThroughForm()
			tt.check(t, h.model.filter)

			if len(client.searches) != searches {
				t.Fatal("reset back to the applied filter refetched")
			}
		})
	}
}

func TestStatusToggleTurnsDefaultIntoExplicitList(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)

	h.openFormPicker(pickerStatus)
	h.press("space")

	requireContains(t, viewText(h.model), customStatusNote)

	h.applyThroughForm()

	want := []string{"Blocked", "In Progress", "In Review", "QA"}

	if !slices.Equal(h.model.filter.Statuses, want) {
		t.Fatalf("statuses %v, want %v", h.model.filter.Statuses, want)
	}

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `status in ("Blocked", "In Progress", "In Review", "QA")`) {
		t.Fatalf("JQL %q has no explicit status list", jql)
	}
}

func TestStatusNothingSelectedMeansAnyStatus(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)

	h.openFormPicker(pickerStatus)

	for range 5 {
		h.press("space")
		h.model.picker.cursor = 0
	}

	requireContains(t, viewText(h.model), anyStatusNote)

	h.applyThroughForm()

	if h.model.filter.Statuses == nil || len(h.model.filter.Statuses) != 0 {
		t.Fatalf("statuses %#v, want an empty explicit list", h.model.filter.Statuses)
	}

	if jql := lastSearch(t, client).jql; strings.Contains(jql, "status") {
		t.Fatalf("JQL %q still filters by status", jql)
	}

	requireContains(t, viewText(h.model), "status any")
}

func TestProjectPickerFiltersLocally(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)

	h.openFormPicker(pickerProject)
	h.typeText("bil")
	text := viewText(h.model)

	requireContains(t, text, "[ ] BILL  Billing")
	requireNotContains(t, text, "SHOP  Shop", "OPS  Operations")

	if len(client.peopleCalls) != 0 || len(h.takePeopleDue()) != 0 {
		t.Fatal("project picker searched people")
	}

	h.press("space")
	h.applyThroughForm()

	if !slices.Equal(h.model.filter.Projects, []string{"BILL"}) {
		t.Fatalf("projects %v, want the first match", h.model.filter.Projects)
	}
}

func TestPeopleSearchDebounce(t *testing.T) {
	client := pickerClient()
	client.people["dan"] = []jira.User{{AccountID: "acc-dan", DisplayName: "Dan R"}}
	h := newPickerHarness(t, client)
	h.openFormPicker(pickerAssignee)

	var scheduled []scheduledMsg

	for _, r := range "dan" {
		for _, msg := range h.press(string(r)) {
			if s, ok := msg.(scheduledMsg); ok {
				scheduled = append(scheduled, s)
			}
		}
	}

	if len(scheduled) != 3 {
		t.Fatalf("scheduled %d people searches, want one per keystroke", len(scheduled))
	}

	for _, s := range scheduled {
		if s.after != peopleDelay {
			t.Fatalf("debounce delay %v, want %v", s.after, peopleDelay)
		}

		h.settle(h.send(s.msg))
	}

	if !slices.Equal(client.peopleCalls, []string{"dan"}) {
		t.Fatalf("people searches %v, want only [dan]", client.peopleCalls)
	}

	requireContains(t, viewText(h.model), "[x] Me · Alice M", "[ ] Unassigned", "[ ] Dan R")
	requireNotContains(t, viewText(h.model), "[ ] Bob K")

	h.press("down")
	h.press("space")
	h.applyThroughForm()

	want := []filter.Person{filter.Me(), filter.User("acc-dan", "Dan R")}

	if !slices.Equal(h.model.filter.Assignees, want) {
		t.Fatalf("assignees %v, want %v", h.model.filter.Assignees, want)
	}

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `assignee in (currentUser(), "acc-dan")`) {
		t.Fatalf("JQL %q has no person", jql)
	}
}

func TestPeopleSearchStaleResultDropped(t *testing.T) {
	client := pickerClient()
	client.people["d"] = []jira.User{{AccountID: "acc-dave", DisplayName: "Dave L"}}
	client.people["da"] = []jira.User{{AccountID: "acc-dan", DisplayName: "Dan R"}}
	h := newPickerHarness(t, client)
	h.openFormPicker(pickerAssignee)

	h.typeText("d")
	due := h.takePeopleDue()
	stale := h.send(due[len(due)-1])

	h.typeText("a")
	h.firePeople()
	h.settle(stale)

	if h.model.picker.found.query != "da" {
		t.Fatalf("people result for %q kept, want the newer da", h.model.picker.found.query)
	}

	requireContains(t, viewText(h.model), "Dan R")
	requireNotContains(t, viewText(h.model), "Dave L")
}

func TestPeopleShownBeforeResultMatchLocally(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerAssignee)
	h.typeText("car")
	text := viewText(h.model)

	requireContains(t, text, "[ ] Carol N", "[x] Me · Alice M", "[ ] Unassigned")
	requireNotContains(t, text, "[ ] Bob K", noPeopleText)
}

func TestPeopleSearchWithoutPermission(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerAssignee)
	h.typeText("dan")
	h.firePeople()

	requireContains(t, viewText(h.model), "search dan", "[x] Me · Alice M", "[ ] Unassigned", noPeopleText)
}

func TestPeopleSearchErrorShown(t *testing.T) {
	client := pickerClient()
	client.peopleErr = jira.ErrForbidden
	h := newPickerHarness(t, client)

	h.openFormPicker(pickerAssignee)
	h.typeText("dan")
	h.firePeople()

	requireContains(t, viewText(h.model), "✗ Couldn't search people: Access denied (403 Forbidden)")
}

func TestPeopleSearchClearedQueryShowsKnownPeople(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)

	h.openFormPicker(pickerAssignee)
	h.typeText("x")
	h.settle(h.press("backspace"))

	due := h.takePeopleDue()

	if len(due) != 1 {
		t.Fatalf("%d people searches pending, want the one for x", len(due))
	}

	h.settle(h.send(due[0]))

	if len(client.peopleCalls) != 0 {
		t.Fatalf("searched people for an empty query: %v", client.peopleCalls)
	}

	requireContains(t, viewText(h.model), "Bob K", "Carol N", "Dave L")
}

func TestPickerOpensOnlyWhenConnected(t *testing.T) {
	h := newHarness(t, pickerClient(), errors.New("boom"))
	h.start()

	h.openFormPicker(pickerAssignee)

	if h.model.picker != nil {
		t.Fatal("picker opened on the setup screen")
	}
}

func TestPickerRetriesFailedSource(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	h.model.projects = source[[]jira.Project]{err: jira.ErrTimeout}

	h.settle(h.openFormPicker(pickerProject))

	requireContains(t, viewText(h.model), "[ ] SHOP  Shop")

	if n := strings.Count(strings.Join(client.calls, " "), "projects"); n != 2 {
		t.Fatalf("projects requested %d times, want a retry on open", n)
	}
}

func TestPickerSourceStates(t *testing.T) {
	h := newPickerHarness(t, pickerClient())
	h.model.statuses = source[[]jira.Status]{}

	h.openFormPicker(pickerStatus)

	requireContains(t, viewText(h.model), "loading statuses…")

	h.press("esc")
	h.model.statuses = source[[]jira.Status]{err: jira.ErrTimeout}
	h.model.requests.start(slotStatuses)
	h.openFormPicker(pickerStatus)

	requireContains(t, viewText(h.model), "✗ Couldn't load statuses: Jira did not answer within 15s")
}

func TestPickerCtrlCQuits(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.openFormPicker(pickerAssignee)

	if !hasMsg[tea.QuitMsg](h.press("ctrl+c")) {
		t.Fatal("ctrl+c inside the picker did not quit")
	}
}

func TestPickerReopensWithAppliedSelection(t *testing.T) {
	tests := []struct {
		name   string
		kind   pickerKind
		apply  func(f *filter.Filter)
		rows   []string
		absent []string
	}{
		{
			name: "assignee",
			kind: pickerAssignee,
			apply: func(f *filter.Filter) {
				f.Assignees = []filter.Person{filter.Unassigned(), filter.User("acc-Bob K", "Bob K")}
			},
			rows:   []string{"[x] Unassigned                       assignee is empty", "[x] Bob K", "[ ] Me · Alice M"},
			absent: []string{"[ ] Bob K", "[ ] Unassigned"},
		},
		{
			name: "project",
			kind: pickerProject,
			apply: func(f *filter.Filter) {
				f.Projects = []string{"BILL", "GONE"}
			},
			rows:   []string{"[x] BILL  Billing", "[x] GONE", "[ ] SHOP  Shop"},
			absent: []string{"[ ] BILL  Billing"},
		},
		{
			name: "status",
			kind: pickerStatus,
			apply: func(f *filter.Filter) {
				f.Statuses = []string{"QA", "Done"}
			},
			rows:   []string{"[x] ● QA", "[x] ● Done", "[ ] ● To Do", customStatusNote},
			absent: []string{"[ ] ● QA", "[ ] ● Done"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := pickerClient()
			h := newPickerHarness(t, client)
			tt.apply(&h.model.filter)
			searches := len(client.searches)

			h.openFormPicker(tt.kind)
			text := viewText(h.model)
			requireContains(t, text, append([]string{selectedGroupTitle}, tt.rows...)...)
			requireNotContains(t, text, tt.absent...)

			before := h.model.filter.JQL()
			h.settle(h.press("enter"))

			if h.model.filter.JQL() != before || len(client.searches) != searches {
				t.Fatalf("reapplying the same selection changed the filter to %q or refetched", h.model.filter.JQL())
			}
		})
	}
}

func TestPeopleResultsSkipTheCurrentUser(t *testing.T) {
	client := pickerClient()
	client.people["al"] = []jira.User{{AccountID: "acc-1", DisplayName: "Alice M"}, {AccountID: "acc-9", DisplayName: "Alan P"}}
	h := newPickerHarness(t, client)

	h.openFormPicker(pickerAssignee)
	h.typeText("al")
	h.firePeople()
	text := viewText(h.model)

	requireContains(t, text, "[x] Me · Alice M", "[ ] Alan P")
	requireNotContains(t, text, "[ ] Alice M")
}

func TestStartupSourceFailures(t *testing.T) {
	client := pickerClient()
	client.projectsErr = jira.ErrTimeout
	client.statusesErr = &jira.APIError{Status: 403}
	client.fieldsErr = jira.ErrNetwork
	client.countErr = jira.ErrTimeout
	h := newSizedHarness(t, client, 140, 40)
	h.startLoaded()

	if due := pendingOf[previewDueMsg](h.pending); len(due) == 0 {
		t.Fatal("preview not scheduled after the sprint field failed")
	}

	text := viewText(h.model)
	requireContains(t, text, "showing 5 · sort: updated, newest first")
	requireNotContains(t, text, "of ~")

	h.model.requests.start(slotProjects)
	h.openFormPicker(pickerProject)
	requireContains(t, viewText(h.model), "✗ Couldn't load projects: Jira did not answer within 15s")

	h.press("esc")
	h.model.requests.start(slotStatuses)
	h.openFormPicker(pickerStatus)
	requireContains(t, viewText(h.model), "✗ Couldn't load statuses: Access denied (403 Forbidden)")
}
