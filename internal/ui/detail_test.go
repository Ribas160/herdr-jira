package ui

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const richDescription = `{"type":"doc","version":1,"content":[
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Context"}]},
{"type":"paragraph","content":[
 {"type":"text","text":"Customers filter by stock in the mobile app, but product search ignores "},
 {"type":"text","text":"availability","marks":[{"type":"code"}]},
 {"type":"text","text":". Add an availability filter to "},
 {"type":"text","text":"/v2/search","marks":[{"type":"code"}]},
 {"type":"text","text":" and return counts per value in the facets."}]},
{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Acceptance criteria"}]},
{"type":"taskList","content":[
 {"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"values "},{"type":"text","text":"in_stock, preorder, out_of_stock","marks":[{"type":"code"}]}]},
 {"type":"taskItem","attrs":{"state":"DONE"},"content":[{"type":"text","text":"facet counts per value"}]},
 {"type":"taskItem","attrs":{"state":"TODO"},"content":[{"type":"text","text":"uses branch stock from "},{"type":"text","text":"inventory-api","marks":[{"type":"code"}]}]}]},
{"type":"codeBlock","content":[{"type":"text","text":"GET /v2/search?q=iphone&availability=in_stock"}]},
{"type":"paragraph","content":[{"type":"text","text":"Error seen on checkout after filtering:"}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-a","type":"file","alt":"checkout-error.png","width":1280,"height":720}}]},
{"type":"paragraph","content":[
 {"type":"text","text":"Spec: "},
 {"type":"text","text":"Search API v2","marks":[{"type":"link","attrs":{"href":"https://acme.atlassian.net/wiki/x/AbC12"}}]}]}
]}`

const filesDescription = `{"type":"doc","version":1,"content":[
{"type":"paragraph","content":[{"type":"text","text":"Screens and spec:"}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-a","type":"file","alt":"checkout-error.png","width":1280,"height":720}}]},
{"type":"mediaGroup","content":[{"type":"media","attrs":{"id":"uuid-c","type":"file"}}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"type":"external","url":"https://images.example.com/flow.png"}}]}
]}`

const checkoutImageID = "10001"

func sampleAttachments() []jira.Attachment {
	bob := &jira.User{AccountID: "acc-Bob K", DisplayName: "Bob K"}
	carol := &jira.User{AccountID: "acc-Carol N", DisplayName: "Carol N"}

	return []jira.Attachment{
		{ID: checkoutImageID, Filename: "checkout-error.png", MimeType: "image/png", Size: 248 << 10, Author: bob, Created: startTime.Add(-48 * time.Hour)},
		{ID: "10002", Filename: "mobile-preorder.png", MimeType: "image/png", Size: 412 << 10, Author: bob, Created: startTime.Add(-time.Hour)},
		{ID: "10003", Filename: "search-api-v2.pdf", MimeType: "application/pdf", Size: 1200 << 10, Author: carol, Created: startTime.Add(-72 * time.Hour)},
	}
}

func richDetail(issue jira.Issue, description string) jira.Detail {
	detail := jira.Detail{
		Issue:       issue,
		Labels:      []string{"search", "api"},
		Created:     startTime.Add(-72 * time.Hour),
		Sprint:      "Shop 24",
		Parent:      &jira.Parent{Key: "SHOP-1100", Summary: "Search v2"},
		Description: json.RawMessage(description),
		Attachments: sampleAttachments(),
		MediaIDs:    map[string]string{"uuid-c": "10003"},
	}

	return detail
}

func plainDetail(issue jira.Issue) jira.Detail {
	detail := detailFor(issue, "Removing a coupon keeps the discounted total until the page reloads. "+
		"The totals service is called before the coupon is detached.")
	detail.Priority, detail.Type, detail.Project = issue.Priority, issue.Type, issue.Project
	detail.Assignee, detail.Reporter = issue.Assignee, issue.Reporter
	detail.Labels = []string{"billing", "coupons"}
	detail.Created = startTime.Add(-96 * time.Hour)
	detail.Sprint = "Billing 18"

	return detail
}

func samplePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: 200, G: 80, B: 80, A: 255})
		}
	}

	var buf bytes.Buffer

	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func detailClient(t *testing.T, description string) *fakeJira {
	t.Helper()
	client := sampleClient(sampleRows)
	shop, bill := sampleRows[0].issue(), sampleRows[1].issue()
	client.details = map[string]jira.Detail{
		shop.Key: richDetail(shop, description),
		bill.Key: plainDetail(bill),
	}
	client.comments = map[string]jira.Comments{shop.Key: {Total: 6}, bill.Key: {Total: 11}}
	client.files = map[string][]byte{checkoutImageID: samplePNG(t, 640, 360)}

	return client
}

func newDetailHarness(t *testing.T, client *fakeJira, mode images.Mode, height int) *harness {
	t.Helper()
	h := newSizedHarness(t, client, 140, height)
	h.connector.images = mode
	h.startLoaded()

	return h
}

func (h *harness) open() {
	h.t.Helper()
	h.settle(h.press("enter"))

	if h.model.screen != screenDetail {
		h.t.Fatalf("screen %v after enter, want detail", h.model.screen)
	}
}

func TestDetailGolden(t *testing.T) {
	tests := []struct {
		name        string
		mode        images.Mode
		sprintField string
		down        bool
		issueErr    error
		description string
	}{
		{name: "description_cards", mode: images.Preview, sprintField: "customfield_10020"},
		{name: "description_files", mode: images.Preview, sprintField: "customfield_10020", description: filesDescription},
		{name: "description_browser", mode: images.Browser, sprintField: "customfield_10020"},
		{name: "description_inline", mode: images.Inline, sprintField: "customfield_10020"},
		{name: "description_plain", mode: images.Preview, sprintField: "customfield_10020", down: true},
		{name: "no_sprint_field", mode: images.Preview},
		{name: "detail_error", mode: images.Preview, sprintField: "customfield_10020", issueErr: jira.ErrTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			description := richDescription

			if tt.description != "" {
				description = tt.description
			}

			client := detailClient(t, description)
			client.sprintField = tt.sprintField
			client.issueErr = tt.issueErr
			h := newDetailHarness(t, client, tt.mode, 40)

			if tt.down {
				h.press("down")
			}

			h.open()
			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestDetailShowsDesignTexts(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, richDescription), images.Preview, 40)
	h.open()

	requireContains(t, viewText(h.model),
		"● In Progress  SHOP-1182  Add availability filter to product search",
		"updated 2 hours ago",
		"Story · ↑ High · SHOP Shop · assignee Alice M · reporter Bob K · labels search api",
		" 1 Description   2 Comments 6   3 Attachments 3 ",
		"DETAILS",
		"DESCRIPTION",
		"Status    ● In Progress",
		"Sprint    Shop 24",
		"Parent    SHOP-1100 Search v2",
		"Labels    search api",
		"Created   3 days ago",
		"t change status",
		"## Context",
		"[x] values in_stock, preorder, out_of_stock",
		"▣ checkout-error.png · 1280×720 · enter preview",
		"esc back · 1-3 section · ↑↓ scroll · enter image · t status · o browser · y copy url · r refresh",
	)
}

func TestDetailCardActionPerMode(t *testing.T) {
	tests := []struct {
		mode images.Mode
		want []string
	}{
		{mode: images.Preview, want: []string{"▣ checkout-error.png · 1280×720 · enter preview", "▤ search-api-v2.pdf · enter preview", "↗ https://images.example.com/flow.png · enter open in browser"}},
		{mode: images.Browser, want: []string{"▣ checkout-error.png · 1280×720 · enter open in browser", "▤ search-api-v2.pdf · enter open in browser"}},
		{mode: images.Inline, want: []string{"checkout-error.png · 1280×720 · enter full size", "▤ search-api-v2.pdf · enter preview", "↗ https://images.example.com/flow.png · enter open in browser"}},
	}

	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			h := newDetailHarness(t, detailClient(t, filesDescription), tt.mode, 40)
			h.open()
			requireContains(t, viewText(h.model), tt.want...)
		})
	}
}

