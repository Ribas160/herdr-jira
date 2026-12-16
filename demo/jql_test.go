package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

func searchKeys(t *testing.T, client *fakeJira, f filter.Filter) []string {
	t.Helper()
	page, err := client.Search(context.Background(), f.JQL(), "", jira.DefaultPageSize)

	if err != nil {
		t.Fatalf("search: %v", err)
	}

	var keys []string

	for _, issue := range page.Issues {
		keys = append(keys, issue.Key)
	}

	slices.Sort(keys)

	return keys
}

func TestSearchFollowsFilterJQL(t *testing.T) {
	tests := []struct {
		name   string
		filter filter.Filter
		want   []string
	}{
		{
			name:   "default: mine, not done",
			filter: filter.Default(),
			want:   []string{"BILL-877", "BILL-880", "OPS-96", "PAY-341", "SHOP-1175", "SHOP-1182", "SHOP-1188"},
		},
		{
			name:   "text matches summary and description, case-insensitive",
			filter: filter.Filter{Assignees: []filter.Person{filter.Me()}, Text: "cArt"},
			want:   []string{"BILL-877", "SHOP-1188"},
		},
		{
			name:   "text in a rich description",
			filter: filter.Filter{Statuses: []string{}, Text: "inventory-api"},
			want:   []string{"SHOP-1182"},
		},
		{
			name:   "key search",
			filter: filter.Filter{Statuses: []string{}, Text: "shop-1190"},
			want:   []string{"SHOP-1190"},
		},
		{
			name:   "project key search, filters still apply",
			filter: filter.Filter{Assignees: []filter.Person{filter.Me()}, Text: "ops", KnownProjects: []string{"OPS", "SHOP"}},
			want:   []string{"OPS-96"},
		},
		{
			name:   "unassigned or a person, any status",
			filter: filter.Filter{Assignees: []filter.Person{filter.Unassigned(), filter.User("acc-carol", "Carol N")}, Statuses: []string{}},
			want:   []string{"OPS-101", "SHOP-1190"},
		},
		{
			name:   "projects and statuses",
			filter: filter.Filter{Projects: []string{"PAY", "SHOP"}, Statuses: []string{"Done", "Cancelled"}},
			want:   []string{"PAY-330", "SHOP-1160"},
		},
		{
			name:   "no clause at all",
			filter: filter.Filter{Statuses: []string{}},
			want:   allKeys(),
		},
	}

	client := newFakeJira(time.Now)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := searchKeys(t, client, tt.filter); !slices.Equal(got, tt.want) {
				t.Errorf("keys = %v, want %v\nJQL: %s", got, tt.want, tt.filter.JQL())
			}

			count, err := client.Count(context.Background(), tt.filter.Where())

			if err != nil || count != len(tt.want) {
				t.Errorf("count = %d, %v, want %d", count, err, len(tt.want))
			}
		})
	}
}

func TestDoTransitionMovesTicket(t *testing.T) {
	client := newFakeJira(time.Now)
	ctx := context.Background()

	if err := client.DoTransition(ctx, "SHOP-1182", "51", nil, "Merged and deployed."); err != nil {
		t.Fatalf("transition: %v", err)
	}

	if got := searchKeys(t, client, filter.Filter{Text: "SHOP-1182"}); len(got) != 0 {
		t.Errorf("done ticket still in the not-done list: %v", got)
	}

	detail, err := client.Issue(ctx, "SHOP-1182", sprintField)

	if err != nil || detail.Status != done || detail.CommentCount != 6 {
		t.Errorf("issue = %+v, %v; want status Done and 6 comments", detail.Issue, err)
	}
}

func TestTransitionsSkipTheCurrentStatus(t *testing.T) {
	transitions, err := newFakeJira(time.Now).Transitions(context.Background(), "SHOP-1182")

	if err != nil {
		t.Fatalf("transitions: %v", err)
	}

	for _, tr := range transitions {
		if tr.To == inProgress {
			t.Errorf("transition %q leads to the current status", tr.Name)
		}
	}
}

func allKeys() []string {
	var keys []string

	for _, r := range rows {
		keys = append(keys, r.key)
	}

	slices.Sort(keys)

	return keys
}

func orderedKeys(t *testing.T, client *fakeJira, sort filter.Sort) []string {
	t.Helper()
	f := filter.Filter{Assignees: []filter.Person{filter.Me()}, Sort: sort}
	page, err := client.Search(context.Background(), f.JQL(), "", jira.DefaultPageSize)

	if err != nil {
		t.Fatalf("search: %v", err)
	}

	var keys []string

	for _, issue := range page.Issues {
		keys = append(keys, issue.Key)
	}

	return keys
}

func TestSearchFollowsTheSort(t *testing.T) {
	client := newFakeJira(func() time.Time { return time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC) })
	tests := []struct {
		name string
		sort filter.Sort
		want []string
	}{
		{name: "due date soonest first, empty last", sort: filter.Sort{Field: filter.SortDue}, want: []string{"BILL-877", "OPS-96", "SHOP-1182", "PAY-341", "BILL-880", "SHOP-1188", "SHOP-1175"}},
		{name: "due date reversed, empty first", sort: filter.Sort{Field: filter.SortDue, Reverse: true}, want: []string{"SHOP-1188", "SHOP-1175", "BILL-880", "PAY-341", "SHOP-1182", "OPS-96", "BILL-877"}},
		{name: "key", sort: filter.Sort{Field: filter.SortKey}, want: []string{"BILL-877", "BILL-880", "OPS-96", "PAY-341", "SHOP-1175", "SHOP-1182", "SHOP-1188"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := orderedKeys(t, client, tt.sort); !slices.Equal(got, tt.want) {
				t.Errorf("order %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSearchSortsByPriorityLevel(t *testing.T) {
	client := newFakeJira(time.Now)
	keys := orderedKeys(t, client, filter.Sort{Field: filter.SortPriority})
	page, _ := client.Search(context.Background(), filter.Filter{Assignees: []filter.Person{filter.Me()}, Sort: filter.Sort{Field: filter.SortPriority}}.JQL(), "", jira.DefaultPageSize)
	levels := make([]jira.PriorityLevel, 0, len(page.Issues))

	for _, issue := range page.Issues {
		levels = append(levels, issue.Priority.Level)
	}

	if len(keys) == 0 || !slices.IsSortedFunc(levels, func(a, b jira.PriorityLevel) int { return int(b) - int(a) }) {
		t.Fatalf("levels %v for %v are not highest first", levels, keys)
	}
}
