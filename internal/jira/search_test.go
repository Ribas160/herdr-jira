package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"
)

type capturedRequest struct {
	method string
	path   string
	query  url.Values
	auth   string
	body   []byte
}

type requestLog struct {
	mu       sync.Mutex
	requests []capturedRequest
}

func (l *requestLog) add(request capturedRequest) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.requests = append(l.requests, request)

	return len(l.requests)
}

func (l *requestLog) all() []capturedRequest {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]capturedRequest(nil), l.requests...)
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))

	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	return data
}

func newFixtureClient(t *testing.T, respond func(n int, request capturedRequest) []byte) (*Client, *requestLog) {
	t.Helper()

	log := &requestLog{}
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request := capturedRequest{method: r.Method, path: r.URL.Path, query: r.URL.Query(), auth: r.Header.Get("Authorization"), body: body}
		n := log.add(request)
		w.Write(respond(n, request))
	})

	return client, log
}

func serveFixture(t *testing.T, name string) (*Client, *requestLog) {
	t.Helper()

	data := fixture(t, name)

	return newFixtureClient(t, func(int, capturedRequest) []byte {
		return data
	})
}

func onlyRequest(t *testing.T, log *requestLog) capturedRequest {
	t.Helper()

	requests := log.all()

	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}

	return requests[0]
}

func decodeBody(t *testing.T, body []byte) map[string]any {
	t.Helper()

	var decoded map[string]any

	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("request body %q is not JSON: %v", body, err)
	}

	return decoded
}

func TestSearchRequestShape(t *testing.T) {
	client, log := serveFixture(t, "search_page.json")
	jql := `assignee in (currentUser()) AND statusCategory != Done ORDER BY updated DESC`

	if _, err := client.Search(context.Background(), jql, "", 0); err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodPost || request.path != "/rest/api/3/search/jql" || len(request.query) != 0 {
		t.Errorf("request = %s %s?%s", request.method, request.path, request.query.Encode())
	}

	if request.auth != "Basic "+basicCredentials() {
		t.Errorf("Authorization header is not Basic email:token")
	}

	want := map[string]any{
		"jql":        jql,
		"maxResults": float64(50),
		"fields":     []any{"summary", "status", "assignee", "reporter", "priority", "issuetype", "project", "updated", "created", "duedate", "attachment", "comment"},
	}

	if got := decodeBody(t, request.body); !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}

func TestSearchSendsPageToken(t *testing.T) {
	client, log := serveFixture(t, "search_last.json")

	if _, err := client.Search(context.Background(), "project = SHOP", "page-token-2", 50); err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	body := decodeBody(t, onlyRequest(t, log).body)

	if body["nextPageToken"] != "page-token-2" {
		t.Errorf("nextPageToken = %v", body["nextPageToken"])
	}
}

func TestSearchMaxResults(t *testing.T) {
	tests := []struct {
		limit int
		want  float64
	}{
		{limit: 0, want: 50},
		{limit: -1, want: 50},
		{limit: 1, want: 1},
		{limit: 75, want: 75},
		{limit: 100, want: 100},
		{limit: 250, want: 100},
	}

	for _, tt := range tests {
		client, log := serveFixture(t, "search_empty.json")

		if _, err := client.Search(context.Background(), "project = SHOP", "", tt.limit); err != nil {
			t.Fatalf("Search(limit %d) error = %v", tt.limit, err)
		}

		if got := decodeBody(t, onlyRequest(t, log).body)["maxResults"]; got != tt.want {
			t.Errorf("Search(limit %d) maxResults = %v, want %v", tt.limit, got, tt.want)
		}
	}
}

func TestSearchMapsIssues(t *testing.T) {
	client, _ := serveFixture(t, "search_page.json")

	page, err := client.Search(context.Background(), "project = SHOP", "", 50)

	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	if page.NextPageToken != "page-token-2" {
		t.Errorf("NextPageToken = %q", page.NextPageToken)
	}

	wantUpdated := []time.Time{
		time.Date(2026, 12, 10, 8, 15, 30, 123000000, time.UTC),
		time.Date(2026, 12, 9, 17, 2, 11, 0, time.UTC),
		time.Date(2026, 12, 8, 13, 0, 0, 0, time.UTC),
	}

	if len(page.Issues) != len(wantUpdated) {
		t.Fatalf("issues = %d, want %d", len(page.Issues), len(wantUpdated))
	}

	for i, issue := range page.Issues {
		if !issue.Updated.Equal(wantUpdated[i]) {
			t.Errorf("%s updated = %v, want %v", issue.Key, issue.Updated, wantUpdated[i])
		}

		page.Issues[i].Updated = time.Time{}
	}

	if created := page.Issues[0].Created; !created.Equal(time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("created = %v", created)
	}

	page.Issues[0].Created = time.Time{}

	alice := &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000001", DisplayName: "Alice Moreau"}
	bob := &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000002", DisplayName: "Bob Keller"}
	carla := &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000003", DisplayName: "Carla Nunes"}

	want := []Issue{
		{
			Key:             "SHOP-1182",
			Summary:         "Add availability filter to product search",
			Status:          Status{Name: "In Progress", Category: CategoryProgress},
			Priority:        &Priority{Name: "High", Level: PriorityHigh},
			Type:            IssueType{Name: "Story"},
			Project:         Project{Key: "SHOP", Name: "Shop"},
			Assignee:        alice,
			Reporter:        bob,
			Due:             time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local),
			CommentCount:    6,
			AttachmentCount: 3,
		},
		{
			Key:     "BILL-861",
			Summary: "Show delivery estimate in the order summary",
			Status:  Status{Name: "To Do", Category: CategoryTodo},
			Type:    IssueType{Name: "Task"},
			Project: Project{Key: "BILL", Name: "Billing"},
		},
		{
			Key:          "PAY-341",
			Summary:      "Retry failed card refunds from the admin panel",
			Status:       Status{Name: "Parked", Category: CategoryTodo},
			Priority:     &Priority{Name: "Blocker", Level: PriorityUnknown},
			Type:         IssueType{Name: "Bug"},
			Project:      Project{Key: "PAY", Name: "Payments"},
			Assignee:     carla,
			Reporter:     alice,
			CommentCount: 1,
		},
	}

	if !reflect.DeepEqual(page.Issues, want) {
		t.Errorf("issues =\n%+v\nwant\n%+v", page.Issues, want)
	}
}

