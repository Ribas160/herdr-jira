package filter

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	emptyBound       = `created >= "1970-01-01"`
	orderBy          = " ORDER BY updated DESC"
	luceneSpecials   = `+-&|!(){}[]^~*?:/`
	maxSummaryNames  = 3
	shownWhenShort   = 2
	summarySeparator = " · "
)

const KeyPattern = `[A-Za-z][A-Za-z0-9_]+-\d+`

var (
	keyPattern     = regexp.MustCompile(`^` + KeyPattern + `$`)
	projectPattern = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*)-?$`)
)

type PersonKind int

const (
	PersonUser PersonKind = iota
	PersonMe
	PersonUnassigned
)

type Person struct {
	Kind      PersonKind
	AccountID string
	Name      string
}

type Filter struct {
	Assignees []Person
	Projects  []string
	Statuses  []string
	Text      string
	// Jira rejects a query naming a project that does not exist, so a search only becomes a project match
	// for these keys.
	KnownProjects []string
}

type SummaryItem struct {
	Key    string
	Value  string
	Search bool
}

func Me() Person {
	return Person{Kind: PersonMe}
}

func Unassigned() Person {
	return Person{Kind: PersonUnassigned}
}

func User(accountID, name string) Person {
	return Person{Kind: PersonUser, AccountID: accountID, Name: name}
}

func Default() Filter {
	return Filter{Assignees: []Person{Me()}}
}

func IsKey(text string) bool {
	return keyPattern.MatchString(strings.TrimSpace(text))
}

func (f Filter) TextProject() (string, bool) {
	match := projectPattern.FindStringSubmatch(strings.TrimSpace(f.Text))

	if match == nil {
		return "", false
	}

	project := strings.ToUpper(match[1])

	return project, slices.Contains(f.KnownProjects, project)
}

func (f Filter) JQL() string {
	return f.Where() + orderBy
}

func (f Filter) Where() string {
	clauses := nonEmpty(f.assigneeClause(), f.projectClause(), f.statusClause(), f.textClause())

	if len(clauses) == 0 {
		return emptyBound
	}

	return strings.Join(clauses, " AND ")
}

func (f Filter) assigneeClause() string {
	var values []string
	unassigned := false

	for _, person := range f.Assignees {
		switch person.Kind {
		case PersonMe:
			values = append(values, "currentUser()")
		case PersonUnassigned:
			unassigned = true
		default:
			values = append(values, quote(person.AccountID))
		}
	}

	switch {
	case len(values) == 0 && unassigned:
		return "assignee is EMPTY"
	case len(values) == 0:
		return ""
	case unassigned:
		return "(" + inClause("assignee", values) + " OR assignee is EMPTY)"
	}

	return inClause("assignee", values)
}

func (f Filter) projectClause() string {
	if len(f.Projects) == 0 {
		return ""
	}

	return inClause("project", quoteAll(f.Projects))
}

func (f Filter) statusClause() string {
	if f.Statuses == nil {
		return "statusCategory != Done"
	}

	if len(f.Statuses) == 0 {
		return ""
	}

	return inClause("status", quoteAll(f.Statuses))
}

func (f Filter) textClause() string {
	text := strings.TrimSpace(f.Text)

	if text == "" {
		return ""
	}

	term := `"` + searchTerm(text) + `"`
	parts := []string{"summary ~ " + term, "description ~ " + term}

	if IsKey(text) {
		parts = append([]string{"key = " + strings.ToUpper(text)}, parts...)
	}

	if project, ok := f.TextProject(); ok {
		parts = append([]string{"project = " + quote(project)}, parts...)
	}

	return "(" + strings.Join(parts, " OR ") + ")"
}

func searchTerm(text string) string {
	var b strings.Builder

	for _, r := range text {
		switch {
		case r == '"':
			b.WriteRune('\\')
		case r == '\\':
			b.WriteString(`\\\`)
		case strings.ContainsRune(luceneSpecials, r):
			b.WriteString(`\\`)
		}

		b.WriteRune(r)
	}

	if endsWithLetterOrDigit(text) {
		b.WriteRune('*')
	}

	return b.String()
}

func endsWithLetterOrDigit(text string) bool {
	runes := []rune(text)
	last := runes[len(runes)-1]

	return unicode.IsLetter(last) || unicode.IsDigit(last)
}

func inClause(field string, values []string) string {
	return fmt.Sprintf("%s in (%s)", field, strings.Join(values, ", "))
}

func quoteAll(values []string) []string {
	quoted := make([]string, 0, len(values))

	for _, value := range values {
		quoted = append(quoted, quote(value))
	}

	return quoted
}

func quote(value string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value)

	return `"` + escaped + `"`
}

func nonEmpty(values ...string) []string {
	var kept []string

	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}

	return kept
}

func (f Filter) Summary() []SummaryItem {
	items := []SummaryItem{
		{Key: "assignee", Value: f.assigneeText()},
		{Key: "project", Value: listText(f.Projects, "all")},
		{Key: "status", Value: f.statusText()},
	}

	if item, ok := f.textItem(); ok {
		items = append(items, item)
	}

	return items
}

func (f Filter) Line() string {
	parts := make([]string, 0, 4)

	for _, item := range f.Summary() {
		parts = append(parts, item.Key+" "+item.Value)
	}

	return strings.Join(parts, summarySeparator)
}

func (f Filter) assigneeText() string {
	names := make([]string, 0, len(f.Assignees))

	for _, person := range f.Assignees {
		names = append(names, person.label())
	}

	return listText(names, "any")
}

func (p Person) label() string {
	switch p.Kind {
	case PersonMe:
		return "me"
	case PersonUnassigned:
		return "unassigned"
	}

	if p.Name == "" {
		return p.AccountID
	}

	return p.Name
}

func (f Filter) statusText() string {
	if f.Statuses == nil {
		return "not done"
	}

	return listText(f.Statuses, "any")
}

func (f Filter) textItem() (SummaryItem, bool) {
	text := strings.TrimSpace(f.Text)

	if text == "" {
		return SummaryItem{}, false
	}

	quoted := "“" + text + "”"

	if IsKey(text) {
		return SummaryItem{Key: "key", Value: strings.ToUpper(text) + " or text " + quoted, Search: true}, true
	}

	if project, ok := f.TextProject(); ok {
		return SummaryItem{Key: "project", Value: project + " or text " + quoted, Search: true}, true
	}

	return SummaryItem{Key: "text", Value: quoted, Search: true}, true
}

func listText(values []string, empty string) string {
	if len(values) == 0 {
		return empty
	}

	if len(values) > maxSummaryNames {
		shown := strings.Join(values[:shownWhenShort], ", ")

		return fmt.Sprintf("%s +%d", shown, len(values)-shownWhenShort)
	}

	return strings.Join(values, ", ")
}
