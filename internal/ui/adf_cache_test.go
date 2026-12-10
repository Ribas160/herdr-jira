package ui

import (
	"encoding/json"
	"testing"

	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

func TestRenderADFReusesUnchangedInputs(t *testing.T) {
	model := New(Config{Palette: theme.Mocha()})
	doc := json.RawMessage(`{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"cached text"}]}]}`)
	detail := jira.Detail{Description: doc}

	first, _ := model.renderDescriptionADF(detail, 40)
	again, _ := model.renderDescriptionADF(detail, 40)

	if &first[0] != &again[0] {
		t.Fatal("same inputs rendered twice, want the cached lines")
	}

	if wider, _ := model.renderDescriptionADF(detail, 60); &wider[0] == &first[0] {
		t.Fatal("another width reused the cached lines")
	}

	detail.Description = json.RawMessage(`{"type":"doc","version":1,"content":[{"type":"paragraph","content":[{"type":"text","text":"new text"}]}]}`)

	if changed, _ := model.renderDescriptionADF(detail, 60); changed[0].Plain() != "new text" {
		t.Fatalf("changed document rendered %q, want the new text", changed[0].Plain())
	}
}
