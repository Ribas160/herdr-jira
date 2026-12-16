package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

func (h *harness) typeText(text string) {
	h.t.Helper()

	for _, r := range text {
		h.settle(h.press(string(r)))
	}
}

func (h *harness) takeSearchDue() []searchDueMsg {
	h.t.Helper()
	due := pendingOf[searchDueMsg](h.pending)
	h.pending = nil

	return due
}

func (h *harness) fireSearch() {
	h.t.Helper()
	due := h.takeSearchDue()

	if len(due) == 0 {
		h.t.Fatal("no search scheduled")
	}

	h.settle(h.send(due[len(due)-1]))
}

func searchClient(rows []sampleRow, results ...jira.Page) *fakeJira {
	client := sampleClient(rows)
	client.pages = append(client.pages, results...)

	for _, page := range results {
		for _, issue := range page.Issues {
			client.details[issue.Key] = detailFor(issue, "Description of "+issue.Key)
		}
	}

	return client
}

func rowsWithKeys(keys ...string) []jira.Issue {
	var issues []jira.Issue

	for _, row := range sampleIssues(sampleRows) {
		for _, key := range keys {
			if row.Key == key {
				issues = append(issues, row)
			}
		}
	}

	return issues
}

func lastSearch(t *testing.T, client *fakeJira) searchCall {
	t.Helper()

	if len(client.searches) == 0 {
		t.Fatal("no search issued")
	}

	return client.searches[len(client.searches)-1]
}

func TestSearchGolden(t *testing.T) {
	outside := sampleRow{"SHOP-1190", "Product search returns archived products", "Bug", "High", "To Do", jira.CategoryTodo, shopProject, "", "Dave L", 0, 0, 1}

	tests := []struct {
		name    string
		text    string
		results jira.Page
	}{
		{name: "search", text: "coupon", results: pageOf("", rowsWithKeys("BILL-877")...)},
		{name: "key_search", text: "shop-1175", results: pageOf("", rowsWithKeys("SHOP-1175")...)},
		{name: "key_outside_filters", text: outside.key, results: pageOf("")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := searchClient(sampleRows, tt.results)
			h := newSizedHarness(t, client, 140, 40)
			h.startLoaded()
			h.pending = nil
			client.count = len(tt.results.Issues)

			h.press("/")
			h.typeText(tt.text)
			h.fireSearch()

			if len(tt.results.Issues) > 0 {
				h.firePreview()
			}

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestSearchShowsDesignTexts(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...))
	h := newHarness(t, client)
	h.startLoaded()
	client.count = 1

	h.press("/")
	h.typeText("coupon")
	h.fireSearch()

	requireContains(t, viewText(h.model),
		"/ coupon",
		searchTextHint,
		"assignee me  project all  status not done  text “coupon”",
		"● BILL-877",
		"showing 1 of ~1 · sort: updated, newest first",
		"type search · enter keep · esc clear · ↓ list",
	)
}

func TestKeySearchSummaryAndHint(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("SHOP-1175")...))
	h := newHarness(t, client)
	h.startLoaded()

	h.press("/")
	h.typeText("shop-1175")
	h.fireSearch()

	requireContains(t, viewText(h.model), searchKeyHint, "key SHOP-1175 or text “shop-1175”")

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, "(key = SHOP-1175 OR summary ~") {
		t.Fatalf("key search JQL %q has no key clause", jql)
	}
}

