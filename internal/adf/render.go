package adf

import (
	"bytes"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	barGlyph       = "▏"
	ruleGlyph      = "─"
	bulletMarker   = "• "
	expandMarker   = "▾ "
	taskIndent     = 4
	expandIndent   = 2
	unreadableText = "(this text could not be read)"
)

type Styles struct {
	Text      lipgloss.Style
	Dim       lipgloss.Style
	Heading   lipgloss.Style
	Code      lipgloss.Style
	CodeBlock lipgloss.Style
	Bar       lipgloss.Style
	Quote     lipgloss.Style
	Link      lipgloss.Style
	Accent    lipgloss.Style
	Checked   lipgloss.Style
	Unchecked lipgloss.Style
	Lozenge   lipgloss.Style
	Card      lipgloss.Style
	CardIcon  lipgloss.Style
}

type Span struct {
	Text  string
	Style lipgloss.Style
}

type Line struct {
	Spans []Span
}

type ImageRef struct {
	Index        int
	AttachmentID string
	Name         string
	MimeType     string
	Width        int
	Height       int
	ExternalURL  string
}

type renderer struct {
	attachments []jira.Attachment
	mediaIDs    map[string]string
	styles      Styles
}

type frame struct {
	width int
	base  lipgloss.Style
}

type output struct {
	lines  []Line
	images []ImageRef
}

func Render(doc json.RawMessage, attachments []jira.Attachment, mediaIDs map[string]string, width int, styles Styles) ([]Line, []ImageRef) {
	trimmed := bytes.TrimSpace(doc)

	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}

	width = max(width, 1)
	root, err := Parse(trimmed)

	if err != nil {
		return []Line{{Spans: []Span{{Text: Truncate(unreadableText, width), Style: styles.Dim}}}}, nil
	}

	r := renderer{attachments: attachments, mediaIDs: mediaIDs, styles: styles}
	out := r.blocks(root.Content, frame{width: width, base: styles.Text})

	return out.lines, out.images
}

func (l Line) Plain() string {
	var text strings.Builder

	for _, span := range l.Spans {
		text.WriteString(span.Text)
	}

	return text.String()
}

func (l Line) Width() int {
	return lipgloss.Width(l.Plain())
}

func (o *output) append(other output) {
	offset := len(o.lines)

	for _, image := range other.images {
		image.Index += offset
		o.images = append(o.images, image)
	}

	o.lines = append(o.lines, other.lines...)
}

func (o *output) addLine(spans ...Span) {
	o.lines = append(o.lines, Line{Spans: spans})
}

func (o *output) addImage(line Line, ref ImageRef) {
	ref.Index = len(o.lines)
	o.images = append(o.images, ref)
	o.lines = append(o.lines, line)
}

func (f frame) narrower(by int) frame {
	return frame{width: max(f.width-by, 1), base: f.base}
}

func (r renderer) blocks(nodes []Node, f frame) output {
	var out output
	var inline []Node

	for _, node := range nodes {
		if isInline(node.Type) {
			inline = append(inline, node)

			continue
		}

		out.append(r.paragraph(inline, f))
		inline = nil
		out.append(r.block(node, f))
	}

	out.append(r.paragraph(inline, f))

	return out
}

func (r renderer) block(node Node, f frame) output {
	switch node.Type {
	case "paragraph":
		return r.paragraphBlock(node, f)
	case "heading":
		return r.heading(node, f)
	case "bulletList", "orderedList":
		return r.list(node, f)
	case "taskList":
		return r.taskList(node, f)
	case "codeBlock":
		return r.codeBlock(node, f)
	case "blockquote", "panel":
		return r.quote(node, f)
	case "rule":
		return r.rule(f)
	case "table":
		return r.table(node, f)
	case "mediaSingle", "mediaGroup":
		return r.mediaBlock(node, f)
	case "media":
		return r.media(node, f)
	case "expand", "nestedExpand":
		return r.expand(node, f)
	case "blockCard", "embedCard":
		return r.inlineText([]Node{{Type: "inlineCard", Attrs: node.Attrs}}, f)
	}

	return r.unknown(node, f)
}

func (r renderer) unknown(node Node, f frame) output {
	if len(node.Content) > 0 {
		return r.blocks(node.Content, f)
	}

	text := plainText(node)

	if text == "" {
		return output{}
	}

	return r.inlineText([]Node{{Type: "text", Text: text}}, f)
}

func (r renderer) paragraphBlock(node Node, f frame) output {
	out := r.paragraph(node.Content, f)

	if len(out.lines) == 0 {
		out.addLine()
	}

	return out
}

