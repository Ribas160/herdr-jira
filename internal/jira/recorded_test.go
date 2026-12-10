package jira

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"
)

var recordedIssues = []string{"recorded_issue_media.json", "recorded_issue_inline.json", "recorded_issue_rich.json"}

func TestRecordedMyself(t *testing.T) {
	client, _ := serveFixture(t, "recorded_myself.json")

	user, err := client.Myself(context.Background())

	if err != nil {
		t.Fatalf("Myself() error = %v", err)
	}

	want := User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000001", DisplayName: "Alice Moreau"}

	if user != want {
		t.Errorf("Myself() = %+v, want %+v", user, want)
	}
}

func TestRecordedSearch(t *testing.T) {
	client, _ := serveFixture(t, "recorded_search.json")

	page, err := client.Search(context.Background(), "updated >= -30d ORDER BY updated DESC", "", 5)

	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	if len(page.Issues) != 5 || page.NextPageToken != "page-token-2" {
		t.Fatalf("Search() = %d issues, token %q; want 5, page-token-2", len(page.Issues), page.NextPageToken)
	}

	want := Issue{
		Key:          "OPS-38",
		Summary:      "Export invoices as CSV",
		Status:       Status{Name: "In progress", Category: CategoryProgress},
		Priority:     &Priority{Name: "Medium", Level: PriorityMedium},
		Type:         IssueType{Name: "Task"},
		Project:      Project{Key: "OPS", Name: "Operations"},
		Assignee:     &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000001", DisplayName: "Alice Moreau"},
		Reporter:     &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000002", DisplayName: "Bob Keller"},
		CommentCount: 2,
	}
	wantUpdated := time.Date(2026, 12, 10, 9, 19, 43, 813_000_000, time.UTC)
	got := page.Issues[0]

	if !got.Updated.Equal(wantUpdated) {
		t.Errorf("Issues[0].Updated = %v, want %v", got.Updated, wantUpdated)
	}

	got.Updated = time.Time{}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("Issues[0] = %+v, want %+v", got, want)
	}

	unassigned := page.Issues[1]

	if unassigned.Key != "DOCS-601" || unassigned.Assignee != nil || unassigned.Type.Name != "Sub-task" || unassigned.Status.Category != CategoryTodo {
		t.Errorf("Issues[1] = %+v, want unassigned DOCS-601 sub-task in To Do", unassigned)
	}
}

func TestRecordedCount(t *testing.T) {
	client, _ := serveFixture(t, "recorded_count.json")

	count, err := client.Count(context.Background(), "updated >= -30d")

	if err != nil || count != 658 {
		t.Errorf("Count() = %d, %v; want 658", count, err)
	}
}

func TestRecordedProjects(t *testing.T) {
	client, log := serveFixture(t, "recorded_projects.json")

	projects, err := client.Projects(context.Background())

	if err != nil {
		t.Fatalf("Projects() error = %v", err)
	}

	want := []Project{
		{Key: "PAY", Name: "Payments"},
		{Key: "SHOP", Name: "Shop"},
		{Key: "OPS", Name: "Operations"},
		{Key: "BILL", Name: "Billing"},
		{Key: "DOCS", Name: "Documentation"},
	}

	if !reflect.DeepEqual(projects, want) {
		t.Errorf("Projects() = %+v, want %+v", projects, want)
	}

	if requests := log.all(); len(requests) != 1 {
		t.Errorf("requests = %d, want 1 (isLast page)", len(requests))
	}
}

func TestRecordedStatuses(t *testing.T) {
	client, _ := serveFixture(t, "recorded_statuses.json")

	statuses, err := client.Statuses(context.Background())

	if err != nil {
		t.Fatalf("Statuses() error = %v", err)
	}

	if len(statuses) != 23 {
		t.Errorf("Statuses() = %d names, want 23 (25 statuses, 2 names twice)", len(statuses))
	}

	want := map[string]Category{"Canceled": CategoryDone, "Done": CategoryDone, "In progress": CategoryProgress, "Open": CategoryTodo, "BackLog": CategoryTodo}

	for _, status := range statuses {
		category, checked := want[status.Name]

		if checked && status.Category != category {
			t.Errorf("status %q category = %v, want %v", status.Name, status.Category, category)
		}
	}
}