func TestDetailFetchesIssueAndCommentsTogether(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Preview, 40)
	msgs := h.press("enter")

	if !hasMsg[response[detailResult]](msgs) || !hasMsg[response[commentsResult]](msgs) {
		t.Fatalf("enter did not start issue and comments together: %v", msgs)
	}

	requireContains(t, viewText(h.model), "Loading SHOP-1182…", " 1 Description   2 Comments   3 Attachments ")
	h.settle(msgs)

	if len(client.issues) != 1 || client.issues[0].key != "SHOP-1182" || client.issues[0].sprintField != "customfield_10020" {
		t.Fatalf("issue calls %v", client.issues)
	}

	requireContains(t, viewText(h.model), "2 Comments 6")
}

func TestDetailReusesPreviewCache(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Preview, 40)
	h.firePreview()
	h.open()

	if len(client.issues) != 1 {
		t.Fatalf("issue calls %v, want only the preview fetch", client.issues)
	}

	if countCalls(client, "comments") != 1 {
		t.Fatalf("calls %v, want one comments fetch", client.calls)
	}

	h.settle(h.press("esc"))
	h.open()

	if len(client.issues) != 1 || countCalls(client, "comments") != 1 {
		t.Fatalf("reopen fetched again: issues %v, calls %v", client.issues, client.calls)
	}
}

func TestDetailRefetchesStaleCache(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Preview, 40)
	h.firePreview()

	stale := client.details["SHOP-1182"]
	stale.Updated = stale.Updated.Add(-time.Hour)
	h.model.details["SHOP-1182"] = stale
	h.open()

	if len(client.issues) != 2 {
		t.Fatalf("issue calls %v, want a refetch of the stale detail", client.issues)
	}
}

func TestDetailRefetchOnR(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Preview, 40)
	h.open()

	client.details["SHOP-1182"] = richDetail(sampleRows[0].issue(), `{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"rewritten"}]}]}`)
	h.settle(h.press("r"))

	if len(client.issues) != 2 || countCalls(client, "comments") != 2 {
		t.Fatalf("r did not refetch: issues %v, calls %v", client.issues, client.calls)
	}

	requireContains(t, viewText(h.model), "rewritten")
}

func TestDetailEscBackToList(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, richDescription), images.Preview, 40)
	h.press("down")
	h.open()
	h.settle(h.press("esc"))

	if h.model.screen != screenList || h.model.detail != nil {
		t.Fatalf("screen %v detail %v, want the list", h.model.screen, h.model.detail)
	}

	if selectedKey(h.model) != "BILL-877" {
		t.Fatalf("selection %q, want BILL-877 kept", selectedKey(h.model))
	}

	requireContains(t, viewText(h.model), "Jira  acme.atlassian.net · Alice M", "showing 5 of ~5")
}

func TestDetailErrorStaysInsidePane(t *testing.T) {
	client := detailClient(t, richDescription)
	client.issueErr = jira.ErrTimeout
	h := newDetailHarness(t, client, images.Preview, 40)
	h.open()

	requireContains(t, viewText(h.model),
		"✗ Couldn't load SHOP-1182: Jira did not answer within 15s (acme.atlassian.net).",
		"r retry",
		" 1 Description   2 Comments   3 Attachments ",
	)

	if h.model.failure != nil || !h.model.list.loaded {
		t.Fatalf("detail error leaked into the list: failure %v", h.model.failure)
	}

	client.issueErr = nil
	h.settle(h.press("r"))
	requireContains(t, viewText(h.model), "DESCRIPTION", "## Context")
}

func TestDetailSectionKeys(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, richDescription), images.Preview, 40)
	h.open()

	for _, tt := range []struct {
		key  string
		want section
	}{{"2", sectionComments}, {"3", sectionAttachments}, {"1", sectionDescription}} {
		h.press(tt.key)

		if h.model.detail.section != tt.want {
			t.Fatalf("key %s → section %v, want %v", tt.key, h.model.detail.section, tt.want)
		}
	}
}

func TestDetailScrollBounds(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, richDescription), images.Preview, 14)
	h.open()

	h.press("up")

	if h.model.detail.scroll != 0 {
		t.Fatalf("scroll %d above the top", h.model.detail.scroll)
	}

	for range 50 {
		h.press("down")
	}

	layout, _ := h.model.currentLayout()
	want := len(layout.lines) - h.model.viewportHeight()

	if h.model.detail.scroll != want {
		t.Fatalf("scroll %d, want the last page at %d", h.model.detail.scroll, want)
	}

	requireContains(t, viewText(h.model), "Spec: Search API v2")
}