func (r renderer) paragraph(nodes []Node, f frame) output {
	var out output
	var segment []Node

	for _, node := range nodes {
		if node.Type != "mediaInline" {
			segment = append(segment, node)

			continue
		}

		out.append(r.inlineText(segment, f))
		segment = nil
		out.append(r.media(node, f))
	}

	out.append(r.inlineText(segment, f))

	return out
}

func (r renderer) inlineText(nodes []Node, f frame) output {
	pieces := r.pieces(nodes, f.base)

	if blank(pieces) {
		return output{}
	}

	return output{lines: wrap(pieces, f.width)}
}

func (r renderer) heading(node Node, f frame) output {
	level, _ := node.attrInt("level")
	style := r.styles.Heading.Inherit(f.base)
	prefix := piece{span: Span{Text: strings.Repeat("#", min(max(level, 1), 6)) + " ", Style: style}}
	pieces := append([]piece{prefix}, r.pieces(node.Content, style)...)

	return output{lines: wrap(pieces, f.width)}
}

func (r renderer) list(node Node, f frame) output {
	markers := listMarkers(node)
	markerWidth := 0

	for _, marker := range markers {
		markerWidth = max(markerWidth, lipgloss.Width(marker))
	}

	var out output

	for i, item := range node.Content {
		child := r.blocks(itemContent(item), f.narrower(markerWidth))
		marker := []Span{{Text: PadRight(markers[i], markerWidth), Style: r.styles.Dim}}
		out.append(prefixed(child, marker, indent(markerWidth, f.base)))
	}

	return out
}

func listMarkers(node Node) []string {
	markers := make([]string, 0, len(node.Content))
	start, ok := node.attrInt("order")

	if !ok {
		start = 1
	}

	for i := range node.Content {
		if node.Type == "orderedList" {
			markers = append(markers, strconv.Itoa(start+i)+". ")

			continue
		}

		markers = append(markers, bulletMarker)
	}

	return markers
}

func itemContent(item Node) []Node {
	if item.Type == "listItem" || item.Type == "taskItem" {
		return item.Content
	}

	return []Node{item}
}

func (r renderer) taskList(node Node, f frame) output {
	var out output

	for _, item := range node.Content {
		child := r.blocks(itemContent(item), f.narrower(taskIndent))
		out.append(prefixed(child, r.taskMarker(item, f.base), indent(taskIndent, f.base)))
	}

	return out
}

func (r renderer) taskMarker(item Node, base lipgloss.Style) []Span {
	if item.Type != "taskItem" {
		return indent(taskIndent, base)
	}

	if item.attrString("state") == "DONE" {
		return []Span{{Text: "[x] ", Style: r.styles.Checked}}
	}

	return []Span{{Text: "[ ] ", Style: r.styles.Unchecked}}
}

func (r renderer) codeBlock(node Node, f frame) output {
	code := strings.TrimSuffix(strings.ReplaceAll(childText(node), "\t", "    "), "\n")
	codeWidth := max(f.width-1, 1)

	var out output

	for _, line := range strings.Split(code, "\n") {
		for _, chunk := range chunks(line, codeWidth) {
			out.addLine(Span{Text: barGlyph, Style: r.styles.Bar}, Span{Text: PadRight(chunk, codeWidth), Style: r.styles.CodeBlock})
		}
	}

	return out
}

func childText(node Node) string {
	var text strings.Builder

	for _, child := range node.Content {
		text.WriteString(child.Text)
	}

	return text.String()
}

func (r renderer) quote(node Node, f frame) output {
	child := r.blocks(node.Content, frame{width: max(f.width-1, 1), base: r.styles.Quote})
	bar := []Span{{Text: barGlyph, Style: r.styles.Bar}}

	return prefixed(child, bar, bar)
}

func (r renderer) rule(f frame) output {
	var out output
	out.addLine(Span{Text: strings.Repeat(ruleGlyph, f.width), Style: r.styles.Bar})

	return out
}

func (r renderer) expand(node Node, f frame) output {
	title := expandMarker + node.attrString("title")
	out := r.inlineText([]Node{{Type: "text", Text: title}}, frame{width: f.width, base: f.base.Bold(true)})
	child := r.blocks(node.Content, f.narrower(expandIndent))
	out.append(prefixed(child, indent(expandIndent, f.base), indent(expandIndent, f.base)))

	return out
}

func prefixed(out output, first, rest []Span) output {
	if len(out.lines) == 0 {
		out.addLine()
	}

	for i := range out.lines {
		prefix := rest

		if i == 0 {
			prefix = first
		}

		out.lines[i].Spans = append(slices.Clone(prefix), out.lines[i].Spans...)
	}

	return out
}

func indent(width int, style lipgloss.Style) []Span {
	return []Span{{Text: strings.Repeat(" ", width), Style: style}}
}
