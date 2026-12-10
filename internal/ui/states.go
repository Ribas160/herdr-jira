package ui

import (
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/herdr"
)

const (
	skeletonFadeAlpha    = 0.6
	alreadyRunningTitle  = herdr.PluginID + " is already running"
	alreadyRunningText   = "Another " + herdr.PluginID + " pane is open in this workspace."
	alreadyRunningAction = "any key closes this pane"
	alreadyRunningHint   = "any key close"
	refreshFailedText    = "✗ Refresh failed: "
	showingListText      = ". Showing the list from "
)

var skeletonWidths = [][2]int{{62, 38}, {70, 44}, {55, 30}, {66, 40}, {58, 35}, {64, 42}}

func (m *Model) noteRateLimit(wait time.Duration) {
	m.rateLimit.set(m.now().Add(wait))
}

func (m *Model) rateLimitStatus() (string, bool) {
	remaining := m.rateLimit.remaining(m.now())

	if remaining <= 0 {
		return "", false
	}

	seconds := int(math.Ceil(remaining.Seconds()))

	return m.styles.yellow.Render(fmt.Sprintf("Jira rate limit · retrying in %ds", seconds)), true
}

func (m *Model) renderLoading(height int) string {
	lines := []string{rowIndent + m.spinnerText(" Loading tickets · "+m.filter.Line()), ""}
	solid := lipgloss.NewStyle().Background(m.styles.palette.Selection)
	faded := lipgloss.NewStyle().Background(blend(m.styles.palette.Panel, m.styles.palette.Selection, skeletonFadeAlpha))

	for _, widths := range skeletonWidths {
		lines = append(lines,
			rowIndent+solid.Render(strings.Repeat(" ", m.skeletonWidth(widths[0]))),
			rowIndent+faded.Render(strings.Repeat(" ", m.skeletonWidth(widths[1]))),
			"",
		)
	}

	return strings.Join(lines[:min(len(lines), height)], "\n")
}

func (m *Model) skeletonWidth(percent int) int {
	return max((m.width-rowIndentWidth)*percent/100, 1)
}

func (m *Model) renderEmpty(height int) string {
	lines := []string{
		m.styles.text.Bold(true).Render("No tickets"),
		m.styles.dim.Render("Nothing matches: " + m.filter.Line()),
	}

	if outside, ok := m.keyOutsideLine(); ok {
		lines = append(lines, m.styles.dim.Render(outside))
	}

	lines = append(lines, m.styles.blue.Render(m.emptyActions()))

	return m.centred(height, lines)
}

func (m *Model) emptyActions() string {
	actions := m.keys.emptyActions()

	if strings.TrimSpace(m.filter.Text) == "" {
		return actions
	}

	return actions + dotSeparator + hintText(m.keys.clearSearch)
}

func (m *Model) renderRefreshBanner() string {
	text := refreshFailedText + errorReason(m.list.refreshErr, m.session.Site) + showingListText + longAge(m.now().Sub(m.list.updatedAt)) + " ago."

	return m.errorBanner(text)
}

func (m *Model) renderAlreadyRunning(height int) string {
	return m.centred(height, []string{
		m.styles.text.Bold(true).Render(alreadyRunningTitle),
		m.styles.dim.Render(alreadyRunningText),
		m.styles.blue.Render(alreadyRunningAction),
	})
}

func (m *Model) centred(height int, lines []string) string {
	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, lines...))
}

func blend(base, over color.Color, alpha float64) color.Color {
	br, bg, bb, _ := base.RGBA()
	or, og, ob, _ := over.RGBA()

	return color.RGBA{
		R: mixChannel(br, or, alpha),
		G: mixChannel(bg, og, alpha),
		B: mixChannel(bb, ob, alpha),
		A: 0xff,
	}
}

func mixChannel(base, over uint32, alpha float64) uint8 {
	mixed := float64(base>>8)*(1-alpha) + float64(over>>8)*alpha

	return uint8(math.Round(mixed))
}
