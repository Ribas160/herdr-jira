package ui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/config"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	outsideKey = "OPS-101"
	outsideURL = "https://acme.atlassian.net/browse/OPS-101?focusedCommentId=1#c"
	foreignURL = "https://globex.atlassian.net/browse/SHOP-1182"
	fromClaude = "w1:p1 claude"
)

func linkClient(t *testing.T) *fakeJira {
	t.Helper()
	client := detailClient(t, richDescription)
	outside := jira.Issue{
		Key:     outsideKey,
		Summary: "Alert on Elasticsearch heap above 85%",
		Status:  jira.Status{Name: "In Review", Category: jira.CategoryProgress},
		Type:    jira.IssueType{Name: "Task"},
		Project: opsProject,
		Updated: startTime.Add(-24 * time.Hour),
	}
	client.details[outsideKey] = plainDetail(outside)

	return client
}

func linkHarness(t *testing.T) *harness {
	t.Helper()

	return newDetailHarness(t, linkClient(t), images.Preview, 40)
}

func (h *harness) followLink(link LinkRequest) {
	h.t.Helper()
	h.settle(h.send(link))
}

func TestLinkGolden(t *testing.T) {
	tests := []struct {
		name string
		link LinkRequest
	}{
		{name: "from_link", link: LinkRequest{URL: shopURL, FromPane: fromClaude}},
		{name: "foreign_site", link: LinkRequest{URL: foreignURL, FromPane: fromClaude}},
		{name: "from_link_without_pane", link: LinkRequest{URL: shopURL}},
		{name: "link_not_recognised", link: LinkRequest{URL: "https://acme.atlassian.net/jira/software/projects/SHOP/boards/1", FromPane: fromClaude}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := linkHarness(t)
			h.followLink(tt.link)

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestLinkOpensDetailWithBreadcrumb(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: shopURL, FromPane: fromClaude})

	if !h.model.showsDetail("SHOP-1182") {
		t.Fatalf("screen %v, detail %+v", h.model.screen, h.model.detail)
	}

	lines := strings.Split(viewText(h.model), "\n")

	if !strings.HasPrefix(lines[0], "↩ opened from a link in pane w1:p1 claude · esc back to list") {
		t.Fatalf("first line %q", lines[0])
	}

	if !strings.HasPrefix(lines[1], "● In Progress  SHOP-1182  Add availability filter") || len(lines) != 40 {
		t.Fatalf("header moved or view height %d:\n%s", len(lines), viewText(h.model))
	}
}

func TestLinkBreadcrumbWithoutSourcePane(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: shopURL})

	if line := strings.Split(viewText(h.model), "\n")[0]; !strings.HasPrefix(line, "↩ opened from a link · esc back to list") {
		t.Fatalf("first line %q", line)
	}
}

func TestLinkBreadcrumbDropsControlCharacters(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: shopURL + "\x1b", FromPane: "w1:p1\x1b[31m claude\x07"})

	if h.model.detail == nil || h.model.detail.fromPane != "w1:p1[31m claude" {
		t.Fatalf("detail %+v", h.model.detail)
	}
}

func TestDetailFromListHasNoBreadcrumb(t *testing.T) {
	h := linkHarness(t)
	h.open()

	if strings.Contains(viewText(h.model), linkOrigin) {
		t.Fatalf("detail opened from the list shows the breadcrumb:\n%s", viewText(h.model))
	}
}

func TestLinkKeyOutsideFilters(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: outsideURL, FromPane: fromClaude})

	if !h.model.showsDetail(outsideKey) {
		t.Fatalf("screen %v, detail %+v", h.model.screen, h.model.detail)
	}

	last := h.client.issues[len(h.client.issues)-1]

	if last.key != outsideKey {
		t.Fatalf("issue calls %+v", h.client.issues)
	}

	requireContains(t, viewText(h.model), "● In Review  OPS-101  Alert on Elasticsearch heap above 85%", "OPS Operations")
}

func TestLinkMissingKeyShowsDetailError(t *testing.T) {
	h := linkHarness(t)
	h.client.issueErr = &jira.APIError{Status: 404, Messages: []string{"Issue does not exist or you do not have permission to see it."}}
	h.followLink(LinkRequest{URL: "https://acme.atlassian.net/browse/SHOP-999999", FromPane: fromClaude})

	if !h.model.showsDetail("SHOP-999999") || h.model.failure != nil || !h.model.list.loaded {
		t.Fatalf("screen %v, detail %+v, failure %v", h.model.screen, h.model.detail, h.model.failure)
	}

	requireContains(t, viewText(h.model),
		"↩ opened from a link in pane w1:p1 claude · esc back to list",
		"✗ Couldn't load SHOP-999999: Issue does not exist or you do not have permission to see it.",
		"r retry",
	)

	h.press("esc")

	if h.model.screen != screenList || len(h.model.list.issues) == 0 {
		t.Fatalf("screen %v rows %d after esc", h.model.screen, len(h.model.list.issues))
	}
}

