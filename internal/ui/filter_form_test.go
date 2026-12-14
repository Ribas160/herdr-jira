package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

func (h *harness) toFilterRow(row filterFormRow) {
	h.t.Helper()

	for range row {
		h.press("down")
	}
}

func TestFilterFormGolden(t *testing.T) {
	tests := []struct {
		name    string
		actions func(h *harness)
	}{
		{name: "default", actions: func(h *harness) { h.press("f") }},
		{name: "search_focused", actions: func(h *harness) {
			h.press("f")
			h.toFilterRow(filterRowSearch)
			h.typeText("ms cart")
		}},
		{name: "picker_from_form", actions: func(h *harness) {
			h.press("f")
			h.toFilterRow(filterRowProject)
			h.press("space")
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

func TestFilterFormShowsDesignTexts(t *testing.T) {
	h := newPickerHarness(t, pickerClient())
	h.model.filter.Text = "coupon"
	h.model.search.SetValue("coupon")

	h.press("f")
	text := viewText(h.model)

	requireContains(t, text,
		"╭─ Filters ",
		"▸ Assignee  me",
		"space pick",
		"  Project   all",
		"  Status    not done",
		"  Search    “coupon”",
		"enter apply   esc cancel   ctrl+r reset",
	)

	if footer := lastLine(text); footer != "↑↓ field · space pick · enter apply · ctrl+r reset · esc cancel" {
		t.Fatalf("footer %q", footer)
	}

	h.toFilterRow(filterRowSearch)

	if footer := lastLine(viewText(h.model)); footer != "type search · ↑↓ field · enter apply · ctrl+r reset · esc cancel" {
		t.Fatalf("search row footer %q", footer)
	}
}

func TestFilterFormEmptySearchShowsNone(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")

	requireContains(t, viewText(h.model), "  Search    none")
}

func TestFilterFormPickerEditsTheDraft(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.press("f")
	h.toFilterRow(filterRowProject)
	h.press("space")

	if h.model.picker == nil || h.model.picker.kind != pickerProject || !h.model.picker.fromForm {
		t.Fatalf("picker %+v, want the project picker from the form", h.model.picker)
	}

	h.press("space")
	h.settle(h.press("enter"))

	if h.model.picker != nil || h.model.filterForm == nil {
		t.Fatalf("picker %v, form %v: want back on the form", h.model.picker, h.model.filterForm)
	}

	if got := h.model.filterForm.draft.Projects; !slices.Equal(got, []string{"SHOP"}) {
		t.Fatalf("draft projects %v, want [SHOP]", got)
	}

	if len(h.model.filter.Projects) != 0 || len(client.searches) != searches {
		t.Fatalf("filter %v and %d searches changed before apply", h.model.filter.Projects, len(client.searches)-searches)
	}

	requireContains(t, viewText(h.model), "▸ Project   SHOP")

	h.settle(h.press("enter"))

	if h.model.filterForm != nil || !slices.Equal(h.model.filter.Projects, []string{"SHOP"}) {
		t.Fatalf("form %v, filter projects %v after apply", h.model.filterForm, h.model.filter.Projects)
	}

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `project in ("SHOP")`) {
		t.Fatalf("search JQL %q has no project clause", jql)
	}
}

func TestFilterFormPickerSeesTheDraft(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.press("space")
	h.press("ctrl+r")
	h.press("down")
	h.press("space")
	h.press("enter")

	want := []filter.Person{filter.Me(), filter.Unassigned()}

	if got := h.model.filterForm.draft.Assignees; !slices.Equal(got, want) {
		t.Fatalf("draft assignees %v, want %v", got, want)
	}

	h.press("space")

	if chosen := h.model.chosenEntries(); len(chosen) != 2 {
		t.Fatalf("reopened picker chose %v, want the draft's two people", chosen)
	}
}

func TestFilterFormPickerEscReturnsToTheForm(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.toFilterRow(filterRowStatus)
	h.press("space")
	h.press("space")
	h.press("esc")

	if h.model.picker != nil || h.model.filterForm == nil || h.model.filterForm.draft.Statuses != nil {
		t.Fatalf("picker %v, form %+v: want the untouched form", h.model.picker, h.model.filterForm)
	}
}

func TestFilterFormSearchTakesEveryKey(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)

	h.press("f")
	h.toFilterRow(filterRowSearch)
	h.typeText("q r f a")
	h.press("space")
	h.press("space")
	h.press("up")
	h.press("down")
	h.settle(h.press("enter"))

	if h.model.filter.Text != "q r f a" || h.model.search.Value() != "q r f a" {
		t.Fatalf("filter text %q, search box %q", h.model.filter.Text, h.model.search.Value())
	}

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `summary ~ "q r f a*"`) {
		t.Fatalf("search JQL %q has no text clause", jql)
	}
}

func TestFilterFormSearchIsLimited(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.toFilterRow(filterRowSearch)
	h.send(tea.PasteMsg{Content: strings.Repeat("x", filterSearchLimit+20)})

	if got := len(h.model.filterForm.search.Value()); got != filterSearchLimit {
		t.Fatalf("search holds %d characters, want %d", got, filterSearchLimit)
	}
}

func TestFilterFormPasteOnlyOnTheSearchRow(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.send(tea.PasteMsg{Content: "ignored"})

	if got := h.model.filterForm.search.Value(); got != "" {
		t.Fatalf("paste on a picker row typed %q", got)
	}
}

func TestFilterFormEscCancels(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.press("f")
	h.toFilterRow(filterRowSearch)
	h.typeText("cart")
	h.press("esc")

	if h.model.filterForm != nil || h.model.filter.Text != "" || len(client.searches) != searches {
		t.Fatalf("form %v, text %q, searches +%d", h.model.filterForm, h.model.filter.Text, len(client.searches)-searches)
	}
}

func TestFilterFormResetRestoresTheDefaults(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	h.model.filter = filter.Filter{Projects: []string{"BILL"}, Statuses: []string{}, Text: "cart", KnownProjects: []string{"BILL"}}
	h.model.search.SetValue("cart")

	h.press("f")
	h.press("ctrl+r")
	h.settle(h.press("enter"))

	want := filter.Default()
	want.KnownProjects = []string{"BILL"}

	if got := h.model.filter; got.JQL() != want.JQL() || !slices.Equal(got.KnownProjects, want.KnownProjects) || h.model.search.Value() != "" {
		t.Fatalf("filter %+v, search %q: want the defaults", got, h.model.search.Value())
	}

	if lastSearch(t, client).jql != want.JQL() {
		t.Fatalf("search JQL %q, want %q", lastSearch(t, client).jql, want.JQL())
	}
}

func TestFilterFormUnchangedApplyKeepsTheList(t *testing.T) {
	client := pickerClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.press("f")

	if cmd := h.model.applyFilterForm(); cmd != nil || len(client.searches) != searches {
		t.Fatalf("cmd %v, searches +%d", cmd, len(client.searches)-searches)
	}
}

func TestFilterFormCursorStaysInTheRows(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.press("up")

	if got := h.model.filterForm.cursor; got != filterRowAssignee {
		t.Fatalf("cursor %d after up at the top", got)
	}

	h.toFilterRow(filterRowSearch + 2)

	if form := h.model.filterForm; form.cursor != filterRowSearch || !form.search.Focused() {
		t.Fatalf("cursor %d, focused %v after moving past the end", form.cursor, form.search.Focused())
	}

	h.press("up")

	if h.model.filterForm.search.Focused() {
		t.Fatal("search keeps focus after leaving its row")
	}
}

func TestFilterFormPickRowKeysDoNothing(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.press("x")

	if h.model.filterForm == nil || h.model.filterForm.search.Value() != "" || h.model.picker != nil {
		t.Fatalf("form %+v, picker %v after a letter on a pick row", h.model.filterForm, h.model.picker)
	}
}

func TestFilterFormFollowsLateProjects(t *testing.T) {
	h := newPickerHarness(t, pickerClient())

	h.press("f")
	h.model.handleProjects(response[[]jira.Project]{value: []jira.Project{{Key: "MS"}}})

	if got := h.model.filterForm.draft.KnownProjects; !slices.Equal(got, []string{"MS"}) {
		t.Fatalf("draft known projects %v, want [MS]", got)
	}
}

func TestFilterFormNeedsAConnection(t *testing.T) {
	m := New(Config{})

	if cmd := m.openFilterForm(); cmd != nil || m.filterForm != nil {
		t.Fatalf("cmd %v, form %v without a session", cmd, m.filterForm)
	}
}
