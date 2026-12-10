package herdr

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

const (
	testSite      = "acme.atlassian.net"
	testTicketURL = "https://acme.atlassian.net/browse/SHOP-1182"
)

type openRecorder struct {
	requests chan Request
}

func newOpenRecorder() *openRecorder {
	return &openRecorder{requests: make(chan Request, 4)}
}

func (r *openRecorder) handle(req Request) error {
	r.requests <- req

	return nil
}

func listenWithOpen(t *testing.T, path, paneID string, onOpen OpenHandler) {
	t.Helper()

	server, err := Listen(path, paneID, onOpen)

	if err != nil {
		t.Fatalf("Listen: %v", err)
	}

	t.Cleanup(func() { server.Close() })
}

func TestParseTicketURL(t *testing.T) {
	tests := []struct {
		name string
		site string
		raw  string
		want TicketLink
	}{
		{name: "plain", site: testSite, raw: testTicketURL, want: TicketLink{Key: "SHOP-1182", Host: testSite}},
		{name: "query", site: testSite, raw: testTicketURL + "?focusedCommentId=10042", want: TicketLink{Key: "SHOP-1182", Host: testSite}},
		{name: "fragment", site: testSite, raw: testTicketURL + "#comment-10042", want: TicketLink{Key: "SHOP-1182", Host: testSite}},
		{name: "query and fragment", site: testSite, raw: testTicketURL + "?a=1#c", want: TicketLink{Key: "SHOP-1182", Host: testSite}},
		{name: "trailing slash", site: testSite, raw: testTicketURL + "/", want: TicketLink{Key: "SHOP-1182", Host: testSite}},
		{name: "surrounding space", site: testSite, raw: "  " + testTicketURL + "\n", want: TicketLink{Key: "SHOP-1182", Host: testSite}},
		{name: "lowercase key is upper-cased", site: testSite, raw: "https://acme.atlassian.net/browse/shop-7", want: TicketLink{Key: "SHOP-7", Host: testSite}},
		{name: "host case ignored", site: testSite, raw: "https://ACME.atlassian.net/browse/BILL-877", want: TicketLink{Key: "BILL-877", Host: testSite}},
		{name: "http scheme", site: testSite, raw: "http://acme.atlassian.net/browse/OPS-96", want: TicketLink{Key: "OPS-96", Host: testSite}},
		{name: "underscore in project key", site: testSite, raw: "https://acme.atlassian.net/browse/PAY_V2-3", want: TicketLink{Key: "PAY_V2-3", Host: testSite}},
		{name: "other site is foreign", site: testSite, raw: "https://globex.atlassian.net/browse/SHOP-1", want: TicketLink{Key: "SHOP-1", Host: "globex.atlassian.net", Foreign: true}},
		{name: "unknown site is never foreign", raw: "https://globex.atlassian.net/browse/SHOP-1", want: TicketLink{Key: "SHOP-1", Host: "globex.atlassian.net"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTicketURL(tt.site, tt.raw)

			if err != nil {
				t.Fatalf("ParseTicketURL: %v", err)
			}

			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseTicketURLRejects(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "not a url", raw: "SHOP-1182"},
		{name: "bad escape", raw: "https://acme.atlassian.net/browse/%zz"},
		{name: "no scheme", raw: "acme.atlassian.net/browse/SHOP-1"},
		{name: "other scheme", raw: "ftp://acme.atlassian.net/browse/SHOP-1"},
		{name: "no host", raw: "https:///browse/SHOP-1"},
		{name: "board url", raw: "https://acme.atlassian.net/jira/software/projects/SHOP/boards/1?selectedIssue=SHOP-1"},
		{name: "project page", raw: "https://acme.atlassian.net/browse/SHOP"},
		{name: "extra path", raw: "https://acme.atlassian.net/browse/SHOP-1/edit"},
		{name: "key without number", raw: "https://acme.atlassian.net/browse/SHOP-x"},
		{name: "key starting with digit", raw: "https://acme.atlassian.net/browse/1SHOP-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTicketURL(testSite, tt.raw)

			if !errors.Is(err, ErrNotTicketURL) || got != (TicketLink{}) {
				t.Fatalf("got %+v, %v, want ErrNotTicketURL", got, err)
			}
		})
	}
}

func TestParseInvocationContext(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    InvocationContext
		wantErr bool
	}{
		{name: "empty", raw: ""},
		{name: "blank", raw: "  \n"},
		{
			name: "link click",
			raw:  `{"invocation_source":"link_click","clicked_url":"` + testTicketURL + `","focused_pane_id":"w1:p1","focused_pane_agent":"claude","tab_label":"shop","link_handler_id":"jira-issue"}`,
			want: InvocationContext{FocusedPaneID: "w1:p1", FocusedPaneAgent: "claude"},
		},
		{
			name: "nulls",
			raw:  `{"focused_pane_id":"w1:p1","focused_pane_agent":null}`,
			want: InvocationContext{FocusedPaneID: "w1:p1"},
		},
		{
			name: "workspace id",
			raw:  `{"invocation_source":"keybinding","workspace_id":"w2","workspace_label":"billing","focused_pane_id":"w2:p4"}`,
			want: InvocationContext{WorkspaceID: "w2", FocusedPaneID: "w2:p4"},
		},
		{name: "malformed", raw: `{"focused_pane_id":`, wantErr: true},
		{name: "not an object", raw: `["w1:p1"]`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseInvocationContext(tt.raw)

			if (err != nil) != tt.wantErr {
				t.Fatalf("err %v, wantErr %v", err, tt.wantErr)
			}

			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSourcePane(t *testing.T) {
	tests := []struct {
		name       string
		invocation InvocationContext
		want       string
	}{
		{name: "pane and agent", invocation: InvocationContext{FocusedPaneID: "w1:p1", FocusedPaneAgent: "claude"}, want: "w1:p1 claude"},
		{name: "pane only", invocation: InvocationContext{FocusedPaneID: "w1:p1"}, want: "w1:p1"},
		{name: "agent only", invocation: InvocationContext{FocusedPaneAgent: "claude"}, want: "claude"},
		{name: "nothing", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.invocation.SourcePane(); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestServerOpenCallsHandler(t *testing.T) {
	path := shortSocketPath(t)
	recorder := newOpenRecorder()
	listenWithOpen(t, path, "w1:p2", recorder.handle)

	resp, err := Send(path, Request{Op: OpOpen, URL: testTicketURL, FromPane: "w1:p1"})

	if err != nil || resp.PaneID != "w1:p2" {
		t.Fatalf("resp %+v, err %v", resp, err)
	}

	if got := <-recorder.requests; got != (Request{Op: OpOpen, URL: testTicketURL, FromPane: "w1:p1"}) {
		t.Fatalf("handler got %+v", got)
	}
}

func TestServerOpenRejections(t *testing.T) {
	tests := []struct {
		name    string
		onOpen  OpenHandler
		req     Request
		wantErr string
	}{
		{name: "no url", onOpen: newOpenRecorder().handle, req: Request{Op: OpOpen}, wantErr: "open needs a url"},
		{name: "no handler", req: Request{Op: OpOpen, URL: testTicketURL}, wantErr: "open is not supported"},
		{name: "handler error", onOpen: func(Request) error { return errors.New("queue full") }, req: Request{Op: OpOpen, URL: testTicketURL}, wantErr: "queue full"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := shortSocketPath(t)
			listenWithOpen(t, path, "w1:p2", tt.onOpen)

			resp, err := Send(path, tt.req)

			if err == nil || err.Error() != tt.wantErr || resp.Error != tt.wantErr {
				t.Fatalf("resp %+v, err %v, want %q", resp, err, tt.wantErr)
			}
		})
	}
}

func TestOpenURLLiveInstanceFocusesPane(t *testing.T) {
	target := NewTarget(shortStateDir(t), "w1")
	recorder := newOpenRecorder()
	listenWithOpen(t, target.Socket, "w1:p2", recorder.handle)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), NewCLI("herdr", fake.run), target, testTicketURL, "w1:p1 claude"); err != nil {
		t.Fatal(err)
	}

	if got := <-recorder.requests; got.URL != testTicketURL || got.FromPane != "w1:p1 claude" {
		t.Fatalf("handler got %+v", got)
	}

	if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, []string{"plugin", "pane", "focus", "w1:p2"}) {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestOpenURLColdStartOpensPane(t *testing.T) {
	tests := []struct {
		name     string
		fromPane string
		wantEnv  []string
	}{
		{name: "with source pane", fromPane: "w1:p1 claude", wantEnv: []string{"--env", OpenURLEnv + "=" + testTicketURL, "--env", FromPaneEnv + "=w1:p1 claude"}},
		{name: "without source pane", wantEnv: []string{"--env", OpenURLEnv + "=" + testTicketURL}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeHerdr()

			target := NewTarget(shortStateDir(t), "w1")

			if err := OpenURL(context.Background(), NewCLI("herdr", fake.run), target, testTicketURL, tt.fromPane); err != nil {
				t.Fatal(err)
			}

			want := append(openPaneArgs("w1", nil), tt.wantEnv...)

			if len(fake.calls) != 1 || !slices.Equal(fake.calls[0].args, want) {
				t.Fatalf("calls %+v, want %q", fake.calls, want)
			}
		})
	}
}

func TestOpenURLStaleSocketOpensPane(t *testing.T) {
	target := NewTarget(shortStateDir(t), "w1")
	writeStaleSocket(t, target.Socket)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), NewCLI("herdr", fake.run), target, testTicketURL, ""); err != nil {
		t.Fatal(err)
	}

	if len(fake.calls) != 1 || fake.calls[0].args[2] != "open" {
		t.Fatalf("calls %+v", fake.calls)
	}
}

func TestOpenURLRefusedLinkDoesNotOpenPane(t *testing.T) {
	target := NewTarget(shortStateDir(t), "w1")
	listenWithOpen(t, target.Socket, "w1:p2", func(Request) error { return errors.New("queue full") })
	fake := newFakeHerdr()

	err := OpenURL(context.Background(), NewCLI("herdr", fake.run), target, testTicketURL, "")

	if err == nil || !strings.Contains(err.Error(), "herdr-jira refused the link: queue full") || len(fake.calls) != 0 {
		t.Fatalf("err %v, calls %+v", err, fake.calls)
	}
}

func TestOpenURLReportsHerdrErrors(t *testing.T) {
	fake := newFakeHerdr()
	fake.err = errors.New("plugin not linked")

	err := OpenURL(context.Background(), NewCLI("herdr", fake.run), NewTarget(shortStateDir(t), "w1"), testTicketURL, "")

	if err == nil || !strings.Contains(err.Error(), "plugin not linked") {
		t.Fatalf("err %v", err)
	}
}

func TestFocusAnsweringPaneNeedsPaneID(t *testing.T) {
	fake := newFakeHerdr()

	if err := focusAnsweringPane(context.Background(), NewCLI("herdr", fake.run), ""); err == nil || len(fake.calls) != 0 {
		t.Fatalf("err %v, calls %+v", err, fake.calls)
	}
}

func TestOpenURLPeerClosingWithoutReplyOpensPane(t *testing.T) {
	target := NewTarget(shortStateDir(t), "w1")
	silentPeer(t, target.Socket, true)
	fake := newFakeHerdr()

	if err := OpenURL(context.Background(), NewCLI("herdr", fake.run), target, testTicketURL, ""); err != nil {
		t.Fatal(err)
	}

	if len(fake.calls) != 1 || fake.calls[0].args[2] != "open" {
		t.Fatalf("calls %+v", fake.calls)
	}
}
