package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ribas160/herdr-jira/internal/herdr"
	"github.com/Ribas160/herdr-jira/internal/ui"
)

func openPaneArgs(workspace string) []string {
	args := []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab"}

	if workspace != "" {
		args = append(args, "--workspace", workspace)
	}

	return append(args, "--focus", "--env", herdr.FocusEnv+"=1")
}

var fakePaneIDs = []string{"w1:p1", "w1:p2", "w1:p5", "w1:p9", "w2:p7", "w3:p9", "wA:p2", "wB:p1", "wB:p7"}

func fakeTabOf(paneID string) string {
	return strings.Replace(paneID, ":p", ":t", 1)
}

func fakePaneList() []byte {
	var panes []string

	for _, paneID := range fakePaneIDs {
		panes = append(panes, fmt.Sprintf(`{"pane_id":%q,"tab_id":%q}`, paneID, fakeTabOf(paneID)))
	}

	return []byte(`{"id":"cli:pane:list","result":{"type":"pane_list","panes":[` + strings.Join(panes, ",") + `]}}`)
}

func focusCalls(paneID string) [][]string {
	return [][]string{{"pane", "list"}, {"tab", "focus", fakeTabOf(paneID)}, {"plugin", "pane", "focus", paneID}}
}

func callArgs(calls []herdrCall) [][]string {
	var args [][]string

	for _, call := range calls {
		args = append(args, call.args)
	}

	return args
}

func sameCalls(calls []herdrCall, want [][]string) bool {
	return slices.EqualFunc(callArgs(calls), want, slices.Equal)
}

type herdrCall struct {
	bin  string
	args []string
}

type fakeHerdr struct {
	calls []herdrCall
	err   error
}

func (f *fakeHerdr) run(_ context.Context, bin string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, herdrCall{bin: bin, args: args})

	if f.err != nil {
		return nil, f.err
	}

	if slices.Equal(args, []string{"pane", "list"}) {
		return fakePaneList(), nil
	}

	return nil, nil
}

func shortStateDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "hj")

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { os.RemoveAll(dir) })

	return dir
}

func listenAt(t *testing.T, dir, paneID string) {
	t.Helper()

	server, err := herdr.Listen(paneSocket(dir, paneID), paneID, nil)

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })
}

func paneSocket(dir, paneID string) string {
	return herdr.SocketPath(dir, herdr.PaneWorkspace(paneID))
}

func runWith(t *testing.T, vars map[string]string, args ...string) (int, string, []ui.Config) {
	t.Helper()

	var stderr bytes.Buffer
	recorder := &uiRecorder{}
	code := runMain(args, &stderr, testEnv(vars, recorder))

	return code, stderr.String(), recorder.configs
}

func TestRunListensForHandOff(t *testing.T) {
	dir := shortStateDir(t)
	path := herdr.SocketPath(dir, "w1")
	var answered string
	recorder := &uiRecorder{}
	env := testEnv(map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p2"}, recorder)
	env.runUI = func(cfg ui.Config) error {
		paneID, err := herdr.Ping(path)
		answered = paneID

		return errors.Join(err, recorder.run(cfg))
	}

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 {
		t.Fatalf("exit code %d", code)
	}

	if answered != "w1:p2" {
		t.Fatalf("ping during run answered %q, want w1:p2", answered)
	}

	if cfg := recorder.configs[0]; cfg.AlreadyRunning || len(cfg.Warnings) != 0 {
		t.Fatalf("already running %v, warnings %v", cfg.AlreadyRunning, cfg.Warnings)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket left after exit: %v", err)
	}
}

func TestRunClaimsItsTab(t *testing.T) {
	tests := []struct {
		name      string
		vars      map[string]string
		herdrErr  error
		wantCalls [][]string
		wantWarn  string
	}{
		{
			name:      "renames the tab",
			wantCalls: [][]string{{"pane", "list"}, {"tab", "rename", "w1:t2", "Jira"}},
		},
		{
			name:      "focuses the tab when opened with focus",
			vars:      map[string]string{herdr.FocusEnv: "1"},
			wantCalls: [][]string{{"pane", "list"}, {"tab", "rename", "w1:t2", "Jira"}, {"tab", "focus", "w1:t2"}},
		},
		{
			name:      "herdr failure is a warning",
			herdrErr:  errors.New("no server"),
			wantCalls: [][]string{{"pane", "list"}},
			wantWarn:  "tab: no server",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{stateDirEnv: shortStateDir(t), paneIDEnv: "w1:p2"}
			maps.Copy(vars, tt.vars)
			recorder := &uiRecorder{}
			fake := &fakeHerdr{err: tt.herdrErr}
			env := testEnv(vars, recorder)
			env.runHerdr = fake.run

			if code := runMain(nil, &bytes.Buffer{}, env); code != 0 {
				t.Fatalf("exit code %d", code)
			}

			if !sameCalls(fake.calls, tt.wantCalls) {
				t.Fatalf("calls %q, want %q", callArgs(fake.calls), tt.wantCalls)
			}

			if got := fmt.Sprint(recorder.configs[0].Warnings); tt.wantWarn != "" && !strings.Contains(got, tt.wantWarn) || tt.wantWarn == "" && got != "[]" {
				t.Fatalf("warnings %s, want %q", got, tt.wantWarn)
			}
		})
	}
}