func TestSearchLastPageHasNoToken(t *testing.T) {
	client, _ := serveFixture(t, "search_last.json")

	page, err := client.Search(context.Background(), "project = OPS", "page-token-2", 50)

	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	if page.NextPageToken != "" || len(page.Issues) != 1 || page.Issues[0].Key != "OPS-77" {
		t.Errorf("page = %+v", page)
	}

	if page.Issues[0].Priority.Level != PriorityLowest || page.Issues[0].Status.Category != CategoryDone {
		t.Errorf("priority = %+v, status = %+v", page.Issues[0].Priority, page.Issues[0].Status)
	}
}

func TestSearchIgnoresTokenOnLastPage(t *testing.T) {
	client, _ := newFixtureClient(t, func(int, capturedRequest) []byte {
		return []byte(`{"issues":[],"nextPageToken":"stale","isLast":true}`)
	})

	page, err := client.Search(context.Background(), "project = OPS", "", 50)

	if err != nil || page.NextPageToken != "" {
		t.Errorf("Search() = %+v, %v; want no token", page, err)
	}
}

func TestSearchEmptyResults(t *testing.T) {
	client, _ := serveFixture(t, "search_empty.json")

	page, err := client.Search(context.Background(), "key = SHOP-999999", "", 50)

	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	if page.Issues == nil || len(page.Issues) != 0 || page.NextPageToken != "" {
		t.Errorf("page = %#v, want empty issues and no token", page)
	}
}

func TestSearchAPIError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"errorMessages":["Unbounded JQL queries are not allowed here. Please add a search restriction to your query."],"errors":{}}`)
	})

	_, err := client.Search(context.Background(), "", "", 50)

	var apiErr *APIError

	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest || len(apiErr.Messages) != 1 {
		t.Errorf("Search() error = %v, want APIError 400 with one message", err)
	}
}

func TestCountRequestShape(t *testing.T) {
	client, log := serveFixture(t, "count.json")
	where := `assignee in (currentUser()) AND statusCategory != Done`

	count, err := client.Count(context.Background(), where)

	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}

	if count != 128 {
		t.Errorf("Count() = %d, want 128", count)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodPost || request.path != "/rest/api/3/search/approximate-count" {
		t.Errorf("request = %s %s", request.method, request.path)
	}

	if got := decodeBody(t, request.body); !reflect.DeepEqual(got, map[string]any{"jql": where}) {
		t.Errorf("body = %v", got)
	}
}

func TestCountError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	count, err := client.Count(context.Background(), "project = SHOP")

	if !errors.Is(err, ErrUnauthorized) || count != 0 {
		t.Errorf("Count() = %d, %v; want 0, ErrUnauthorized", count, err)
	}
}

func TestCategoryOf(t *testing.T) {
	tests := map[string]Category{
		"new":           CategoryTodo,
		"indeterminate": CategoryProgress,
		"done":          CategoryDone,
		"undefined":     CategoryTodo,
		"":              CategoryTodo,
	}

	for key, want := range tests {
		if got := CategoryOf(key); got != want {
			t.Errorf("CategoryOf(%q) = %v, want %v", key, got, want)
		}
	}
}

func TestPriorityLevelOf(t *testing.T) {
	tests := map[string]PriorityLevel{
		"Highest": PriorityHighest,
		"High":    PriorityHigh,
		"Medium":  PriorityMedium,
		"Low":     PriorityLow,
		"Lowest":  PriorityLowest,
		"medium":  PriorityMedium,
		"Blocker": PriorityUnknown,
		"":        PriorityUnknown,
	}

	for name, want := range tests {
		if got := PriorityLevelOf(name); got != want {
			t.Errorf("PriorityLevelOf(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		value string
		want  time.Time
	}{
		{value: "2026-12-20", want: time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)},
		{value: "2026-12-20T10:00:00Z", want: time.Time{}},
		{value: "", want: time.Time{}},
	}

	for _, tt := range tests {
		if got := parseDate(tt.value); !got.Equal(tt.want) {
			t.Errorf("parseDate(%q) = %v, want %v", tt.value, got, tt.want)
		}
	}
}

func TestParseTime(t *testing.T) {
	tests := []struct {
		value string
		want  time.Time
	}{
		{value: "2026-12-10T09:15:30.123+0100", want: time.Date(2026, 12, 10, 8, 15, 30, 123000000, time.UTC)},
		{value: "2026-12-10T09:15:30Z", want: time.Date(2026, 12, 10, 9, 15, 30, 0, time.UTC)},
		{value: "yesterday", want: time.Time{}},
		{value: "", want: time.Time{}},
	}

	for _, tt := range tests {
		if got := parseTime(tt.value); !got.Equal(tt.want) {
			t.Errorf("parseTime(%q) = %v, want %v", tt.value, got, tt.want)
		}
	}
}
