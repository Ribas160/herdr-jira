package ui

import (
	"errors"
	"testing"

	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

func usePlatform(h *harness, platform string) {
	h.model.platform = platform
	h.model.previewApp = previewTextsFor(platform)
	h.model.keys = defaultKeys(h.model.previewApp.key)
}

func TestNewTakesPreviewTextsFromPlatform(t *testing.T) {
	tests := []struct {
		platform string
		want     string
	}{
		{platform: "darwin", want: "Quick Look"},
		{platform: "linux", want: "default viewer"},
		{platform: "windows", want: "default viewer"},
		{platform: "", want: "default viewer"},
	}

	for _, tt := range tests {
		model := New(Config{Platform: tt.platform})

		if model.previewApp.key != tt.want || model.keys.previewImage.Help().Desc != tt.want {
			t.Errorf("platform %q: preview key %q, binding %q, want %q", tt.platform, model.previewApp.key, model.keys.previewImage.Help().Desc, tt.want)
		}
	}
}

func TestPreviewTextsPerPlatform(t *testing.T) {
	tests := []struct {
		platform  string
		title     string
		image     string
		file      string
		failed    string
		viewer    string
		helpEntry string
	}{
		{
			platform:  "darwin",
			title:     "3 attachments · images open in Quick Look",
			image:     "▣ checkout-error.png opened in Quick Look · space or esc there closes it",
			file:      "▤ search-api-v2.pdf opened in Quick Look",
			failed:    "✗ Quick Look failed for checkout-error.png · opened in the browser",
			viewer:    "esc back · ←→ image · p Quick Look · o browser",
			helpEntry: "Quick Look",
		},
		{
			platform:  "linux",
			title:     "3 attachments · images open in the default viewer",
			image:     "▣ checkout-error.png opened in the default viewer",
			file:      "▤ search-api-v2.pdf opened in the default viewer",
			failed:    "✗ Default viewer failed for checkout-error.png · opened in the browser",
			viewer:    "esc back · ←→ image · p default viewer · o browser",
			helpEntry: "default viewer",
		},
		{
			platform:  "windows",
			title:     "3 attachments · images open in the default viewer",
			image:     "▣ checkout-error.png opened in the default viewer",
			file:      "▤ search-api-v2.pdf opened in the default viewer",
			failed:    "✗ Default viewer failed for checkout-error.png · opened in the browser",
			viewer:    "esc back · ←→ image · p default viewer · o browser",
			helpEntry: "default viewer",
		},
	}

	for _, tt := range tests {
		t.Run(tt.platform, func(t *testing.T) {
			requirePreviewToasts(t, tt.platform, tt.title, tt.image, tt.file)
			requirePreviewFailure(t, tt.platform, tt.failed)
			requireViewerAndHelp(t, tt.platform, tt.viewer, tt.helpEntry)
		})
	}
}

func requirePreviewToasts(t *testing.T, platform, title, image, file string) {
	t.Helper()

	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 40, "3")
	usePlatform(h, platform)
	requireContains(t, viewText(h.model), title)

	h.settle(h.press("enter"))
	text := viewText(h.model)
	requireContains(t, text, image)

	if platform != "darwin" {
		requireNotContains(t, text, "space or esc there closes it")
	}

	h.press("down")
	h.press("down")
	h.settle(h.press("enter"))
	requireContains(t, viewText(h.model), file)
}

func requirePreviewFailure(t *testing.T, platform, failed string) {
	t.Helper()

	h := newSectionsHarness(t, sectionsClient(t), images.Preview, 40, "3")
	usePlatform(h, platform)
	h.opener.previewErr = errors.New("viewer missing")
	h.settle(h.press("enter"))
	requireContains(t, viewText(h.model), failed)
}

func requireViewerAndHelp(t *testing.T, platform, viewer, helpEntry string) {
	t.Helper()

	h := newSectionsHarness(t, sectionsClient(t), images.Inline, 40, "3")
	usePlatform(h, platform)
	h.settle(h.press("enter"))
	requireContains(t, viewText(h.model), viewer)

	h.settle(h.press("p"))

	if len(h.opener.previewed) != 1 {
		t.Fatalf("p previewed %v, want the viewer image", h.opener.previewed)
	}

	requireContains(t, stripANSI(h.model.renderHelp()), "p       "+helpEntry)
}

func TestActiveAttachmentsOpenInBrowserOffMacOS(t *testing.T) {
	tests := []struct {
		platform string
		previews bool
	}{
		{platform: "darwin", previews: true},
		{platform: "linux"},
		{platform: "windows"},
	}

	for _, tt := range tests {
		t.Run(tt.platform, func(t *testing.T) {
			client := sectionsClient(t)
			detail := client.details["SHOP-1182"]
			detail.Attachments = []jira.Attachment{{ID: "10009", Filename: "invoice.hta", MimeType: "application/hta", Size: 900, Created: startTime}}
			client.details["SHOP-1182"] = detail
			client.files["10009"] = []byte("<script>")
			h := newSectionsHarness(t, client, images.Preview, 40, "3")
			usePlatform(h, tt.platform)
			h.settle(h.press("enter"))

			if got := len(h.opener.previewed) == 1; got != tt.previews {
				t.Fatalf("previewed %v, browsed %v; want preview %v", h.opener.previewed, h.opener.browsed, tt.previews)
			}

			if !tt.previews {
				requireBrowsed(t, h, "https://acme.atlassian.net/rest/api/3/attachment/content/10009")
				requireContains(t, viewText(h.model), "invoice.hta opened in the browser")
			}
		})
	}
}

func requireBrowsed(t *testing.T, h *harness, want string) {
	t.Helper()

	if len(h.opener.browsed) != 1 || h.opener.browsed[0] != want {
		t.Fatalf("browsed %v, want %s", h.opener.browsed, want)
	}
}
