package adf

import (
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

var update = flag.Bool("update", false, "rewrite golden files")

const (
	textHex      = "#cdd6f4"
	subtextHex   = "#a6adc8"
	dimHex       = "#9399b2"
	blueHex      = "#89b4fa"
	greenHex     = "#a6e3a1"
	peachHex     = "#fab387"
	mauveHex     = "#cba6f7"
	borderHex    = "#45475a"
	selectionHex = "#313244"
	mantleHex    = "#181825"
	recordedDir  = "../jira/testdata"
	jiraTime     = "2006-01-02T15:04:05.000-0700"
	recordedSize = 80
)

var paletteNames = map[string]string{
	textHex:      "text",
	subtextHex:   "subtext",
	dimHex:       "dim",
	blueHex:      "blue",
	greenHex:     "green",
	peachHex:     "peach",
	mauveHex:     "mauve",
	borderHex:    "border",
	selectionHex: "selection",
	mantleHex:    "mantle",
}

type goldenCase struct {
	Width       int               `json:"width"`
	Attachments []jira.Attachment `json:"attachments"`
	MediaIDs    map[string]string `json:"mediaIDs"`
	Doc         json.RawMessage   `json:"doc"`
	DocText     string            `json:"docText"`
}

type recordedIssue struct {
	Fields struct {
		Description json.RawMessage `json:"description"`
		Attachment  []struct {
			ID       string `json:"id"`
			Filename string `json:"filename"`
			MimeType string `json:"mimeType"`
			Created  string `json:"created"`
		} `json:"attachment"`
	} `json:"fields"`
	RenderedFields struct {
		Description string `json:"description"`
	} `json:"renderedFields"`
}

func testStyles() Styles {
	fg := func(hex string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(hex))
	}

	return Styles{
		Text:      fg(textHex),
		Dim:       fg(dimHex),
		Heading:   fg(mauveHex).Bold(true),
		Code:      fg(peachHex),
		CodeBlock: fg(peachHex).Background(lipgloss.Color(mantleHex)),
		Bar:       fg(borderHex),
		Quote:     fg(subtextHex),
		Link:      fg(blueHex).Underline(true),
		Accent:    fg(blueHex),
		Checked:   fg(greenHex),
		Unchecked: fg(dimHex),
		Lozenge:   fg(textHex).Background(lipgloss.Color(selectionHex)).Bold(true),
		Card:      fg(textHex).Background(lipgloss.Color(selectionHex)),
		CardIcon:  fg(blueHex).Background(lipgloss.Color(selectionHex)),
	}
}

func TestRenderGolden(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "*.json"))

	if err != nil || len(paths) == 0 {
		t.Fatalf("no golden inputs: %v", err)
	}

	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(name, func(t *testing.T) {
			c := readCase(t, path)
			lines, images := Render(c.document(), c.Attachments, c.MediaIDs, c.Width, testStyles())
			checkRender(t, lines, images, c.Width)
			assertGolden(t, name, lines, images)
		})
	}
}

func TestRenderRecordedIssues(t *testing.T) {
	for _, name := range []string{"recorded_issue_media", "recorded_issue_inline", "recorded_issue_rich"} {
		t.Run(name, func(t *testing.T) {
			issue := readRecordedIssue(t, filepath.Join(recordedDir, name+".json"))
			mediaIDs := jira.MediaIDs(issue.RenderedFields.Description)
			lines, images := Render(issue.Fields.Description, recordedAttachments(t, issue), mediaIDs, recordedSize, testStyles())
			checkRender(t, lines, images, recordedSize)
			assertGolden(t, name, lines, images)
		})
	}
}

