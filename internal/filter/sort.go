package filter

import "strings"

type SortField int

const (
	SortUpdated SortField = iota
	SortCreated
	SortPriority
	SortDue
	SortKey
)

type Sort struct {
	Field   SortField
	Reverse bool
}

type sortSpec struct {
	label   string
	jql     string
	desc    bool
	order   string
	reverse string
}

// Jira sorts priority by its configured order, not by name; an empty due date sorts last ascending.
var sortSpecs = map[SortField]sortSpec{
	SortUpdated:  {label: "Updated", jql: "updated", desc: true, order: "newest first", reverse: "oldest first"},
	SortCreated:  {label: "Created", jql: "created", desc: true, order: "newest first", reverse: "oldest first"},
	SortPriority: {label: "Priority", jql: "priority", desc: true, order: "highest first", reverse: "lowest first"},
	SortDue:      {label: "Due date", jql: "duedate", order: "soonest first", reverse: "latest first"},
	SortKey:      {label: "Key", jql: "key", order: "A→Z", reverse: "Z→A"},
}

func SortFields() []SortField {
	return []SortField{SortUpdated, SortCreated, SortPriority, SortDue, SortKey}
}

func (f SortField) Label() string {
	return sortSpecs[f].label
}

func (s Sort) Direction() string {
	spec := sortSpecs[s.Field]

	if s.Reverse {
		return spec.reverse
	}

	return spec.order
}

func (s Sort) Text() string {
	return "sort: " + strings.ToLower(s.Field.Label()) + ", " + s.Direction()
}

func (s Sort) Toggled() Sort {
	return Sort{Field: s.Field, Reverse: !s.Reverse}
}

func (s Sort) orderBy() string {
	spec := sortSpecs[s.Field]
	clause := " ORDER BY " + spec.jql + direction(spec.desc != s.Reverse)

	if s.Field != SortUpdated {
		clause += ", updated DESC"
	}

	return clause
}

func direction(desc bool) string {
	if desc {
		return " DESC"
	}

	return " ASC"
}