func TestRecordedSearchUsers(t *testing.T) {
	client, _ := serveFixture(t, "recorded_users.json")

	users, err := client.SearchUsers(context.Background(), "a")

	if err != nil {
		t.Fatalf("SearchUsers() error = %v", err)
	}

	var names []string

	for _, user := range users {
		names = append(names, user.DisplayName)
	}

	want := []string{"Greta Novak", "Hugo Brandt", "Ines Duarte", "Jonas Weber", "Dan Ortega", "Kira Petrov"}

	if !reflect.DeepEqual(names, want) {
		t.Errorf("SearchUsers() = %v, want %v (app accounts dropped)", names, want)
	}
}

func TestRecordedSprintField(t *testing.T) {
	client, _ := serveFixture(t, "recorded_fields.json")

	id, err := client.SprintField(context.Background())

	if err != nil || id != sprintFieldID {
		t.Errorf("SprintField() = %q, %v; want %q", id, err, sprintFieldID)
	}
}

func TestRecordedIssues(t *testing.T) {
	tests := []struct {
		fixture     string
		key         string
		parent      *Parent
		attachments []string
		mediaIDs    map[string]string
		nodes       []string
	}{
		{
			fixture:     "recorded_issue_media.json",
			key:         "SHOP-48",
			attachments: []string{"notes-2.txt", "screenshot-1.png"},
			mediaIDs:    map[string]string{"5f1c2a9e-0000-4000-8000-000000000301": "23884"},
			nodes:       []string{"codeBlock", "inlineCard", "mediaSingle", "mediaGroup", "hardBreak"},
		},
		{
			fixture:     "recorded_issue_inline.json",
			key:         "BILL-564",
			attachments: []string{"page-3.html", "screenshot-4.png"},
			mediaIDs:    map[string]string{"5f1c2a9e-0000-4000-8000-000000000312": "23995"},
			nodes:       []string{"orderedList", "mediaInline", "mediaSingle"},
		},
		{
			fixture:  "recorded_issue_rich.json",
			key:      "PAY-281",
			parent:   &Parent{Key: "PAY-280", Summary: "Fix coupon rounding on mixed carts"},
			mediaIDs: map[string]string{},
			nodes:    []string{"heading", "bulletList", "table", "tableHeader", "taskList", "taskItem"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			client, _ := serveFixture(t, tt.fixture)

			detail, err := client.Issue(context.Background(), tt.key, sprintFieldID)

			if err != nil {
				t.Fatalf("Issue() error = %v", err)
			}

			if detail.Key != tt.key || detail.Sprint != "" || !reflect.DeepEqual(detail.Parent, tt.parent) {
				t.Errorf("Issue() key %q, sprint %q, parent %+v; want %q, no sprint, parent %+v", detail.Key, detail.Sprint, detail.Parent, tt.key, tt.parent)
			}

			if got := attachmentNames(detail.Attachments); !reflect.DeepEqual(got, tt.attachments) {
				t.Errorf("attachments = %v, want %v", got, tt.attachments)
			}

			if !reflect.DeepEqual(detail.MediaIDs, tt.mediaIDs) {
				t.Errorf("MediaIDs = %v, want %v", detail.MediaIDs, tt.mediaIDs)
			}

			nodes := nodeTypes(t, detail.Description)

			for _, node := range tt.nodes {
				if !slices.Contains(nodes, node) {
					t.Errorf("description has no %s node (has %v)", node, nodes)
				}
			}
		})
	}
}

func TestRecordedMediaMapping(t *testing.T) {
	for _, name := range recordedIssues {
		t.Run(name, func(t *testing.T) {
			client, _ := serveFixture(t, name)

			detail, err := client.Issue(context.Background(), "SHOP-1", "")

			if err != nil {
				t.Fatalf("Issue() error = %v", err)
			}

			assertMediaMapping(t, detail)
		})
	}
}