func TestLinkEscGoesBackToList(t *testing.T) {
	h := linkHarness(t)
	h.followLink(LinkRequest{URL: outsideURL})
	h.press("esc")

	if h.model.screen != screenList || h.model.detail != nil {
		t.Fatalf("screen %v after esc", h.model.screen)
	}
}

func TestLinkRejections(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		wantText string
		wantKind toastKind
	}{
		{name: "foreign site", url: foreignURL, wantText: "Ticket is on another Jira site (globex.atlassian.net)", wantKind: toastWarning},
		{name: "malformed", url: "https://acme.atlassian.net/jira/software/projects/SHOP/boards/1", wantText: "✗ Ticket link not recognised: https://acme.atlassian.net/jira/software/projects/SHOP/boards/1", wantKind: toastError},
		{name: "not a url", url: "SHOP-1182", wantText: "✗ Ticket link not recognised: SHOP-1182", wantKind: toastError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := linkHarness(t)
			calls := len(h.client.issues)
			h.followLink(LinkRequest{URL: tt.url, FromPane: fromClaude})

			if h.model.screen != screenList || h.model.detail != nil || len(h.client.issues) != calls {
				t.Fatalf("screen %v, issue calls %d → %d", h.model.screen, calls, len(h.client.issues))
			}

			if h.model.toast != (toast{text: tt.wantText, kind: tt.wantKind}) {
				t.Fatalf("toast %+v, want %q", h.model.toast, tt.wantText)
			}

			requireContains(t, viewText(h.model), tt.wantText)
		})
	}
}

func TestLinkClosesOverlays(t *testing.T) {
	tests := []struct {
		name string
		keys []string
	}{
		{name: "picker", keys: []string{"s"}},
		{name: "help", keys: []string{"?"}},
		{name: "search", keys: []string{"/"}},
		{name: "transition", keys: []string{"t"}},
		{name: "viewer", keys: []string{"enter"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := linkHarness(t)

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			h.followLink(LinkRequest{URL: outsideURL})

			if !h.model.showsDetail(outsideKey) || h.model.picker != nil || h.model.helpOpen || h.model.transition != nil || h.model.viewer != nil || h.model.searchFocused() {
				t.Fatalf("screen %v, picker %v, help %v, transition %v, search %v", h.model.screen, h.model.picker != nil, h.model.helpOpen, h.model.transition != nil, h.model.searchFocused())
			}
		})
	}
}

func TestLinkReplacesOpenDetail(t *testing.T) {
	h := linkHarness(t)
	h.open()
	h.press("2")
	h.followLink(LinkRequest{URL: outsideURL, FromPane: fromClaude})

	if !h.model.showsDetail(outsideKey) || h.model.detail.section != sectionDescription || !h.model.detail.fromLink {
		t.Fatalf("detail %+v", h.model.detail)
	}
}

func TestStartupLinkOpensAfterConnect(t *testing.T) {
	h := newSizedHarness(t, linkClient(t), 140, 40)
	h.model.followLink(LinkRequest{URL: shopURL, FromPane: fromClaude})

	if h.model.pendingLink == nil || h.model.screen != screenList {
		t.Fatalf("pending %v, screen %v before connect", h.model.pendingLink, h.model.screen)
	}

	h.start()

	if !h.model.showsDetail("SHOP-1182") || !h.model.detail.fromLink || h.model.pendingLink != nil {
		t.Fatalf("screen %v, detail %+v, pending %v", h.model.screen, h.model.detail, h.model.pendingLink)
	}

	requireContains(t, viewText(h.model), "↩ opened from a link in pane w1:p1 claude")
}

func TestStartupLinkFromConfig(t *testing.T) {
	model := New(Config{Link: LinkRequest{URL: " " + shopURL + " ", FromPane: fromClaude}})

	if model.pendingLink == nil || *model.pendingLink != (LinkRequest{URL: shopURL, FromPane: fromClaude}) {
		t.Fatalf("pending %+v", model.pendingLink)
	}

	if blank := New(Config{Link: LinkRequest{URL: "  "}}); blank.pendingLink != nil {
		t.Fatalf("blank link kept as pending: %+v", blank.pendingLink)
	}
}

func TestLinkWaitsForSetupRetry(t *testing.T) {
	h := newHarness(t, linkClient(t), config.ErrNotConfigured)
	h.start()
	h.followLink(LinkRequest{URL: shopURL})

	if h.model.screen != screenSetup || h.model.pendingLink == nil {
		t.Fatalf("screen %v, pending %v", h.model.screen, h.model.pendingLink)
	}

	h.settle(h.press("r"))

	if !h.model.showsDetail("SHOP-1182") || h.model.pendingLink != nil {
		t.Fatalf("screen %v, pending %v after retry", h.model.screen, h.model.pendingLink)
	}
}

