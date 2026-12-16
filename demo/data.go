package main

import (
	"encoding/json"
	"time"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

var (
	alice = &jira.User{AccountID: "acc-alice", DisplayName: "Alice M"}
	bob   = &jira.User{AccountID: "acc-bob", DisplayName: "Bob K"}
	carol = &jira.User{AccountID: "acc-carol", DisplayName: "Carol N"}
	dave  = &jira.User{AccountID: "acc-dave", DisplayName: "Dave L"}

	people = []*jira.User{alice, bob, carol, dave}
)

var (
	shop = jira.Project{Key: "SHOP", Name: "Shop"}
	bill = jira.Project{Key: "BILL", Name: "Billing"}
	pay  = jira.Project{Key: "PAY", Name: "Payments"}
	ops  = jira.Project{Key: "OPS", Name: "Operations"}

	projects = []jira.Project{shop, bill, pay, ops}
)

var (
	toDo       = jira.Status{Name: "To Do", Category: jira.CategoryTodo}
	blocked    = jira.Status{Name: "Blocked", Category: jira.CategoryTodo}
	inProgress = jira.Status{Name: "In Progress", Category: jira.CategoryProgress}
	inReview   = jira.Status{Name: "In Review", Category: jira.CategoryProgress}
	qa         = jira.Status{Name: "QA", Category: jira.CategoryProgress}
	done       = jira.Status{Name: "Done", Category: jira.CategoryDone}
	cancelled  = jira.Status{Name: "Cancelled", Category: jira.CategoryDone}

	statuses = []jira.Status{toDo, blocked, inProgress, inReview, qa, done, cancelled}
)

type row struct {
	key         string
	summary     string
	kind        string
	priority    string
	status      jira.Status
	project     jira.Project
	assignee    *jira.User
	reporter    *jira.User
	updated     time.Duration
	created     time.Duration
	labels      []string
	sprint      string
	description string
}

var rows = []row{
	{"SHOP-1182", "Add availability filter to product search", "Story", "High", inProgress, shop, alice, bob, 2 * time.Hour, 72 * time.Hour, []string{"search", "api"}, "Shop 24", ""},
	{"BILL-877", "Cart totals not recalculated after coupon removal", "Bug", "Highest", inReview, bill, alice, carol, 5 * time.Hour, 96 * time.Hour, []string{"billing", "coupons"}, "Billing 18",
		"Removing a coupon keeps the discounted total until the page reloads. The totals service is called before the coupon is detached."},
	{"SHOP-1188", "Keep cart contents after signing in", "Story", "Medium", toDo, shop, alice, dave, 9 * time.Hour, 48 * time.Hour, []string{"cart"}, "Shop 24",
		"Guests lose their cart when they sign in during checkout. Merge the guest cart into the account cart instead."},
	{"PAY-341", "Retry failed card refunds from the admin panel", "Task", "Medium", toDo, pay, alice, dave, 26 * time.Hour, 170 * time.Hour, []string{"refunds"}, "Payments 31",
		"Support needs a retry button for refunds that failed with a gateway timeout, instead of asking developers to rerun them."},
	{"BILL-880", "Round VAT per line on invoices", "Task", "Low", inProgress, bill, alice, carol, 30 * time.Hour, 120 * time.Hour, []string{"billing", "invoices"}, "Billing 18",
		"Invoice totals differ by a cent from the order summary because VAT is rounded on the total instead of per line."},
	{"SHOP-1175", "Index product bundles in the search cluster", "Story", "Medium", blocked, shop, alice, bob, 50 * time.Hour, 340 * time.Hour, []string{"search"}, "Shop 24",
		"Bundles are missing from search results. Blocked until the bundle pricing API is released."},
	{"OPS-96", "Rotate staging database credentials", "Task", "Low", qa, ops, alice, carol, 74 * time.Hour, 330 * time.Hour, []string{"security"}, "",
		"Quarterly rotation of the staging database credentials and the matching deployment secrets."},
	{"BILL-861", "Show delivery estimate in the cart summary", "Story", "Medium", inProgress, bill, bob, alice, 4 * time.Hour, 120 * time.Hour, []string{"billing"}, "Billing 18",
		"Show the delivery estimate for the selected warehouse under the cart total."},
	{"SHOP-1190", "Product search returns archived products", "Bug", "High", toDo, shop, nil, dave, 6 * time.Hour, 6 * time.Hour, []string{"search"}, "",
		"Archived products appear in search results when the query matches their old SKU."},
	{"PAY-330", "Add idempotency key to wallet top-up", "Story", "High", done, pay, alice, dave, 28 * time.Hour, 500 * time.Hour, []string{"wallet"}, "Payments 30",
		"Double taps created two top-ups. The endpoint now accepts an Idempotency-Key header."},
	{"SHOP-1160", "Remove legacy price API endpoints", "Task", "Low", cancelled, shop, alice, bob, 120 * time.Hour, 720 * time.Hour, []string{"cleanup"}, "",
		"Superseded by the price service migration."},
	{"OPS-101", "Alert on search cluster heap above 85%", "Task", "Medium", inReview, ops, carol, alice, 27 * time.Hour, 96 * time.Hour, []string{"monitoring"}, "",
		"Add an alert for the search cluster heap usage."},
}

const richDescription = `{"type":"doc","version":1,"content":[
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Context"}]},
{"type":"paragraph","content":[
 {"type":"text","text":"Customers filter by stock in the mobile app, but product search ignores "},
 {"type":"text","text":"availability","marks":[{"type":"code"}]},
 {"type":"text","text":". Add an availability filter to "},
 {"type":"text","text":"/v2/search","marks":[{"type":"code"}]},
 {"type":"text","text":" and return counts per value in the facets."}]},
{"type":"bulletList","content":[
 {"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"web and mobile use the same endpoint"}]}]},
 {"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"unknown values are ignored, not rejected"}]}]}]},
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Acceptance criteria"}]},
{"type":"taskList","content":[
 {"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"values "},{"type":"text","text":"in_stock, preorder, out_of_stock","marks":[{"type":"code"}]}]},
 {"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"facet counts per value"}]},
 {"type":"taskItem","attrs":{"state":"TODO"},"content":[{"type":"text","text":"uses branch stock from "},{"type":"text","text":"inventory-api","marks":[{"type":"code"}]}]}]},
{"type":"codeBlock","content":[{"type":"text","text":"GET /v2/search?q=headphones&availability=in_stock"}]},
{"type":"paragraph","content":[{"type":"text","text":"Error seen on checkout after filtering:"}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-a","type":"file","alt":"checkout-error.png","width":1280,"height":720}}]},
{"type":"paragraph","content":[
 {"type":"text","text":"Spec: "},
 {"type":"text","text":"Search API v2","marks":[{"type":"link","attrs":{"href":"https://acme.atlassian.net/wiki/x/AbC12"}}]}]}
]}`

var dueInDays = map[string]int{"SHOP-1182": 2, "BILL-877": -1, "PAY-341": 5, "BILL-880": 9, "OPS-96": 0, "SHOP-1190": 1}

func dueDate(now time.Time, key string) time.Time {
	days, ok := dueInDays[key]

	if !ok {
		return time.Time{}
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	return today.AddDate(0, 0, days)
}

func sampleTickets(now time.Time) []*ticket {
	tickets := make([]*ticket, 0, len(rows))

	for _, r := range rows {
		tickets = append(tickets, &ticket{detail: r.detail(now)})
	}

	rich := tickets[0]
	rich.detail.Description = json.RawMessage(richDescription)
	rich.detail.Parent = &jira.Parent{Key: "SHOP-1100", Summary: "Search v2"}
	rich.detail.Attachments = richAttachments(now)
	rich.comments = richComments(now)
	tickets[1].comments = []jira.Comment{newComment(carol, now.Add(-5*time.Hour), "Reproduced on staging with any percentage coupon.")}

	return tickets
}

func (r row) detail(now time.Time) jira.Detail {
	return jira.Detail{
		Issue: jira.Issue{
			Key:      r.key,
			Summary:  r.summary,
			Status:   r.status,
			Priority: &jira.Priority{Name: r.priority, Level: jira.PriorityLevelOf(r.priority)},
			Type:     jira.IssueType{Name: r.kind},
			Project:  r.project,
			Assignee: r.assignee,
			Reporter: r.reporter,
			Updated:  now.Add(-r.updated),
			Created:  now.Add(-r.created),
			Due:      dueDate(now, r.key),
		},
		Labels:      r.labels,
		Created:     now.Add(-r.created),
		Sprint:      r.sprint,
		Description: paragraphDoc(r.description),
	}
}

func richAttachments(now time.Time) []jira.Attachment {
	return []jira.Attachment{
		{ID: "10001", Filename: "checkout-error.png", MimeType: "image/png", Size: 248 << 10, Author: bob, Created: now.Add(-48 * time.Hour)},
		{ID: "10002", Filename: "mobile-preorder.png", MimeType: "image/png", Size: 412 << 10, Author: bob, Created: now.Add(-time.Hour)},
		{ID: "10003", Filename: "search-api-v2.pdf", MimeType: "application/pdf", Size: 1200 << 10, Author: carol, Created: now.Add(-72 * time.Hour)},
	}
}

func richComments(now time.Time) []jira.Comment {
	ago := func(hours int) time.Time {
		return now.Add(-time.Duration(hours) * time.Hour)
	}

	return []jira.Comment{
		{ID: "c1", Author: bob, Created: ago(1), Updated: ago(1), Body: json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"paragraph","content":[{"type":"text","text":"Facet counts look right on staging. One issue: preorder items show as out of stock in the mobile app, screenshot below."}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-p","type":"file","alt":"mobile-preorder.png","width":750,"height":1334}}]}]}`)},
		{ID: "c2", Author: alice, Created: ago(3), Updated: ago(2), Body: json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"paragraph","content":[{"type":"text","text":"Pushed the "},{"type":"text","text":"availability","marks":[{"type":"code"}]},
{"type":"text","text":" facet to staging. "},{"type":"mention","attrs":{"id":"acc-bob","text":"@Bob K"}},{"type":"text","text":" can you check the counts?"}]}]}`)},
		{ID: "c3", Author: carol, Created: ago(24), Updated: ago(24), Body: json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"uses branch stock from inventory-api"}]}]},
{"type":"paragraph","content":[{"type":"text","text":"Use "},{"type":"text","text":"/v3/branches/{id}/stock","marks":[{"type":"code"}]},
{"type":"text","text":". The v2 endpoint goes away next sprint."}]}]}`)},
		newComment(bob, ago(48), "Attached the checkout error we saw on staging."),
		newComment(dave, ago(70), "Raised from a support request."),
	}
}

