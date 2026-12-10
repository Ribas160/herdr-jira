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

	if err := f.failures[args[2]]; err != nil {
		return nil, err
	}

	return []byte(openPaneOutput), nil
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

			if err := NewCLI(tt.bin, fake.run).FocusPane(context.Background(), "w1:p2"); err != nil {
				t.Fatal(err)
			}

			if fake.calls[0].bin != tt.want {
				t.Fatalf("bin %q, want %q", fake.calls[0].bin, tt.want)
			}
		})
	}
}

func TestFocusPaneArgs(t *testing.T) {
	fake := newFakeHerdr()

	if err := NewCLI("herdr", fake.run).FocusPane(context.Background(), "w1:p2"); err != nil {
		t.Fatal(err)
	}

	want := []string{"plugin", "pane", "focus", "w1:p2"}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
		t.Fatalf("calls %+v, want %v", fake.calls, want)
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
			want: []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--focus"},
		},
		{
			name:      "workspace before focus",
			workspace: "w2",
			want:      []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w2", "--focus"},
		},
		{
			name:      "env pairs in order",
			workspace: "w1",
			env:       []string{"HERDR_JIRA_OPEN_URL=https://acme.atlassian.net/browse/SHOP-1182", "HERDR_JIRA_FROM_PANE=w1:p1"},
			want: []string{
				"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w1", "--focus",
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
		name     string
		setup    func(t *testing.T, path string)
		wantArgs []string
	}{
		{
			name:     "live instance is focused",
			setup:    func(t *testing.T, path string) { listen(t, path, "w1:p2") },
			wantArgs: []string{"plugin", "pane", "focus", "w1:p2"},
		},
		{
			name:     "no listener opens a pane in the workspace",
			setup:    func(*testing.T, string) {},
			wantArgs: []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w1", "--focus"},
		},
		{
			name:     "stale socket opens a pane in the workspace",
			setup:    writeStaleSocket,
			wantArgs: []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "w1", "--focus"},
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

			if len(fake.calls) != 1 || fake.calls[0].bin != "/opt/herdr" || !slices.Equal(fake.calls[0].args, tt.wantArgs) {
				t.Fatalf("calls %+v, want %q", fake.calls, tt.wantArgs)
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
	fake := &fakeHerdr{failures: map[string]error{"focus": errors.New("pane w1:p2 not found")}}

	err := Toggle(context.Background(), NewCLI("herdr", fake.run), target)

	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("error %v, want the focus error", err)
	}

	if len(fake.calls) != 1 || fake.calls[0].args[2] != "focus" {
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
