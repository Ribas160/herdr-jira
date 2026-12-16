package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/adf"
	"github.com/Ribas160/herdr-jira/internal/filter"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	appTitle         = "Jira"
	dotSeparator     = " · "
	missingValue     = "–"
	unassignedText   = "Unassigned"
	loadingText      = " Loading "
	couldNotLoadText = "✗ Couldn't load "
	titleGap         = "  "
	summaryGap       = "  "
)

func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.Images = m.screenImages()

	return view
}

func (m *Model) render() string {
	bodyHeight := m.bodyHeight()
	body := lipgloss.NewStyle().Height(bodyHeight).MaxHeight(bodyHeight).Render(m.renderBody(bodyHeight))

	if m.screen == screenList || m.screen == screenDetail {
		body = m.withOverlay(body)
	}

	return lipgloss.JoinVertical(lipgloss.Left, m.renderHeader(), body, m.renderBottom())
}

func (m *Model) withOverlay(body string) string {
	switch {
	case m.helpOpen:
		return m.overlay(body, m.renderHelp())
	case m.picker != nil:
		return m.overlay(body, m.renderPicker())
	case m.filterForm != nil:
		return m.overlay(body, m.renderFilterForm())
	case m.sorting != nil:
		return m.overlay(body, m.renderSort())
	case m.transition != nil:
		return m.overlay(body, m.renderTransition())
	}

	return body
}

func (m *Model) bodyHeight() int {
	return max(m.height-lipgloss.Height(m.renderHeader())-lipgloss.Height(m.renderBottom()), 0)
}

func (m *Model) listAreaHeight() int {
	height := m.bodyHeight()

	if m.list.refreshErr != nil {
		height--
	}

	return max(height, 0)
}

func (m *Model) screenImages() []tea.Image {
	if m.transition != nil {
		return nil
	}

	if m.screen == screenViewer {
		return m.viewerImages()
	}

	return m.detailImages()
}

func (m *Model) renderHeader() string {
	switch m.screen {
	case screenDetail:
		return m.renderDetailHeader()
	case screenViewer:
		return m.renderViewerHeader()
	}

	title := m.spread(m.headerTitle(), m.headerStatus())

	if m.screen == screenSetup || m.screen == screenRunning {
		return title + "\n" + m.dividerLine(m.width)
	}

	return strings.Join([]string{title, m.searchLine(), m.summaryLine(), m.dividerLine(m.width)}, "\n")
}

func (m *Model) summaryLine() string {
	items := make([]string, 0, 4)

	for _, item := range m.filter.Summary() {
		items = append(items, m.summaryItem(item))
	}

	return m.spread(strings.Join(items, summaryGap), m.styles.blue.Render(m.keys.filterHints()))
}

func (m *Model) summaryItem(item filter.SummaryItem) string {
	if item.Search {
		return m.styles.peach.Render(item.Key + " " + item.Value)
	}

	return m.styles.dim.Render(item.Key) + " " + m.styles.text.Render(item.Value)
}

func (m *Model) headerTitle() string {
	title := m.styles.title.Render(appTitle)
	account := joinNonEmpty(dotSeparator, m.session.Site, m.me.DisplayName)

	if account == "" {
		return title
	}

	return title + titleGap + m.styles.dim.Render(account)
}

func (m *Model) headerStatus() string {
	if status, ok := m.rateLimitStatus(); ok && m.screen == screenList {
		return status
	}

	switch {
	case m.screen == screenRunning:
		return ""
	case m.screen == screenSetup:
		return m.styles.errText.Render("✗ " + m.setupNotice().headline)
	case !m.list.loaded:
		return m.spinnerText(" loading…")
	case m.list.refreshErr != nil:
		return m.styles.errText.Render("✗ refresh failed · data from " + shortAge(m.now().Sub(m.list.updatedAt)) + " ago")
	}

	icon := m.styles.dim.Render("↻")

	if m.requests.busy(slotList) {
		icon = m.spinner.View()
	}

	return icon + m.styles.dim.Render(fmt.Sprintf(" updated %s ago · every %ds", shortAge(m.now().Sub(m.list.updatedAt)), int(refreshInterval/time.Second)))
}

func (m *Model) renderBody(height int) string {
	switch {
	case m.screen == screenRunning:
		return m.renderAlreadyRunning(height)
	case m.screen == screenSetup:
		return m.renderSetup(height)
	case m.screen == screenDetail:
		return m.renderDetailBody(height)
	case m.screen == screenViewer:
		return m.renderViewerBody()
	case !m.list.loaded:
		return m.renderLoading(height)
	case m.list.refreshErr != nil:
		return m.renderRefreshBanner() + "\n" + m.renderListArea(m.listAreaHeight())
	case len(m.list.issues) == 0:
		return m.renderEmpty(height)
	}

	return m.renderListArea(height)
}

