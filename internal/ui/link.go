package ui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/herdr"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	linkOrigin       = "↩ opened from a link"
	linkBackText     = "esc back to list"
	linkUnrecognised = "✗ Ticket link not recognised: "
	foreignSiteText  = "Ticket is on another Jira site ("
)

type LinkRequest struct {
	URL      string
	FromPane string
}

func (m *Model) waitForLink() tea.Cmd {
	links := m.links

	if links == nil {
		return nil
	}

	return func() tea.Msg {
		link, ok := <-links

		if !ok {
			return nil
		}

		return link
	}
}

func (m *Model) handleLink(link LinkRequest) tea.Cmd {
	return tea.Batch(m.followLink(link), m.waitForLink())
}

func (m *Model) followLink(link LinkRequest) tea.Cmd {
	link = LinkRequest{URL: plainText(link.URL), FromPane: plainText(link.FromPane)}

	if link.URL == "" {
		return nil
	}

	if !m.connected() || m.failure != nil {
		m.pendingLink = &link

		return nil
	}

	return m.openLink(link)
}

func (m *Model) openPendingLink() tea.Cmd {
	if m.pendingLink == nil {
		return nil
	}

	link := *m.pendingLink
	m.pendingLink = nil

	return m.openLink(link)
}

func (m *Model) openLink(link LinkRequest) tea.Cmd {
	ticket, err := herdr.ParseTicketURL(m.session.Site, link.URL)

	switch {
	case err != nil:
		m.toast = toast{text: linkUnrecognised + link.URL, kind: toastError}

		return nil
	case ticket.Foreign:
		m.toast = toast{text: foreignSiteText + ticket.Host + ")", kind: toastWarning}

		return nil
	}

	m.closeOverlays()
	cmd := m.openDetail(m.linkRow(ticket.Key))
	m.detail.fromLink = true
	m.detail.fromPane = link.FromPane

	return cmd
}

func (m *Model) linkRow(key string) jira.Issue {
	if index := indexOfKey(m.list.issues, key); index >= 0 {
		return m.list.issues[index]
	}

	return jira.Issue{Key: key}
}

func (m *Model) renderBreadcrumb() string {
	origin := linkOrigin

	if m.detail.fromPane != "" {
		origin += " in pane " + m.detail.fromPane
	}

	line := m.styles.dim.Render(origin+dotSeparator) + m.styles.blue.Render(linkBackText)

	return lipgloss.NewStyle().MaxWidth(m.width).Render(line)
}

func plainText(text string) string {
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, text)

	return strings.TrimSpace(clean)
}
