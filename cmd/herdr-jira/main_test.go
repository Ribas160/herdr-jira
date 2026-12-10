package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ribas160/herdr-jira/internal/config"
	"github.com/Ribas160/herdr-jira/internal/images"
	"github.com/Ribas160/herdr-jira/internal/jira"
	"github.com/Ribas160/herdr-jira/internal/theme"
	"github.com/Ribas160/herdr-jira/internal/ui"
)

const ticketURL = "https://acme.atlassian.net/browse/SHOP-1182"

func testGetenv(vars map[string]string) func(string) string {
	return func(key string) string {
		return vars[key]
	}
}

func TestParseOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		vars map[string]string
		want options
	}{
		{
			name: "default command is run",
			args: nil,
			want: options{command: commandRun},
		},
		{
			name: "explicit run",
			args: []string{"run"},
			want: options{command: commandRun},
		},
		{
			name: "toggle",
			args: []string{"toggle"},
			want: options{command: commandToggle},
		},
		{
			name: "all flags",
			args: []string{"--site", "acme.atlassian.net", "--email=dana@example.com", "--images", "preview", "run"},
			want: options{site: "acme.atlassian.net", email: "dana@example.com", images: "preview", command: commandRun},
		},
		{
			name: "flag values are trimmed",
			args: []string{"--site", " acme.atlassian.net ", "--images", " inline "},
			want: options{site: "acme.atlassian.net", images: "inline", command: commandRun},
		},
		{
			name: "images auto",
			args: []string{"--images", "auto", "toggle"},
			want: options{images: "auto", command: commandToggle},
		},
		{
			name: "images browser",
			args: []string{"--images", "browser"},
			want: options{images: "browser", command: commandRun},
		},
		{
			name: "open-url from env only",
			args: []string{"open-url"},
			vars: map[string]string{clickedURLEnv: ticketURL},
			want: options{command: commandOpenURL, url: ticketURL},
		},
		{
			name: "open-url from arg only",
			args: []string{"open-url", ticketURL},
			want: options{command: commandOpenURL, url: ticketURL},
		},
		{
			name: "open-url prefers env over arg",
			args: []string{"open-url", "https://acme.atlassian.net/browse/BILL-7"},
			vars: map[string]string{clickedURLEnv: ticketURL},
			want: options{command: commandOpenURL, url: ticketURL},
		},
		{
			name: "open-url keeps flags",
			args: []string{"--site", "acme.atlassian.net", "open-url", ticketURL},
			want: options{site: "acme.atlassian.net", command: commandOpenURL, url: ticketURL},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOptions(tt.args, testGetenv(tt.vars))

			if err != nil {
				t.Fatalf("parseOptions: %v", err)
			}

			if got != tt.want {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseOptionsUsageErrors(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		vars     map[string]string
		wantText string
	}{
		{name: "unknown command", args: []string{"frobnicate"}, wantText: `unknown command "frobnicate"`},
		{name: "open-url without url", args: []string{"open-url"}, wantText: "open-url needs a URL"},
		{name: "open-url with blank env and no arg", args: []string{"open-url"}, vars: map[string]string{clickedURLEnv: "  "}, wantText: "open-url needs a URL"},
		{name: "open-url with two urls", args: []string{"open-url", "a", "b"}, wantText: "at most one URL"},
		{name: "toggle with argument", args: []string{"toggle", "x"}, wantText: "toggle takes no arguments"},
		{name: "run with argument", args: []string{"run", "x"}, wantText: "run takes no arguments"},
		{name: "invalid images mode", args: []string{"--images", "sixel"}, wantText: `invalid --images "sixel"`},
		{name: "images mode is case sensitive", args: []string{"--images", "Auto"}, wantText: `invalid --images "Auto"`},
		{name: "images without value", args: []string{"--images"}, wantText: "flag needs an argument"},
		{name: "unknown flag", args: []string{"--host", "x"}, wantText: "flag provided but not defined"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseOptions(tt.args, testGetenv(tt.vars))

			var usageErr usageError

			if !errors.As(err, &usageErr) {
				t.Fatalf("got %v, want usage error", err)
			}

			if !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("error %q does not contain %q", err, tt.wantText)
			}
		})
	}
}

func TestParseOptionsHelp(t *testing.T) {
	_, err := parseOptions([]string{"--help"}, testGetenv(nil))

	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("got %v, want flag.ErrHelp", err)
	}
}

type uiRecorder struct {
	configs []ui.Config
	err     error
}

func (r *uiRecorder) run(cfg ui.Config) error {
	r.configs = append(r.configs, cfg)

	return r.err
}

func testUserDir(vars map[string]string, kind string) func() (string, error) {
	return func() (string, error) {
		home := vars["HOME"]

		if home == "" {
			return "", errors.New("no home directory in this test")
		}

		return filepath.Join(home, kind), nil
	}
}

