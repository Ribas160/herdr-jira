package herdr

import (
	"bufio"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const paneListOutput = `{"id":"cli:pane:list","result":{"type":"pane_list","panes":[{"pane_id":"w1:p1","tab_id":"w1:t1"},{"pane_id":"w1:p2","tab_id":"w1:t2"},{"pane_id":"wB:p7","tab_id":"wB:t3"}]}}`

const openPaneOutput = `{"id":"1","result":{"type":"plugin_pane_opened","plugin_pane":{"pane":{"pane_id":"w1:p9","tab_id":"w1:t3"}}}}`

type herdrCall struct {
	bin  string
	args []string
}

type fakeHerdr struct {
	calls    []herdrCall
	err      error
	failures map[string]error
}

func (f *fakeHerdr) run(_ context.Context, bin string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, herdrCall{bin: bin, args: args})

	if f.err != nil {
		return nil, f.err
	}

	command := strings.Join(args, " ")

	for prefix, err := range f.failures {
		if strings.HasPrefix(command, prefix) {
			return nil, err
		}
	}

	if command == "pane list" {
		return []byte(paneListOutput), nil
	}

	return []byte(openPaneOutput), nil
}

func focusCalls(paneID, tabID string) [][]string {
	return [][]string{{"pane", "list"}, {"tab", "focus", tabID}, {"plugin", "pane", "focus", paneID}}
}

func sameCalls(calls []herdrCall, want [][]string) bool {
	return slices.EqualFunc(calls, want, func(call herdrCall, args []string) bool { return slices.Equal(call.args, args) })
}

func newFakeHerdr() *fakeHerdr {
	return &fakeHerdr{}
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

func shortSocketPath(t *testing.T) string {
	t.Helper()

	return SocketPath(shortStateDir(t), "w1")
}

func listen(t *testing.T, path, paneID string) *Server {
	t.Helper()

	server, err := Listen(path, paneID, nil)

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })

	return server
}

func writeStaleSocket(t *testing.T, path string) {
	t.Helper()

	listener, err := net.Listen("unix", path)

	if err != nil {
		t.Fatal(err)
	}

	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	listener.Close()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stale socket missing: %v", err)
	}
}

func TestNewCLIBinary(t *testing.T) {
	tests := []struct {
		name string
		bin  string
		want string
	}{
		{name: "HERDR_BIN_PATH value", bin: "/opt/herdr/bin/herdr", want: "/opt/herdr/bin/herdr"},
		{name: "empty falls back to PATH lookup", bin: "", want: "herdr"},
		{name: "blank falls back to PATH lookup", bin: "  ", want: "herdr"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeHerdr()

			if err := NewCLI(tt.bin, fake.run).FocusTab(context.Background(), "w1:t2"); err != nil {
				t.Fatal(err)
			}

			if fake.calls[0].bin != tt.want {
				t.Fatalf("bin %q, want %q", fake.calls[0].bin, tt.want)
			}
		})
	}
}

func TestFocusPaneFocusesItsTabFirst(t *testing.T) {
	fake := newFakeHerdr()

	if err := NewCLI("herdr", fake.run).FocusPane(context.Background(), "w1:p2"); err != nil {
		t.Fatal(err)
	}

	if want := focusCalls("w1:p2", "w1:t2"); !sameCalls(fake.calls, want) {
		t.Fatalf("calls %+v, want %v", fake.calls, want)
	}
}

func TestFocusPaneFailures(t *testing.T) {
	tests := []struct {
		name      string
		paneID    string
		failures  map[string]error
		wantErr   string
		wantCalls int
	}{
		{name: "pane missing from the list", paneID: "w9:p1", wantErr: "pane w9:p1 not found", wantCalls: 1},
		{name: "pane list fails", paneID: "w1:p2", failures: map[string]error{"pane list": errors.New("no server")}, wantErr: "no server", wantCalls: 1},
		{name: "tab focus fails", paneID: "w1:p2", failures: map[string]error{"tab focus": errors.New("tab gone")}, wantErr: "tab gone", wantCalls: 2},
		{name: "pane focus fails", paneID: "w1:p2", failures: map[string]error{"plugin pane focus": errors.New("pane gone")}, wantErr: "pane gone", wantCalls: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeHerdr{failures: tt.failures}

			err := NewCLI("herdr", fake.run).FocusPane(context.Background(), tt.paneID)

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) || len(fake.calls) != tt.wantCalls {
				t.Fatalf("err %v, calls %+v", err, fake.calls)
			}
		})
	}
}