func TestSearchHint(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"coupon", searchTextHint},
		{"shop-1175", searchKeyHint},
		{" SHOP-1175 ", searchKeyHint},
		{"SHOP-", searchProjectHint},
		{"shop", searchProjectHint},
		{"OPS-", searchTextHint},
		{"SHOP 1175", searchTextHint},
	}

	known := filter.Filter{KnownProjects: []string{"SHOP", "BILL"}}

	for _, tt := range tests {
		if got := searchHint(known, tt.text); got != tt.want {
			t.Errorf("searchHint(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestSearchDebounceCoalescesKeystrokes(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...))
	h := newHarness(t, client)
	h.startLoaded()
	h.pending = nil
	searches := len(client.searches)

	h.press("/")

	var scheduled []scheduledMsg

	for _, r := range "coupon" {
		for _, msg := range h.press(string(r)) {
			if s, ok := msg.(scheduledMsg); ok {
				scheduled = append(scheduled, s)
			}
		}
	}

	if len(scheduled) != len("coupon") {
		t.Fatalf("scheduled %d debounce msgs, want one per keystroke", len(scheduled))
	}

	for _, s := range scheduled {
		if s.after != searchDelay {
			t.Fatalf("debounce delay %v, want %v", s.after, searchDelay)
		}
	}

	if len(client.searches) != searches {
		t.Fatal("searched before the debounce fired")
	}

	for _, s := range scheduled {
		h.settle(h.send(s.msg))
	}

	if len(client.searches) != searches+1 {
		t.Fatalf("searches after debounce %d, want %d", len(client.searches), searches+1)
	}

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `summary ~ "coupon*"`) {
		t.Fatalf("search JQL %q has no text clause", jql)
	}

	if len(client.counts) == 0 || !strings.Contains(client.counts[len(client.counts)-1], "coupon") {
		t.Fatalf("count not refetched with the text: %v", client.counts)
	}
}

func TestSearchEscClearsAndRefetches(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...), pageOf("", sampleIssues(sampleRows)...))
	h := newHarness(t, client)
	h.startLoaded()
	h.press("/")
	h.typeText("coupon")
	h.fireSearch()
	searches := len(client.searches)

	h.settle(h.press("esc"))

	if h.model.searchFocused() || h.model.search.Value() != "" || h.model.filter.Text != "" {
		t.Fatalf("esc left focus %v, value %q, filter %q", h.model.searchFocused(), h.model.search.Value(), h.model.filter.Text)
	}

	if len(client.searches) != searches+1 {
		t.Fatalf("esc did not refetch: %d searches, want %d", len(client.searches), searches+1)
	}

	if jql := lastSearch(t, client).jql; strings.Contains(jql, "summary ~") {
		t.Fatalf("JQL after esc %q still has the text clause", jql)
	}

	if len(h.model.list.issues) != len(sampleRows) {
		t.Fatalf("rows after esc %d, want %d", len(h.model.list.issues), len(sampleRows))
	}
}

func TestEscInListClearsKeptSearch(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...), pageOf("", sampleIssues(sampleRows)...))
	h := newHarness(t, client)
	h.startLoaded()
	h.press("/")
	h.typeText("coupon")
	h.settle(h.press("enter"))
	searches := len(client.searches)

	h.settle(h.press("esc"))

	if h.model.filter.Text != "" || h.model.search.Value() != "" {
		t.Fatalf("esc in the list kept filter %q, input %q", h.model.filter.Text, h.model.search.Value())
	}

	if len(client.searches) != searches+1 {
		t.Fatal("esc in the list did not refetch")
	}

	h.settle(h.press("esc"))

	if len(client.searches) != searches+1 {
		t.Fatal("esc without a search refetched")
	}
}

func TestSearchStaleResultDropped(t *testing.T) {
	first := pageOf("", rowsWithKeys("BILL-877")...)
	second := pageOf("", rowsWithKeys("SHOP-1175")...)
	client := searchClient(sampleRows, first, second)
	h := newHarness(t, client)
	h.startLoaded()
	h.pending = nil

	h.press("/")
	h.typeText("c")
	due := h.takeSearchDue()
	stale := h.send(due[len(due)-1])

	h.typeText("x")
	h.fireSearch()
	h.settle(stale)

	if got := selectedKey(h.model); got != "SHOP-1175" || len(h.model.list.issues) != 1 {
		t.Fatalf("list after stale response: %d rows, selected %q; want the newer result", len(h.model.list.issues), got)
	}

	if ctx := client.searches[len(client.searches)-2].ctx; ctx.Err() == nil {
		t.Fatal("older search context not cancelled")
	}
}

func TestKeySearchWithoutResultShowsKeyEmptyState(t *testing.T) {
	client := searchClient(sampleRows, pageOf(""))
	h := newHarness(t, client)
	h.startLoaded()
	client.count = 0

	h.press("/")
	h.typeText("shop-404")
	h.fireSearch()

	if h.model.screen != screenList || h.model.list.refreshErr != nil {
		t.Fatalf("missing key changed the screen: screen %v, err %v", h.model.screen, h.model.list.refreshErr)
	}

	requireContains(t, viewText(h.model),
		"No tickets",
		"Nothing matches: assignee me · project all · status not done · key SHOP-404 or text “shop-404”",
		"SHOP-404 may exist outside these filters: they always apply",
		"f change filters · / search · esc clear search",
	)
}