func testEnv(vars map[string]string, recorder *uiRecorder) environment {
	return environment{
		getenv:        testGetenv(vars),
		goos:          "darwin",
		userConfigDir: testUserDir(vars, "config"),
		userCacheDir:  testUserDir(vars, "cache"),
		command:       helperCommand("acli-logged-out", nil),
		now:           func() time.Time { return testNow },
		loadTheme:     func() (theme.Palette, error) { return theme.Mocha(), nil },
		runUI:         recorder.run,
		runHerdr:      (&fakeHerdr{}).run,
		tokens:        &memoryStore{},
		executable:    func() (string, error) { return testBinary, nil },
		stdin:         strings.NewReader(""),
		stdout:        io.Discard,
		isTerminal:    func() bool { return false },
		readHidden:    func() ([]byte, error) { return nil, errors.New("no terminal in tests") },
	}
}

func TestRunMainExitCodes(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		uiErr      error
		wantCode   int
		wantUIRuns int
		wantStderr string
	}{
		{name: "unknown command prints usage", args: []string{"nope"}, wantCode: 2, wantStderr: "usage: herdr-jira"},
		{name: "bad images prints usage", args: []string{"--images", "sixel"}, wantCode: 2, wantStderr: "usage: herdr-jira"},
		{name: "open-url without url prints usage", args: []string{"open-url"}, wantCode: 2, wantStderr: "usage: herdr-jira"},
		{name: "help", args: []string{"-h"}, wantCode: 0, wantStderr: "usage: herdr-jira"},
		{name: "run starts the UI", args: nil, wantCode: 0, wantUIRuns: 1},
		{name: "UI failure exits 1", args: []string{"run"}, uiErr: errors.New("no tty"), wantCode: 1, wantUIRuns: 1, wantStderr: "no tty"},
		{name: "open-url without a URL prints usage", args: []string{"open-url"}, wantCode: 2, wantStderr: "open-url needs a URL"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			recorder := &uiRecorder{err: tt.uiErr}
			code := runMain(tt.args, &stderr, testEnv(map[string]string{"HOME": t.TempDir()}, recorder))

			if code != tt.wantCode {
				t.Fatalf("exit code %d, want %d (stderr %q)", code, tt.wantCode, stderr.String())
			}

			if len(recorder.configs) != tt.wantUIRuns {
				t.Fatalf("UI ran %d times, want %d", len(recorder.configs), tt.wantUIRuns)
			}

			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

const (
	helperScenarioEnv = "HERDR_JIRA_MAIN_HELPER"
	helperToken       = "test-token-value"
	testBinary        = "/opt/herdr-jira/bin/herdr-jira"
)

var testNow = time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

func TestHelperProcess(t *testing.T) {
	switch os.Getenv(helperScenarioEnv) {
	case "":
		return
	default:
		os.Exit(1)
	}
}

type commandCall struct {
	name string
	args []string
}

func helperCommand(scenario string, calls *[]commandCall) func(context.Context, string, ...string) *exec.Cmd {
	return func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if calls != nil {
			*calls = append(*calls, commandCall{name: name, args: args})
		}

		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperScenarioEnv+"="+scenario)

		return cmd
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestConnectorNotConfigured(t *testing.T) {
	var calls []commandCall
	env := testEnv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": t.TempDir()}, &uiRecorder{})
	env.command = helperCommand("acli-logged-out", &calls)

	session, err := connector(options{}, env)(context.Background())

	if !errors.Is(err, config.ErrNotConfigured) {
		t.Fatalf("got %v, want ErrNotConfigured", err)
	}

	if session.Client != nil {
		t.Fatal("client set without settings")
	}

	if len(calls) != 1 || calls[0].name != "acli" {
		t.Fatalf("calls %+v, want one acli call", calls)
	}
}

func TestConnectorNoToken(t *testing.T) {
	var calls []commandCall
	dir := writeConfig(t, "site = \"acme.atlassian.net\"\nemail = \"dana@example.com\"\n")
	store := &memoryStore{}
	env := testEnv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": dir}, &uiRecorder{})
	env.command = helperCommand("acli-logged-out", &calls)
	env.tokens = store

	session, err := connector(options{}, env)(context.Background())

	if !errors.Is(err, jira.ErrNoToken) {
		t.Fatalf("got %v, want ErrNoToken", err)
	}

	if session.Site != "acme.atlassian.net" || session.Email != "dana@example.com" || session.Client != nil {
		t.Fatalf("session %+v, want site and email without client", session)
	}

	if len(calls) != 0 {
		t.Fatalf("calls %+v, want no external commands", calls)
	}

	if want := []string{"get jira-herdr dana@example.com"}; !slices.Equal(store.calls, want) {
		t.Fatalf("store calls %v, want %v", store.calls, want)
	}
}

func TestConnectorSuccess(t *testing.T) {
	tests := []struct {
		name       string
		opts       options
		wantImages images.Mode
	}{
		{name: "auto images resolve to preview", opts: options{}, wantImages: images.Preview},
		{name: "flag overrides images", opts: options{images: "inline"}, wantImages: images.Inline},
		{name: "flags override the file", opts: options{site: "other.atlassian.net", images: "browser"}, wantImages: images.Browser},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeConfig(t, "site = \"acme.atlassian.net\"\nemail = \"dana@example.com\"\n")
			env := testEnv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": dir}, &uiRecorder{})
			env.tokens = &memoryStore{secrets: map[string]string{"jira-herdr/dana@example.com": helperToken}}

			session, err := connector(tt.opts, env)(context.Background())

			if err != nil {
				t.Fatalf("connect: %v", err)
			}

			if session.Client == nil {
				t.Fatal("no client")
			}

			if session.Images != tt.wantImages {
				t.Fatalf("images %q, want %q", session.Images, tt.wantImages)
			}

			wantSite := cmp.Or(tt.opts.site, "acme.atlassian.net")

			if session.Site != wantSite || session.Email != "dana@example.com" {
				t.Fatalf("session site %q email %q", session.Site, session.Email)
			}
		})
	}
}

