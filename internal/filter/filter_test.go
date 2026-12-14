package filter

import (
	"reflect"
	"strings"
	"testing"
)

const (
	defaultWhere = `assignee in (currentUser()) AND statusCategory != Done`
	anyOpen      = `statusCategory != Done`
)

func TestDefault(t *testing.T) {
	want := Filter{Assignees: []Person{{Kind: PersonMe}}}

	if got := Default(); !reflect.DeepEqual(got, want) {
		t.Errorf("Default() = %+v, want %+v", got, want)
	}
}

func TestDefaultJQL(t *testing.T) {
	want := defaultWhere + " ORDER BY updated DESC"

	if got := Default().JQL(); got != want {
		t.Errorf("JQL() = %q, want %q", got, want)
	}
}

func TestWhere(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   string
	}{
		{
			name:   "default",
			filter: Default(),
			want:   defaultWhere,
		},
		{
			name:   "me, person and unassigned",
			filter: Filter{Assignees: []Person{Me(), User("acc-1", "Bob K"), Unassigned()}},
			want:   `(assignee in (currentUser(), "acc-1") OR assignee is EMPTY) AND ` + anyOpen,
		},
		{
			name:   "two people",
			filter: Filter{Assignees: []Person{User("acc-1", "Bob K"), User("acc-2", "Carol N")}},
			want:   `assignee in ("acc-1", "acc-2") AND ` + anyOpen,
		},
		{
			name:   "only unassigned",
			filter: Filter{Assignees: []Person{Unassigned()}},
			want:   `assignee is EMPTY AND ` + anyOpen,
		},
		{
			name:   "any assignee",
			filter: Filter{},
			want:   anyOpen,
		},
		{
			name:   "any assignee from an empty selection",
			filter: Filter{Assignees: []Person{}},
			want:   anyOpen,
		},
		{
			name:   "projects",
			filter: Filter{Projects: []string{"SHOP", "BILL"}},
			want:   `project in ("SHOP", "BILL") AND ` + anyOpen,
		},
		{
			name:   "explicit statuses",
			filter: Filter{Statuses: []string{"To Do", "In Review"}},
			want:   `status in ("To Do", "In Review")`,
		},
		{
			name:   "status with quote and backslash",
			filter: Filter{Statuses: []string{`Say "hi"`, `a\b`}},
			want:   `status in ("Say \"hi\"", "a\\b")`,
		},
		{
			name:   "empty status list means any status",
			filter: Filter{Assignees: []Person{Me()}, Statuses: []string{}},
			want:   `assignee in (currentUser())`,
		},
		{
			name:   "all empty is bounded",
			filter: Filter{Statuses: []string{}},
			want:   `created >= "1970-01-01"`,
		},
		{
			name:   "blank text is ignored",
			filter: Filter{Statuses: []string{}, Text: "   "},
			want:   `created >= "1970-01-01"`,
		},
		{
			name: "every clause",
			filter: Filter{
				Assignees: []Person{Me()},
				Projects:  []string{"SHOP"},
				Statuses:  []string{"QA"},
				Text:      "coupon",
			},
			want: `assignee in (currentUser()) AND project in ("SHOP") AND status in ("QA") AND ` +
				`(summary ~ "coupon*" OR description ~ "coupon*")`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.Where(); got != tt.want {
				t.Errorf("Where() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWhereHasNoOrderBy(t *testing.T) {
	filters := []Filter{Default(), {Statuses: []string{}}, {Text: "SHOP-1"}}

	for _, f := range filters {
		if got := f.Where(); strings.Contains(got, "ORDER BY") {
			t.Errorf("Where() = %q contains ORDER BY", got)
		}

		if got, want := f.JQL(), f.Where()+" ORDER BY updated DESC"; got != want {
			t.Errorf("JQL() = %q, want %q", got, want)
		}
	}
}

func TestTextClause(t *testing.T) {
	tests := []struct {
		text string
		term string
	}{
		{text: "coupon", term: `coupon*`},
		{text: "  coupon  ", term: `coupon*`},
		{text: "invoice pdf", term: `invoice pdf*`},
		{text: `say "hi"`, term: `say \"hi\"`},
		{text: `a\b`, term: `a\\\\b*`},
		{text: `ends with\`, term: `ends with\\\\`},
		{text: `a\(`, term: `a\\\\\\(`},
		{text: "[bug]", term: `\\[bug\\]`},
		{text: "foo(", term: `foo\\(`},
		{text: "a:b", term: `a\\:b*`},
		{text: "wow!", term: `wow\\!`},
		{text: "x^2", term: `x\\^2*`},
		{text: "{json", term: `\\{json*`},
		{text: "-foo", term: `\\-foo*`},
		{text: "+foo", term: `\\+foo*`},
		{text: "a/b", term: `a\\/b*`},
		{text: "a&b|c~d", term: `a\\&b\\|c\\~d*`},
		{text: "what?", term: `what\\?`},
		{text: "glob*", term: `glob\\*`},
		{text: "done.", term: `done.`},
		{text: "price,", term: `price,`},
		{text: "ünïcödé", term: `ünïcödé*`},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			f := Filter{Statuses: []string{}, Text: tt.text}
			want := `(summary ~ "` + tt.term + `" OR description ~ "` + tt.term + `")`

			if got := f.Where(); got != want {
				t.Errorf("Where() = %q, want %q", got, want)
			}
		})
	}
}

func TestKeySearch(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "key with key search",
			text: "shop-1175",
			want: `(key = SHOP-1175 OR summary ~ "shop\\-1175*" OR description ~ "shop\\-1175*")`,
		},
		{
			name: "plain text with key search",
			text: "coupon",
			want: `(summary ~ "coupon*" OR description ~ "coupon*")`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Filter{Statuses: []string{}, Text: tt.text}

			if got := f.Where(); got != tt.want {
				t.Errorf("Where() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestKeySearchKeepsFilters(t *testing.T) {
	f := Default()
	f.Text = "BILL-12"
	want := defaultWhere + ` AND (key = BILL-12 OR summary ~ "BILL\\-12*" OR description ~ "BILL\\-12*")`

	if got := f.Where(); got != want {
		t.Errorf("Where() = %q, want %q", got, want)
	}
}

func TestProjectSearch(t *testing.T) {
	known := []string{"SHOP", "BILL", "MS"}
	tests := []struct {
		name        string
		text        string
		known       []string
		wantWhere   string
		wantSummary string
	}{
		{
			name:        "project key matches the project and text",
			text:        "ms",
			known:       known,
			wantWhere:   `(project = "MS" OR summary ~ "ms*" OR description ~ "ms*")`,
			wantSummary: "project MS or text “ms”",
		},
		{
			name:        "project key with a trailing dash",
			text:        " Shop- ",
			known:       known,
			wantWhere:   `(project = "SHOP" OR summary ~ "Shop\\-" OR description ~ "Shop\\-")`,
			wantSummary: "project SHOP or text “Shop-”",
		},
		{
			name:        "unknown project stays text",
			text:        "fix",
			known:       known,
			wantWhere:   `(summary ~ "fix*" OR description ~ "fix*")`,
			wantSummary: "text “fix”",
		},
		{
			name:        "projects not loaded yet",
			text:        "ms",
			wantWhere:   `(summary ~ "ms*" OR description ~ "ms*")`,
			wantSummary: "text “ms”",
		},
		{
			name:        "full key stays an exact key",
			text:        "ms-38",
			known:       known,
			wantWhere:   `(key = MS-38 OR summary ~ "ms\\-38*" OR description ~ "ms\\-38*")`,
			wantSummary: "key MS-38 or text “ms-38”",
		},
		{
			name:        "two words are text",
			text:        "ms bill",
			known:       known,
			wantWhere:   `(summary ~ "ms bill*" OR description ~ "ms bill*")`,
			wantSummary: "text “ms bill”",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Filter{Statuses: []string{}, Text: tt.text, KnownProjects: tt.known}

			if got := f.Where(); got != tt.wantWhere {
				t.Errorf("Where() = %q, want %q", got, tt.wantWhere)
			}

			if item := f.Summary()[3]; item.Key+" "+item.Value != tt.wantSummary {
				got := item.Key + " " + item.Value
				t.Errorf("summary %q, want %q", got, tt.wantSummary)
			}
		})
	}
}

func TestProjectSearchKeepsFilters(t *testing.T) {
	f := Default()
	f.Projects = []string{"BILL"}
	f.Text = "MS"
	f.KnownProjects = []string{"MS"}
	want := `assignee in (currentUser()) AND project in ("BILL") AND statusCategory != Done AND (project = "MS" OR summary ~ "MS*" OR description ~ "MS*")`

	if got := f.Where(); got != want {
		t.Errorf("Where() = %q, want %q", got, want)
	}
}

func TestIsKey(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{text: "SHOP-1182", want: true},
		{text: "shop-1182", want: true},
		{text: "Shop-7", want: true},
		{text: " BILL-12 ", want: true},
		{text: "A1_B-3", want: true},
		{text: "SHOP", want: false},
		{text: "SHOP-", want: false},
		{text: "-12", want: false},
		{text: "S-12", want: false},
		{text: "1SHOP-12", want: false},
		{text: "SHOP-12a", want: false},
		{text: "SHOP-12 coupon", want: false},
		{text: "SHOP_12", want: false},
		{text: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := IsKey(tt.text); got != tt.want {
				t.Errorf("IsKey(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestSummary(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   []SummaryItem
	}{
		{
			name:   "default",
			filter: Default(),
			want:   []SummaryItem{{"assignee", "me", false}, {"project", "all", false}, {"status", "not done", false}},
		},
		{
			name:   "all empty",
			filter: Filter{Assignees: []Person{}, Statuses: []string{}},
			want:   []SummaryItem{{"assignee", "any", false}, {"project", "all", false}, {"status", "any", false}},
		},
		{
			name: "three entries each",
			filter: Filter{
				Assignees: []Person{Me(), Unassigned(), User("acc-1", "Bob K")},
				Projects:  []string{"SHOP", "BILL", "PAY"},
				Statuses:  []string{"To Do", "Blocked", "QA"},
			},
			want: []SummaryItem{
				{"assignee", "me, unassigned, Bob K", false},
				{"project", "SHOP, BILL, PAY", false},
				{"status", "To Do, Blocked, QA", false},
			},
		},
		{
			name: "long lists are shortened",
			filter: Filter{
				Assignees: []Person{User("acc-1", "Bob K"), User("acc-2", "Carol N"), Me(), Unassigned()},
				Projects:  []string{"SHOP", "BILL", "PAY", "OPS"},
				Statuses:  []string{"To Do", "Blocked", "QA", "In Review", "In Progress"},
			},
			want: []SummaryItem{
				{"assignee", "Bob K, Carol N +2", false},
				{"project", "SHOP, BILL +2", false},
				{"status", "To Do, Blocked +3", false},
			},
		},
		{
			name:   "person without a name shows the account id",
			filter: Filter{Assignees: []Person{User("acc-9", "")}},
			want:   []SummaryItem{{"assignee", "acc-9", false}, {"project", "all", false}, {"status", "not done", false}},
		},
		{
			name:   "text",
			filter: Filter{Assignees: []Person{Me()}, Text: " coupon "},
			want: []SummaryItem{
				{"assignee", "me", false}, {"project", "all", false}, {"status", "not done", false}, {"text", "“coupon”", true},
			},
		},
		{
			name:   "key",
			filter: Filter{Assignees: []Person{Me()}, Text: "shop-1175"},
			want: []SummaryItem{
				{"assignee", "me", false}, {"project", "all", false}, {"status", "not done", false}, {"key", "SHOP-1175 or text “shop-1175”", true},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.Summary(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Summary() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLine(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   string
	}{
		{
			name:   "default",
			filter: Default(),
			want:   "assignee me · project all · status not done",
		},
		{
			name:   "text",
			filter: Filter{Assignees: []Person{Me()}, Text: "invoice pdf"},
			want:   "assignee me · project all · status not done · text “invoice pdf”",
		},
		{
			name:   "key",
			filter: Filter{Assignees: []Person{Me()}, Text: "SHOP-1190"},
			want:   "assignee me · project all · status not done · key SHOP-1190 or text “SHOP-1190”",
		},
		{
			name:   "any",
			filter: Filter{Statuses: []string{}},
			want:   "assignee any · project all · status any",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.Line(); got != tt.want {
				t.Errorf("Line() = %q, want %q", got, tt.want)
			}
		})
	}
}
