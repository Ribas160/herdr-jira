package jira

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"testing"
	"time"
)

const sprintFieldID = "customfield_10020"

func TestIssueRequestShape(t *testing.T) {
	tests := []struct {
		name        string
		sprintField string
		wantFields  string
	}{
		{
			name:        "with sprint field",
			sprintField: sprintFieldID,
			wantFields:  "summary,status,issuetype,priority,assignee,reporter,labels,created,updated,description,attachment,parent,project,customfield_10020",
		},
		{
			name:       "without sprint field",
			wantFields: "summary,status,issuetype,priority,assignee,reporter,labels,created,updated,description,attachment,parent,project",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, log := serveFixture(t, "issue_full.json")

			if _, err := client.Issue(context.Background(), "SHOP-1182", tt.sprintField); err != nil {
				t.Fatalf("Issue() error = %v", err)
			}

			request := onlyRequest(t, log)

			if request.method != http.MethodGet || request.path != "/rest/api/3/issue/SHOP-1182" {
				t.Errorf("request = %s %s", request.method, request.path)
			}

			if got := request.query.Get("fields"); got != tt.wantFields {
				t.Errorf("fields = %q, want %q", got, tt.wantFields)
			}

			if got := request.query.Get("expand"); got != "renderedFields" {
				t.Errorf("expand = %q, want renderedFields", got)
			}

			if request.auth != "Basic "+basicCredentials() {
				t.Errorf("Authorization header is not Basic email:token")
			}
		})
	}
}

func TestIssueFullDetail(t *testing.T) {
	client, _ := serveFixture(t, "issue_full.json")

	detail, err := client.Issue(context.Background(), "SHOP-1182", sprintFieldID)

	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	assertDocument(t, detail.Description, 4)
	detail.Description = nil

	alice := &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000001", DisplayName: "Alice Moreau"}
	bob := &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000002", DisplayName: "Bob Keller"}

	want := Detail{
		Issue: Issue{
			Key:      "SHOP-1182",
			Summary:  "Add availability filter to product search",
			Status:   Status{Name: "In Review", Category: CategoryProgress},
			Priority: &Priority{Name: "High", Level: PriorityHigh},
			Type:     IssueType{Name: "Story"},
			Project:  Project{Key: "SHOP", Name: "Shop"},
			Assignee: alice,
			Reporter: bob,
			Updated:  time.Date(2026, 12, 10, 8, 15, 30, 123000000, time.UTC),
		},
		Labels:  []string{"search", "storefront"},
		Created: time.Date(2026, 11, 28, 13, 5, 0, 0, time.UTC),
		Sprint:  "Shop Sprint 12",
		Parent:  &Parent{Key: "SHOP-1100", Summary: "Search improvements"},
		Attachments: []Attachment{
			{ID: "20001", Filename: "filter-mockup.png", MimeType: "image/png", Size: 48213, Author: bob, Created: time.Date(2026, 11, 28, 13, 6, 12, 0, time.UTC)},
			{ID: "20002", Filename: "search-flow.pdf", MimeType: "application/pdf", Size: 90112, Author: alice, Created: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)},
			{ID: "20003", Filename: "notes.zip", MimeType: "application/zip", Size: 2048, Created: time.Date(2026, 12, 3, 8, 30, 0, 0, time.UTC)},
		},
		MediaIDs: map[string]string{
			"5f1c2a9e-0000-4000-8000-000000000102": "20002",
			"5f1c2a9e-0000-4000-8000-000000000103": "20003",
		},
	}

	assertDetail(t, detail, want)
}

func TestIssueMinimalDetail(t *testing.T) {
	client, _ := serveFixture(t, "issue_minimal.json")

	detail, err := client.Issue(context.Background(), "BILL-861", sprintFieldID)

	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	want := Detail{
		Issue: Issue{
			Key:      "BILL-861",
			Summary:  "Show delivery estimate in the order summary",
			Status:   Status{Name: "To Do", Category: CategoryTodo},
			Type:     IssueType{Name: "Task"},
			Project:  Project{Key: "BILL", Name: "Billing"},
			Reporter: &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000003", DisplayName: "Carla Nunes"},
			Updated:  time.Date(2026, 12, 9, 17, 2, 11, 0, time.UTC),
		},
		Labels:      []string{},
		Created:     time.Date(2026, 12, 9, 16, 40, 0, 0, time.UTC),
		Attachments: []Attachment{},
		MediaIDs:    map[string]string{},
	}

	assertDetail(t, detail, want)
}

func TestIssueSprintNeedsField(t *testing.T) {
	client, _ := serveFixture(t, "issue_full.json")

	detail, err := client.Issue(context.Background(), "SHOP-1182", "")

	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if detail.Sprint != "" {
		t.Errorf("Sprint = %q without a sprint field, want empty", detail.Sprint)
	}
}

func TestIssueNotFound(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"errorMessages":["Issue does not exist or you do not have permission to see it."],"errors":{}}`)
	})

	_, err := client.Issue(context.Background(), "SHOP-999999", "")

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Issue() error = %v, want ErrNotFound", err)
	}

	if err.Error() != "Issue does not exist or you do not have permission to see it." {
		t.Errorf("error text = %q", err.Error())
	}

	assertNoSecrets(t, err)
}

func TestIssueMalformedFields(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"key":"SHOP-1","fields":{"summary":42}}`)
	})

	if _, err := client.Issue(context.Background(), "SHOP-1", ""); err == nil {
		t.Fatal("Issue() error = nil, want a decode error")
	}
}