func TestNewUIConfig(t *testing.T) {
	stateDir := t.TempDir()
	cacheDir := filepath.Join(stateDir, "cache")
	expired := filepath.Join(cacheDir, "10001-old.png")
	fresh := filepath.Join(cacheDir, "10002-new.png")

	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{expired, fresh} {
		if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Chtimes(expired, testNow.Add(-8*24*time.Hour), testNow.Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	if err := os.Chtimes(fresh, testNow.Add(-time.Hour), testNow.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}

	configDir := t.TempDir()
	env := testEnv(map[string]string{stateDirEnv: stateDir, "HERDR_PLUGIN_CONFIG_DIR": configDir}, &uiRecorder{})
	themeErr := errors.New("parse herdr config: bad toml")
	env.loadTheme = func() (theme.Palette, error) { return theme.Mocha(), themeErr }

	cfg := newUIConfig(options{}, env)

	if cfg.Connect == nil || cfg.Opener == nil || cfg.Now == nil {
		t.Fatalf("config missing connect, opener or clock: %+v", cfg)
	}

	if !cfg.Now().Equal(testNow) {
		t.Fatalf("clock %v, want the injected one", cfg.Now())
	}

	if cfg.Binary != testBinary {
		t.Fatalf("binary %q, want %q", cfg.Binary, testBinary)
	}

	if cfg.ConfigPath != filepath.Join(configDir, "config.toml") {
		t.Fatalf("config path %q", cfg.ConfigPath)
	}

	if want := images.NewCache(stateDir).Path("1", "a.png"); cfg.Cache.Path("1", "a.png") != want {
		t.Fatalf("cache path %q, want %q", cfg.Cache.Path("1", "a.png"), want)
	}

	if len(cfg.Warnings) != 1 || !errors.Is(cfg.Warnings[0], themeErr) {
		t.Fatalf("warnings %v, want the theme error only", cfg.Warnings)
	}

	if _, err := os.Stat(expired); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("expired cache file still there: %v", err)
	}

	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("fresh cache file removed: %v", err)
	}
}

func TestNewUIConfigWithoutStateDirDisablesCache(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	cfg := newUIConfig(options{}, testEnv(nil, &uiRecorder{}))

	if len(cfg.Warnings) != 1 || !errors.Is(cfg.Warnings[0], errNoStateDir) {
		t.Fatalf("warnings %v, want the missing state dir", cfg.Warnings)
	}

	_, err := cfg.Cache.Fetch(t.Context(), "10001", "a.png", nil)

	if !errors.Is(err, images.ErrNoCacheDir) {
		t.Fatalf("Fetch() error = %v, want ErrNoCacheDir", err)
	}

	if entries, _ := os.ReadDir(workDir); len(entries) != 0 {
		t.Fatalf("working directory got %v, want nothing written", entries)
	}
}

func TestStateDir(t *testing.T) {
	home := filepath.Join("home", "dana")
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{name: "plugin state dir", vars: map[string]string{stateDirEnv: "/state/herdr-jira", "HOME": home}, want: "/state/herdr-jira"},
		{name: "user cache dir fallback", vars: map[string]string{"HOME": home}, want: filepath.Join(home, "cache", "herdr-jira")},
		{name: "blank plugin state dir", vars: map[string]string{stateDirEnv: " ", "HOME": home}, want: filepath.Join(home, "cache", "herdr-jira")},
		{name: "no user cache dir", vars: nil, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stateDir(testEnv(tt.vars, &uiRecorder{})); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConfigPathFallsBackToUserConfigDir(t *testing.T) {
	home := filepath.Join("home", "dana")
	env := testEnv(map[string]string{"HOME": home}, &uiRecorder{})

	if got, want := configPath(env), filepath.Join(home, "config", "herdr-jira", "config.toml"); got != want {
		t.Fatalf("config path %q, want %q", got, want)
	}

	env.getenv = testGetenv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": "/plugin/config", "HOME": home})

	if got, want := configPath(env), filepath.Join("/plugin/config", "config.toml"); got != want {
		t.Fatalf("config path %q, want %q", got, want)
	}
}

func TestUIConfigCarriesThePlatform(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		env := testEnv(map[string]string{stateDirEnv: t.TempDir()}, &uiRecorder{})
		env.goos = goos

		if cfg := newUIConfig(options{}, env); cfg.Platform != goos || cfg.Opener == nil {
			t.Errorf("%s: platform %q, opener %v", goos, cfg.Platform, cfg.Opener)
		}
	}
}
