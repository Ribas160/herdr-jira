package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const sampleDescription = "Customers filter by stock in the mobile app, but product search ignores availability. " +
	"Add an availability filter to /v2/search and return counts per value in the facets."

type sampleRow struct {
	key       string
	summary   string
	issueType string
	priority  string
	status    string
	category  jira.Category
	project   jira.Project
	assignee  string
	reporter  string
	age       time.Duration
	comments  int
	files     int
}

var (
	shopProject = jira.Project{Key: "SHOP", Name: "Shop"}
	billProject = jira.Project{Key: "BILL", Name: "Billing"}
	payProject  = jira.Project{Key: "PAY", Name: "Payments"}
	opsProject  = jira.Project{Key: "OPS", Name: "Operations"}
)

var sampleRows = []sampleRow{
	{"SHOP-1182", "Add availability filter to product search", "Story", "High", "In Progress", jira.CategoryProgress, shopProject, "Alice M", "Bob K", 2 * time.Hour, 6, 3},
	{"BILL-877", "Order totals not recalculated after coupon removal", "Bug", "Highest", "In Review", jira.CategoryProgress, billProject, "Alice M", "Carol N", 5 * time.Hour, 11, 2},
	{"PAY-341", "Retry failed card refunds from the admin panel", "Task", "Medium", "To Do", jira.CategoryTodo, payProject, "Alice M", "Dave L", 24 * time.Hour, 2, 0},
	{"SHOP-1175", "Index product bundles in Elasticsearch", "Story", "Medium", "Blocked", jira.CategoryTodo, shopProject, "Alice M", "Bob K", 48 * time.Hour, 4, 1},
	{"OPS-96", "Rotate staging database credentials", "Task", "Low", "QA", jira.CategoryProgress, opsProject, "Alice M", "Carol N", 72 * time.Hour, 1, 0},
}

func (r sampleRow) issue() jira.Issue {
	issue := jira.Issue{
		Key:             r.key,
		Summary:         r.summary,
		Status:          jira.Status{Name: r.status, Category: r.category},
		Type:            jira.IssueType{Name: r.issueType},
		Project:         r.project,
		Updated:         startTime.Add(-r.age),
		CommentCount:    r.comments,
		AttachmentCount: r.files,
	}

	if r.priority != "" {
		issue.Priority = &jira.Priority{Name: r.priority, Level: jira.PriorityLevelOf(r.priority)}
	}

	if r.assignee != "" {
		issue.Assignee = &jira.User{AccountID: "acc-" + r.assignee, DisplayName: r.assignee}
	}

	if r.reporter != "" {
		issue.Reporter = &jira.User{AccountID: "acc-" + r.reporter, DisplayName: r.reporter}
	}

	return issue
}

func sampleIssues(rows []sampleRow) []jira.Issue {
	issues := make([]jira.Issue, 0, len(rows))

	for _, row := range rows {
		issues = append(issues, row.issue())
	}

	return issues
}

func paragraphDoc(text string) json.RawMessage {
	doc, _ := json.Marshal(map[string]any{
		"type":    "doc",
		"version": 1,
		"content": []any{map[string]any{
			"type":    "paragraph",
			"content": []any{map[string]any{"type": "text", "text": text}},
		}},
	})

	return doc
}

func detailFor(issue jira.Issue, description string) jira.Detail {
	detail := jira.Detail{Issue: jira.Issue{Key: issue.Key, Summary: issue.Summary, Status: issue.Status, Updated: issue.Updated}}

	if description != "" {
		detail.Description = paragraphDoc(description)
	}

	return detail
}

func sampleClient(rows []sampleRow) *fakeJira {
	issues := sampleIssues(rows)
	client := loadedClient(pageOf("", issues...))
	client.count = len(issues)
	client.sprintField = "customfield_10020"
	client.details = map[string]jira.Detail{issues[0].Key: detailFor(issues[0], sampleDescription)}

	return client
}

func newSizedHarness(t *testing.T, client *fakeJira, width, height int) *harness {
	t.Helper()
	h := newHarness(t, client)
	h.model.Update(tea.WindowSizeMsg{Width: width, Height: height})

	return h
}

func (h *harness) firePreview() {
	h.t.Helper()
	due := pendingOf[previewDueMsg](h.pending)

	if len(due) == 0 {
		h.t.Fatal("no preview fetch scheduled")
	}

	h.pending = nil
	h.settle(h.send(due[len(due)-1]))
}