func TestStartupForeignLinkShowsToastAfterConnect(t *testing.T) {
	h := newSizedHarness(t, linkClient(t), 140, 40)
	h.model.followLink(LinkRequest{URL: foreignURL})
	h.start()

	if h.model.screen != screenList || h.model.toast.text != "Ticket is on another Jira site (globex.atlassian.net)" {
		t.Fatalf("screen %v, toast %+v", h.model.screen, h.model.toast)
	}
}

func TestWaitForLink(t *testing.T) {
	h := newHarness(t, loadedClient())

	if h.model.waitForLink() != nil {
		t.Fatal("waitForLink without a channel must be nil")
	}

	links := make(chan LinkRequest, 1)
	h.model.links = links
	links <- LinkRequest{URL: shopURL, FromPane: "w1:p1"}

	if msg := h.model.waitForLink()(); msg != (LinkRequest{URL: shopURL, FromPane: "w1:p1"}) {
		t.Fatalf("msg %+v", msg)
	}

	close(links)

	if msg := h.model.waitForLink()(); msg != nil {
		t.Fatalf("closed channel gave %+v", msg)
	}
}

func TestInitSubscribesToLinks(t *testing.T) {
	links := make(chan LinkRequest, 1)
	links <- LinkRequest{URL: shopURL}
	h := newHarness(t, linkClient(t))
	h.model.links = links

	if msgs := runCmd(h.model.Init()); !hasMsg[LinkRequest](msgs) {
		t.Fatalf("init msgs %v carry no link", msgs)
	}
}

func TestHandleLinkResubscribes(t *testing.T) {
	links := make(chan LinkRequest, 1)
	h := linkHarness(t)
	h.model.links = links
	links <- LinkRequest{URL: outsideURL}

	msgs := h.send(LinkRequest{URL: shopURL})

	if !hasMsg[LinkRequest](msgs) {
		t.Fatalf("handled link did not wait for the next one: %v", msgs)
	}
}

func TestLinkHeaderBeforeTheTicketLoads(t *testing.T) {
	h := linkHarness(t)
	h.send(LinkRequest{URL: outsideURL})

	lines := strings.Split(viewText(h.model), "\n")

	if !strings.HasPrefix(lines[1], "OPS-101  ") || strings.Contains(lines[1], "●") {
		t.Fatalf("title line %q", lines[1])
	}
}

func TestStartupLinkWaitsForSprintField(t *testing.T) {
	client := linkClient(t)
	client.sprintField = "customfield_10020"
	h := newHarness(t, client)
	h.model.followLink(LinkRequest{URL: outsideURL})
	h.start()

	if !h.model.showsDetail(outsideKey) {
		t.Fatalf("screen %v, want the linked detail", h.model.screen)
	}

	for _, call := range client.issues {
		if call.sprintField != "customfield_10020" {
			t.Fatalf("issue calls %+v, want every call with the sprint field", client.issues)
		}
	}

	if countCalls(client, "issue") == 0 {
		t.Fatal("linked detail never fetched")
	}
}

func TestDetailFetchesWhenSprintFieldFails(t *testing.T) {
	client := linkClient(t)
	h := newHarness(t, client)
	h.model.followLink(LinkRequest{URL: outsideURL})
	msgs := runCmd(h.model.Init())

	for len(msgs) > 0 {
		var next []tea.Msg

		for _, msg := range msgs {
			if res, ok := msg.(response[string]); ok {
				res.err = jira.ErrTimeout
				msg = res
			}

			next = append(next, h.deliver([]tea.Msg{msg})...)
		}

		msgs = next
	}

	if _, ok := h.model.shownDetail(); !ok {
		t.Fatalf("detail not shown after the sprint field failed: issues %+v", client.issues)
	}
}

func TestLinkDuringStartupFailureWaitsForRetry(t *testing.T) {
	client := linkClient(t)
	client.searchErr = jira.ErrTimeout
	h := newHarness(t, client)
	h.start()

	if h.model.screen != screenSetup {
		t.Fatalf("screen %v after a failed first load, want setup", h.model.screen)
	}

	h.followLink(LinkRequest{URL: outsideURL})

	if h.model.screen != screenSetup || h.model.pendingLink == nil {
		t.Fatalf("screen %v, pending %v; want the link kept for the retry", h.model.screen, h.model.pendingLink)
	}

	client.searchErr = nil
	h.settle(h.press("r"))

	if !h.model.showsDetail(outsideKey) {
		t.Fatalf("screen %v after retry, want the linked detail", h.model.screen)
	}

	h.settle(h.press("esc"))

	if h.model.screen != screenList || !h.model.list.loaded {
		t.Fatalf("screen %v, loaded %v after esc; want the loaded list", h.model.screen, h.model.list.loaded)
	}
}
