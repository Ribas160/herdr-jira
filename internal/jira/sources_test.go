package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
)

func TestMyself(t *testing.T) {
	client, log := serveFixture(t, "myself.json")

	user, err := client.Myself(context.Background())

	if err != nil {
		t.Fatalf("Myself() error = %v", err)
	}

	want := User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000001", DisplayName: "Alice Moreau"}

	if user != want {
		t.Errorf("Myself() = %+v, want %+v", user, want)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodGet || request.path != "/rest/api/3/myself" || len(request.body) != 0 {
		t.Errorf("request = %s %s body %q", request.method, request.path, request.body)
	}
}

func TestMyselfUnauthorized(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	if _, err := client.Myself(context.Background()); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("Myself() error = %v, want ErrUnauthorized", err)
	}
}

func TestProjectsPaginates(t *testing.T) {
	pages := [][]byte{fixture(t, "projects_page1.json"), fixture(t, "projects_page2.json")}
	client, log := newFixtureClient(t, func(n int, _ capturedRequest) []byte {
		return pages[min(n, len(pages))-1]
	})

	projects, err := client.Projects(context.Background())

	if err != nil {
		t.Fatalf("Projects() error = %v", err)
	}

	want := []Project{{Key: "BILL", Name: "Billing"}, {Key: "OPS", Name: "Operations"}, {Key: "SHOP", Name: "Shop"}}

	if !reflect.DeepEqual(projects, want) {
		t.Errorf("Projects() = %+v, want %+v", projects, want)
	}

	requests := log.all()

	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}

	for i, startAt := range []string{"0", "2"} {
		request := requests[i]

		if request.method != http.MethodGet || request.path != "/rest/api/3/project/search" {
			t.Errorf("request %d = %s %s", i, request.method, request.path)
		}

		if request.query.Get("startAt") != startAt || request.query.Get("maxResults") != "100" {
			t.Errorf("request %d query = %q, want startAt=%s maxResults=100", i, request.query.Encode(), startAt)
		}
	}
}

func TestProjectsStopsOnEmptyPage(t *testing.T) {
	client, log := newFixtureClient(t, func(int, capturedRequest) []byte {
		return []byte(`{"values":[],"isLast":false}`)
	})

	projects, err := client.Projects(context.Background())

	if err != nil || len(projects) != 0 {
		t.Errorf("Projects() = %+v, %v; want none", projects, err)
	}

	if len(log.all()) != 1 {
		t.Errorf("requests = %d, want 1", len(log.all()))
	}
}

func TestProjectsErrorOnLaterPage(t *testing.T) {
	first := fixture(t, "projects_page1.json")
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("startAt") != "0" {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		w.Write(first)
	})

	projects, err := client.Projects(context.Background())

	if !errors.Is(err, ErrForbidden) || projects != nil {
		t.Errorf("Projects() = %+v, %v; want nil, ErrForbidden", projects, err)
	}
}

func TestStatusesGroupedByName(t *testing.T) {
	client, log := serveFixture(t, "statuses.json")

	statuses, err := client.Statuses(context.Background())

	if err != nil {
		t.Fatalf("Statuses() error = %v", err)
	}

	want := []Status{
		{Name: "To Do", Category: CategoryTodo},
		{Name: "In Progress", Category: CategoryProgress},
		{Name: "Done", Category: CategoryDone},
		{Name: "In Review", Category: CategoryProgress},
		{Name: "Blocked", Category: CategoryDone},
		{Name: "QA", Category: CategoryProgress},
		{Name: "Parked", Category: CategoryTodo},
	}

	if !reflect.DeepEqual(statuses, want) {
		t.Errorf("Statuses() = %+v, want %+v", statuses, want)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodGet || request.path != "/rest/api/3/status" || len(request.query) != 0 {
		t.Errorf("request = %s %s?%s", request.method, request.path, request.query.Encode())
	}
}

func TestStatusesEmpty(t *testing.T) {
	client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
		return []byte(`[]`)
	})

	statuses, err := client.Statuses(context.Background())

	if err != nil || len(statuses) != 0 {
		t.Errorf("Statuses() = %+v, %v; want none", statuses, err)
	}
}

