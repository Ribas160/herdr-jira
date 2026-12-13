package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	FocusEnv = "HERDR_JIRA_FOCUS"
	TabTitle = "Jira"
)

type paneList struct {
	Result struct {
		Panes []paneEntry `json:"panes"`
	} `json:"result"`
}

type paneEntry struct {
	PaneID string `json:"pane_id"`
	TabID  string `json:"tab_id"`
}

func (c *CLI) FocusTab(ctx context.Context, tabID string) error {
	_, err := c.run(ctx, c.bin, "tab", "focus", tabID)

	return err
}

func (c *CLI) RenameTab(ctx context.Context, tabID, title string) error {
	_, err := c.run(ctx, c.bin, "tab", "rename", tabID, title)

	return err
}

func (c *CLI) PaneTab(ctx context.Context, paneID string) (string, error) {
	out, err := c.run(ctx, c.bin, "pane", "list")

	if err != nil {
		return "", err
	}

	var list paneList

	if err := json.Unmarshal(out, &list); err != nil {
		return "", fmt.Errorf("parse herdr pane list: %w", err)
	}

	for _, pane := range list.Result.Panes {
		if pane.PaneID == paneID && pane.TabID != "" {
			return pane.TabID, nil
		}
	}

	return "", fmt.Errorf("pane %s not found in herdr pane list", paneID)
}

// HERDR_TAB_ID is fixed at spawn and goes stale once the pane moves, so the pane list wins.
func (c *CLI) ResolveTab(ctx context.Context, paneID, envTabID string) (string, error) {
	tabID, err := c.PaneTab(ctx, paneID)

	if err == nil {
		return tabID, nil
	}

	if envTabID = strings.TrimSpace(envTabID); envTabID != "" {
		return envTabID, nil
	}

	return "", err
}

// `plugin pane focus` does not switch tabs or workspaces, so the pane's tab is focused first.
func (c *CLI) FocusPane(ctx context.Context, paneID string) error {
	tabID, err := c.PaneTab(ctx, paneID)

	if err != nil {
		return err
	}

	if err := c.FocusTab(ctx, tabID); err != nil {
		return err
	}

	_, err = c.run(ctx, c.bin, "plugin", "pane", "focus", paneID)

	return err
}

func (c *CLI) ClaimTab(ctx context.Context, paneID, envTabID string, focus bool) error {
	tabID, err := c.ResolveTab(ctx, paneID, envTabID)

	if err != nil {
		return err
	}

	renameErr := c.RenameTab(ctx, tabID, TabTitle)

	if !focus {
		return renameErr
	}

	return errors.Join(renameErr, c.FocusTab(ctx, tabID))
}
