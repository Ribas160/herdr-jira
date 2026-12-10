package opener

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"testing"
	"time"
)

const (
	helperScenarioEnv = "HERDR_JIRA_OPENER_HELPER_SCENARIO"
	exitGrace         = 5 * time.Second
	blockGrace        = 200 * time.Millisecond
	ticketURL         = "https://acme.atlassian.net/browse/SHOP-1182"
	cachedImage       = "/tmp/cache/10001-screen.png"
)

func TestHelperProcess(t *testing.T) {
	scenario := os.Getenv(helperScenarioEnv)

	if scenario == "" {
		return
	}

	if scenario == "block" {
		time.Sleep(time.Minute)
	}

	code, _ := strconv.Atoi(scenario)
	os.Exit(code)
}

type commandRecord struct {
	name string
	args []string
}

func fakeCommand(t *testing.T, scenario string) (CommandFunc, *commandRecord) {
	t.Helper()

	record := &commandRecord{}
	command := func(_ context.Context, name string, args ...string) *exec.Cmd {
		record.name = name
		record.args = args
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperScenarioEnv+"="+scenario)

		return cmd
	}

	return command, record
}

func missingCommand(_ context.Context, _ string, _ ...string) *exec.Cmd {
	return exec.Command("/nonexistent/herdr-jira-opener-test")
}

func newTestOpener(goos string, command CommandFunc) *System {
	return newOpenerWithGrace(goos, command, exitGrace)
}

func newOpenerWithGrace(goos string, command CommandFunc, grace time.Duration) *System {
	system := New(goos, command)
	system.grace = grace

	return system
}

func TestArgvPerPlatform(t *testing.T) {
	tests := []struct {
		goos        string
		wantBrowser []string
		wantPreview []string
	}{
		{goos: "darwin", wantBrowser: []string{"open", ticketURL}, wantPreview: []string{"qlmanage", "-p", cachedImage}},
		{goos: "linux", wantBrowser: []string{"xdg-open", ticketURL}, wantPreview: []string{"xdg-open", cachedImage}},
		{goos: "freebsd", wantBrowser: []string{"xdg-open", ticketURL}, wantPreview: []string{"xdg-open", cachedImage}},
		{
			goos:        "windows",
			wantBrowser: []string{"rundll32", "url.dll,FileProtocolHandler", ticketURL},
			wantPreview: []string{"rundll32", "url.dll,FileProtocolHandler", cachedImage},
		},
	}

	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			command, record := fakeCommand(t, "0")
			system := newTestOpener(tt.goos, command)

			if err := system.Browser(ticketURL); err != nil {
				t.Fatalf("Browser() error = %v", err)
			}

			requireArgv(t, "Browser", record, tt.wantBrowser)

			if err := system.Preview(cachedImage); err != nil {
				t.Fatalf("Preview() error = %v", err)
			}

			requireArgv(t, "Preview", record, tt.wantPreview)
		})
	}
}

func requireArgv(t *testing.T, call string, record *commandRecord, want []string) {
	t.Helper()

	got := append([]string{record.name}, record.args...)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s() ran %v, want %v", call, got, want)
	}
}

func TestPreviewDoesNotShareLauncherArgs(t *testing.T) {
	command, record := fakeCommand(t, "0")
	system := newTestOpener("windows", command)

	for _, path := range []string{"/tmp/a.png", "/tmp/b.png"} {
		if err := system.Preview(path); err != nil {
			t.Fatalf("Preview() error = %v", err)
		}
	}

	requireArgv(t, "Preview", record, []string{"rundll32", "url.dll,FileProtocolHandler", "/tmp/b.png"})

	if err := system.Browser(ticketURL); err != nil {
		t.Fatalf("Browser() error = %v", err)
	}

	requireArgv(t, "Browser", record, []string{"rundll32", "url.dll,FileProtocolHandler", ticketURL})
}

func TestBrowserFailure(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		command, _ := fakeCommand(t, "1")

		if err := newTestOpener(goos, command).Browser("https://acme.atlassian.net"); err == nil {
			t.Errorf("%s: Browser() error = nil, want exit error", goos)
		}
	}
}

func TestBrowserStillRunningIsSuccess(t *testing.T) {
	command, _ := fakeCommand(t, "block")

	if err := newOpenerWithGrace("linux", command, blockGrace).Browser(ticketURL); err != nil {
		t.Fatalf("Browser() error = %v, want nil while xdg-open keeps running", err)
	}
}

