package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
)

const setupBoxWidth = 85

type styles struct {
	palette  theme.Palette
	title    lipgloss.Style
	text     lipgloss.Style
	subtext  lipgloss.Style
	dim      lipgloss.Style
	accent   lipgloss.Style
	blue     lipgloss.Style
	errText  lipgloss.Style
	green    lipgloss.Style
	yellow   lipgloss.Style
	peach    lipgloss.Style
	teal     lipgloss.Style
	divider  lipgloss.Style
	banner   lipgloss.Style
	setupBox lipgloss.Style
	preview  lipgloss.Style
	overlay  lipgloss.Style
	backdrop lipgloss.Style
	adf      adf.Styles
}

func newStyles(palette theme.Palette) styles {
	return styles{
		palette: palette,
		title:   fg(palette.Blue).Bold(true),
		text:    fg(palette.Text),
		subtext: fg(palette.Subtext),
		dim:     fg(palette.Dim),
		accent:  fg(palette.Accent),
		blue:    fg(palette.Blue),
		errText: fg(palette.Red),
		green:   fg(palette.Green),
		yellow:  fg(palette.Yellow),
		peach:   fg(palette.Peach),
		teal:    fg(palette.Teal),
		divider: fg(palette.Selection),
		banner:  fg(palette.Red).Background(palette.ErrorBg),
		setupBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(palette.Red).
			Padding(1, 2),
		preview: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, false, true).
			BorderForeground(palette.Selection).
			PaddingLeft(1),
		overlay: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder(), false, true, true, true).
			BorderForeground(palette.Blue).
			Padding(1, 2),
		backdrop: fg(palette.Border),
		adf:      newADFStyles(palette),
	}
}

func newADFStyles(palette theme.Palette) adf.Styles {
	return adf.Styles{
		Text:      fg(palette.Text),
		Dim:       fg(palette.Dim),
		Heading:   fg(palette.Mauve).Bold(true),
		Code:      fg(palette.Peach),
		CodeBlock: fg(palette.Peach).Background(palette.Mantle),
		Bar:       fg(palette.Border),
		Quote:     fg(palette.Subtext),
		Link:      fg(palette.Blue).Underline(true),
		Accent:    fg(palette.Blue),
		Checked:   fg(palette.Green),
		Unchecked: fg(palette.Dim),
		Lozenge:   fg(palette.Text).Background(palette.Selection).Bold(true),
		Card:      fg(palette.Text).Background(palette.Selection),
		CardIcon:  fg(palette.Blue).Background(palette.Selection),
	}
}

func fg(c color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c)
}

func (s styles) toast(kind toastKind) lipgloss.Style {
	switch kind {
	case toastSuccess:
		return s.green
	case toastWarning:
		return s.yellow
	case toastError:
		return s.errText
	}

	return s.accent
}

func (s styles) category(category jira.Category) lipgloss.Style {
	switch category {
	case jira.CategoryProgress:
		return s.blue
	case jira.CategoryDone:
		return s.green
	}

	return s.subtext
}

func (s styles) priority(priority *jira.Priority) (string, lipgloss.Style) {
	if priority == nil {
		return "", s.dim
	}

	switch priority.Level {
	case jira.PriorityHighest:
		return "⇈ " + priority.Name, s.errText
	case jira.PriorityHigh:
		return "↑ " + priority.Name, s.peach
	case jira.PriorityMedium:
		return "= " + priority.Name, s.yellow
	case jira.PriorityLow:
		return "↓ " + priority.Name, s.blue
	case jira.PriorityLowest:
		return "⇊ " + priority.Name, s.dim
	}

	return priority.Name, s.dim
}
