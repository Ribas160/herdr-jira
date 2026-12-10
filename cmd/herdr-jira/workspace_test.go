package main

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/Ribas160/herdr-jira/internal/herdr"
	"github.com/Ribas160/herdr-jira/internal/ui"
)

func runToggle(t *testing.T, vars map[string]string) []herdrCall {
	t.Helper()

	fake := &fakeHerdr{}
	env := testEnv(vars, &uiRecorder{})
	env.runHerdr = fake.run
	var stderr bytes.Buffer

	if code := runMain([]string{"toggle"}, &stderr, env); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, stderr.String())
	}

	return fake.calls
}

func TestToggleWorkspaceSources(t *testing.T) {
	tests := []struct {
		name     string
		vars     map[string]string
		wantPane string
	}{
		{name: "context workspace id wins", vars: map[string]string{contextJSONEnv: `{"workspace_id":"w2","focused_pane_id":"w3:p4"}`, workspaceIDEnv: "w1", paneIDEnv: "w1:p1"}, wantPane: "w2:p7"},
		{name: "context focused pane", vars: map[string]string{contextJSONEnv: `{"focused_pane_id":"w3:p4"}`, workspaceIDEnv: "w1", paneIDEnv: "w1:p1"}, wantPane: "w3:p9"},
		{name: "workspace env", vars: map[string]string{workspaceIDEnv: "w2", paneIDEnv: "w1:p1"}, wantPane: "w2:p7"},
		{name: "pane id prefix", vars: map[string]string{paneIDEnv: "w3:p1"}, wantPane: "w3:p9"},
		{name: "malformed context falls back to the env", vars: map[string]string{contextJSONEnv: `{"workspace_id":`, paneIDEnv: "w2:p1"}, wantPane: "w2:p7"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := shortStateDir(t)

			for _, paneID := range []string{"w1:p2", "w2:p7", "w3:p9"} {
				listenAt(t, dir, paneID)
			}

			tt.vars[stateDirEnv] = dir
			calls := runToggle(t, tt.vars)

			if len(calls) != 1 || !slices.Equal(calls[0].args, []string{"plugin", "pane", "focus", tt.wantPane}) {
				t.Fatalf("calls %+v, want focus %s", calls, tt.wantPane)
			}
		})
	}
}

func TestToggleInAnotherWorkspaceOpensThere(t *testing.T) {
	dir := shortStateDir(t)
	listenAt(t, dir, "wA:p2")

	calls := runToggle(t, map[string]string{stateDirEnv: dir, paneIDEnv: "wB:p1"})

	if len(calls) != 1 || !slices.Equal(calls[0].args, openPaneArgs("wB")) {
		t.Fatalf("calls %+v, want %q", calls, openPaneArgs("wB"))
	}
}

func TestOpenURLFromAnotherWorkspaceOpensThere(t *testing.T) {
	dir := shortStateDir(t)
	recorder := listenForLinks(t, dir, "wA:p2")
	click := `{"invocation_source":"link_click","workspace_id":"wB","focused_pane_id":"wB:p1","focused_pane_agent":"claude"}`
	fake := &fakeHerdr{}
	env := testEnv(map[string]string{stateDirEnv: dir, clickedURLEnv: ticketURL, contextJSONEnv: click, paneIDEnv: "wA:p5"}, &uiRecorder{})
	env.runHerdr = fake.run
	var stderr bytes.Buffer

	if code := runMain([]string{"open-url"}, &stderr, env); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, stderr.String())
	}

	want := append(openPaneArgs("wB"), "--env", herdr.OpenURLEnv+"="+ticketURL, "--env", herdr.FromPaneEnv+"=wB:p1 claude")

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
		t.Fatalf("calls %+v, want %q", fake.calls, want)
	}

	if got := recorder.only(t); len(got) != 0 {
		t.Fatalf("workspace A received %+v", got)
	}
}

func TestOpenURLGoesToTheClickedWorkspace(t *testing.T) {
	dir := shortStateDir(t)
	other := listenForLinks(t, dir, "wA:p2")
	clicked := listenForLinks(t, dir, "wB:p7")
	click := `{"invocation_source":"link_click","focused_pane_id":"wB:p1"}`
	fake := &fakeHerdr{}
	env := testEnv(map[string]string{stateDirEnv: dir, clickedURLEnv: ticketURL, contextJSONEnv: click}, &uiRecorder{})
	env.runHerdr = fake.run

	if code := runMain([]string{"open-url"}, &bytes.Buffer{}, env); code != 0 {
		t.Fatalf("exit code %d", code)
	}

	if got := clicked.only(t); !slices.Equal(got, []herdr.Request{{Op: herdr.OpOpen, URL: ticketURL, FromPane: "wB:p1"}}) {
		t.Fatalf("workspace B got %+v", got)
	}

	if got := other.only(t); len(got) != 0 {
		t.Fatalf("workspace A got %+v", got)
	}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, []string{"plugin", "pane", "focus", "wB:p7"}) {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestRunInAnotherWorkspaceIsIndependent(t *testing.T) {
	dir := shortStateDir(t)
	listenAt(t, dir, "wA:p2")
	var answered string
	recorder := &uiRecorder{}
	env := testEnv(map[string]string{stateDirEnv: dir, paneIDEnv: "wB:p7"}, recorder)
	env.runUI = func(cfg ui.Config) error {
		paneID, err := herdr.Ping(herdr.SocketPath(dir, "wB"))
		answered = paneID

		return errors.Join(err, recorder.run(cfg))
	}

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 {
		t.Fatalf("exit code %d", code)
	}

	if cfg := recorder.configs[0]; cfg.AlreadyRunning || len(cfg.Warnings) != 0 || cfg.Links == nil {
		t.Fatalf("already running %v, warnings %v, links %v", cfg.AlreadyRunning, cfg.Warnings, cfg.Links)
	}

	if answered != "wB:p7" {
		t.Fatalf("workspace B socket answered %q", answered)
	}

	if paneID, err := herdr.Ping(herdr.SocketPath(dir, "wA")); err != nil || paneID != "wA:p2" {
		t.Fatalf("workspace A answered %q, err %v", paneID, err)
	}
}

func TestRunPrefersTheWorkspaceEnv(t *testing.T) {
	dir := shortStateDir(t)
	var answered string
	env := testEnv(map[string]string{stateDirEnv: dir, workspaceIDEnv: "wB", paneIDEnv: "p7"}, &uiRecorder{})
	env.runUI = func(ui.Config) error {
		paneID, err := herdr.Ping(herdr.SocketPath(dir, "wB"))
		answered = paneID

		return err
	}

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 || answered != "p7" {
		t.Fatalf("exit code %d, workspace B socket answered %q", code, answered)
	}
}
