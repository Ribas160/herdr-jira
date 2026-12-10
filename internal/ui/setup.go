package ui

import (
	"errors"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Ribas160/herdr-jira/internal/config"
	"github.com/Ribas160/herdr-jira/internal/herdr"
	"github.com/Ribas160/herdr-jira/internal/jira"
)

const (
	emailPlaceholder      = "<your Atlassian email>"
	configPathPlaceholder = "<plugin config dir>/config.toml"
	binaryPlaceholder     = "<plugin dir>/bin/" + herdr.PluginID
	sampleSite            = "acme.atlassian.net"
	retryAsk              = "Press r to retry."
	tokenPage             = "Create a classic token at id.atlassian.com/manage-profile/security/api-tokens"
	tokenKind             = `("Create API token", not "Create API token with scopes")`
	boxMargin             = 2
)

var jiraErrors = []error{jira.ErrTimeout, jira.ErrNetwork}

type setupNotice struct {
	headline  string
	title     string
	text      string
	details   []string
	ask       string
	command   string
	tokenHelp bool
}

func (m *Model) setupNotice() setupNotice {
	err := m.failure

	switch {
	case errors.Is(err, config.ErrNotConfigured):
		return m.notConfiguredNotice()
	case errors.Is(err, jira.ErrNoToken):
		return m.tokenMissingNotice()
	case errors.Is(err, jira.ErrUnauthorized):
		return m.tokenRejectedNotice()
	case isJiraError(err):
		return m.unreachableNotice(err)
	}

	return setupNotice{headline: "setup failed", title: "Can't start " + herdr.PluginID, text: err.Error(), ask: retryAsk}
}

func (m *Model) notConfiguredNotice() setupNotice {
	return setupNotice{
		headline: "not configured",
		title:    "Jira site not configured",
		text:     herdr.PluginID + " takes the site and email from acli jira auth status, or from its config file:",
		details:  []string{m.configFilePath(), `site = "` + sampleSite + `"`, `email = "` + emailPlaceholder + `"`},
		ask:      "Log in with acli jira auth login or create the file, then press r here:",
	}
}

func (m *Model) tokenMissingNotice() setupNotice {
	return setupNotice{
		headline:  "no token",
		title:     "Jira token not found",
		text:      herdr.PluginID + " reads your Atlassian API token from the system keyring (service " + jira.TokenService + ", account = your Atlassian email).",
		ask:       "Store it from any shell pane, then press r here:",
		command:   m.loginCommand(),
		tokenHelp: true,
	}
}

func (m *Model) tokenRejectedNotice() setupNotice {
	return setupNotice{
		headline:  "token rejected",
		title:     "Can't reach Jira",
		text:      "Token rejected for " + m.session.Site + " (401 Unauthorized).",
		ask:       "Create a new token, store it again, then press r here:",
		command:   m.loginCommand(),
		tokenHelp: true,
	}
}

func (m *Model) unreachableNotice(err error) setupNotice {
	text := errorReason(err, m.session.Site) + "."

	if errors.Is(err, jira.ErrRateLimited) {
		text = errorReason(err, m.session.Site) + " on " + m.session.Site + "."
	}

	return setupNotice{headline: "can't reach Jira", title: "Can't reach Jira", text: text, ask: retryAsk}
}

func (m *Model) emailText() string {
	if m.session.Email == "" {
		return emailPlaceholder
	}

	return m.session.Email
}

func (m *Model) loginCommand() string {
	return m.binaryText() + " --email " + m.emailText() + " login"
}

func (m *Model) binaryText() string {
	if m.binary == "" {
		return binaryPlaceholder
	}

	if strings.ContainsAny(m.binary, " \t") {
		return `"` + m.binary + `"`
	}

	return m.binary
}

func (m *Model) configFilePath() string {
	if m.configPath == "" {
		return configPathPlaceholder
	}

	return m.configPath
}

func (m *Model) renderSetup(height int) string {
	notice := m.setupNotice()
	lines := []string{m.styles.text.Bold(true).Render(notice.title), m.styles.subtext.Render(notice.text)}
	lines = append(lines, styledLines(m.styles.peach, notice.details)...)
	lines = append(lines, m.styles.subtext.Render(notice.ask))

	if notice.command != "" {
		lines = append(lines, m.styles.peach.Render(notice.command))
	}

	if notice.tokenHelp {
		lines = append(lines, m.styles.dim.Render(tokenPage), m.styles.dim.Render(tokenKind))
	}

	width := max(min(setupBoxWidth, m.width-boxMargin), 0)
	box := m.styles.setupBox.Width(width).Render(strings.Join(lines, "\n"))

	return lipgloss.Place(m.width, height, lipgloss.Center, lipgloss.Center, box)
}

func styledLines(style lipgloss.Style, texts []string) []string {
	lines := make([]string, 0, len(texts))

	for _, text := range texts {
		lines = append(lines, style.Render(text))
	}

	return lines
}

func isJiraError(err error) bool {
	var apiErr *jira.APIError

	if errors.As(err, &apiErr) {
		return true
	}

	for _, kind := range jiraErrors {
		if errors.Is(err, kind) {
			return true
		}
	}

	return false
}
