package herdr

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const (
	PluginID          = "herdr-jira"
	browserEntrypoint = "browser"
	defaultBinary     = "herdr"
	waitDelay         = time.Second
)

type Runner func(ctx context.Context, bin string, args ...string) ([]byte, error)

type CLI struct {
	bin string
	run Runner
}

func NewCLI(bin string, run Runner) *CLI {
	bin = strings.TrimSpace(bin)

	if bin == "" {
		bin = defaultBinary
	}

	return &CLI{bin: bin, run: run}
}

func (c *CLI) FocusPane(ctx context.Context, paneID string) error {
	_, err := c.run(ctx, c.bin, "plugin", "pane", "focus", paneID)

	return err
}

func (c *CLI) OpenPane(ctx context.Context, workspace string, env []string) error {
	_, err := c.run(ctx, c.bin, openPaneArgs(workspace, env)...)

	return err
}

func openPaneArgs(workspace string, env []string) []string {
	args := []string{"plugin", "pane", "open", "--plugin", PluginID, "--entrypoint", browserEntrypoint, "--placement", "tab"}

	if workspace != "" {
		args = append(args, "--workspace", workspace)
	}

	args = append(args, "--focus")

	for _, pair := range env {
		args = append(args, "--env", pair)
	}

	return args
}

func ExecRunner(ctx context.Context, bin string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.WaitDelay = waitDelay

	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), commandError(args, err, stdout.Bytes(), stderr.Bytes())
	}

	return stdout.Bytes(), nil
}

func commandError(args []string, err error, stdout, stderr []byte) error {
	command := strings.Join(args, " ")
	detail := strings.TrimSpace(string(stderr))

	if detail == "" {
		detail = strings.TrimSpace(string(stdout))
	}

	if detail == "" {
		return fmt.Errorf("herdr %s: %w", command, err)
	}

	return fmt.Errorf("herdr %s: %w: %s", command, err, detail)
}