func (m *Model) renderListArea(height int) string {
	if !m.showPreview() {
		return m.renderList(m.width, height)
	}

	list := m.renderList(m.width-previewWidth-previewGap, height)

	return lipgloss.JoinHorizontal(lipgloss.Top, list, strings.Repeat(" ", previewGap), m.renderPreview(height))
}

func (m *Model) errorBanner(text string) string {
	retry := m.styles.text.Background(m.styles.palette.ErrorBg).Render(hintText(m.keys.retry) + " ")
	gap := max(m.width-lipgloss.Width(text)-lipgloss.Width(retry)-1, 1)

	return m.styles.banner.Render(" "+text+strings.Repeat(" ", gap)) + retry
}

func (m *Model) renderBottom() string {
	lines := make([]string, 0, 3)

	if m.toast.text != "" {
		lines = append(lines, m.styles.toast(m.toast.kind).Render(adf.Truncate(m.toast.text, m.width)))
	}

	hints := lipgloss.NewStyle().MaxWidth(m.width).Render(m.hintLine())

	return strings.Join(append(lines, m.dividerLine(m.width), hints), "\n")
}

func (m *Model) hintLine() string {
	switch {
	case m.screen == screenRunning:
		return m.styles.dim.Render(alreadyRunningHint)
	case m.screen == screenSetup:
		return renderHints(m.styles, m.keys.setupHints())
	case m.transition != nil:
		return m.transitionHintLine()
	case m.screen == screenDetail:
		return m.detailHintLine()
	case m.screen == screenViewer:
		return renderBackHints(m.styles, m.keys.back, m.keys.viewerHints())
	case m.helpOpen:
		return m.styles.blue.Render(hintText(m.keys.closeHelp))
	case m.searchFocused():
		return m.searchHintLine()
	case m.picker != nil:
		return m.pickerHintLine()
	case m.filterForm != nil:
		return m.filterFormHintLine()
	case m.sorting != nil:
		return m.sortHintLine()
	}

	return renderHints(m.styles, m.keys.listHints())
}

func (m *Model) dividerLine(width int) string {
	return m.styles.divider.Render(strings.Repeat("─", width))
}

func (m *Model) spread(left, right string) string {
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)

	return left + strings.Repeat(" ", gap) + right
}

func errorReason(err error, site string) string {
	switch {
	case errors.Is(err, jira.ErrTimeout):
		return fmt.Sprintf("Jira did not answer within %ds (%s)", int(jira.RequestTimeout/time.Second), site)
	case errors.Is(err, jira.ErrRateLimited):
		return "Jira rate limit (429 Too Many Requests)"
	case errors.Is(err, jira.ErrNetwork):
		return "Jira is unreachable (" + site + ")"
	case errors.Is(err, jira.ErrUnauthorized):
		return "Token rejected (401 Unauthorized)"
	case errors.Is(err, jira.ErrForbidden):
		return "Access denied (403 Forbidden)"
	}

	return err.Error()
}

func (m *Model) statusText(status jira.Status) string {
	return m.styles.category(status.Category).Render(statusLabel(status))
}

func statusLabel(status jira.Status) string {
	return "● " + status.Name
}

func userName(user *jira.User, fallback string) string {
	if user == nil {
		return fallback
	}

	return user.DisplayName
}

func projectLabel(project jira.Project) string {
	return strings.TrimSpace(project.Key + " " + project.Name)
}

func joinNonEmpty(separator string, values ...string) string {
	kept := make([]string, 0, len(values))

	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}

	return strings.Join(kept, separator)
}

func shortAge(d time.Duration) string {
	return age(d, "s", "m", "h", "d")
}

func longAge(d time.Duration) string {
	return age(d, " s", " min", " h", " d")
}

func age(d time.Duration, seconds, minutes, hours, days string) string {
	d = max(d, 0)

	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d%s", int(d/time.Second), seconds)
	case d < time.Hour:
		return fmt.Sprintf("%d%s", int(d/time.Minute), minutes)
	case d < 24*time.Hour:
		return fmt.Sprintf("%d%s", int(d/time.Hour), hours)
	}

	return fmt.Sprintf("%d%s", int(d/(24*time.Hour)), days)
}

func (m *Model) spinnerText(text string) string {
	return m.spinner.View() + m.styles.accent.Render(text)
}