func TestRecordedMediaMapping(t *testing.T) {
	tests := []struct {
		name string
		want []string
	}{
		{name: "recorded_issue_media", want: []string{"23883", "23884"}},
		{name: "recorded_issue_inline", want: []string{"23995", "24039"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			issue := readRecordedIssue(t, filepath.Join(recordedDir, tt.name+".json"))
			_, images := Render(issue.Fields.Description, recordedAttachments(t, issue), jira.MediaIDs(issue.RenderedFields.Description), recordedSize, testStyles())

			var got []string

			for _, image := range images {
				got = append(got, image.AttachmentID)
			}

			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("attachment ids = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRenderEmptyInput(t *testing.T) {
	for _, doc := range []string{"", "null", "  "} {
		lines, images := Render(json.RawMessage(doc), nil, nil, 40, testStyles())

		if lines != nil || images != nil {
			t.Fatalf("Render(%q) = %v, %v, want nothing", doc, lines, images)
		}
	}
}

func TestRenderMalformedNeverPanics(t *testing.T) {
	docs := []string{
		`{`,
		`[]`,
		`"text"`,
		`42`,
		`{"type":"doc","content":"x"}`,
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","marks":"x"}]}]}`,
		`{"type":"doc","content":[{"type":"table","content":[{"type":"tableRow"},{"type":"tableRow","content":[{"type":"tableCell"}]}]}]}`,
		`{"type":"doc","content":[{"type":"media","attrs":{"width":"wide","height":null,"type":7}}]}`,
		`{"type":"doc","content":[{"type":"date","attrs":{"timestamp":"soon"}},{"type":"mention"},{"type":"status"}]}`,
		`{"type":"doc","content":[{"type":"codeBlock"},{"type":"blockquote"},{"type":"expand"},{"type":"taskList","content":[{"type":"taskItem"}]}]}`,
		`{"content":[{"type":"text","text":"no doc type"}]}`,
	}

	for _, doc := range docs {
		for _, width := range []int{-5, 0, 1, 3, 40} {
			Render(json.RawMessage(doc), nil, nil, width, testStyles())
		}
	}
}

func TestPlainText(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{name: "empty", doc: "", want: ""},
		{name: "null", doc: "null", want: ""},
		{name: "malformed", doc: `{"type":"doc","content":"x"}`, want: ""},
		{
			name: "paragraphs and inline nodes",
			doc: `{"type":"doc","content":[
				{"type":"heading","content":[{"type":"text","text":"Context"}]},
				{"type":"paragraph","content":[{"type":"text","text":"Ask "},{"type":"mention","attrs":{"text":"@Bob K"}},{"type":"text","text":"  about\nit."}]},
				{"type":"mediaSingle","content":[{"type":"media","attrs":{"id":"uuid","alt":"shot.png"}}]},
				{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"one"}]}]}]}
			]}`,
			want: "Context Ask @Bob K about it. one",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PlainText(json.RawMessage(tt.doc)); got != tt.want {
				t.Fatalf("PlainText = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderTinyWidthsTerminate(t *testing.T) {
	c := readCase(t, filepath.Join("testdata", "blocks.json"))

	for width := -1; width <= 8; width++ {
		lines, _ := Render(c.document(), c.Attachments, c.MediaIDs, width, testStyles())

		if len(lines) == 0 {
			t.Fatalf("width %d rendered no lines", width)
		}
	}
}

func TestRenderTableNeverExceedsWidth(t *testing.T) {
	cells := make([]string, 0, 12)

	for i := range 12 {
		cells = append(cells, fmt.Sprintf(`{"type":"tableCell","content":[{"type":"paragraph","content":[{"type":"text","text":"cell %d"}]}]}`, i))
	}

	row := `{"type":"tableRow","content":[` + strings.Join(cells, ",") + `]}`
	doc := json.RawMessage(`{"type":"doc","version":1,"content":[{"type":"table","content":[` + row + `,` + row + `]}]}`)

	for _, width := range []int{1, 3, 7, 20, 41} {
		lines, _ := Render(doc, nil, nil, width, testStyles())

		for _, line := range lines {
			if line.Width() > width {
				t.Fatalf("width %d: line %q is %d cells wide", width, line.Plain(), line.Width())
			}
		}
	}
}

func TestLinePlainAndWidth(t *testing.T) {
	styles := testStyles()
	line := Line{Spans: []Span{{Text: "plain ", Style: lipgloss.NewStyle()}, {Text: "code", Style: styles.Code}}}

	if line.Plain() != "plain code" {
		t.Fatalf("Plain() = %q", line.Plain())
	}

	if line.Width() != 10 {
		t.Fatalf("Width() = %d, want 10", line.Width())
	}
}

func TestColumnWidths(t *testing.T) {
	tests := []struct {
		name      string
		natural   []int
		available int
		want      string
	}{
		{name: "fits", natural: []int{5, 10}, available: 20, want: "[5 10]"},
		{name: "shrinks widest first", natural: []int{5, 30, 10}, available: 30, want: "[5 15 10]"},
		{name: "evens out", natural: []int{20, 20}, available: 21, want: "[10 11]"},
		{name: "never below one", natural: []int{3, 3}, available: 0, want: "[1 1]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fmt.Sprint(columnWidths(tt.natural, tt.available))

			if got != tt.want {
				t.Fatalf("columnWidths = %s, want %s", got, tt.want)
			}
		})
	}
}

func (c goldenCase) document() json.RawMessage {
	if c.DocText != "" {
		return json.RawMessage(c.DocText)
	}

	return c.Doc
}

func readCase(t *testing.T, path string) goldenCase {
	t.Helper()

	data, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	var c goldenCase

	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return c
}

func readRecordedIssue(t *testing.T, path string) recordedIssue {
	t.Helper()

	data, err := os.ReadFile(path)

	if err != nil {
		t.Fatal(err)
	}

	var issue recordedIssue

	if err := json.Unmarshal(data, &issue); err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	return issue
}

func recordedAttachments(t *testing.T, issue recordedIssue) []jira.Attachment {
	t.Helper()

	var attachments []jira.Attachment

	for _, raw := range issue.Fields.Attachment {
		created, err := time.Parse(jiraTime, raw.Created)

		if err != nil {
			t.Fatal(err)
		}

		attachments = append(attachments, jira.Attachment{ID: raw.ID, Filename: raw.Filename, MimeType: raw.MimeType, Created: created})
	}

	return attachments
}

func checkRender(t *testing.T, lines []Line, images []ImageRef, width int) {
	t.Helper()

	for i, line := range lines {
		if line.Width() > width {
			t.Errorf("line %d is %d wide, limit %d: %q", i, line.Width(), width, line.Plain())
		}
	}

	for _, image := range images {
		if image.Index < 0 || image.Index >= len(lines) {
			t.Fatalf("image index %d outside %d lines", image.Index, len(lines))
		}

		plain := lines[image.Index].Plain()

		if !strings.ContainsAny(plain, "▣▤↗") {
			t.Errorf("image %+v points at %q, not a card", image, plain)
		}
	}
}

func assertGolden(t *testing.T, name string, lines []Line, images []ImageRef) {
	t.Helper()

	path := filepath.Join("testdata", name+".golden")
	got := goldenText(lines, images)

	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)

	if err != nil {
		t.Fatalf("%v (run go test ./internal/adf -update)", err)
	}

	if got != string(want) {
		t.Fatalf("%s differs from the golden file\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func goldenText(lines []Line, images []ImageRef) string {
	var text strings.Builder
	text.WriteString("-- text --\n")

	for _, line := range lines {
		text.WriteString(line.Plain() + "\n")
	}

	text.WriteString("-- styles --\n")

	for _, line := range lines {
		text.WriteString(styledLine(line) + "\n")
	}

	text.WriteString("-- images --\n")

	for _, image := range images {
		fmt.Fprintf(&text, "%+v\n", image)
	}

	return text.String()
}

func styledLine(line Line) string {
	var text strings.Builder
	previous := ""

	for _, span := range line.Spans {
		if span.Text == "" {
			continue
		}

		style := describe(span.Style)

		if style != previous {
			text.WriteString("‹" + style + "›")
			previous = style
		}

		text.WriteString(span.Text)
	}

	return text.String()
}

func describe(style lipgloss.Style) string {
	parts := []string{colorName(style.GetForeground(), "plain")}

	if background := colorName(style.GetBackground(), ""); background != "" {
		parts = append(parts, "on "+background)
	}

	flags := []struct {
		on   bool
		name string
	}{
		{style.GetBold(), "bold"},
		{style.GetItalic(), "italic"},
		{style.GetUnderline(), "underline"},
		{style.GetStrikethrough(), "strike"},
	}

	for _, attribute := range flags {
		if attribute.on {
			parts = append(parts, attribute.name)
		}
	}

	return strings.Join(parts, " ")
}

func colorName(c color.Color, none string) string {
	if _, ok := c.(lipgloss.NoColor); ok || c == nil {
		return none
	}

	r, g, b, _ := c.RGBA()
	hex := fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)

	if name, ok := paletteNames[hex]; ok {
		return name
	}

	return hex
}