func pendingOf[T any](msgs []tea.Msg) []T {
	var found []T

	for _, msg := range msgs {
		if inner, ok := msg.(T); ok {
			found = append(found, inner)
		}
	}

	return found
}

func scheduledOf[T any](msgs []tea.Msg) []T {
	var inner []tea.Msg

	for _, msg := range msgs {
		if scheduled, ok := msg.(scheduledMsg); ok {
			inner = append(inner, scheduled.msg)
		}
	}

	return pendingOf[T](inner)
}

func TestListGolden(t *testing.T) {
	longRows := []sampleRow{
		{"SHOP-1190", "Product search returns archived products when the query matches the old SKU of a product that was merged", "Bug", "High", "To Do", jira.CategoryTodo, jira.Project{Key: "SHOP", Name: "Shop storefront and mobile search experience"}, "", "Dave L", 6 * time.Hour, 0, 1},
		{"BILL-861", "Show delivery estimate in the order summary for every warehouse that can ship the whole basket today", "Story", "Trivial", "Waiting for customer approval", jira.CategoryProgress, billProject, "Bob K", "Alice M", 4 * time.Hour, 123, 12},
		{"PAY-330", "Add idempotency key to wallet top-up", "Story", "", "Done", jira.CategoryDone, payProject, "Alice M", "", 26 * 24 * time.Hour, 5, 0},
		{"SHOP-1160", "Remove legacy price API endpoints", "Task", "Lowest", "Cancelled", jira.CategoryDone, shopProject, "Alice M", "Bob K", 5 * 24 * time.Hour, 2, 0},
	}

	tests := []struct {
		name    string
		rows    []sampleRow
		width   int
		preview bool
		keys    []string
	}{
		{name: "list", rows: sampleRows, width: 140, preview: true},
		{name: "list_preview_loading", rows: sampleRows, width: 140},
		{name: "list_long_titles", rows: longRows, width: 140, keys: []string{"down"}},
		{name: "list_narrow", rows: sampleRows, width: 109},
		{name: "help", rows: sampleRows, width: 140, preview: true, keys: []string{"?"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newSizedHarness(t, sampleClient(tt.rows), tt.width, 40)
			h.startLoaded()

			if tt.preview {
				h.firePreview()
			}

			for _, key := range tt.keys {
				h.press(key)
			}

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestListRowsShowDesignTexts(t *testing.T) {
	h := newHarness(t, sampleClient(sampleRows))
	h.startLoaded()
	h.firePreview()

	requireContains(t, viewText(h.model),
		"Jira  acme.atlassian.net · Alice M",
		"/ search key, summary or description…",
		"assignee me  project all  status not done",
		"a assignee  p project  s status",
		"● SHOP-1182  Add availability filter to product search",
		"In Progress  ↑ High",
		"Story · SHOP Shop · Alice M",
		"✎ 6   ▣ 3",
		"✎ 11  ▣ 2",
		"⇈ Highest",
		"= Medium",
		"↓ Low",
		"showing 5 of ~5 · newest updated first",
		"│ SHOP-1182  ● In Progress",
		"Type      Story",
		"Priority  ↑ High",
		"Project   SHOP Shop",
		"Assignee  Alice M",
		"Reporter  Bob K",
		"Updated   2 hours ago",
		"Customers filter by stock in the mobile app, but",
		"enter open · t status · o browser · y copy url",
	)
}

func TestPreviewShowsLoadingUntilDetailArrives(t *testing.T) {
	h := newHarness(t, sampleClient(sampleRows))
	h.startLoaded()

	requireContains(t, viewText(h.model), "│ SHOP-1182  ● In Progress", loadingExcerptText)

	if len(h.client.issues) != 0 {
		t.Fatalf("detail fetched before the debounce fired: %v", h.client.issues)
	}

	h.firePreview()

	if len(h.client.issues) != 1 || h.client.issues[0] != (issueCall{key: "SHOP-1182", sprintField: "customfield_10020"}) {
		t.Fatalf("issue calls %v, want SHOP-1182 with the sprint field", h.client.issues)
	}

	if strings.Contains(viewText(h.model), loadingExcerptText) {
		t.Fatal("loading text kept after the detail arrived")
	}
}

func TestPreviewDebounceFetchesOnlyTheLastSelection(t *testing.T) {
	h := newHarness(t, sampleClient(sampleRows))
	h.startLoaded()
	h.pending = nil

	first := scheduledOf[previewDueMsg](h.press("down"))
	second := scheduledOf[previewDueMsg](h.press("down"))

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("scheduled %d and %d preview fetches, want one per move", len(first), len(second))
	}

	if msgs := h.send(first[0]); len(msgs) != 0 || len(h.client.issues) != 0 {
		t.Fatalf("superseded debounce fetched: msgs %v calls %v", msgs, h.client.issues)
	}

	h.settle(h.send(second[0]))

	if len(h.client.issues) != 1 || h.client.issues[0].key != "PAY-341" {
		t.Fatalf("issue calls %v, want only PAY-341", h.client.issues)
	}
}

func TestPreviewDelay(t *testing.T) {
	h := newHarness(t, sampleClient(sampleRows))
	h.startLoaded()

	for _, msg := range h.press("down") {
		if scheduled, ok := msg.(scheduledMsg); ok && scheduled.after != previewDelay {
			t.Fatalf("preview scheduled after %v, want %v", scheduled.after, previewDelay)
		}
	}
}

func TestPreviewCacheReuse(t *testing.T) {
	client := sampleClient(sampleRows)
	h := newHarness(t, client)
	h.startLoaded()
	h.firePreview()

	h.settle(h.send(scheduledOf[previewDueMsg](h.press("down"))[0]))

	if due := scheduledOf[previewDueMsg](h.press("up")); len(due) != 0 {
		t.Fatalf("cached ticket scheduled another fetch: %v", due)
	}

	if len(client.issues) != 2 {
		t.Fatalf("issue calls %v, want one per ticket", client.issues)
	}

	requireContains(t, viewText(h.model), "Customers filter by stock in the mobile app, but")
}

func TestPreviewRefetchesUpdatedTicket(t *testing.T) {
	client := sampleClient(sampleRows)
	h := newHarness(t, client)
	h.startLoaded()
	h.firePreview()

	updated := sampleRows[0].issue()
	updated.Updated = startTime
	client.pages = []jira.Page{pageOf("", updated)}
	client.details[updated.Key] = detailFor(updated, "fresh text")
	h.pending = nil
	h.settle(h.press("r"))

	requireContains(t, viewText(h.model), loadingExcerptText)
	h.firePreview()
	requireContains(t, viewText(h.model), "fresh text")
}

func TestPreviewStaleResponseDropped(t *testing.T) {
	client := sampleClient(sampleRows)
	client.details["BILL-877"] = detailFor(sampleRows[1].issue(), "bill text")
	h := newHarness(t, client)
	h.startLoaded()

	slow := h.send(pendingOf[previewDueMsg](h.pending)[0])
	h.settle(h.send(scheduledOf[previewDueMsg](h.press("down"))[0]))
	h.deliver(slow)

	if _, ok := h.model.details["SHOP-1182"]; ok {
		t.Fatal("stale preview response stored")
	}

	if _, ok := h.model.details["BILL-877"]; !ok {
		t.Fatal("latest preview response not stored")
	}
}

func TestPreviewFailureShowsNote(t *testing.T) {
	client := sampleClient(sampleRows)
	client.issueErr = jira.ErrTimeout
	h := newHarness(t, client)
	h.startLoaded()
	h.firePreview()

	requireContains(t, viewText(h.model), failedExcerptText)
}

func TestPreviewWithoutDescription(t *testing.T) {
	client := sampleClient(sampleRows)
	client.details["SHOP-1182"] = detailFor(sampleRows[0].issue(), "")
	h := newHarness(t, client)
	h.startLoaded()
	h.firePreview()

	requireContains(t, viewText(h.model), noDescriptionText)
}

func TestPreviewWaitsForSprintField(t *testing.T) {
	h := newHarness(t, sampleClient(sampleRows))
	h.startLoaded()
	h.model.sprintField = source[string]{}

	if due := scheduledOf[previewDueMsg](h.press("down")); len(due) != 0 {
		t.Fatalf("preview scheduled before the sprint field is known: %v", due)
	}

	if due := scheduledOf[previewDueMsg](h.send(response[string]{slot: slotFields, err: errors.New("fields failed")})); len(due) != 0 {
		t.Fatal("untracked fields response must be dropped")
	}

	h.model.sprintField.err = errors.New("fields failed")

	if due := scheduledOf[previewDueMsg](h.press("down")); len(due) != 1 {
		t.Fatalf("preview not scheduled once the sprint field failed: %v", due)
	}
}

func TestNoPreviewBelowMinWidth(t *testing.T) {
	h := newSizedHarness(t, sampleClient(sampleRows), previewMinWidth-1, 40)
	h.startLoaded()

	if due := pendingOf[previewDueMsg](h.pending); len(due) != 0 {
		t.Fatalf("preview scheduled without a preview pane: %v", due)
	}

	if text := viewText(h.model); strings.Contains(text, "enter open · t status · o browser · y copy url") || strings.Contains(text, "│") {
		t.Fatalf("preview drawn below %d columns:\n%s", previewMinWidth, text)
	}

	h.model.Update(tea.WindowSizeMsg{Width: previewMinWidth, Height: 40})

	requireContains(t, viewText(h.model), "enter open · t status · o browser · y copy url")
}

func TestSelectionBoundsOnEmptyList(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("")))
	h.startLoaded()

	h.press("down")
	h.press("up")

	if h.model.list.selected != 0 {
		t.Fatalf("selected %d on an empty list", h.model.list.selected)
	}
}

func TestScrollKeepsSelectionVisible(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("", tickets("SHOP", 1, 40)...)))
	h.startLoaded()
	visible := rowsVisible(h.model.listAreaHeight())

	for range visible + 3 {
		h.press("down")
	}

	text := viewText(h.model)

	if !strings.Contains(text, fmt.Sprintf("SHOP-%d ", visible+4)) || strings.Contains(text, "SHOP-1 ") {
		t.Fatalf("selected row not scrolled into view (%d visible):\n%s", visible, text)
	}

	for range visible + 3 {
		h.press("up")
	}

	if h.model.list.offset != 0 || !strings.Contains(viewText(h.model), "SHOP-1 ") {
		t.Fatalf("offset %d after moving back to the top", h.model.list.offset)
	}
}