func TestPaneTabRejectsMalformedList(t *testing.T) {
	run := func(context.Context, string, ...string) ([]byte, error) { return []byte("not json"), nil }

	if _, err := NewCLI("herdr", run).PaneTab(context.Background(), "w1:p2"); err == nil || !strings.Contains(err.Error(), "parse herdr pane list") {
		t.Fatalf("err %v", err)
	}
}

func TestClaimTab(t *testing.T) {
	tests := []struct {
		name      string
		paneID    string
		envTab    string
		focus     bool
		failures  map[string]error
		wantCalls [][]string
		wantErr   string
	}{
		{
			name:      "renames the listed tab",
			paneID:    "w1:p2",
			envTab:    "w1:t9",
			wantCalls: [][]string{{"pane", "list"}, {"tab", "rename", "w1:t2", "Jira"}},
		},
		{
			name:      "focuses when asked",
			paneID:    "w1:p2",
			focus:     true,
			wantCalls: [][]string{{"pane", "list"}, {"tab", "rename", "w1:t2", "Jira"}, {"tab", "focus", "w1:t2"}},
		},
		{
			name:      "falls back to HERDR_TAB_ID when the list fails",
			paneID:    "w1:p2",
			envTab:    " w1:t9 ",
			failures:  map[string]error{"pane list": errors.New("no server")},
			wantCalls: [][]string{{"pane", "list"}, {"tab", "rename", "w1:t9", "Jira"}},
		},
		{
			name:      "no tab anywhere",
			paneID:    "w9:p1",
			wantCalls: [][]string{{"pane", "list"}},
			wantErr:   "pane w9:p1 not found",
		},
		{
			name:      "rename failure still focuses",
			paneID:    "w1:p2",
			focus:     true,
			failures:  map[string]error{"tab rename": errors.New("rename refused")},
			wantCalls: [][]string{{"pane", "list"}, {"tab", "rename", "w1:t2", "Jira"}, {"tab", "focus", "w1:t2"}},
			wantErr:   "rename refused",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeHerdr{failures: tt.failures}

			err := NewCLI("herdr", fake.run).ClaimTab(context.Background(), tt.paneID, tt.envTab, tt.focus)

			if !sameCalls(fake.calls, tt.wantCalls) {
				t.Fatalf("calls %+v, want %q", fake.calls, tt.wantCalls)
			}

			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("err %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestOpenPaneArgsAndEnv(t *testing.T) {
	tests := []struct {
		name      string
		workspace string
		env       []string
		want      []string
	}{
		{
			name: "no workspace, no env",
			want: []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--focus", "--env", "HERDR_JIRA_FOCUS=1"},
		},
		{
			name:      "workspace before focus",
			workspace: "w2",
			want:      []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w2", "--focus", "--env", "HERDR_JIRA_FOCUS=1"},
		},
		{
			name:      "env pairs in order",
			workspace: "w1",
			env:       []string{"HERDR_JIRA_OPEN_URL=https://acme.atlassian.net/browse/SHOP-1182", "HERDR_JIRA_FROM_PANE=w1:p1"},
			want: []string{
				"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w1", "--focus", "--env", "HERDR_JIRA_FOCUS=1",
				"--env", "HERDR_JIRA_OPEN_URL=https://acme.atlassian.net/browse/SHOP-1182",
				"--env", "HERDR_JIRA_FROM_PANE=w1:p1",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeHerdr()

			if err := NewCLI("herdr", fake.run).OpenPane(context.Background(), tt.workspace, tt.env); err != nil {
				t.Fatal(err)
			}

			if !slices.Equal(fake.calls[0].args, tt.want) {
				t.Fatalf("args %q\nwant %q", fake.calls[0].args, tt.want)
			}
		})
	}
}

func TestOpenPaneReportsRunnerError(t *testing.T) {
	fake := &fakeHerdr{err: errors.New("exit status 1: plugin not found")}

	err := NewCLI("herdr", fake.run).OpenPane(context.Background(), "w1", nil)

	if err == nil || !strings.Contains(err.Error(), "plugin not found") {
		t.Fatalf("error %v", err)
	}
}

func TestExecRunner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses /bin/sh")
	}

	out, err := ExecRunner(context.Background(), "/bin/sh", "-c", "printf ok")

	if err != nil || string(out) != "ok" {
		t.Fatalf("out %q, err %v", out, err)
	}

	_, err = ExecRunner(context.Background(), "/bin/sh", "-c", "echo 'pane not found' >&2; exit 3")

	if err == nil || !strings.Contains(err.Error(), "pane not found") || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("error %v", err)
	}

	_, err = ExecRunner(context.Background(), "/bin/sh", "-c", "echo '{\"error\":\"bad\"}'; exit 1")

	if err == nil || !strings.Contains(err.Error(), `{"error":"bad"}`) {
		t.Fatalf("stdout must be the detail when stderr is empty: %v", err)
	}

	_, err = ExecRunner(context.Background(), filepath.Join(t.TempDir(), "missing"))

	if err == nil {
		t.Fatal("missing binary must fail")
	}
}