func TestRecordedComments(t *testing.T) {
	client, _ := serveFixture(t, "recorded_comments.json")

	comments, err := client.Comments(context.Background(), "SHOP-48")

	if err != nil {
		t.Fatalf("Comments() error = %v", err)
	}

	if comments.Total != 3 || len(comments.Items) != 3 {
		t.Fatalf("Comments() = total %d, %d items; want 3, 3", comments.Total, len(comments.Items))
	}

	first := comments.Items[0]
	wantAuthor := &User{AccountID: "712020:0f3c6a1e-1b2d-4c5e-9f00-000000000002", DisplayName: "Bob Keller"}
	wantCreated := time.Date(2026, 12, 1, 8, 19, 43, 270_000_000, time.UTC)

	if first.ID != "32080" || !reflect.DeepEqual(first.Author, wantAuthor) || !first.Created.Equal(wantCreated) {
		t.Errorf("Items[0] = %s by %+v at %v; want 32080 by Bob Keller at %v", first.ID, first.Author, first.Created, wantCreated)
	}

	if nodes := nodeTypes(t, comments.Items[2].Body); !slices.Contains(nodes, "mediaSingle") || !slices.Contains(nodes, "link") {
		t.Errorf("Items[2] body nodes = %v, want mediaSingle and a link mark", nodes)
	}
}

func TestRecordedTransitions(t *testing.T) {
	client, _ := serveFixture(t, "recorded_transitions.json")

	transitions, err := client.Transitions(context.Background(), "SHOP-48")

	if err != nil {
		t.Fatalf("Transitions() error = %v", err)
	}

	if len(transitions) != 9 {
		t.Fatalf("Transitions() = %d, want 9", len(transitions))
	}

	for _, transition := range transitions {
		if len(transition.Fields) != 0 {
			t.Errorf("transition %q has %d fields, want none (no screens on the recorded site)", transition.Name, len(transition.Fields))
		}
	}

	want := Transition{ID: "11", Name: "Backlog", To: Status{Name: "BackLog", Category: CategoryTodo}}

	if !reflect.DeepEqual(transitions[0], want) {
		t.Errorf("Transitions()[0] = %+v, want %+v", transitions[0], want)
	}

	if done := transitions[3]; done.Name != "Done" || done.To.Category != CategoryDone {
		t.Errorf("Transitions()[3] = %+v, want Done in the done category", done)
	}
}

func attachmentNames(attachments []Attachment) []string {
	var names []string

	for _, attachment := range attachments {
		names = append(names, attachment.Filename)
	}

	return names
}

func assertMediaMapping(t *testing.T, detail Detail) {
	t.Helper()

	filenames := map[string]bool{}
	ids := map[string]bool{}

	for _, attachment := range detail.Attachments {
		filenames[attachment.Filename] = true
		ids[attachment.ID] = true
	}

	media := mediaAttrs(t, detail.Description)

	for _, attrs := range media {
		if attrs["alt"] != "" && !filenames[attrs["alt"]] {
			t.Errorf("media alt %q matches no attachment filename", attrs["alt"])
		}
	}

	for uuid, attachmentID := range detail.MediaIDs {
		if !ids[attachmentID] {
			t.Errorf("MediaIDs[%s] = %s, not an attachment id", uuid, attachmentID)
		}

		if !slices.ContainsFunc(media, func(attrs map[string]string) bool { return attrs["id"] == uuid }) {
			t.Errorf("MediaIDs key %s is no media id in the description", uuid)
		}
	}
}

func nodeTypes(t *testing.T, raw json.RawMessage) []string {
	t.Helper()

	var types []string
	walkADF(t, raw, func(node map[string]any) {
		if name, ok := node["type"].(string); ok && !slices.Contains(types, name) {
			types = append(types, name)
		}
	})

	return types
}

func mediaAttrs(t *testing.T, raw json.RawMessage) []map[string]string {
	t.Helper()

	var found []map[string]string
	walkADF(t, raw, func(node map[string]any) {
		if node["type"] != "media" && node["type"] != "mediaInline" {
			return
		}

		attrs, _ := node["attrs"].(map[string]any)
		id, _ := attrs["id"].(string)
		alt, _ := attrs["alt"].(string)
		found = append(found, map[string]string{"id": id, "alt": alt})
	})

	return found
}

func walkADF(t *testing.T, raw json.RawMessage, visit func(map[string]any)) {
	t.Helper()

	var doc any

	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("description is not JSON: %v", err)
	}

	var walk func(any)
	walk = func(value any) {
		switch node := value.(type) {
		case map[string]any:
			visit(node)

			for _, child := range node {
				walk(child)
			}
		case []any:
			for _, child := range node {
				walk(child)
			}
		}
	}

	walk(doc)
}
