package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	preorderImageID = "10002"
	specFileID      = "10003"
	attachmentURL   = "https://acme.atlassian.net/rest/api/3/attachment/content/"
)

type fakeOpener struct {
	browsed    []string
	previewed  []string
	browserErr error
	previewErr error
}

func (f *fakeOpener) Browser(rawURL string) error {
	f.browsed = append(f.browsed, rawURL)

	return f.browserErr
}

func (f *fakeOpener) Preview(path string) error {
	f.previewed = append(f.previewed, path)

	return f.previewErr
}

func sampleComments() jira.Comments {
	alice := &jira.User{DisplayName: "Alice M"}
	bob := &jira.User{DisplayName: "Bob K"}
	carol := &jira.User{DisplayName: "Carol N"}
	dave := &jira.User{DisplayName: "Dave L"}
	at := func(hours int) time.Time {
		return startTime.Add(-time.Duration(hours) * time.Hour)
	}

	return jira.Comments{Total: 6, Items: []jira.Comment{
		{ID: "c1", Author: bob, Created: at(1), Updated: at(1), Body: json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"paragraph","content":[{"type":"text","text":"Facet counts look right on staging. One issue: preorder items show as out of stock in the mobile app, screenshot below."}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-p","type":"file","alt":"mobile-preorder.png","width":750,"height":1334}}]}]}`)},
		{ID: "c2", Author: alice, Created: at(3), Updated: at(2), Body: json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"paragraph","content":[{"type":"text","text":"Pushed the "},{"type":"text","text":"availability","marks":[{"type":"code"}]},
{"type":"text","text":" facet to staging. "},{"type":"mention","attrs":{"id":"acc-bob","text":"@Bob K"}},{"type":"text","text":" can you check the counts?"}]}]}`)},
		{ID: "c3", Author: carol, Created: at(24), Updated: at(24), Body: json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"blockquote","content":[{"type":"paragraph","content":[{"type":"text","text":"uses branch stock from inventory-api"}]}]},
{"type":"paragraph","content":[{"type":"text","text":"Use "},{"type":"text","text":"/v3/branches/{id}/stock","marks":[{"type":"code"}]},
{"type":"text","text":". The v2 endpoint goes away next sprint."}]}]}`)},
		{ID: "c4", Author: bob, Created: at(48), Updated: at(48), Body: paragraphDoc("Attached the checkout error we saw on staging.")},
		{ID: "c5", Author: alice, Created: at(72), Updated: at(72), Body: paragraphDoc("Moved the facet work into this ticket.")},
		{ID: "c6", Author: dave, Created: at(96), Updated: at(96), Body: paragraphDoc("Raised from a support request.")},
	}}
}

func sectionsClient(t *testing.T) *fakeJira {
	t.Helper()
	client := detailClient(t, richDescription)
	client.comments["SHOP-1182"] = sampleComments()
	client.files[preorderImageID] = samplePNG(t, 150, 267)
	client.files[specFileID] = []byte("%PDF-1.4")

	return client
}

func newSectionsHarness(t *testing.T, client *fakeJira, mode images.Mode, height int, section string) *harness {
	t.Helper()
	h := newDetailHarness(t, client, mode, height)
	h.open()
	h.press(section)

	return h
}