func TestDominantCategory(t *testing.T) {
	tests := []struct {
		name   string
		counts [3]int
		want   Category
	}{
		{name: "single to do", counts: [3]int{1, 0, 0}, want: CategoryTodo},
		{name: "most frequent wins", counts: [3]int{1, 0, 2}, want: CategoryDone},
		{name: "progress beats done by count", counts: [3]int{0, 3, 2}, want: CategoryProgress},
		{name: "tie done over progress", counts: [3]int{0, 2, 2}, want: CategoryDone},
		{name: "tie done over to do", counts: [3]int{1, 0, 1}, want: CategoryDone},
		{name: "tie progress over to do", counts: [3]int{2, 2, 0}, want: CategoryProgress},
		{name: "three-way tie", counts: [3]int{1, 1, 1}, want: CategoryDone},
	}

	for _, tt := range tests {
		if got := dominantCategory(tt.counts); got != tt.want {
			t.Errorf("%s: dominantCategory(%v) = %v, want %v", tt.name, tt.counts, got, tt.want)
		}
	}
}

func TestSearchUsersKeepsActiveAtlassianAccounts(t *testing.T) {
	client, log := serveFixture(t, "users.json")

	people, err := client.SearchUsers(context.Background(), "ke")

	if err != nil {
		t.Fatalf("SearchUsers() error = %v", err)
	}

	want := []User{
		{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000002", DisplayName: "Bob Keller"},
		{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000003", DisplayName: "Carla Nunes"},
	}

	if !reflect.DeepEqual(people, want) {
		t.Errorf("SearchUsers() = %+v, want %+v", people, want)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodGet || request.path != "/rest/api/3/user/search" {
		t.Errorf("request = %s %s", request.method, request.path)
	}

	if request.query.Get("query") != "ke" || request.query.Get("maxResults") != "20" {
		t.Errorf("query = %q", request.query.Encode())
	}
}

func TestSearchUsersEmptyList(t *testing.T) {
	client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
		return []byte(`[]`)
	})

	people, err := client.SearchUsers(context.Background(), "nobody")

	if err != nil || people == nil || len(people) != 0 {
		t.Errorf("SearchUsers() = %#v, %v; want empty list", people, err)
	}
}

func TestSprintField(t *testing.T) {
	tests := []struct {
		fixture string
		want    string
	}{
		{fixture: "fields.json", want: "customfield_10020"},
		{fixture: "fields_no_sprint.json", want: ""},
	}

	for _, tt := range tests {
		client, log := serveFixture(t, tt.fixture)

		id, err := client.SprintField(context.Background())

		if err != nil || id != tt.want {
			t.Errorf("SprintField(%s) = %q, %v; want %q", tt.fixture, id, err, tt.want)
		}

		request := onlyRequest(t, log)

		if request.method != http.MethodGet || request.path != "/rest/api/3/field" {
			t.Errorf("request = %s %s", request.method, request.path)
		}
	}
}

func TestSprintFieldError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})

	if _, err := client.SprintField(context.Background()); !errors.Is(err, ErrForbidden) {
		t.Errorf("SprintField() error = %v, want ErrForbidden", err)
	}
}

func TestSprintName(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "active one among others",
			raw:  `[{"id":31,"name":"Shop 23","state":"closed","boardId":4},{"id":32,"name":"Shop 24","state":"active","boardId":4,"goal":"","startDate":"2026-12-01T09:00:00.000Z","endDate":"2026-12-15T09:00:00.000Z"},{"id":33,"name":"Shop 25","state":"future","boardId":4}]`,
			want: "Shop 24",
		},
		{
			name: "no active takes the last",
			raw:  `[{"id":31,"name":"Shop 23","state":"closed"},{"id":33,"name":"Shop 25","state":"future"}]`,
			want: "Shop 25",
		},
		{name: "single closed", raw: `[{"id":12,"name":"Billing 18","state":"closed"}]`, want: "Billing 18"},
		{name: "empty array", raw: `[]`, want: ""},
		{name: "null", raw: `null`, want: ""},
		{name: "missing", raw: ``, want: ""},
		{name: "not an array", raw: `"Shop 24"`, want: ""},
	}

	for _, tt := range tests {
		if got := sprintName(json.RawMessage(tt.raw)); got != tt.want {
			t.Errorf("%s: sprintName() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSourceErrorsPassThrough(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, `{"errorMessages":["You do not have the permission to see the specified user."]}`)
	})

	if _, err := client.Statuses(context.Background()); !errors.Is(err, ErrForbidden) {
		t.Errorf("Statuses() error = %v, want ErrForbidden", err)
	}

	users, err := client.SearchUsers(context.Background(), "dan")

	if !errors.Is(err, ErrForbidden) || users != nil {
		t.Errorf("SearchUsers() = %v, %v; want nil and ErrForbidden", users, err)
	}
}