func TestTextSearchEmptyStateHasNoKeyLine(t *testing.T) {
	client := searchClient(sampleRows, pageOf(""))
	h := newHarness(t, client)
	h.startLoaded()

	h.press("/")
	h.typeText("invoice pdf")
	h.settle(h.press("enter"))

	text := viewText(h.model)
	requireContains(t, text, "Nothing matches: assignee me · project all · status not done · text “invoice pdf”", "esc clear search")

	if strings.Contains(text, "may exist outside these filters") {
		t.Fatal("text search shows the key empty-state line")
	}
}

func TestEmptyStateWithoutSearchOmitsClearHint(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("")))
	h.startLoaded()

	text := viewText(h.model)
	requireContains(t, text, "f change filters · / search")

	if strings.Contains(text, "esc clear search") {
		t.Fatal("empty state without a search offers esc clear search")
	}
}

func TestSearchEnterAndDownKeepTextAndApplyNow(t *testing.T) {
	for _, leave := range []string{"enter", "down"} {
		t.Run(leave, func(t *testing.T) {
			client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...))
			h := newHarness(t, client)
			h.startLoaded()
			searches := len(client.searches)

			h.press("/")
			h.typeText("coupon")
			h.settle(h.press(leave))

			if h.model.searchFocused() {
				t.Fatalf("%s kept the search focused", leave)
			}

			if h.model.search.Value() != "coupon" || h.model.filter.Text != "coupon" {
				t.Fatalf("%s lost the text: input %q, filter %q", leave, h.model.search.Value(), h.model.filter.Text)
			}

			if len(client.searches) != searches+1 {
				t.Fatalf("%s did not search right away", leave)
			}

			for _, due := range h.takeSearchDue() {
				h.settle(h.send(due))
			}

			if len(client.searches) != searches+1 {
				t.Fatal("pending debounce searched again after leaving")
			}

			requireContains(t, viewText(h.model), "/ coupon", "↑↓ move · enter open")
		})
	}
}

func TestSearchCapturesListKeys(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...))
	h := newHarness(t, client)
	h.startLoaded()
	h.press("/")

	msgs := h.press("q")

	if hasMsg[tea.QuitMsg](msgs) {
		t.Fatal("q quit while typing a search")
	}

	h.typeText("r?j")

	if got := h.model.search.Value(); got != "qr?j" {
		t.Fatalf("search value %q, want the typed keys", got)
	}

	if h.model.helpOpen || selectedKey(h.model) != "SHOP-1182" {
		t.Fatal("typed keys acted on the list")
	}

	if !hasMsg[tea.QuitMsg](h.press("ctrl+c")) {
		t.Fatal("ctrl+c did not quit while searching")
	}
}

func TestSearchBackspaceSchedulesSearch(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...), pageOf("", rowsWithKeys("BILL-877")...))
	h := newHarness(t, client)
	h.startLoaded()
	h.press("/")
	h.typeText("coupons")
	h.fireSearch()

	h.settle(h.press("backspace"))
	h.fireSearch()

	if h.model.filter.Text != "coupon" {
		t.Fatalf("filter text %q after backspace, want coupon", h.model.filter.Text)
	}
}

func TestSearchWhitespaceOnlyChangeDoesNotRefetch(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...))
	h := newHarness(t, client)
	h.startLoaded()
	h.press("/")
	h.typeText("coupon")
	h.fireSearch()
	searches := len(client.searches)

	h.typeText(" ")
	h.fireSearch()

	if len(client.searches) != searches {
		t.Fatal("trailing space refetched")
	}
}

func TestSearchPasteGoesToInput(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", rowsWithKeys("BILL-877")...))
	h := newHarness(t, client)
	h.startLoaded()

	h.settle(h.send(tea.PasteMsg{Content: "ignored"}))

	if h.model.search.Value() != "" {
		t.Fatal("paste reached the unfocused search")
	}

	h.press("/")
	h.settle(h.send(tea.PasteMsg{Content: "coupon"}))
	h.fireSearch()

	if h.model.filter.Text != "coupon" {
		t.Fatalf("filter text %q after paste, want coupon", h.model.filter.Text)
	}
}

