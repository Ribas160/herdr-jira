package adf

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	columnSeparator = " │ "
	headerSeparator = "─┼─"
)

func (r renderer) table(node Node, f frame) output {
	rows := tableRows(node)
	columns := 0

	for _, row := range rows {
		columns = max(columns, len(row))
	}

	if columns == 0 {
		return output{}
	}

	separatorWidth := lipgloss.Width(columnSeparator)
	columns = min(columns, max((f.width+separatorWidth)/(1+separatorWidth), 1))
	rows = keepColumns(rows, columns)
	available := f.width - separatorWidth*(columns-1)
	widths := columnWidths(r.naturalWidths(rows, columns, f), available)

	var out output

	for i, row := range rows {
		out.append(r.tableRow(row, widths, f))

		if i == 0 && isHeaderRow(row) {
			out.addLine(r.headerRule(widths))
		}
	}

	return out
}

func tableRows(node Node) [][]Node {
	rows := make([][]Node, 0, len(node.Content))

	for _, row := range node.Content {
		rows = append(rows, row.Content)
	}

	return rows
}

func keepColumns(rows [][]Node, columns int) [][]Node {
	kept := make([][]Node, 0, len(rows))

	for _, row := range rows {
		kept = append(kept, row[:min(len(row), columns)])
	}

	return kept
}

func isHeaderRow(row []Node) bool {
	if len(row) == 0 {
		return false
	}

	for _, cell := range row {
		if cell.Type != "tableHeader" {
			return false
		}
	}

	return true
}

func (r renderer) naturalWidths(rows [][]Node, columns int, f frame) []int {
	widths := make([]int, columns)

	for i := range widths {
		widths[i] = 1
	}

	for _, row := range rows {
		for j, cell := range row {
			for _, line := range r.cell(cell, f.width, f).lines {
				widths[j] = max(widths[j], line.Width())
			}
		}
	}

	return widths
}

func columnWidths(natural []int, available int) []int {
	widths := slices.Clone(natural)
	total := 0

	for _, width := range widths {
		total += width
	}

	for total > available {
		widest := 0

		for i, width := range widths {
			if width > widths[widest] {
				widest = i
			}
		}

		if widths[widest] <= 1 {
			return widths
		}

		widths[widest]--
		total--
	}

	return widths
}

func (r renderer) cell(cell Node, width int, f frame) output {
	base := f.base

	if cell.Type == "tableHeader" {
		base = base.Bold(true)
	}

	return r.blocks(cell.Content, frame{width: width, base: base})
}

func (r renderer) tableRow(row []Node, widths []int, f frame) output {
	cells := make([]output, len(widths))
	height := 1

	for j := range widths {
		if j < len(row) {
			cells[j] = r.cell(row[j], widths[j], f)
		}

		height = max(height, len(cells[j].lines))
	}

	var out output

	for i := range height {
		out.addLine(r.rowLine(cells, widths, i, f)...)
	}

	for _, cell := range cells {
		out.images = append(out.images, cell.images...)
	}

	return out
}

func (r renderer) rowLine(cells []output, widths []int, index int, f frame) []Span {
	var spans []Span

	for j, cell := range cells {
		if j > 0 {
			spans = append(spans, Span{Text: columnSeparator, Style: r.styles.Bar})
		}

		width := 0

		if index < len(cell.lines) {
			spans = append(spans, cell.lines[index].Spans...)
			width = cell.lines[index].Width()
		}

		if width < widths[j] {
			spans = append(spans, Span{Text: strings.Repeat(" ", widths[j]-width), Style: f.base})
		}
	}

	return spans
}

func (r renderer) headerRule(widths []int) Span {
	parts := make([]string, 0, len(widths))

	for _, width := range widths {
		parts = append(parts, strings.Repeat(ruleGlyph, width))
	}

	return Span{Text: strings.Join(parts, headerSeparator), Style: r.styles.Bar}
}