func TestDetailImageFocusOrder(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, filesDescription), images.Preview, 40)
	h.open()

	layout, _ := h.model.currentLayout()
	var names []string

	for _, slot := range layout.slots {
		names = append(names, slot.ref.Name+slot.ref.ExternalURL)
	}

	if want := []string{"checkout-error.png", "search-api-v2.pdf", "https://images.example.com/flow.png"}; !slices.Equal(names, want) {
		t.Fatalf("focus order %v, want %v", names, want)
	}

	for _, want := range []int{1, 2, 0} {
		h.press("tab")

		if h.model.detail.focus != want {
			t.Fatalf("focus %d, want %d", h.model.detail.focus, want)
		}
	}
}

func TestDetailTabRevealsFocusedImage(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, richDescription), images.Preview, 12)
	h.open()

	if h.model.detail.scroll != 0 {
		t.Fatalf("scroll %d before tab", h.model.detail.scroll)
	}

	h.press("tab")
	layout, _ := h.model.currentLayout()
	slot := layout.slots[0]
	bottom := h.model.detail.scroll + h.model.viewportHeight()

	if slot.top < h.model.detail.scroll || slot.top+slot.height > bottom {
		t.Fatalf("focused card at %d not within scroll %d..%d", slot.top, h.model.detail.scroll, bottom)
	}
}

func TestDetailNoViewImagesOutsideInlineMode(t *testing.T) {
	for _, mode := range []images.Mode{images.Preview, images.Browser} {
		client := detailClient(t, richDescription)
		h := newDetailHarness(t, client, mode, 40)
		h.open()

		if got := h.model.View().Images; len(got) != 0 {
			t.Fatalf("mode %s: view images %v, want none", mode, got)
		}

		if len(client.downloads) != 0 {
			t.Fatalf("mode %s downloaded %v", mode, client.downloads)
		}
	}
}

func TestDetailInlineImageClippedToViewport(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Inline, 30)
	h.open()

	placed := h.model.View().Images

	if len(placed) != 1 {
		t.Fatalf("view images %v, want one", placed)
	}

	top := h.model.descriptionTop()
	left := detailsColumnWidth + descriptionGap
	viewport := image.Rect(left, top, left+h.model.descriptionWidth(), top+h.model.viewportHeight())
	layout, _ := h.model.currentLayout()
	slot := layout.slots[0]
	img := placed[0]

	if img.Key != checkoutImageID || img.X != left || img.Y != top+slot.top || img.Width != 64 || img.Height != 18 {
		t.Fatalf("image %+v, want key %s at %d,%d size 64×18", img, checkoutImageID, left, top+slot.top)
	}

	if img.Clip == nil || *img.Clip != viewport {
		t.Fatalf("clip %v, want the viewport %v", img.Clip, viewport)
	}

	h.press("down")
	h.press("down")

	if moved := h.model.View().Images[0]; moved.Y != img.Y-2 || *moved.Clip != viewport {
		t.Fatalf("scrolled image %+v, want y %d inside %v", moved, img.Y-2, viewport)
	}

	h.press("esc")

	if got := h.model.View().Images; len(got) != 0 {
		t.Fatalf("images %v after leaving the detail", got)
	}
}

func TestDetailInlineImageScrolledOut(t *testing.T) {
	client := detailClient(t, `{"type":"doc","version":1,"content":[
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-a","type":"file","alt":"checkout-error.png","width":1280,"height":720}}]},
{"type":"paragraph","content":[{"type":"text","text":"a"}]},{"type":"paragraph","content":[{"type":"text","text":"b"}]},
{"type":"paragraph","content":[{"type":"text","text":"c"}]},{"type":"paragraph","content":[{"type":"text","text":"d"}]},
{"type":"paragraph","content":[{"type":"text","text":"e"}]},{"type":"paragraph","content":[{"type":"text","text":"f"}]}]}`)
	h := newDetailHarness(t, client, images.Inline, 14)
	h.open()

	for range 30 {
		h.press("down")
	}

	if got := h.model.View().Images; len(got) != 0 {
		t.Fatalf("images %v, want none once scrolled out of the viewport", got)
	}
}