func TestDetailSectionsGolden(t *testing.T) {
	tests := []struct {
		name    string
		mode    images.Mode
		section string
		keys    []string
		prepare func(*harness)
	}{
		{name: "comments_cards", mode: images.Preview, section: "2"},
		{name: "comments_inline", mode: images.Inline, section: "2"},
		{name: "attachments_quick_look", mode: images.Preview, section: "3"},
		{name: "attachments_browser", mode: images.Browser, section: "3"},
		{name: "attachments_inline", mode: images.Inline, section: "3"},
		{name: "image_viewer", mode: images.Inline, section: "3", keys: []string{"enter"}},
		{name: "toast_quick_look", mode: images.Preview, section: "3", keys: []string{"enter"}},
		{name: "toast_quick_look_file", mode: images.Preview, section: "3", keys: []string{"down", "down", "enter"}},
		{name: "toast_browser", mode: images.Browser, section: "3", keys: []string{"enter"}},
		{name: "toast_quick_look_failed", mode: images.Preview, section: "3", keys: []string{"enter"}, prepare: func(h *harness) {
			h.opener.previewErr = errors.New("qlmanage missing")
		}},
		{name: "toast_default_viewer", mode: images.Preview, section: "3", keys: []string{"enter"}, prepare: func(h *harness) {
			usePlatform(h, "linux")
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newSectionsHarness(t, sectionsClient(t), tt.mode, 40, tt.section)

			if tt.prepare != nil {
				tt.prepare(h)
			}

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}

func TestCommentsShowDesignTexts(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 40, "2")

	requireContains(t, viewText(h.model),
		"6 comments · newest first",
		" Bob K · 1h ago",
		"Facet counts look right on staging.",
		" ▣ mobile-preorder.png · 750×1334 · enter preview",
		" Alice M · 3h ago · edited",
		"Pushed the availability facet to staging. @Bob K can you check the counts?",
		" ▏uses branch stock from inventory-api",
		" Carol N · 1d ago",
		"esc back · 1-3 section · ↑↓ scroll · enter image",
	)

	if strings.Contains(viewText(h.model), "more comments") || strings.Contains(viewText(h.model), "older comments") {
		t.Fatalf("all comments fit, want no more/older line:\n%s", viewText(h.model))
	}
}

func TestCommentsEmptyLoadingAndError(t *testing.T) {
	client := sectionsClient(t)
	client.comments["SHOP-1182"] = jira.Comments{}
	h := newSectionsHarness(t, client, images.Preview, 40, "2")
	requireContains(t, viewText(h.model), "No comments")

	client.commentsErr = jira.ErrTimeout
	h.settle(h.press("r"))
	requireContains(t, viewText(h.model), "✗ Couldn't load comments: Jira did not answer within 15s (acme.atlassian.net).", "r retry")
}

func TestCommentsMoreAndOlderLines(t *testing.T) {
	client := sectionsClient(t)
	comments := client.comments["SHOP-1182"]
	comments.Total = 130
	client.comments["SHOP-1182"] = comments
	h := newSectionsHarness(t, client, images.Preview, 16, "2")

	requireContains(t, viewText(h.model), "130 comments · newest first", "↓ 4 more comments")

	for range 40 {
		h.press("down")
	}

	if h.model.detail.comment != 5 {
		t.Fatalf("selected comment %d, want the last one", h.model.detail.comment)
	}

	requireContains(t, viewText(h.model), "Raised from a support request.", "124 older comments · o browser")

	if strings.Contains(viewText(h.model), "more comment") {
		t.Fatalf("more line at the end:\n%s", viewText(h.model))
	}
}

func TestCommentsNavigationKeepsSelectionVisible(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 16, "2")

	h.press("up")

	if h.model.detail.comment != 0 || h.model.detail.commentScroll != 0 {
		t.Fatalf("up on the first comment: comment %d scroll %d", h.model.detail.comment, h.model.detail.commentScroll)
	}

	for want := 1; want <= 3; want++ {
		h.press("down")

		if h.model.detail.comment != want {
			t.Fatalf("comment %d, want %d", h.model.detail.comment, want)
		}

		layout, _ := h.model.currentComments()
		block := layout.blocks[want]
		room := h.model.commentsRoom(len(layout.lines))
		scroll := h.model.commentsScroll(layout)

		if block.top < scroll || block.top+block.height > scroll+room {
			t.Fatalf("comment %d at %d..%d outside %d..%d", want, block.top, block.top+block.height, scroll, scroll+room)
		}
	}

	for range 10 {
		h.press("up")
	}

	if h.model.detail.comment != 0 || h.model.detail.commentScroll != 0 {
		t.Fatalf("back up: comment %d scroll %d", h.model.detail.comment, h.model.detail.commentScroll)
	}
}

func TestCommentsReloadWithFewerCommentsClampsSelection(t *testing.T) {
	client := sectionsClient(t)
	client.transitions = map[string][]jira.Transition{"SHOP-1182": {{ID: "11", Name: "Back to To Do", To: jira.Status{Name: "To Do"}}}}
	h := newSectionsHarness(t, client, images.Preview, 40, "2")
	h.model.detail.comment = 3
	comments := sampleComments()
	client.comments["SHOP-1182"] = jira.Comments{Total: 1, Items: comments.Items[:1]}

	h.openTransitions()
	h.pick("Back to To Do")

	for _, key := range []string{"down", "up", "tab", "enter"} {
		h.settle(h.press(key))
	}

	if h.model.detail.comment != 0 {
		t.Fatalf("selected comment %d, want 0 after the reload", h.model.detail.comment)
	}
}

func TestCommentsReloadWhileViewerOpenClampsSelection(t *testing.T) {
	client := sectionsClient(t)
	h := newSectionsHarness(t, client, images.Inline, 40, "2")
	h.settle(h.press("enter"))

	if h.model.screen != screenViewer {
		t.Fatalf("screen %v, want the viewer", h.model.screen)
	}

	h.model.detail.comment = 3
	comments := sampleComments()
	client.comments["SHOP-1182"] = jira.Comments{Total: 1, Items: comments.Items[:1]}
	h.settle(runCmd(h.model.fetchComments("SHOP-1182")))
	h.press("esc")

	for _, key := range []string{"down", "up", "tab", "enter"} {
		h.settle(h.press(key))
	}

	if h.model.detail.comment != 0 {
		t.Fatalf("selected comment %d, want 0 after the reload", h.model.detail.comment)
	}
}

func TestCommentImageOpensInQuickLook(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 40, "2")
	h.settle(h.press("enter"))

	if len(h.opener.previewed) != 1 || !strings.Contains(h.opener.previewed[0], preorderImageID+"-mobile-preorder.png") {
		t.Fatalf("quick look %v, want the comment image", h.opener.previewed)
	}

	requireContains(t, viewText(h.model), "▣ mobile-preorder.png opened in Quick Look · space or esc there closes it")

	h.press("down")
	h.settle(h.press("enter"))

	if len(h.opener.previewed) != 1 || len(h.opener.browsed) != 0 {
		t.Fatalf("enter on a comment without images opened %v %v", h.opener.previewed, h.opener.browsed)
	}
}