func TestSearchReloadReplacesRowsAndResetsSelection(t *testing.T) {
	head := tickets("SHOP", 1, 50)
	client := loadedClient(pageOf("next", head...), pageOf("", tickets("SHOP", 51, 10)...), pageOf("", ticket("BILL-1"), ticket("BILL-2")))
	h := newHarness(t, client)
	h.startLoaded()

	for range 48 {
		h.settle(h.press("down"))
	}

	if len(h.model.list.issues) != 60 {
		t.Fatalf("rows before search %d, want 60 after load more", len(h.model.list.issues))
	}

	h.press("/")
	h.typeText("bill")
	h.fireSearch()

	if keys := len(h.model.list.issues); keys != 2 || selectedKey(h.model) != "BILL-1" || h.model.list.offset != 0 {
		t.Fatalf("after search: %d rows, selected %q, offset %d", keys, selectedKey(h.model), h.model.list.offset)
	}

	if limit := lastSearch(t, client).limit; limit != jira.DefaultPageSize {
		t.Fatalf("search limit %d, want a first page of %d", limit, jira.DefaultPageSize)
	}

	if call := lastSearch(t, client); call.pageToken != "" {
		t.Fatalf("search sent page token %q", call.pageToken)
	}
}

func TestSearchBlurredOnSetupScreen(t *testing.T) {
	client := searchClient(sampleRows)
	h := newHarness(t, client)
	h.startLoaded()
	h.press("/")

	client.meErr = &jira.APIError{Status: 401}
	h.model.fail(client.meErr)

	if h.model.searchFocused() {
		t.Fatal("search stayed focused on the setup screen")
	}
}

func TestSearchProjectKeyMatchesTheProject(t *testing.T) {
	client := searchClient(sampleRows, pageOf("", sampleIssues(sampleRows)...))
	client.projects = []jira.Project{{Key: "SHOP", Name: "Shop"}, {Key: "BILL", Name: "Billing"}}
	h := newHarness(t, client)
	h.startLoaded()

	h.press("/")
	h.typeText("bill-")
	h.settle(h.press("enter"))

	if jql := lastSearch(t, client).jql; !strings.Contains(jql, `(project = "BILL" OR summary ~ "bill\\-"`) {
		t.Fatalf("search JQL %q has no project clause", jql)
	}

	if line, ok := h.model.keyOutsideLine(); !ok || line != "BILL tickets"+keyOutsideText {
		t.Fatalf("outside line %q, %v", line, ok)
	}
}

func TestProjectsLoadedAfterAProjectSearchReload(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		wantReload bool
	}{
		{name: "project search reloads", text: "shop", wantReload: true},
		{name: "plain search keeps the list", text: "coupon"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := searchClient(sampleRows, pageOf("", sampleIssues(sampleRows)...))
			h := newHarness(t, client)
			h.startLoaded()
			h.model.filter.Text = tt.text
			h.model.filter.KnownProjects = nil
			searches := len(client.searches)

			res := response[[]jira.Project]{value: []jira.Project{{Key: "shop", Name: "Shop"}}}
			h.settle(runCmd(h.model.handleProjects(res)))

			if got := len(client.searches) > searches; got != tt.wantReload {
				t.Fatalf("reloaded %v, want %v (searches %d → %d)", got, tt.wantReload, searches, len(client.searches))
			}

			if want := []string{"SHOP"}; !slices.Equal(h.model.filter.KnownProjects, want) {
				t.Fatalf("known projects %v, want %v", h.model.filter.KnownProjects, want)
			}
		})
	}
}

func TestProjectsLoadFailureKeepsKnownProjects(t *testing.T) {
	h := newHarness(t, searchClient(sampleRows))
	h.startLoaded()
	h.model.filter.KnownProjects = []string{"SHOP"}

	if cmd := h.model.handleProjects(response[[]jira.Project]{err: errors.New("boom")}); cmd != nil || len(h.model.filter.KnownProjects) != 1 {
		t.Fatalf("cmd %v, known %v", cmd, h.model.filter.KnownProjects)
	}
}