func TestRunSecondInstanceLeavesTheTabAlone(t *testing.T) {
	dir := shortStateDir(t)
	listenAt(t, dir, "w1:p2")
	fake := &fakeHerdr{}
	env := testEnv(map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p5", herdr.FocusEnv: "1"}, &uiRecorder{})
	env.runHerdr = fake.run

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 {
		t.Fatalf("exit code %d", code)
	}

	if len(fake.calls) != 0 {
		t.Fatalf("calls %q, want none", callArgs(fake.calls))
	}
}

func TestRunReplacesStaleSocket(t *testing.T) {
	dir := shortStateDir(t)
	path := herdr.SocketPath(dir, "w1")

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var answered string
	env := testEnv(map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p2"}, &uiRecorder{})
	env.runUI = func(ui.Config) error {
		paneID, err := herdr.Ping(path)
		answered = paneID

		return err
	}

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 || answered != "w1:p2" {
		t.Fatalf("exit code %d, ping answered %q", code, answered)
	}
}

func TestRunSecondInstanceShowsAlreadyRunning(t *testing.T) {
	dir := shortStateDir(t)
	listenAt(t, dir, "w1:p2")

	code, stderr, configs := runWith(t, map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p5"})

	if code != 0 || len(configs) != 1 {
		t.Fatalf("exit code %d, UI runs %d, stderr %q", code, len(configs), stderr)
	}

	if !configs[0].AlreadyRunning || len(configs[0].Warnings) != 0 {
		t.Fatalf("already running %v, warnings %v", configs[0].AlreadyRunning, configs[0].Warnings)
	}

	if paneID, err := herdr.Ping(herdr.SocketPath(dir, "w1")); err != nil || paneID != "w1:p2" {
		t.Fatalf("first instance must keep answering: %q, %v", paneID, err)
	}
}

func TestRunWithoutPaneIDSkipsHandOff(t *testing.T) {
	dir := shortStateDir(t)

	code, _, configs := runWith(t, map[string]string{stateDirEnv: dir})

	if code != 0 || configs[0].AlreadyRunning || len(configs[0].Warnings) != 0 {
		t.Fatalf("exit code %d, config %+v", code, configs[0])
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("socket created outside a herdr pane: %v, %v", entries, err)
	}
}

func TestRunHandOffFailureIsAWarning(t *testing.T) {
	tests := []struct {
		name     string
		vars     func(t *testing.T) map[string]string
		wantText string
	}{
		{
			name:     "no state dir",
			vars:     func(*testing.T) map[string]string { return map[string]string{paneIDEnv: "w1:p2"} },
			wantText: "hand-off: no state dir",
		},
		{
			name: "state dir is a file",
			vars: func(t *testing.T) map[string]string {
				file := filepath.Join(shortStateDir(t), "state")

				if err := os.WriteFile(file, nil, 0o600); err != nil {
					t.Fatal(err)
				}

				return map[string]string{stateDirEnv: file, paneIDEnv: "w1:p2"}
			},
			wantText: "hand-off: create socket dir",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, configs := runWith(t, tt.vars(t))

			if code != 0 || len(configs) != 1 || configs[0].AlreadyRunning {
				t.Fatalf("exit code %d, configs %+v", code, configs)
			}

			warnings := configs[0].Warnings

			if len(warnings) == 0 || !strings.Contains(warnings[len(warnings)-1].Error(), tt.wantText) {
				t.Fatalf("warnings %v, want %q last", warnings, tt.wantText)
			}
		})
	}
}

func TestToggleCommand(t *testing.T) {
	tests := []struct {
		name      string
		live      bool
		bin       string
		wantBin   string
		wantCalls [][]string
	}{
		{name: "live instance tab and pane are focused", live: true, bin: "/opt/herdr/bin/herdr", wantBin: "/opt/herdr/bin/herdr", wantCalls: focusCalls("w1:p2")},
		{name: "no listener opens a pane in the workspace", bin: "/opt/herdr/bin/herdr", wantBin: "/opt/herdr/bin/herdr", wantCalls: [][]string{openPaneArgs("w1")}},
		{name: "herdr from PATH without HERDR_BIN_PATH", wantBin: "herdr", wantCalls: [][]string{openPaneArgs("w1")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := shortStateDir(t)

			if tt.live {
				listenAt(t, dir, "w1:p2")
			}

			fake := &fakeHerdr{}
			env := testEnv(map[string]string{stateDirEnv: dir, herdrBinEnv: tt.bin, paneIDEnv: "w1:p1"}, &uiRecorder{})
			env.runHerdr = fake.run
			var stderr bytes.Buffer

			if code := runMain([]string{"toggle"}, &stderr, env); code != 0 {
				t.Fatalf("exit code %d, stderr %q", code, stderr.String())
			}

			if !sameCalls(fake.calls, tt.wantCalls) || fake.calls[0].bin != tt.wantBin {
				t.Fatalf("calls %+v, want %s %q", fake.calls, tt.wantBin, tt.wantCalls)
			}
		})
	}
}

func TestToggleCommandFailures(t *testing.T) {
	tests := []struct {
		name       string
		withState  bool
		herdrErr   error
		wantStderr string
	}{
		{name: "no state dir", wantStderr: "no state dir"},
		{name: "herdr fails", withState: true, herdrErr: errors.New("herdr plugin pane open: exit status 1: plugin not found"), wantStderr: "plugin not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{}

			if tt.withState {
				vars[stateDirEnv] = shortStateDir(t)
			}

			env := testEnv(vars, &uiRecorder{})
			env.runHerdr = (&fakeHerdr{err: tt.herdrErr}).run
			var stderr bytes.Buffer

			if code := runMain([]string{"toggle"}, &stderr, env); code != 1 || !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("exit code %d, stderr %q, want %q", code, stderr.String(), tt.wantStderr)
			}
		})
	}
}

