package adf

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

type piece struct {
	span      Span
	lineBreak bool
}

type inlineBuilder struct {
	styles   Styles
	base     lipgloss.Style
	pieces   []piece
	href     string
	linkText string
}

func (r renderer) pieces(nodes []Node, base lipgloss.Style) []piece {
	b := inlineBuilder{styles: r.styles, base: base}

	for _, node := range nodes {
		b.add(node)
	}

	b.closeLink()

	return b.pieces
}

func (b *inlineBuilder) add(node Node) {
	href := linkHref(node.Marks)

	if href != b.href {
		b.closeLink()
		b.href = href
	}

	switch node.Type {
	case "text":
		b.text(node.Text, b.markStyle(node.Marks))
		b.linkText += node.Text
	case "hardBreak":
		b.pieces = append(b.pieces, piece{lineBreak: true})
	case "mention":
		b.text(mentionText(node), b.styles.Accent.Inherit(b.base))
	case "emoji":
		b.text(emojiText(node), b.base)
	case "inlineCard":
		b.text(node.attrString("url"), b.styles.Accent.Inherit(b.base))
	case "date":
		b.text(dateText(node), b.base)
	case "status":
		b.text(strings.ToUpper(node.attrString("text")), b.styles.Lozenge)
	default:
		b.text(plainText(node), b.base)
	}
}

func (b *inlineBuilder) text(text string, style lipgloss.Style) {
	if text == "" {
		return
	}

	b.pieces = append(b.pieces, piece{span: Span{Text: text, Style: style}})
}

func (b *inlineBuilder) closeLink() {
	url := displayURL(b.href)
	shown := strings.TrimSpace(b.linkText)

	if b.href != "" && shown != url && shown != b.href {
		b.text(" ", b.base)
		b.text(url, b.styles.Dim)
	}

	b.href = ""
	b.linkText = ""
}

func (b *inlineBuilder) markStyle(marks []Mark) lipgloss.Style {
	style := b.base

	for _, mark := range marks {
		style = applyMark(b.styles, mark.Type, style)
	}

	return style
}

func applyMark(styles Styles, mark string, style lipgloss.Style) lipgloss.Style {
	switch mark {
	case "strong":
		return style.Bold(true)
	case "em":
		return style.Italic(true)
	case "underline":
		return style.Underline(true)
	case "strike":
		return style.Strikethrough(true)
	case "code":
		return styles.Code.Inherit(style)
	case "link":
		return styles.Link.Inherit(style)
	}

	return style
}

func displayURL(href string) string {
	url := strings.TrimPrefix(strings.TrimPrefix(href, "https://"), "http://")

	return strings.TrimSuffix(url, "/")
}

func mentionText(node Node) string {
	name := strings.TrimPrefix(node.attrString("text"), "@")

	if name == "" {
		name = "user"
	}

	return "@" + name
}

func emojiText(node Node) string {
	if name := node.attrString("shortName"); name != "" {
		return name
	}

	return node.attrString("text")
}

func dateText(node Node) string {
	millis, ok := node.attrInt("timestamp")

	if !ok {
		return node.attrString("timestamp")
	}

	return time.UnixMilli(int64(millis)).UTC().Format(time.DateOnly)
}

func blank(pieces []piece) bool {
	for _, p := range pieces {
		if strings.TrimSpace(p.span.Text) != "" {
			return false
		}
	}

	return true
}