func TestCommentTabCyclesItsImages(t *testing.T) {
	client := sectionsClient(t)
	comments := sampleComments()
	comments.Items[0].Body = json.RawMessage(`{"type":"doc","version":1,"content":[
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-p","type":"file","alt":"mobile-preorder.png"}}]},
{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid-x","type":"file","alt":"checkout-error.png"}}]}]}`)
	client.comments["SHOP-1182"] = comments
	h := newSectionsHarness(t, client, images.Preview, 40, "2")

	h.press("tab")
	h.settle(h.press("enter"))

	if len(h.opener.previewed) != 1 || !strings.Contains(h.opener.previewed[0], checkoutImageID+"-checkout-error.png") {
		t.Fatalf("tab then enter previewed %v, want the second image", h.opener.previewed)
	}

	h.press("tab")
	h.settle(h.press("enter"))

	if len(h.opener.previewed) != 2 || !strings.Contains(h.opener.previewed[1], preorderImageID+"-mobile-preorder.png") {
		t.Fatalf("second tab previewed %v, want focus back on the first image", h.opener.previewed)
	}
}

func TestCommentInlineImageBesideCaption(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Inline, 40, "2")

	placed := h.model.View().Images

	if len(placed) != 1 || placed[0].Key != preorderImageID {
		t.Fatalf("view images %+v, want the comment image", placed)
	}

	img := placed[0]
	top := h.model.descriptionTop()

	if img.X != commentIndent || img.Y != top+3 || img.Height != maxCommentImageRows {
		t.Fatalf("image at %d,%d height %d, want %d,%d height %d", img.X, img.Y, img.Height, commentIndent, top+3, maxCommentImageRows)
	}

	lines := strings.Split(viewText(h.model), "\n")
	caption := lines[img.Y+img.Height-1]
	want := strings.Repeat(" ", commentIndent+img.Width+1) + "mobile-preorder.png · 750×1334 · enter full size"

	if !strings.HasPrefix(caption, want) {
		t.Fatalf("caption line %q, want prefix %q", caption, want)
	}

	h.press("1")

	if got := h.model.View().Images; len(got) != 1 || got[0].Key != checkoutImageID {
		t.Fatalf("description images %+v", got)
	}
}