const clickContext = `{"invocation_source":"link_click","clicked_url":"` + ticketURL + `","focused_pane_id":"w1:p1","focused_pane_agent":"claude","link_handler_id":"jira-issue"}`

type linkRecorder struct {
	requests chan herdr.Request
}

func listenForLinks(t *testing.T, dir, paneID string) *linkRecorder {
	t.Helper()
	recorder := &linkRecorder{requests: make(chan herdr.Request, 4)}
	server, err := herdr.Listen(paneSocket(dir, paneID), paneID, func(req herdr.Request) error {
		recorder.requests <- req

		return nil
	})

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })

	return recorder
}

func (r *linkRecorder) only(t *testing.T) []herdr.Request {
	t.Helper()
	close(r.requests)

	var got []herdr.Request

	for req := range r.requests {
		got = append(got, req)
	}

	return got
}

func TestOpenURLCommandLiveInstance(t *testing.T) {
	tests := []struct {
		name     string
		vars     map[string]string
		args     []string
		wantFrom string
	}{
		{name: "clicked url and context", vars: map[string]string{clickedURLEnv: ticketURL, contextJSONEnv: clickContext}, args: []string{"open-url"}, wantFrom: "w1:p1 claude"},
		{name: "argument without context", args: []string{"open-url", ticketURL}},
		{name: "malformed context drops the source pane", vars: map[string]string{clickedURLEnv: ticketURL, contextJSONEnv: `{"focused_pane_id":`}, args: []string{"open-url"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := shortStateDir(t)
			recorder := listenForLinks(t, dir, "w1:p2")
			vars := map[string]string{stateDirEnv: dir, herdrBinEnv: "/opt/herdr/bin/herdr", paneIDEnv: "w1:p1"}

			for k, v := range tt.vars {
				vars[k] = v
			}

			fake := &fakeHerdr{}
			env := testEnv(vars, &uiRecorder{})
			env.runHerdr = fake.run
			var stderr bytes.Buffer

			if code := runMain(tt.args, &stderr, env); code != 0 {
				t.Fatalf("exit code %d, stderr %q", code, stderr.String())
			}

			want := []herdr.Request{{Op: herdr.OpOpen, URL: ticketURL, FromPane: tt.wantFrom}}

			if got := recorder.only(t); !slices.Equal(got, want) {
				t.Fatalf("live instance got %+v, want %+v", got, want)
			}

			if !sameCalls(fake.calls, focusCalls("w1:p2")) || fake.calls[0].bin != "/opt/herdr/bin/herdr" {
				t.Fatalf("calls %+v", fake.calls)
			}
		})
	}
}

