package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/Ribas160/herdr-jira/internal/filter"
)

const (
	OpenURLEnv  = "HERDR_JIRA_OPEN_URL"
	FromPaneEnv = "HERDR_JIRA_FROM_PANE"
)

var (
	ErrNotTicketURL = errors.New("not a Jira ticket URL")
	ticketPath      = regexp.MustCompile(`^/browse/(` + filter.KeyPattern + `)/?$`)
)

type TicketLink struct {
	Key     string
	Host    string
	Foreign bool
}

func ParseTicketURL(site, raw string) (TicketLink, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))

	if err != nil || !webScheme(parsed.Scheme) || parsed.Hostname() == "" {
		return TicketLink{}, notTicketURL(raw)
	}

	match := ticketPath.FindStringSubmatch(parsed.Path)

	if match == nil {
		return TicketLink{}, notTicketURL(raw)
	}

	host := strings.ToLower(parsed.Hostname())
	foreign := site != "" && !strings.EqualFold(host, site)

	return TicketLink{Key: strings.ToUpper(match[1]), Host: host, Foreign: foreign}, nil
}

func webScheme(scheme string) bool {
	return strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http")
}

func notTicketURL(raw string) error {
	return fmt.Errorf("%w: %s", ErrNotTicketURL, raw)
}

type InvocationContext struct {
	WorkspaceID      string `json:"workspace_id"`
	FocusedPaneID    string `json:"focused_pane_id"`
	FocusedPaneAgent string `json:"focused_pane_agent"`
}

func ParseInvocationContext(raw string) (InvocationContext, error) {
	var invocation InvocationContext

	if strings.TrimSpace(raw) == "" {
		return invocation, nil
	}

	if err := json.Unmarshal([]byte(raw), &invocation); err != nil {
		return InvocationContext{}, fmt.Errorf("parse plugin context: %w", err)
	}

	return invocation, nil
}

func (c InvocationContext) SourcePane() string {
	parts := []string{strings.TrimSpace(c.FocusedPaneID), strings.TrimSpace(c.FocusedPaneAgent)}

	return strings.TrimSpace(strings.Join(parts, " "))
}

func (c InvocationContext) Workspace() string {
	if workspace := strings.TrimSpace(c.WorkspaceID); workspace != "" {
		return workspace
	}

	return PaneWorkspace(c.FocusedPaneID)
}

func OpenURL(ctx context.Context, cli *CLI, target Target, link, fromPane string) error {
	resp, err := SendLink(target.Socket, link, fromPane)

	if err == nil {
		return focusAnsweringPane(ctx, cli, resp.PaneID)
	}

	if resp.Error != "" {
		return fmt.Errorf("%s refused the link: %w", PluginID, err)
	}

	return cli.OpenPane(ctx, target.Workspace, linkEnv(link, fromPane))
}

func SendLink(socketPath, link, fromPane string) (Response, error) {
	return Send(socketPath, Request{Op: OpOpen, URL: link, FromPane: fromPane})
}

func focusAnsweringPane(ctx context.Context, cli *CLI, paneID string) error {
	if paneID == "" {
		return errNoPaneID
	}

	return cli.FocusPane(ctx, paneID)
}

func linkEnv(link, fromPane string) []string {
	env := []string{OpenURLEnv + "=" + link}

	if fromPane != "" {
		env = append(env, FromPaneEnv+"="+fromPane)
	}

	return env
}
