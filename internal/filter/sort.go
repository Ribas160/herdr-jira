package filter

type SortField int

const (
	SortUpdated SortField = iota
	SortCreated
	SortPriority
	SortStatus
	SortDue
	SortProject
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

// Jira sorts priority and status by their configured order, not by name; an empty value sorts last ascending.
var sortSpecs = map[SortField]sortSpec{
	SortUpdated:  {label: "Updated", jql: "updated", desc: true, order: "newest updated first", reverse: "oldest updated first"},
	SortCreated:  {label: "Created", jql: "created", desc: true, order: "newest created first", reverse: "oldest created first"},
	SortPriority: {label: "Priority", jql: "priority", desc: true, order: "highest priority first", reverse: "lowest priority first"},
	SortStatus:   {label: "Status", jql: "status", order: "status order", reverse: "reverse status order"},
	SortDue:      {label: "Due date", jql: "duedate", order: "soonest due first", reverse: "latest due first"},
	SortProject:  {label: "Project", jql: "project", order: "project A→Z", reverse: "project Z→A"},
	SortKey:      {label: "Key", jql: "key", order: "key A→Z, oldest first", reverse: "key Z→A, newest first"},
}

func SortFields() []SortField {
	return []SortField{SortUpdated, SortCreated, SortPriority, SortStatus, SortDue, SortProject, SortKey}
}

func (f SortField) Label() string {
	return sortSpecs[f].label
}

func (s Sort) Text() string {
	spec := sortSpecs[s.Field]

	if s.Reverse {
		return spec.reverse
	}

	return spec.order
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