func TestOpenURLCommandColdStart(t *testing.T) {
	tests := []struct {
		name          string
		vars          map[string]string
		wantWorkspace string
		wantEnv       []string
	}{
		{
			name:          "with source pane",
			vars:          map[string]string{contextJSONEnv: clickContext},
			wantWorkspace: "w1",
			wantEnv:       []string{"--env", herdr.OpenURLEnv + "=" + ticketURL, "--env", herdr.FromPaneEnv + "=w1:p1 claude"},
		},
		{
			name:    "without context or pane",
			wantEnv: []string{"--env", herdr.OpenURLEnv + "=" + ticketURL},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{stateDirEnv: shortStateDir(t), clickedURLEnv: ticketURL}

			for k, v := range tt.vars {
				vars[k] = v
			}

			fake := &fakeHerdr{}
			env := testEnv(vars, &uiRecorder{})
			env.runHerdr = fake.run
			var stderr bytes.Buffer

			if code := runMain([]string{"open-url"}, &stderr, env); code != 0 {
				t.Fatalf("exit code %d, stderr %q", code, stderr.String())
			}

			want := append(openPaneArgs(tt.wantWorkspace), tt.wantEnv...)

			if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
				t.Fatalf("calls %+v, want %q", fake.calls, want)
			}
		})
	}
}

func TestOpenURLCommandFailures(t *testing.T) {
	tests := []struct {
		name       string
		withState  bool
		herdrErr   error
		wantCode   int
		wantStderr string
	}{
		{name: "no state dir", wantCode: 1, wantStderr: "no state dir"},
		{name: "herdr fails", withState: true, herdrErr: errors.New("plugin not found"), wantCode: 1, wantStderr: "plugin not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := map[string]string{clickedURLEnv: ticketURL}

			if tt.withState {
				vars[stateDirEnv] = shortStateDir(t)
			}

			fake := &fakeHerdr{err: tt.herdrErr}
			env := testEnv(vars, &uiRecorder{})
			env.runHerdr = fake.run
			var stderr bytes.Buffer

			if code := runMain([]string{"open-url"}, &stderr, env); code != tt.wantCode || !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("exit code %d, stderr %q", code, stderr.String())
			}
		})
	}
}

func TestOpenURLCommandForwardsUnrecognisedURLToTheTab(t *testing.T) {
	const boardURL = "https://acme.atlassian.net/browse/SHOP-12abc"
	fake := &fakeHerdr{}
	env := testEnv(map[string]string{stateDirEnv: shortStateDir(t), clickedURLEnv: boardURL}, &uiRecorder{})
	env.runHerdr = fake.run
	var stderr bytes.Buffer

	if code := runMain([]string{"open-url"}, &stderr, env); code != 0 || len(fake.calls) != 1 {
		t.Fatalf("exit code %d, calls %+v, stderr %q", code, fake.calls, stderr.String())
	}

	if args := strings.Join(fake.calls[0].args, " "); !strings.Contains(args, herdr.OpenURLEnv+"="+boardURL) {
		t.Fatalf("pane open args %q, want the URL handed to the tab", args)
	}
}

