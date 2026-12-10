package ui

import (
	"errors"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/Ribas160/herdr-jira/internal/images"
)

const (
	browseURL = "https://acme.atlassian.net/browse/"
	shopURL   = browseURL + "SHOP-1182"
)

func clipboardMsg(text string) tea.Msg {
	return tea.SetClipboard(text)()
}

func TestBrowserKeyOpens(t *testing.T) {
	tests := []struct {
		name    string
		mode    images.Mode
		keys    []string
		browsed string
		toast   string
	}{
		{name: "list ticket", browsed: shopURL, toast: "↗ SHOP-1182 opened in the browser"},
		{name: "list second ticket", keys: []string{"down"}, browsed: browseURL + "BILL-877", toast: "↗ BILL-877 opened in the browser"},
		{name: "description ticket", mode: images.Preview, keys: []string{"enter"}, browsed: shopURL, toast: "↗ SHOP-1182 opened in the browser"},
		{name: "comments ticket", mode: images.Preview, keys: []string{"enter", "2"}, browsed: shopURL, toast: "↗ SHOP-1182 opened in the browser"},
		{name: "attachment image", mode: images.Preview, keys: []string{"enter", "3"}, browsed: attachmentURL + checkoutImageID, toast: "↗ checkout-error.png opened in the browser"},
		{name: "attachment file", mode: images.Preview, keys: []string{"enter", "3", "down", "down"}, browsed: attachmentURL + specFileID, toast: "↗ search-api-v2.pdf opened in the browser"},
		{name: "attachments without files", mode: images.Preview, keys: []string{"down", "enter", "3"}, browsed: browseURL + "BILL-877", toast: "↗ BILL-877 opened in the browser"},
		{name: "viewer image", mode: images.Inline, keys: []string{"enter", "3", "enter"}, browsed: attachmentURL + checkoutImageID, toast: "↗ checkout-error.png opened in the browser"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newDetailHarness(t, sectionsClient(t), tt.mode, 40)

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			h.settle(h.press("o"))

			if !slices.Equal(h.opener.browsed, []string{tt.browsed}) || len(h.opener.previewed) != 0 {
				t.Fatalf("o opened %v (quick look %v), want %q", h.opener.browsed, h.opener.previewed, tt.browsed)
			}

			requireContains(t, viewText(h.model), tt.toast)
		})
	}
}

func TestBrowserKeyFailureToast(t *testing.T) {
	h := newDetailHarness(t, sectionsClient(t), images.Preview, 40)
	h.opener.browserErr = errors.New("open failed")

	h.settle(h.press("o"))

	if h.model.toast.kind != toastError {
		t.Fatalf("toast %+v, want an error toast", h.model.toast)
	}

	requireContains(t, viewText(h.model), "✗ Couldn't open SHOP-1182")
}

func TestCopyKeyCopiesTicketURL(t *testing.T) {
	tests := []struct {
		name string
		keys []string
		want string
	}{
		{name: "list", want: shopURL},
		{name: "list second ticket", keys: []string{"down"}, want: browseURL + "BILL-877"},
		{name: "detail", keys: []string{"enter"}, want: shopURL},
		{name: "attachments", keys: []string{"enter", "3", "down"}, want: shopURL},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newDetailHarness(t, sectionsClient(t), images.Preview, 40)

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			msgs := h.press("y")

			if !slices.Contains(msgs, clipboardMsg(tt.want)) {
				t.Fatalf("y sent %#v, want the clipboard set to %q", msgs, tt.want)
			}

			if len(h.opener.browsed) != 0 {
				t.Fatalf("y opened the browser: %v", h.opener.browsed)
			}

			if h.model.toast.kind != toastInfo {
				t.Fatalf("toast %+v, want an info toast", h.model.toast)
			}

			requireContains(t, viewText(h.model), "copied "+tt.want)
		})
	}
}

func TestActionKeysWithoutTicket(t *testing.T) {
	h := newHarness(t, loadedClient(pageOf("")))
	h.startLoaded()

	for _, key := range []string{"o", "y"} {
		msgs := h.press(key)

		if len(msgs) != 0 || h.model.toast.text != "" {
			t.Fatalf("%s on an empty list sent %#v, toast %q", key, msgs, h.model.toast.text)
		}
	}

	if len(h.opener.browsed) != 0 {
		t.Fatalf("browser opened on an empty list: %v", h.opener.browsed)
	}
}

func TestActionKeysTypeIntoSearch(t *testing.T) {
	h := newDetailHarness(t, sectionsClient(t), images.Preview, 40)
	h.press("/")

	msgs := h.press("y")
	h.press("o")

	if slices.Contains(msgs, clipboardMsg(shopURL)) || len(h.opener.browsed) != 0 {
		t.Fatalf("search keys triggered actions: msgs %#v, browsed %v", msgs, h.opener.browsed)
	}

	if got := h.model.search.Value(); got != "yo" {
		t.Fatalf("search value %q, want %q", got, "yo")
	}
}

func TestActionsGolden(t *testing.T) {
	tests := []struct {
		name string
		keys []string
	}{
		{name: "copied", keys: []string{"y"}},
		{name: "opened", keys: []string{"o"}},
		{name: "detail_copied", keys: []string{"enter", "y"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newDetailHarness(t, sectionsClient(t), images.Preview, 40)

			for _, key := range tt.keys {
				h.settle(h.press(key))
			}

			teatest.RequireEqualOutput(t, []byte(h.model.View().Content))
		})
	}
}
