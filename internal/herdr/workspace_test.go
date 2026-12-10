package herdr

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var socketFileName = regexp.MustCompile(`^[A-Za-z0-9_-]+\.sock$`)

func TestSocketPath(t *testing.T) {
	tests := []struct {
		name      string
		workspace string
		want      string
	}{
		{name: "no workspace keeps the plugin socket", workspace: "", want: "herdr-jira.sock"},
		{name: "blank workspace", workspace: "  ", want: "herdr-jira.sock"},
		{name: "short id", workspace: "w1", want: "ws-w1.sock"},
		{name: "generated id", workspace: "w6543a1b2c3d4e5f", want: "ws-w6543a1b2c3d4e5f.sock"},
		{name: "trimmed", workspace: " w7 ", want: "ws-w7.sock"},
		{name: "separator is hashed", workspace: "a/b", want: "wh-c14cddc033f64b9d.sock"},
		{name: "long id is hashed", workspace: strings.Repeat("w", 33), want: "wh-b39e8c1208236c16.sock"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SocketPath("/state", tt.workspace); got != filepath.Join("/state", tt.want) {
				t.Fatalf("got %q, want %q", got, filepath.Join("/state", tt.want))
			}
		})
	}
}

func TestSocketNamesStayShortAndDistinct(t *testing.T) {
	ids := []string{"", "w1", "w2", "W1", "w1:p2", "w1_p2", "w1-p2", strings.Repeat("x", 200), strings.Repeat("x", 201), "../w1", "w 1"}
	var names []string

	for _, id := range ids {
		name := filepath.Base(SocketPath("/state", id))

		if len(name) > 40 || !socketFileName.MatchString(name) {
			t.Fatalf("socket name %q for %q is long or unsafe", name, id)
		}

		if slices.Contains(names, name) {
			t.Fatalf("socket name %q is shared by two workspaces", name)
		}

		names = append(names, name)
	}
}

func TestNewTarget(t *testing.T) {
	target := NewTarget("/state", " w2 ")

	if target != (Target{Workspace: "w2", Socket: filepath.Join("/state", "ws-w2.sock")}) {
		t.Fatalf("target %+v", target)
	}
}

func TestPaneWorkspace(t *testing.T) {
	tests := []struct {
		paneID string
		want   string
	}{
		{paneID: "w1:p2", want: "w1"},
		{paneID: " w7:p5 ", want: "w7"},
		{paneID: "w6543a1b2c3d4e5f:p12", want: "w6543a1b2c3d4e5f"},
		{paneID: "p5", want: ""},
		{paneID: "", want: ""},
	}

	for _, tt := range tests {
		if got := PaneWorkspace(tt.paneID); got != tt.want {
			t.Fatalf("PaneWorkspace(%q) = %q, want %q", tt.paneID, got, tt.want)
		}
	}
}

func TestInvocationWorkspace(t *testing.T) {
	tests := []struct {
		name       string
		invocation InvocationContext
		want       string
	}{
		{name: "workspace id wins", invocation: InvocationContext{WorkspaceID: "w2", FocusedPaneID: "w1:p1"}, want: "w2"},
		{name: "focused pane prefix", invocation: InvocationContext{FocusedPaneID: "w3:p1"}, want: "w3"},
		{name: "blank workspace id falls back", invocation: InvocationContext{WorkspaceID: " ", FocusedPaneID: "w3:p1"}, want: "w3"},
		{name: "nothing", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.invocation.Workspace(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTwoWorkspacesRunTwoInstances(t *testing.T) {
	dir := shortStateDir(t)
	first, second := NewTarget(dir, "wA"), NewTarget(dir, "wB")

	listen(t, first.Socket, "wA:p2")
	listen(t, second.Socket, "wB:p7")

	if first.Socket == second.Socket {
		t.Fatalf("both workspaces share %s", first.Socket)
	}

	for socket, want := range map[string]string{first.Socket: "wA:p2", second.Socket: "wB:p7"} {
		if paneID, err := Ping(socket); err != nil || paneID != want {
			t.Fatalf("%s answered %q, err %v, want %s", socket, paneID, err, want)
		}
	}
}

func TestSameWorkspaceSecondInstanceIsAlreadyRunning(t *testing.T) {
	dir := shortStateDir(t)
	listen(t, NewTarget(dir, "wA").Socket, "wA:p2")
	listen(t, NewTarget(dir, "wB").Socket, "wB:p7")

	second, err := Listen(NewTarget(dir, "wB").Socket, "wB:p9", nil)

	var running AlreadyRunningError

	if second != nil || !errors.As(err, &running) || running.PaneID != "wB:p7" {
		t.Fatalf("server %v, err %v", second, err)
	}
}

func TestToggleNeverFocusesAnotherWorkspace(t *testing.T) {
	dir := shortStateDir(t)
	listen(t, NewTarget(dir, "wA").Socket, "wA:p2")
	fake := newFakeHerdr()

	if err := Toggle(context.Background(), NewCLI("herdr", fake.run), NewTarget(dir, "wB")); err != nil {
		t.Fatal(err)
	}

	want := []string{"plugin", "pane", "open", "--plugin", "herdr-jira", "--entrypoint", "browser", "--placement", "tab", "--workspace", "wB", "--focus"}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
		t.Fatalf("calls %+v, want %q", fake.calls, want)
	}
}

func TestToggleFocusesItsOwnWorkspace(t *testing.T) {
	dir := shortStateDir(t)
	listen(t, NewTarget(dir, "wA").Socket, "wA:p2")
	listen(t, NewTarget(dir, "wB").Socket, "wB:p7")
	fake := newFakeHerdr()

	if err := Toggle(context.Background(), NewCLI("herdr", fake.run), NewTarget(dir, "wB")); err != nil {
		t.Fatal(err)
	}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, []string{"plugin", "pane", "focus", "wB:p7"}) {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestLinkFromAnotherWorkspaceOpensThere(t *testing.T) {
	dir := shortStateDir(t)
	recorder := newOpenRecorder()
	listenWithOpen(t, NewTarget(dir, "wA").Socket, "wA:p2", recorder.handle)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), NewCLI("herdr", fake.run), NewTarget(dir, "wB"), testTicketURL, "wB:p1 claude"); err != nil {
		t.Fatal(err)
	}

	want := append(openPaneArgs("wB", nil), "--env", OpenURLEnv+"="+testTicketURL, "--env", FromPaneEnv+"=wB:p1 claude")

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
		t.Fatalf("calls %+v, want %q", fake.calls, want)
	}

	if len(recorder.requests) != 0 {
		t.Fatalf("workspace A received the link: %+v", <-recorder.requests)
	}
}

func TestStaleSocketIsReplacedPerWorkspace(t *testing.T) {
	dir := shortStateDir(t)
	first, second := NewTarget(dir, "wA"), NewTarget(dir, "wB")
	listen(t, first.Socket, "wA:p2")
	writeStaleSocket(t, second.Socket)

	listen(t, second.Socket, "wB:p7")

	if paneID, err := Ping(second.Socket); err != nil || paneID != "wB:p7" {
		t.Fatalf("workspace B answered %q, err %v", paneID, err)
	}

	if paneID, err := Ping(first.Socket); err != nil || paneID != "wA:p2" {
		t.Fatalf("workspace A answered %q, err %v", paneID, err)
	}
}