func TestDetailInlineFailureFallsBackToCard(t *testing.T) {
	client := detailClient(t, richDescription)
	client.files = map[string][]byte{checkoutImageID: []byte("not a png")}
	h := newDetailHarness(t, client, images.Inline, 40)
	h.open()

	if got := h.model.View().Images; len(got) != 0 {
		t.Fatalf("images %v for an undecodable file", got)
	}

	requireContains(t, viewText(h.model), "▣ checkout-error.png · 1280×720 · enter preview")
}

func TestDetailInlineLoadsEachImageOnce(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Inline, 40)
	h.open()
	h.settle(h.press("esc"))
	h.open()
	h.settle(h.press("r"))

	if len(client.downloads) != 1 {
		t.Fatalf("downloads %v, want one", client.downloads)
	}
}

func TestDetailCloseDropsInlineImages(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Inline, 40)
	pending := h.deliver(h.press("enter"))

	if !h.model.requests.busy(slotImage + slot(checkoutImageID)) {
		t.Fatalf("no inline image request after the detail arrived")
	}

	h.press("esc")

	if h.model.requests.busy(slotImage+slot(checkoutImageID)) || len(h.model.inline) != 0 {
		t.Fatalf("after esc: image request busy %v, inline %v; want both dropped", h.model.requests.busy(slotImage+slot(checkoutImageID)), h.model.inline)
	}

	h.settle(pending)

	if len(h.model.inline) != 0 {
		t.Fatalf("late image response stored %v after the detail closed", h.model.inline)
	}
}

func TestDetailOpenKeepsOnlyItsOwnInlineImages(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Inline, 40)
	h.open()

	if _, ok := h.model.inline[checkoutImageID]; !ok {
		t.Fatalf("inline %v, want the description image", h.model.inline)
	}

	h.settle(h.press("esc"))
	h.press("down")
	h.open()

	if len(h.model.inline) != 0 {
		t.Fatalf("inline %v on another ticket, want the previous ticket's images dropped", h.model.inline)
	}
}

func TestDetailRefetchRetriesFailedInlineImage(t *testing.T) {
	client := detailClient(t, richDescription)
	png := client.files[checkoutImageID]
	delete(client.files, checkoutImageID)
	h := newDetailHarness(t, client, images.Inline, 40)
	h.open()

	if got := h.model.View().Images; len(got) != 0 {
		t.Fatalf("images %v for a failed download", got)
	}

	client.files[checkoutImageID] = png
	h.settle(h.press("r"))

	if got := h.model.View().Images; len(got) != 1 {
		t.Fatalf("images %v after r, want the image retried", got)
	}
}

func TestDetailImageSupportSetsCellSize(t *testing.T) {
	h := newDetailHarness(t, detailClient(t, richDescription), images.Inline, 40)
	h.open()
	h.send(tea.ImageSupportMsg{Protocol: tea.ImageProtocolKitty, CellWidth: 20, CellHeight: 40})

	if img := h.model.View().Images[0]; img.Width != 32 || img.Height != 9 {
		t.Fatalf("image box %d×%d, want 32×9 with 20×40 px cells", img.Width, img.Height)
	}
}

func countCalls(client *fakeJira, name string) int {
	count := 0

	for _, call := range client.calls {
		if call == name {
			count++
		}
	}

	return count
}

func TestDetailResponsesAfterLeavingAreCachedOnly(t *testing.T) {
	client := detailClient(t, richDescription)
	h := newDetailHarness(t, client, images.Preview, 40)
	pending := h.press("enter")
	h.press("esc")
	h.settle(pending)

	if h.model.screen != screenList || h.model.detail != nil {
		t.Fatalf("screen %v, detail %+v; want the list after esc", h.model.screen, h.model.detail)
	}

	if _, ok := h.model.details["SHOP-1182"]; !ok {
		t.Fatal("late detail response not cached")
	}

	if _, ok := h.model.comments["SHOP-1182"]; !ok {
		t.Fatal("late comments response not cached")
	}
}