func TestAttachmentsShowDesignTexts(t *testing.T) {
	tests := []struct {
		mode images.Mode
		want []string
	}{
		{mode: images.Preview, want: []string{"3 attachments · images open in Quick Look", "enter preview"}},
		{mode: images.Browser, want: []string{"3 attachments · images open in the browser", "enter open in browser"}},
		{mode: images.Inline, want: []string{"3 attachments · images open inline (Kitty graphics)", "enter full size"}},
	}

	for _, tt := range tests {
		t.Run(string(tt.mode), func(t *testing.T) {
			h := newSectionsHarness(t, sectionsClient(t), tt.mode, 40, "3")
			text := viewText(h.model)
			requireContains(t, text, tt.want...)
			requireContains(t, text, "▣ checkout-error.png", "248 KB  PNG image", "Bob K · 2d ago", "▤ search-api-v2.pdf", "1.2 MB  PDF", "Carol N · 3d ago")
		})
	}
}

func TestAttachmentsNavigationBounds(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 40, "3")

	for _, step := range []struct {
		key  string
		want int
	}{{"up", 0}, {"down", 1}, {"down", 2}, {"down", 2}, {"up", 1}} {
		h.press(step.key)

		if h.model.detail.attachment != step.want {
			t.Fatalf("after %s attachment %d, want %d", step.key, h.model.detail.attachment, step.want)
		}
	}
}

func TestAttachmentsScrollKeepsCursorVisible(t *testing.T) {
	client := sectionsClient(t)
	detail := client.details["SHOP-1182"]

	for i := range 20 {
		detail.Attachments = append(detail.Attachments, jira.Attachment{ID: fmt.Sprintf("2%04d", i), Filename: fmt.Sprintf("log-%02d.txt", i), MimeType: "text/plain", Size: 900, Created: startTime})
	}

	client.details["SHOP-1182"] = detail
	h := newSectionsHarness(t, client, images.Preview, 14, "3")

	for range 22 {
		h.press("down")
	}

	requireContains(t, viewText(h.model), "log-19.txt", "900 B  TXT")
}

func TestAttachmentOpenPerMode(t *testing.T) {
	tests := []struct {
		name      string
		mode      images.Mode
		keys      []string
		quickLook string
		browsed   string
		toast     string
		viewer    bool
	}{
		{name: "quick look image", mode: images.Preview, keys: []string{"enter"}, quickLook: checkoutImageID + "-checkout-error.png", toast: "▣ checkout-error.png opened in Quick Look · space or esc there closes it"},
		{name: "quick look file", mode: images.Preview, keys: []string{"down", "down", "enter"}, quickLook: specFileID + "-search-api-v2.pdf", toast: "▤ search-api-v2.pdf opened in Quick Look"},
		{name: "browser image", mode: images.Browser, keys: []string{"enter"}, browsed: attachmentURL + checkoutImageID, toast: "↗ checkout-error.png opened in the browser"},
		{name: "browser file", mode: images.Browser, keys: []string{"down", "down", "enter"}, browsed: attachmentURL + specFileID, toast: "↗ search-api-v2.pdf opened in the browser"},
		{name: "inline image", mode: images.Inline, keys: []string{"enter"}, viewer: true},
		{name: "inline file", mode: images.Inline, keys: []string{"down", "down", "enter"}, quickLook: specFileID + "-search-api-v2.pdf", toast: "▤ search-api-v2.pdf opened in Quick Look"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newSectionsHarness(t, sectionsClient(t), tt.mode, 40, "3")

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			requireOpened(t, h.opener, tt.quickLook, tt.browsed)

			if (h.model.screen == screenViewer) != tt.viewer {
				t.Fatalf("screen %v, viewer wanted %v", h.model.screen, tt.viewer)
			}

			if tt.toast != "" {
				requireContains(t, viewText(h.model), tt.toast)
			}
		})
	}
}

