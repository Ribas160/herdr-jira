package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

func datedIssues() []jira.Issue {
	issues := sampleIssues(sampleRows)
	dues := []time.Duration{-48 * time.Hour, 0, 72 * time.Hour, 0, 30 * 24 * time.Hour}
	today := time.Date(startTime.Year(), startTime.Month(), startTime.Day(), 0, 0, 0, 0, time.UTC)

	for i := range issues {
		issues[i].Created = startTime.Add(-time.Duration(i+1) * 7 * 24 * time.Hour)

		if i != 3 {
			issues[i].Due = today.Add(dues[i])
		}
	}

	return issues
}

func sortClient() *fakeJira {
	return searchClient(sampleRows, pageOf("", datedIssues()...), pageOf("", datedIssues()...))
}

func (h *harness) sortBy(field filter.SortField) {
	h.t.Helper()
	h.press("s")

	for range h.model.sorting.cursor {
		h.press("up")
	}

	for range int(field) {
		h.press("down")
	}

	h.settle(h.press("enter"))
}

func TestSortGolden(t *testing.T) {
	tests := []struct {
		name    string
		actions func(h *harness)
	}{
		{name: "menu", actions: func(h *harness) { h.press("s") }},
		{name: "menu_after_reverse", actions: func(h *harness) {
			h.sortBy(filter.SortPriority)
			h.sortBy(filter.SortPriority)
			h.press("s")
			h.press("down")
		}},
		{name: "list_by_due_date", actions: func(h *harness) { h.sortBy(filter.SortDue) }},
		{name: "list_by_created", actions: func(h *harness) { h.sortBy(filter.SortCreated) }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newPickerHarness(t, sortClient())

			tt.actions(h)

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestSortMenuShowsDesignTexts(t *testing.T) {
	h := newPickerHarness(t, sortClient())

	h.press("s")
	text := viewText(h.model)

	requireContains(t, text,
		"╭─ Sort ",
		"▸ Updated    newest updated first",
		"  Created    newest created first",
		"  Priority   highest priority first",
		"  Status     status order",
		"  Due date   soonest due first",
		"  Project    project A→Z",
		"  Key        key A→Z, oldest first",
		sortNote,
		"enter sort   esc cancel",
	)

	if footer := lastLine(text); footer != "↑↓ move · enter sort · again reverses · esc cancel" {
		t.Fatalf("footer %q", footer)
	}
}

func TestSortByAnotherField(t *testing.T) {
	client := sortClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.sortBy(filter.SortPriority)

	if h.model.sorting != nil || h.model.filter.Sort != (filter.Sort{Field: filter.SortPriority}) {
		t.Fatalf("menu %v, sort %+v", h.model.sorting, h.model.filter.Sort)
	}

	if len(client.searches) != searches+1 || !strings.HasSuffix(lastSearch(t, client).jql, " ORDER BY priority DESC, updated DESC") {
		t.Fatalf("searches +%d, JQL %q", len(client.searches)-searches, lastSearch(t, client).jql)
	}

	requireContains(t, viewText(h.model), "showing 5 of ~5 · highest priority first")
}

func TestSortOnTheCurrentFieldReverses(t *testing.T) {
	client := sortClient()
	h := newPickerHarness(t, client)

	h.sortBy(filter.SortUpdated)

	if !h.model.filter.Sort.Reverse || !strings.HasSuffix(lastSearch(t, client).jql, " ORDER BY updated ASC") {
		t.Fatalf("sort %+v, JQL %q", h.model.filter.Sort, lastSearch(t, client).jql)
	}

	requireContains(t, viewText(h.model), "oldest updated first")

	h.sortBy(filter.SortUpdated)

	if h.model.filter.Sort.Reverse {
		t.Fatal("a second enter on the current sort did not reverse it back")
	}
}

func TestSortAnotherFieldStartsInItsOwnDirection(t *testing.T) {
	h := newPickerHarness(t, sortClient())
	h.model.filter.Sort = filter.Sort{Field: filter.SortUpdated, Reverse: true}

	h.sortBy(filter.SortDue)

	if h.model.filter.Sort != (filter.Sort{Field: filter.SortDue}) {
		t.Fatalf("sort %+v, want due date in its natural direction", h.model.filter.Sort)
	}
}

func TestSortMenuOpensOnTheCurrentField(t *testing.T) {
	h := newPickerHarness(t, sortClient())
	h.model.filter.Sort = filter.Sort{Field: filter.SortStatus, Reverse: true}

	h.press("s")

	if h.model.sorting.cursor != int(filter.SortStatus) {
		t.Fatalf("cursor %d, want the status row", h.model.sorting.cursor)
	}

	requireContains(t, viewText(h.model), "▸ Status     reverse status order")
}

func TestSortEscCancels(t *testing.T) {
	client := sortClient()
	h := newPickerHarness(t, client)
	searches := len(client.searches)

	h.press("s")
	h.press("down")
	h.press("esc")

	if h.model.sorting != nil || h.model.filter.Sort != (filter.Sort{}) || len(client.searches) != searches {
		t.Fatalf("menu %v, sort %+v, searches +%d", h.model.sorting, h.model.filter.Sort, len(client.searches)-searches)
	}
}

func TestSortCursorStaysInTheRows(t *testing.T) {
	h := newPickerHarness(t, sortClient())

	h.press("s")
	h.press("up")

	if h.model.sorting.cursor != 0 {
		t.Fatalf("cursor %d after up at the top", h.model.sorting.cursor)
	}

	for range len(filter.SortFields()) + 2 {
		h.press("j")
	}

	if h.model.sorting.cursor != len(filter.SortFields())-1 {
		t.Fatalf("cursor %d after moving past the end", h.model.sorting.cursor)
	}
}

func TestSortMenuKeepsListKeys(t *testing.T) {
	h := newPickerHarness(t, sortClient())

	h.press("s")

	if msgs := h.press("q"); hasMsg[tea.QuitMsg](msgs) || h.model.sorting == nil {
		t.Fatal("q inside the sort menu left it")
	}

	h.press("/")

	if h.model.searchFocused() {
		t.Fatal("/ inside the sort menu focused the search")
	}
}

func TestFilterFormResetKeepsTheSort(t *testing.T) {
	client := sortClient()
	h := newPickerHarness(t, client)
	h.sortBy(filter.SortPriority)

	h.press("f")
	h.press("ctrl+r")
	h.settle(h.press("enter"))

	if h.model.filter.Sort != (filter.Sort{Field: filter.SortPriority}) {
		t.Fatalf("sort %+v after the filters reset", h.model.filter.Sort)
	}
}

func TestDueText(t *testing.T) {
	h := newPickerHarness(t, sortClient())
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		due     time.Time
		want    string
		overdue bool
	}{
		{name: "no due date", want: missingValue},
		{name: "today", due: today, want: "0d"},
		{name: "in three days", due: today.Add(72 * time.Hour), want: "3d"},
		{name: "two days late", due: today.Add(-48 * time.Hour), want: "-2d", overdue: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, style := h.model.dueText(tt.due)
			wantStyle := h.model.styles.dim

			if tt.overdue {
				wantStyle = h.model.styles.errText
			}

			if text != tt.want || style.Render("x") != wantStyle.Render("x") {
				t.Fatalf("dueText = %q, %q; want %q, overdue %v", text, style.Render("x"), tt.want, tt.overdue)
			}
		})
	}
}

func TestDueLongText(t *testing.T) {
	h := newPickerHarness(t, sortClient())
	today := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		due  time.Time
		want string
	}{
		{want: missingValue},
		{due: today, want: "today"},
		{due: today.Add(24 * time.Hour), want: "in 1 day"},
		{due: today.Add(72 * time.Hour), want: "in 3 days"},
		{due: today.Add(-48 * time.Hour), want: "2 days late"},
	}

	for _, tt := range tests {
		if got, _ := h.model.dueLongText(tt.due); got != tt.want {
			t.Errorf("dueLongText(%v) = %q, want %q", tt.due, got, tt.want)
		}
	}
}

