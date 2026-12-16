package filter

import (
	"slices"
	"strings"
	"testing"
)

func TestSortJQL(t *testing.T) {
	tests := []struct {
		sort Sort
		want string
	}{
		{sort: Sort{}, want: " ORDER BY updated DESC"},
		{sort: Sort{Field: SortUpdated, Reverse: true}, want: " ORDER BY updated ASC"},
		{sort: Sort{Field: SortCreated}, want: " ORDER BY created DESC, updated DESC"},
		{sort: Sort{Field: SortPriority}, want: " ORDER BY priority DESC, updated DESC"},
		{sort: Sort{Field: SortPriority, Reverse: true}, want: " ORDER BY priority ASC, updated DESC"},
		{sort: Sort{Field: SortDue}, want: " ORDER BY duedate ASC, updated DESC"},
		{sort: Sort{Field: SortDue, Reverse: true}, want: " ORDER BY duedate DESC, updated DESC"},
		{sort: Sort{Field: SortKey, Reverse: true}, want: " ORDER BY key DESC, updated DESC"},
	}

	for _, tt := range tests {
		f := Filter{Statuses: []string{}, Sort: tt.sort}

		if got := f.JQL(); got != emptyBound+tt.want {
			t.Errorf("JQL(%+v) = %q, want %q", tt.sort, got, emptyBound+tt.want)
		}
	}
}

func TestSortTexts(t *testing.T) {
	for _, field := range SortFields() {
		order, reverse := Sort{Field: field}.Direction(), Sort{Field: field, Reverse: true}.Direction()

		if field.Label() == "" || order == "" || reverse == "" || order == reverse {
			t.Errorf("field %d: label %q, order %q, reverse %q", field, field.Label(), order, reverse)
		}
	}

	if got := (Sort{}).Text(); got != "sort: updated, newest first" {
		t.Errorf("default sort text %q", got)
	}

	if got := (Sort{Field: SortDue, Reverse: true}).Text(); got != "sort: due date, latest first" {
		t.Errorf("reversed due date text %q", got)
	}
}

func TestSortToggled(t *testing.T) {
	sort := Sort{Field: SortPriority}

	if got := sort.Toggled(); got != (Sort{Field: SortPriority, Reverse: true}) {
		t.Errorf("toggled %+v", got)
	}

	if got := sort.Toggled().Toggled(); got != sort {
		t.Errorf("toggled twice %+v", got)
	}
}

func TestSortFieldsListEveryField(t *testing.T) {
	fields := SortFields()

	if len(fields) != len(sortSpecs) || fields[0] != SortUpdated {
		t.Fatalf("fields %v", fields)
	}

	for field := range sortSpecs {
		if !slices.Contains(fields, field) {
			t.Errorf("field %d missing from SortFields", field)
		}
	}
}

func TestSortDoesNotChangeTheWhereClause(t *testing.T) {
	f := Default()
	f.Sort = Sort{Field: SortKey}

	if strings.Contains(f.Where(), "ORDER BY") {
		t.Fatalf("where %q contains the sort", f.Where())
	}
}