func requireOpened(t *testing.T, opener *fakeOpener, quickLook, browsed string) {
	t.Helper()

	if quickLook == "" && len(opener.previewed) != 0 || quickLook != "" && (len(opener.previewed) != 1 || !strings.HasSuffix(opener.previewed[0], quickLook)) {
		t.Fatalf("quick look %v, want %q", opener.previewed, quickLook)
	}

	if browsed == "" && len(opener.browsed) != 0 || browsed != "" && (len(opener.browsed) != 1 || opener.browsed[0] != browsed) {
		t.Fatalf("browser %v, want %q", opener.browsed, browsed)
	}
}

func TestDescriptionEnterOpensFocusedImage(t *testing.T) {
	tests := []struct {
		name      string
		mode      images.Mode
		tabs      int
		quickLook string
		browsed   string
		section   section
	}{
		{name: "image in quick look", mode: images.Preview, quickLook: checkoutImageID + "-checkout-error.png"},
		{name: "image in browser", mode: images.Browser, browsed: attachmentURL + checkoutImageID},
		{name: "file in quick look", mode: images.Preview, tabs: 1, quickLook: specFileID + "-search-api-v2.pdf"},
		{name: "external link", mode: images.Preview, tabs: 2, browsed: "https://images.example.com/flow.png"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := detailClient(t, filesDescription)
			client.files[specFileID] = []byte("%PDF-1.4")
			h := newDetailHarness(t, client, tt.mode, 40)
			h.open()

			for range tt.tabs {
				h.press("tab")
			}

			h.settle(h.press("enter"))
			requireOpened(t, h.opener, tt.quickLook, tt.browsed)

			if h.model.detail.section != tt.section {
				t.Fatalf("section %v, want %v", h.model.detail.section, tt.section)
			}
		})
	}
}

func TestUnmatchedMediaOpensAttachmentsSection(t *testing.T) {
	client := detailClient(t, `{"type":"doc","version":1,"content":[{"type":"mediaGroup","content":[{"type":"media","attrs":{"id":"uuid-x","type":"file"}}]}]}`)
	h := newDetailHarness(t, client, images.Preview, 40)
	h.open()
	h.settle(h.press("enter"))

	if h.model.detail.section != sectionAttachments {
		t.Fatalf("section %v, want attachments", h.model.detail.section)
	}

	requireOpened(t, h.opener, "", "")
}

func TestQuickLookFailureOpensBrowser(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 40, "3")
	h.opener.previewErr = errors.New("qlmanage missing")
	h.settle(h.press("enter"))

	if len(h.opener.browsed) != 1 || h.opener.browsed[0] != attachmentURL+checkoutImageID {
		t.Fatalf("browser %v after a Quick Look failure", h.opener.browsed)
	}

	requireContains(t, viewText(h.model), "✗ Quick Look failed for checkout-error.png · opened in the browser")

	if h.model.toast.kind != toastError {
		t.Fatalf("toast kind %v, want error", h.model.toast.kind)
	}

	h.press("down")

	if h.model.toast.text != "" {
		t.Fatalf("toast %q kept after the next key", h.model.toast.text)
	}
}

func TestBrowserFailureShowsError(t *testing.T) {
	h := newSectionsHarness(t, sectionsClient(t), images.Browser, 40, "3")
	h.opener.browserErr = errors.New("open failed")
	h.settle(h.press("enter"))

	requireContains(t, viewText(h.model), "✗ Couldn't open checkout-error.png: open failed")
}

