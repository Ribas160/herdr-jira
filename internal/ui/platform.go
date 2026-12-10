package ui

import "github.com/Ribas160/herdr-jira/internal/opener"

const (
	quickLookApp     = "Quick Look"
	defaultViewerApp = "the default viewer"
	quickLookHint    = " · space or esc there closes it"
)

type previewTexts struct {
	in        string
	failed    string
	key       string
	imageHint string
}

func previewTextsFor(platform string) previewTexts {
	if opener.UsesQuickLook(platform) {
		return previewTexts{
			in:        "in " + quickLookApp,
			failed:    "✗ " + quickLookApp + " failed for ",
			key:       quickLookApp,
			imageHint: quickLookHint,
		}
	}

	return previewTexts{
		in:     "in " + defaultViewerApp,
		failed: "✗ Default viewer failed for ",
		key:    "default viewer",
	}
}