func TestMediaIDs(t *testing.T) {
	tests := []struct {
		name string
		html string
		want map[string]string
	}{
		{
			name: "file anchor",
			html: `<a href="/rest/api/3/attachment/content/20002" data-media-services-id="uuid-1" data-attachment-name="a.pdf">a.pdf</a>`,
			want: map[string]string{"uuid-1": "20002"},
		},
		{
			name: "id before href",
			html: `<a data-media-services-type="file" data-media-services-id="uuid-2" href="/rest/api/3/attachment/content/20005">b.zip</a>`,
			want: map[string]string{"uuid-2": "20005"},
		},
		{
			name: "single quotes",
			html: `<a href='/rest/api/3/attachment/content/20006' data-media-services-id='uuid-3'>c</a>`,
			want: map[string]string{"uuid-3": "20006"},
		},
		{
			name: "image without uuid",
			html: `<img src="https://acme.atlassian.net/rest/api/3/attachment/content/20001" alt="shot.png" />`,
			want: map[string]string{},
		},
		{
			name: "uuid without attachment link",
			html: `<span data-media-services-id="uuid-4">external</span>`,
			want: map[string]string{},
		},
		{
			name: "several tags",
			html: `<p>x <a href="/rest/api/3/attachment/content/1" data-media-services-id="u1">1</a></p><p><img src="/rest/api/3/attachment/content/2"/><a data-media-services-id="u3" href="/rest/api/3/attachment/content/3">3</a></p>`,
			want: map[string]string{"u1": "1", "u3": "3"},
		},
		{
			name: "empty",
			want: map[string]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MediaIDs(tt.html); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("MediaIDs() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCommentsRequestShape(t *testing.T) {
	client, log := serveFixture(t, "comments.json")

	if _, err := client.Comments(context.Background(), "SHOP-1182"); err != nil {
		t.Fatalf("Comments() error = %v", err)
	}

	request := onlyRequest(t, log)

	if request.method != http.MethodGet || request.path != "/rest/api/3/issue/SHOP-1182/comment" {
		t.Errorf("request = %s %s", request.method, request.path)
	}

	wantQuery := map[string]string{"orderBy": "-created", "maxResults": "100", "expand": "renderedBody"}

	for name, want := range wantQuery {
		if got := request.query.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestCommentsMapping(t *testing.T) {
	client, _ := serveFixture(t, "comments.json")

	comments, err := client.Comments(context.Background(), "SHOP-1182")

	if err != nil {
		t.Fatalf("Comments() error = %v", err)
	}

	if comments.Total != 134 || len(comments.Items) != 2 {
		t.Fatalf("comments = total %d, items %d, want 134 and 2", comments.Total, len(comments.Items))
	}

	for i := range comments.Items {
		assertDocument(t, comments.Items[i].Body, 1)
		comments.Items[i].Body = nil
	}

	want := []Comment{
		{
			ID:       "30012",
			Author:   &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000001", DisplayName: "Alice Moreau"},
			Created:  time.Date(2026, 12, 10, 7, 0, 0, 0, time.UTC),
			Updated:  time.Date(2026, 12, 10, 7, 20, 0, 0, time.UTC),
			MediaIDs: map[string]string{"5f1c2a9e-0000-4000-8000-000000000201": "20010"},
		},
		{
			ID:       "30011",
			Created:  time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC),
			Updated:  time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC),
			MediaIDs: map[string]string{},
		},
	}

	for i := range want {
		assertComment(t, comments.Items[i], want[i])
	}
}

func TestCommentsEmpty(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"startAt":0,"maxResults":100,"total":0,"comments":[]}`)
	})

	comments, err := client.Comments(context.Background(), "BILL-861")

	if err != nil {
		t.Fatalf("Comments() error = %v", err)
	}

	if comments.Total != 0 || comments.Items == nil || len(comments.Items) != 0 {
		t.Errorf("comments = %+v, want total 0 and an empty list", comments)
	}
}

func TestDocument(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{raw: "", want: ""},
		{raw: "null", want: ""},
		{raw: " null ", want: ""},
		{raw: `{"type":"doc"}`, want: `{"type":"doc"}`},
	}

	for _, tt := range tests {
		if got := string(document(json.RawMessage(tt.raw))); got != tt.want {
			t.Errorf("document(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func assertDocument(t *testing.T, raw json.RawMessage, blocks int) {
	t.Helper()

	var doc struct {
		Type    string            `json:"type"`
		Content []json.RawMessage `json:"content"`
	}

	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("document %q is not JSON: %v", raw, err)
	}

	if doc.Type != "doc" || len(doc.Content) != blocks {
		t.Errorf("document = type %q with %d blocks, want doc with %d", doc.Type, len(doc.Content), blocks)
	}
}

func assertDetail(t *testing.T, got, want Detail) {
	t.Helper()

	for _, detail := range []*Detail{&got, &want} {
		detail.Created = detail.Created.UTC()
		detail.Updated = detail.Updated.UTC()

		for i := range detail.Attachments {
			detail.Attachments[i].Created = detail.Attachments[i].Created.UTC()
		}
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("detail =\n%+v\nwant\n%+v", got, want)
	}
}

func assertComment(t *testing.T, got, want Comment) {
	t.Helper()

	if !got.Created.Equal(want.Created) || !got.Updated.Equal(want.Updated) {
		t.Errorf("comment %s times = %v / %v, want %v / %v", got.ID, got.Created, got.Updated, want.Created, want.Updated)
	}

	got.Created, got.Updated, want.Created, want.Updated = time.Time{}, time.Time{}, time.Time{}, time.Time{}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("comment =\n%+v\nwant\n%+v", got, want)
	}
}