func TestKeepVisible(t *testing.T) {
	tests := []struct {
		name     string
		rows     int
		selected int
		offset   int
		visible  int
		want     int
	}{
		{name: "fits", rows: 3, selected: 2, offset: 0, visible: 5, want: 0},
		{name: "below window", rows: 20, selected: 12, offset: 0, visible: 5, want: 8},
		{name: "above window", rows: 20, selected: 3, offset: 8, visible: 5, want: 3},
		{name: "inside window", rows: 20, selected: 10, offset: 8, visible: 5, want: 8},
		{name: "list shrank", rows: 6, selected: 5, offset: 10, visible: 5, want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list := listState{issues: tickets("SHOP", 1, tt.rows), selected: tt.selected, offset: tt.offset}
			list.keepVisible(tt.visible)

			if list.offset != tt.want {
				t.Fatalf("offset %d, want %d", list.offset, tt.want)
			}

			if start, end := list.window(tt.visible); tt.selected < start || tt.selected >= end {
				t.Fatalf("selected %d outside window %d..%d", tt.selected, start, end)
			}
		})
	}
}

func TestLoadMoreTriggersWithinMargin(t *testing.T) {
	client := loadedClient(pageOf("page-2", tickets("SHOP", 1, 10)...), pageOf("", tickets("SHOP", 11, 2)...))
	h := newHarness(t, client)
	h.startLoaded()

	for i := range 4 {
		if msgs := h.press("down"); hasMsg[response[jira.Page]](msgs) {
			t.Fatalf("load more started at row %d, before the last %d rows", i+1, loadMoreMargin)
		}
	}

	msgs := h.press("down")

	if countMsgs[response[jira.Page]](msgs) != 1 || h.model.list.selected != 10-loadMoreMargin {
		t.Fatalf("load more not started at row %d: %v", h.model.list.selected, msgs)
	}

	requireContains(t, viewText(h.model), "loading more")
	h.settle(msgs)

	if len(h.model.list.issues) != 12 || selectedKey(h.model) != "SHOP-6" {
		t.Fatalf("after load more: %d rows, selected %q", len(h.model.list.issues), selectedKey(h.model))
	}
}