func TestRunPassesStartupLink(t *testing.T) {
	vars := map[string]string{herdr.OpenURLEnv: " " + ticketURL + " ", herdr.FromPaneEnv: "w1:p1 claude"}

	code, _, configs := runWith(t, vars)

	if code != 0 || configs[0].Link != (ui.LinkRequest{URL: ticketURL, FromPane: "w1:p1 claude"}) {
		t.Fatalf("exit code %d, link %+v", code, configs[0].Link)
	}

	if configs[0].Links != nil {
		t.Fatal("links channel passed without a listening socket")
	}
}

func TestRunQueuesSocketLinksForTheUI(t *testing.T) {
	dir := shortStateDir(t)
	path := herdr.SocketPath(dir, "w1")
	var received ui.LinkRequest
	env := testEnv(map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p2"}, &uiRecorder{})
	env.runUI = func(cfg ui.Config) error {
		resp, err := herdr.SendLink(path, ticketURL, "w1:p1")

		if err != nil || resp.PaneID != "w1:p2" {
			return errors.Join(err, errors.New("open not answered with the pane id"))
		}

		received = <-cfg.Links

		return nil
	}

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 {
		t.Fatalf("exit code %d", code)
	}

	if received != (ui.LinkRequest{URL: ticketURL, FromPane: "w1:p1"}) {
		t.Fatalf("UI received %+v", received)
	}
}

func TestQueueLinkRefusesWhenFull(t *testing.T) {
	links := make(chan ui.LinkRequest, 1)
	queue := queueLink(links)

	if err := queue(herdr.Request{Op: herdr.OpOpen, URL: ticketURL}); err != nil {
		t.Fatal(err)
	}

	if err := queue(herdr.Request{Op: herdr.OpOpen, URL: ticketURL}); err == nil || !strings.Contains(err.Error(), "too many links waiting") {
		t.Fatalf("full queue error %v", err)
	}
}

func TestRunSecondInstanceForwardsStartupLink(t *testing.T) {
	dir := shortStateDir(t)
	recorder := listenForLinks(t, dir, "w1:p2")
	fake := &fakeHerdr{}
	uiRuns := &uiRecorder{}
	vars := map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p5", herdr.OpenURLEnv: ticketURL, herdr.FromPaneEnv: "w1:p1 claude"}
	env := testEnv(vars, uiRuns)
	env.runHerdr = fake.run

	if code := runMain(nil, &bytes.Buffer{}, env); code != 0 || len(uiRuns.configs) != 0 {
		t.Fatalf("exit code %d, UI runs %d", code, len(uiRuns.configs))
	}

	want := []herdr.Request{{Op: herdr.OpOpen, URL: ticketURL, FromPane: "w1:p1 claude"}}

	if got := recorder.only(t); !slices.Equal(got, want) {
		t.Fatalf("live instance got %+v", got)
	}

	if !sameCalls(fake.calls, focusCalls("w1:p2")) {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestRunSecondInstanceHandOffFailures(t *testing.T) {
	tests := []struct {
		name     string
		onOpen   herdr.OpenHandler
		herdrErr error
		wantText string
	}{
		{name: "live pane refuses the link", onOpen: func(herdr.Request) error { return errors.New("too many links waiting") }, wantText: "did not take the link: too many links waiting"},
		{name: "live pane cannot be focused", onOpen: func(herdr.Request) error { return nil }, herdrErr: errors.New("pane not found"), wantText: "cannot be focused: pane not found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := shortStateDir(t)
			server, err := herdr.Listen(herdr.SocketPath(dir, "w1"), "w1:p2", tt.onOpen)

			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { server.Close() })

			uiRuns := &uiRecorder{}
			env := testEnv(map[string]string{stateDirEnv: dir, paneIDEnv: "w1:p5", herdr.OpenURLEnv: ticketURL}, uiRuns)
			env.runHerdr = (&fakeHerdr{err: tt.herdrErr}).run

			if code := runMain(nil, &bytes.Buffer{}, env); code != 0 || len(uiRuns.configs) != 1 {
				t.Fatalf("exit code %d, UI runs %d", code, len(uiRuns.configs))
			}

			cfg := uiRuns.configs[0]
			warnings := cfg.Warnings

			if cfg.AlreadyRunning || cfg.Link.URL != ticketURL || len(warnings) == 0 || !strings.Contains(warnings[len(warnings)-1].Error(), tt.wantText) {
				t.Fatalf("config %+v, want warning %q", cfg, tt.wantText)
			}
		})
	}
}