func sampleTransitions() []jira.Transition {
	return []jira.Transition{
		{ID: "11", Name: "Back to To Do", To: toDo},
		{ID: "21", Name: "Block", To: blocked},
		{ID: "31", Name: "Send to review", To: inReview},
		{ID: "41", Name: "Ready for QA", To: qa},
		{ID: "51", Name: "Done", To: done, Fields: []jira.Field{resolutionField()}},
		{ID: "61", Name: "Cancel", To: cancelled, Fields: []jira.Field{cancellationField()}},
	}
}

func resolutionField() jira.Field {
	return jira.Field{
		Key:      "resolution",
		Name:     "Resolution",
		Required: true,
		Kind:     jira.FieldChoice,
		Schema:   jira.Schema{Type: "resolution", System: "resolution"},
		Allowed: []jira.Option{
			{ID: "10000", Label: "Done"},
			{ID: "10001", Label: "Won't Do"},
			{ID: "10002", Label: "Duplicate"},
		},
	}
}

func cancellationField() jira.Field {
	return jira.Field{
		Key:      "customfield_10072",
		Name:     "Cancellation reason",
		Required: true,
		Kind:     jira.FieldUnsupported,
		Schema:   jira.Schema{Type: "option-with-child", Custom: "com.atlassian.jira.plugin.system.customfieldtypes:cascadingselect"},
	}
}

func newComment(author *jira.User, at time.Time, text string) jira.Comment {
	return jira.Comment{ID: at.Format(time.RFC3339Nano), Author: author, Created: at, Updated: at, Body: paragraphDoc(text)}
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