func TestPageAppendKeepsSelection(t *testing.T) {
	moved := ticket("SHOP-2")
	moved.Summary = "updated on page 2"
	client := loadedClient(pageOf("page-2", tickets("SHOP", 1, 6)...), pageOf("", moved, ticket("SHOP-7")))
	h := newHarness(t, client)
	h.startLoaded()

	h.settle(h.press("down"))

	if len(h.model.list.issues) != 7 || selectedKey(h.model) != "SHOP-2" || h.model.list.selected != 1 {
		t.Fatalf("after append: %d rows, selected %q at %d", len(h.model.list.issues), selectedKey(h.model), h.model.list.selected)
	}

	if h.model.list.issues[1].Summary != "updated on page 2" {
		t.Fatalf("duplicate key not updated in place: %q", h.model.list.issues[1].Summary)
	}
}

func TestHelpOverlay(t *testing.T) {
	h := newHarness(t, sampleClient(sampleRows))
	h.startLoaded()

	h.press("?")
	text := viewText(h.model)

	requireContains(t, text, "╭─ Keys ", "List", "Search", "Filters form and pickers", "f       filters form", "Detail", "Viewer", "Status change", "ctrl+r", "Quick Look")

	if footer := lastLine(text); footer != "esc close" {
		t.Fatalf("footer %q, want %q", footer, "esc close")
	}

	h.press("down")

	if h.model.list.selected != 0 || !h.model.helpOpen {
		t.Fatalf("keys reached the list while help is open: selected %d open %v", h.model.list.selected, h.model.helpOpen)
	}

	h.press("esc")

	if h.model.helpOpen || strings.Contains(viewText(h.model), "╭─ Keys ") {
		t.Fatal("esc did not close help")
	}

	h.press("?")
	h.press("?")

	if h.model.helpOpen {
		t.Fatal("? did not close help")
	}

	h.press("?")

	if msgs := h.press("q"); !hasMsg[tea.QuitMsg](msgs) {
		t.Fatalf("q inside help returned %v", msgs)
	}
}

