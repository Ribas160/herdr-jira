package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/theme"
	"github.com/Ribas160/herdr-jira/internal/ui"
)

const (
	demoSite  = "acme.atlassian.net"
	demoEmail = "alice@example.com"
)

type noopOpener struct{}

func (noopOpener) Browser(string) error {
	return nil
}

func (noopOpener) Preview(string) error {
	return nil
}

func main() {
	client := newFakeJira(time.Now)
	model := ui.New(demoConfig(client))
	program := tea.NewProgram(model, tea.WithImageProtocol(tea.ImageProtocolKitty))

	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "herdr-jira demo: %v\n", err)
		os.Exit(1)
	}
}

func demoConfig(client *fakeJira) ui.Config {
	return ui.Config{
		Connect:  connect(client),
		Binary:   "bin/herdr-jira",
		Palette:  theme.Mocha(),
		Opener:   noopOpener{},
		Platform: "darwin",
		Cache:    images.NewCache(filepath.Join(os.TempDir(), "herdr-jira-demo")),
		Now:      time.Now,
	}
}

func connect(client *fakeJira) ui.ConnectFunc {
	return func(context.Context) (ui.Session, error) {
		return ui.Session{Client: client, Site: demoSite, Email: demoEmail, Images: images.Preview}, nil
	}
}