func TestViewerSwitchesImagesAndActions(t *testing.T) {
	client := sectionsClient(t)
	h := newSectionsHarness(t, client, images.Inline, 40, "3")
	h.settle(h.press("enter"))

	if h.model.screen != screenViewer {
		t.Fatalf("screen %v, want the viewer", h.model.screen)
	}

	requireContains(t, viewText(h.model),
		"checkout-error.png  640×360 · 248 KB · image 1 of 2 · SHOP-1182",
		"inline · Kitty graphics",
		"esc back · ←→ image · p Quick Look · o browser",
	)
	requireViewerImage(t, h, checkoutImageID)

	h.settle(h.press("right"))
	requireContains(t, viewText(h.model), "mobile-preorder.png  150×267 · 412 KB · image 2 of 2 · SHOP-1182")
	requireViewerImage(t, h, preorderImageID)

	h.settle(h.press("right"))
	requireViewerImage(t, h, checkoutImageID)

	h.settle(h.press("left"))
	requireViewerImage(t, h, preorderImageID)

	h.settle(h.press("p"))
	h.settle(h.press("o"))
	requireOpened(t, h.opener, preorderImageID+"-mobile-preorder.png", attachmentURL+preorderImageID)
	requireContains(t, viewText(h.model), "↗ mobile-preorder.png opened in the browser")

	h.press("esc")

	if h.model.screen != screenDetail || h.model.viewer != nil || h.model.detail.section != sectionAttachments {
		t.Fatalf("esc left screen %v viewer %v section %v", h.model.screen, h.model.viewer, h.model.detail.section)
	}

	if got := h.model.View().Images; len(got) != 0 {
		t.Fatalf("images %+v after leaving the viewer", got)
	}
}

func requireViewerImage(t *testing.T, h *harness, key string) {
	t.Helper()
	placed := h.model.View().Images

	if len(placed) != 1 || placed[0].Key != key {
		t.Fatalf("viewer images %+v, want %s", placed, key)
	}

	img := placed[0]
	top, height := 2, h.model.bodyHeight()

	if img.Clip != nil || img.X < 0 || img.X+img.Width > h.model.width || img.Y < top || img.Y+img.Height > top+height {
		t.Fatalf("viewer image %+v outside the pane body %d..%d", img, top, top+height)
	}

	if img.X != (h.model.width-img.Width)/2 || img.Y != top+(height-img.Height)/2 {
		t.Fatalf("viewer image %+v not centred in %d×%d", img, h.model.width, height)
	}
}

func TestViewerFromDescriptionReturnsToDescriptionImages(t *testing.T) {
	h := newDetailHarness(t, sectionsClient(t), images.Inline, 40)
	h.open()
	before := h.model.View().Images
	h.settle(h.press("enter"))

	if h.model.screen != screenViewer {
		t.Fatalf("screen %v, want the viewer", h.model.screen)
	}

	inViewer := h.model.View().Images

	if len(inViewer) != 1 || inViewer[0].Width == before[0].Width && inViewer[0].Y == before[0].Y {
		t.Fatalf("viewer image %+v, want the full-pane placement, not %+v", inViewer, before)
	}

	h.press("esc")
	after := h.model.View().Images

	if len(after) != 1 || after[0].Width != before[0].Width || after[0].Y != before[0].Y {
		t.Fatalf("images after leaving %+v, want the description placement %+v", after, before)
	}
}

func TestViewerShowsLoadFailure(t *testing.T) {
	client := sectionsClient(t)
	delete(client.files, preorderImageID)
	h := newSectionsHarness(t, client, images.Inline, 40, "3")
	h.settle(h.press("enter"))
	h.settle(h.press("right"))

	requireContains(t, viewText(h.model), "mobile-preorder.png  412 KB · image 2 of 2", "✗ Couldn't load mobile-preorder.png: ")

	if got := h.model.View().Images; len(got) != 0 {
		t.Fatalf("images %+v for a failed download", got)
	}
}

func TestFormatSizeAndFileType(t *testing.T) {
	sizes := map[int64]string{512: "512 B", 248 << 10: "248 KB", 1200 << 10: "1.2 MB"}

	for size, want := range sizes {
		if got := formatSize(size); got != want {
			t.Fatalf("formatSize(%d) = %q, want %q", size, got, want)
		}
	}

	types := []struct {
		attachment jira.Attachment
		want       string
	}{
		{jira.Attachment{Filename: "a.png", MimeType: "image/png"}, "PNG image"},
		{jira.Attachment{Filename: "a.jpg", MimeType: "image/jpeg; charset=binary"}, "JPEG image"},
		{jira.Attachment{Filename: "spec.pdf", MimeType: "application/pdf"}, "PDF"},
		{jira.Attachment{Filename: "dump", MimeType: "application/zip"}, "ZIP"},
	}

	for _, tt := range types {
		if got := fileType(tt.attachment); got != tt.want {
			t.Fatalf("fileType(%s) = %q, want %q", tt.attachment.Filename, got, tt.want)
		}
	}
}
