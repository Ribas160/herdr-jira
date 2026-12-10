package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const copiedText = "copied "

func (m *Model) selectedTicket() (jira.Issue, bool) {
	row, ok := m.list.selectedIssue()

	return row, ok && m.connected()
}

func (m *Model) openSelectedInBrowser() tea.Cmd {
	row, ok := m.selectedTicket()

	if !ok {
		return nil
	}

	return m.openTicketInBrowser(row.Key)
}

func (m *Model) copySelectedURL() tea.Cmd {
	row, ok := m.selectedTicket()

	if !ok {
		return nil
	}

	return m.copyTicketURL(row.Key)
}

func (m *Model) openDetailInBrowser() tea.Cmd {
	if m.detail.section == sectionAttachments {
		if attachment, ok := m.selectedAttachment(); ok {
			return m.openExternally(attachmentRef(attachment), images.Browser)
		}
	}

	return m.openTicketInBrowser(m.detail.key)
}

func (m *Model) copyTicketURL(key string) tea.Cmd {
	url := m.ticketURL(key)
	m.toast = toast{text: copiedText + url}

	return tea.SetClipboard(url)
}