func TestPingAnswersPaneID(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	paneID, err := Ping(path)

	if err != nil || paneID != "w1:p2" {
		t.Fatalf("pane %q, err %v", paneID, err)
	}
}

func TestServerRejectsBadRequests(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	if _, err := Send(path, Request{Op: "frobnicate"}); err == nil || !strings.Contains(err.Error(), `unknown op "frobnicate"`) {
		t.Fatalf("unknown op error %v", err)
	}

	conn, err := net.Dial("unix", path)

	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	if _, err := conn.Write([]byte("{not json\n{\"op\":\"ping\"}\n")); err != nil {
		t.Fatal(err)
	}

	reader := bufio.NewReader(conn)
	first, _ := reader.ReadString('\n')
	second, _ := reader.ReadString('\n')

	if strings.TrimSpace(first) != `{"error":"malformed request"}` || strings.TrimSpace(second) != `{"pane_id":"w1:p2"}` {
		t.Fatalf("replies %q, %q", first, second)
	}
}

func TestPingWithoutListener(t *testing.T) {
	if _, err := Ping(shortSocketPath(t)); err == nil {
		t.Fatal("ping without a listener must fail")
	}
}

func TestListenReplacesStaleSocket(t *testing.T) {
	path := shortSocketPath(t)
	writeStaleSocket(t, path)

	listen(t, path, "w1:p2")

	if paneID, err := Ping(path); err != nil || paneID != "w1:p2" {
		t.Fatalf("pane %q, err %v", paneID, err)
	}
}

func TestListenCreatesStateDir(t *testing.T) {
	nested := SocketPath(filepath.Join(shortStateDir(t), "state"), "w1")

	listen(t, nested, "w1:p2")

	if _, err := Ping(nested); err != nil {
		t.Fatal(err)
	}
}

func TestSecondInstanceIsRejected(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	second, err := Listen(path, "w1:p5", nil)

	var running AlreadyRunningError

	if !errors.As(err, &running) || second != nil {
		t.Fatalf("got server %v, err %v", second, err)
	}

	if running.PaneID != "w1:p2" || err.Error() != "already running in pane w1:p2" {
		t.Fatalf("error %+v", running)
	}

	if paneID, err := Ping(path); err != nil || paneID != "w1:p2" {
		t.Fatalf("first instance must keep answering: %q, %v", paneID, err)
	}
}