func TestPreviewDateFollowsTheSort(t *testing.T) {
	tests := []struct {
		field filter.SortField
		want  string
	}{
		{field: filter.SortUpdated, want: "Updated   2 hours ago"},
		{field: filter.SortCreated, want: "Created   1 week ago"},
		{field: filter.SortDue, want: "Due       2 days late"},
		{field: filter.SortPriority, want: "Updated   2 hours ago"},
	}

	for _, tt := range tests {
		h := newPickerHarness(t, sortClient())
		h.model.filter.Sort = filter.Sort{Field: tt.field}
		issue := datedIssues()[0]

		if row := h.model.sortDateRow(issue); row.label+strings.Repeat(" ", 10-len(row.label))+row.value != tt.want {
			t.Errorf("sort %v: row %q %q, want %q", tt.field, row.label, row.value, tt.want)
		}
	}
}

func TestDueTextCountsDaysInTheDueDatesZone(t *testing.T) {
	h := newPickerHarness(t, sortClient())
	zone := time.FixedZone("UTC+10", 10*60*60)

	if text, _ := h.model.dueText(time.Date(2026, 12, 11, 0, 0, 0, 0, zone)); text != "1d" {
		t.Fatalf("09:00 UTC is the evening of Dec 10 in UTC+10, so Dec 11 is 1d away: got %q", text)
	}
}

func TestSortNeedsAConnection(t *testing.T) {
	m := New(Config{})

	if cmd := m.openSort(); cmd != nil || m.sorting != nil {
		t.Fatalf("cmd %v, menu %v without a session", cmd, m.sorting)
	}
}
