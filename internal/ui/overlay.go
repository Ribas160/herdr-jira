package ui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
)

var ansiSequence = regexp.MustCompile(`\x1b\[[0-9;:]*[A-Za-z]`)

func (s styles) titledBox(title, content string, width int) string {
	border := s.overlay.GetBorderStyle()
	label := "─ " + title + " "
	fill := max(width-lipgloss.Width(border.TopLeft+label+border.TopRight), 0)
	edge := s.blue.Render(border.TopLeft+"─ ") + s.blue.Bold(true).Render(title) +
		s.blue.Render(" "+strings.Repeat(border.Top, fill)+border.TopRight)

	return edge + "\n" + s.overlay.Width(width).Render(content)
}

func (m *Model) overlay(background, box string) string {
	height := lipgloss.Height(background)
	box = lipgloss.NewStyle().MaxHeight(height).Render(box)
	backdrop := m.styles.backdrop.Render(stripANSI(background))
	x := max((m.width-lipgloss.Width(box))/2, 0)
	y := max((height-lipgloss.Height(box))/2, 0)

	return lipgloss.NewCompositor(lipgloss.NewLayer(backdrop), lipgloss.NewLayer(box).X(x).Y(y).Z(1)).Render()
}

func stripANSI(text string) string {
	return ansiSequence.ReplaceAllString(text, "")
}