func TestBrowserRejectsNonWebURLs(t *testing.T) {
	urls := []string{"file:///etc/hosts", "-a Calculator", "javascript:alert(1)", "https://", "ssh://acme.atlassian.net", ""}

	for _, goos := range []string{"darwin", "linux", "windows"} {
		for _, url := range urls {
			command, record := fakeCommand(t, "0")
			err := newTestOpener(goos, command).Browser(url)

			if !errors.Is(err, ErrUnsupportedURL) {
				t.Errorf("%s: Browser(%q) error = %v, want ErrUnsupportedURL", goos, url, err)
			}

			if record.name != "" {
				t.Errorf("%s: Browser(%q) ran %s, want no command", goos, url, record.name)
			}
		}
	}
}

func TestPreviewStillRunningIsSuccess(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		command, _ := fakeCommand(t, "block")
		start := time.Now()

		if err := newOpenerWithGrace(goos, command, blockGrace).Preview(cachedImage); err != nil {
			t.Fatalf("%s: Preview() error = %v, want nil while the viewer keeps running", goos, err)
		}

		if elapsed := time.Since(start); elapsed > 5*time.Second {
			t.Errorf("%s: Preview() waited %v, want about the grace period", goos, elapsed)
		}
	}
}

func TestPreviewEarlyNonZeroExit(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		command, _ := fakeCommand(t, "3")

		if err := newTestOpener(goos, command).Preview(cachedImage); err == nil {
			t.Errorf("%s: Preview() error = nil, want early exit error", goos)
		}
	}
}

func TestPreviewStartError(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		if err := newTestOpener(goos, missingCommand).Preview(cachedImage); err == nil {
			t.Errorf("%s: Preview() error = nil, want start error", goos)
		}
	}
}

func TestPreviewRefusesActiveFilesOffMacOS(t *testing.T) {
	paths := []string{"/tmp/cache/1-run.hta", "/tmp/cache/2-setup.exe", "/tmp/cache/3-x.bat", "/tmp/cache/4-a.js",
		"/tmp/cache/5-link.lnk", "/tmp/cache/6-icon.svg", "/tmp/cache/7-app.desktop", "/tmp/cache/8-noext"}
	for _, goos := range []string{"linux", "windows", "freebsd"} {
		for _, path := range paths {
			command, record := fakeCommand(t, "0")
			err := newTestOpener(goos, command).Preview(path)

			if !errors.Is(err, ErrUnsupportedFile) || record.name != "" {
				t.Errorf("%s: Preview(%q) error = %v, ran %q; want ErrUnsupportedFile and no command", goos, path, err, record.name)
			}
		}
	}
}

func TestPreviewOnMacOSAcceptsAnyFile(t *testing.T) {
	command, record := fakeCommand(t, "0")

	if err := newTestOpener("darwin", command).Preview("/tmp/cache/1-setup.exe"); err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	requireArgv(t, "Preview", record, []string{"qlmanage", "-p", "/tmp/cache/1-setup.exe"})
}

func TestCanPreview(t *testing.T) {
	tests := []struct {
		goos, name, mimeType string
		want                 bool
	}{
		{"darwin", "setup.exe", "application/octet-stream", true},
		{"linux", "screen.png", "image/png", true},
		{"linux", "SCREEN.PNG", "", true},
		{"windows", "photo.jpeg", "image/jpeg; charset=binary", true},
		{"windows", "spec.pdf", "application/pdf", true},
		{"linux", "notes.txt", "text/plain", true},
		{"windows", "run.hta", "application/hta", false},
		{"windows", "fake.png", "application/x-msdownload", false},
		{"linux", "logo.svg", "image/svg+xml", false},
		{"linux", "page.html", "text/html", false},
		{"windows", "report.png", "not a mime type;;", false},
		{"windows", "archive.zip", "application/zip", false},
	}

	for _, tt := range tests {
		if got := CanPreview(tt.goos, tt.name, tt.mimeType); got != tt.want {
			t.Errorf("CanPreview(%q, %q, %q) = %v, want %v", tt.goos, tt.name, tt.mimeType, got, tt.want)
		}
	}
}

func TestNewUsesOneSecondGrace(t *testing.T) {
	if got := New("darwin", missingCommand).grace; got != time.Second {
		t.Errorf("New().grace = %v, want 1s", got)
	}
}

func TestUsesQuickLook(t *testing.T) {
	for goos, want := range map[string]bool{"darwin": true, "linux": false, "windows": false, "freebsd": false} {
		if got := UsesQuickLook(goos); got != want {
			t.Errorf("UsesQuickLook(%q) = %v, want %v", goos, got, want)
		}
	}
}
