package adf

import (
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"
)

type token struct {
	spans     []Span
	width     int
	space     bool
	lineBreak bool
}

type wrapper struct {
	width      int
	lines      []Line
	line       []Span
	used       int
	space      []Span
	spaceWidth int
}

func wrap(pieces []piece, width int) []Line {
	w := wrapper{width: max(width, 1)}

	for _, t := range tokenize(pieces) {
		switch {
		case t.lineBreak:
			w.newLine()
		case t.space:
			w.space = append(w.space, t.spans...)
			w.spaceWidth += t.width
		default:
			w.addWord(t)
		}
	}

	if len(w.line) > 0 {
		w.newLine()
	}

	return w.lines
}

func tokenize(pieces []piece) []token {
	var tokens []token

	for _, p := range pieces {
		if p.lineBreak {
			tokens = append(tokens, token{lineBreak: true})

			continue
		}

		for _, run := range splitRuns(p.span.Text) {
			tokens = appendRun(tokens, Span{Text: run, Style: p.span.Style})
		}
	}

	return tokens
}

func appendRun(tokens []token, span Span) []token {
	space := strings.TrimSpace(span.Text) == ""

	if space {
		span.Text = strings.Repeat(" ", len([]rune(span.Text)))
	}

	width := lipgloss.Width(span.Text)
	last := len(tokens) - 1

	if last >= 0 && !tokens[last].lineBreak && tokens[last].space == space {
		tokens[last].spans = append(tokens[last].spans, span)
		tokens[last].width += width

		return tokens
	}

	return append(tokens, token{spans: []Span{span}, width: width, space: space})
}

func splitRuns(text string) []string {
	var runs []string
	start := 0
	runes := []rune(text)

	for i := 1; i <= len(runes); i++ {
		if i < len(runes) && unicode.IsSpace(runes[i]) == unicode.IsSpace(runes[start]) {
			continue
		}

		runs = append(runs, string(runes[start:i]))
		start = i
	}

	return runs
}

func (w *wrapper) addWord(t token) {
	if w.used > 0 && w.used+w.spaceWidth+t.width > w.width {
		w.newLine()
	}

	if w.used > 0 {
		w.line = append(w.line, w.space...)
		w.used += w.spaceWidth
	}

	w.space = nil
	w.spaceWidth = 0
	spans := t.spans
	width := t.width

	for width > w.width-w.used {
		head, tail := splitSpans(spans, w.width-w.used)
		w.line = append(w.line, head...)
		w.newLine()
		spans = tail
		width = spansWidth(tail)
	}

	w.line = append(w.line, spans...)
	w.used += width
}

func (w *wrapper) newLine() {
	w.lines = append(w.lines, Line{Spans: w.line})
	w.line = nil
	w.used = 0
	w.space = nil
	w.spaceWidth = 0
}

func splitSpans(spans []Span, width int) ([]Span, []Span) {
	var head []Span

	for i, span := range spans {
		spanWidth := lipgloss.Width(span.Text)

		if spanWidth <= width {
			head = append(head, span)
			width -= spanWidth

			continue
		}

		front, back := cutWidth(span.Text, width, len(head) == 0)

		if front != "" {
			head = append(head, Span{Text: front, Style: span.Style})
		}

		tail := append([]Span{{Text: back, Style: span.Style}}, spans[i+1:]...)

		return head, tail
	}

	return head, nil
}

func cutWidth(text string, width int, atLeastOne bool) (string, string) {
	used := 0
	runes := []rune(text)

	for i, r := range runes {
		runeWidth := lipgloss.Width(string(r))

		if used+runeWidth > width && (i > 0 || !atLeastOne) {
			return string(runes[:i]), string(runes[i:])
		}

		used += runeWidth
	}

	return text, ""
}

func chunks(text string, width int) []string {
	parts := []string{}

	for {
		head, tail := cutWidth(text, width, true)
		parts = append(parts, head)

		if tail == "" {
			return parts
		}

		text = tail
	}
}

func spansWidth(spans []Span) int {
	width := 0

	for _, span := range spans {
		width += lipgloss.Width(span.Text)
	}

	return width
}

func PadRight(text string, width int) string {
	return text + strings.Repeat(" ", max(width-lipgloss.Width(text), 0))
}

func Truncate(text string, width int) string {
	if lipgloss.Width(text) <= width {
		return text
	}

	if width <= 0 {
		return ""
	}

	head, _ := cutWidth(text, width-1, false)

	return head + "…"
}