func TestCloseRemovesSocket(t *testing.T) {
	path := shortSocketPath(t)
	server := listen(t, path, "w1:p2")

	if err := server.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket still exists: %v", err)
	}

	if err := server.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestToggle(t *testing.T) {
	tests := []struct {
		name      string
		setup     func(t *testing.T, path string)
		wantCalls [][]string
	}{
		{
			name:      "live instance tab and pane are focused",
			setup:     func(t *testing.T, path string) { listen(t, path, "w1:p2") },
			wantCalls: focusCalls("w1:p2", "w1:t2"),
		},
		{
			name:      "no listener opens a pane in the workspace",
			setup:     func(*testing.T, string) {},
			wantCalls: [][]string{{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w1", "--focus", "--env", "HERDR_JIRA_FOCUS=1"}},
		},
		{
			name:      "stale socket opens a pane in the workspace",
			setup:     writeStaleSocket,
			wantCalls: [][]string{{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w1", "--focus", "--env", "HERDR_JIRA_FOCUS=1"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := NewTarget(shortStateDir(t), "w1")
			tt.setup(t, target.Socket)
			fake := newFakeHerdr()

			if err := Toggle(context.Background(), NewCLI("/opt/herdr", fake.run), target); err != nil {
				t.Fatal(err)
			}

			if !sameCalls(fake.calls, tt.wantCalls) || fake.calls[0].bin != "/opt/herdr" {
				t.Fatalf("calls %+v, want %q", fake.calls, tt.wantCalls)
			}
		})
	}
}

func TestToggleReportsHerdrErrors(t *testing.T) {
	target := NewTarget(shortStateDir(t), "w1")
	listen(t, target.Socket, "w1:p2")
	fake := &fakeHerdr{err: errors.New("pane w1:p2 not found")}

	err := Toggle(context.Background(), NewCLI("herdr", fake.run), target)

	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error %v", err)
	}
}

func TestToggleDoesNotOpenSecondPaneWhenFocusFails(t *testing.T) {
	target := NewTarget(shortStateDir(t), "w1")
	listen(t, target.Socket, "w1:p2")
	fake := &fakeHerdr{failures: map[string]error{"plugin pane focus": errors.New("pane w1:p2 not found")}}

	err := Toggle(context.Background(), NewCLI("herdr", fake.run), target)

	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error %v, want the focus error", err)
	}

	if !sameCalls(fake.calls, focusCalls("w1:p2", "w1:t2")) {
		t.Fatalf("calls %+v, want only the focus attempt", fake.calls)
	}
}

func silentPeer(t *testing.T, path string, closeConn bool) {
	t.Helper()

	listener, err := net.Listen("unix", path)

	if err != nil {
		t.Fatal(err)
	}

	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	t.Cleanup(func() { listener.Close() })

	go holdConnections(listener, closeConn)
}

func holdConnections(listener net.Listener, closeConn bool) {
	for {
		conn, err := listener.Accept()

		if err != nil {
			return
		}

		if closeConn {
			bufio.NewReader(conn).ReadString('\n')
			conn.Close()
		}
	}
}

func TestPingSilentPeer(t *testing.T) {
	tests := []struct {
		name      string
		closeConn bool
		wantText  string
	}{
		{name: "closes without replying", closeConn: true, wantText: "read ping reply"},
		{name: "never replies", closeConn: false, wantText: "i/o timeout"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := shortSocketPath(t)
			silentPeer(t, path, tt.closeConn)

			if _, err := Ping(path); err == nil || !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("error %v, want %q", err, tt.wantText)
			}
		})
	}
}

func TestListenReplacesSilentPeer(t *testing.T) {
	path := shortSocketPath(t)
	silentPeer(t, path, false)

	listen(t, path, "w1:p2")

	if paneID, err := Ping(path); err != nil || paneID != "w1:p2" {
		t.Fatalf("pane %q, err %v", paneID, err)
	}
}

func TestClaimByPing(t *testing.T) {
	path := shortSocketPath(t)

	if lock, err := claimByPing(path); err != nil || lock == nil {
		t.Fatalf("no listener: lock %v, err %v", lock, err)
	}

	silentPeer(t, path, true)

	if lock, err := claimByPing(path); err != nil || lock == nil || lock.Close() != nil {
		t.Fatalf("silent peer: lock %v, err %v", lock, err)
	}
}

func TestClaimByPingSeesLiveInstance(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	lock, err := claimByPing(path)

	var running AlreadyRunningError

	if lock != nil || !errors.As(err, &running) || running.PaneID != "w1:p2" {
		t.Fatalf("lock %v, err %v", lock, err)
	}
}

func TestListenAfterCloseTakesOver(t *testing.T) {
	path := shortSocketPath(t)
	first := listen(t, path, "w1:p2")

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	listen(t, path, "w1:p5")

	if paneID, err := Ping(path); err != nil || paneID != "w1:p5" {
		t.Fatalf("pane %q, err %v", paneID, err)
	}
}