func TestRelativeAge(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{d: -time.Minute, want: "just now"},
		{d: 30 * time.Second, want: "just now"},
		{d: time.Minute, want: "1 minute ago"},
		{d: 5 * time.Minute, want: "5 minutes ago"},
		{d: 2 * time.Hour, want: "2 hours ago"},
		{d: 24 * time.Hour, want: "1 day ago"},
		{d: 8 * 24 * time.Hour, want: "1 week ago"},
		{d: 21 * 24 * time.Hour, want: "3 weeks ago"},
		{d: 40 * 24 * time.Hour, want: "1 month ago"},
		{d: 800 * 24 * time.Hour, want: "2 years ago"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := relativeAge(tt.d); got != tt.want {
				t.Fatalf("relativeAge(%v) = %q, want %q", tt.d, got, tt.want)
			}
		})
	}
}

func TestTruncateText(t *testing.T) {
	tests := []struct {
		text  string
		width int
		want  string
	}{
		{text: "short", width: 10, want: "short"},
		{text: "exactly10!", width: 10, want: "exactly10!"},
		{text: "a longer title", width: 8, want: "a longe…"},
		{text: "● status", width: 1, want: "…"},
		{text: "anything", width: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			if got := adf.Truncate(tt.text, tt.width); got != tt.want {
				t.Fatalf("adf.Truncate(%q, %d) = %q, want %q", tt.text, tt.width, got, tt.want)
			}
		})
	}
}

func TestExcerptLimitsLines(t *testing.T) {
	lines := excerpt(strings.Repeat("word ", 40), 20, 3)

	if len(lines) != 3 || !strings.HasSuffix(lines[2], "…") {
		t.Fatalf("excerpt %q, want 3 lines ending with …", lines)
	}

	for _, line := range lines {
		if len([]rune(line)) > 20 {
			t.Fatalf("line %q wider than 20", line)
		}
	}
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")

	return strings.TrimSpace(lines[len(lines)-1])
}

func TestPreviewRecoversAfterFailure(t *testing.T) {
	client := sampleClient(sampleRows)
	client.issueErr = jira.ErrTimeout
	h := newHarness(t, client)
	h.startLoaded()
	h.firePreview()

	requireContains(t, viewText(h.model), failedExcerptText)

	client.issueErr = nil
	h.settle(h.press("down"))
	h.settle(h.press("up"))
	h.firePreview()

	if h.model.preview.failedKey != "" || strings.Contains(viewText(h.model), failedExcerptText) {
		t.Fatalf("failed key %q after a successful retry, want it cleared", h.model.preview.failedKey)
	}
}
