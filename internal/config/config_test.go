package config

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const helperScenarioEnv = "HERDR_JIRA_ACLI_HELPER_SCENARIO"

type helperResponse struct {
	stdout string
	stderr string
	exit   int
}

var helperScenarios = map[string]helperResponse{
	"logged-in":     {stdout: "✓ Authenticated\n  Site: acme.atlassian.net\n  Email: alice@example.com\n  Authentication Type: oauth\n"},
	"site-with-url": {stdout: "✓ Authenticated\n  Site: https://acme.atlassian.net/\n  Email: alice@example.com\n"},
	"not-logged-in": {stderr: "✗ Error: unauthorized: use 'acli jira auth login' to authenticate\n", exit: 1},
	"failed-output": {stdout: "  Site: acme.atlassian.net\n  Email: alice@example.com\n", exit: 1},
	"no-account":    {stdout: "✓ Authenticated\n"},
}

func TestHelperProcess(t *testing.T) {
	scenario := os.Getenv(helperScenarioEnv)

	if scenario == "" {
		return
	}

	if scenario == "block" {
		time.Sleep(time.Minute)
	}

	response := helperScenarios[scenario]
	fmt.Fprint(os.Stdout, response.stdout)
	fmt.Fprint(os.Stderr, response.stderr)
	os.Exit(response.exit)
}

type commandRecord struct {
	calls int
	name  string
	args  []string
}

func fakeCommand(scenario string) (CommandFunc, *commandRecord) {
	record := &commandRecord{}
	command := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		record.calls++
		record.name = name
		record.args = args
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperProcess$")
		cmd.Env = append(os.Environ(), helperScenarioEnv+"="+scenario)

		return cmd
	}

	return command, record
}

func missingCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, filepath.Join(os.TempDir(), "herdr-jira-missing-acli"), args...)
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.toml")

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

func absentConfig(t *testing.T) string {
	t.Helper()

	return filepath.Join(t.TempDir(), "config.toml")
}

func userConfigDirAt(dir string, err error) func() (string, error) {
	return func() (string, error) {
		return dir, err
	}
}

func envWith(vars map[string]string) func(string) string {
	return func(key string) string {
		return vars[key]
	}
}

func TestResolvePrecedence(t *testing.T) {
	fullFile := "site = \"file.atlassian.net\"\nemail = \"file@example.com\"\nimages = \"browser\"\n"
	tests := []struct {
		name     string
		flags    Settings
		file     string
		scenario string
		want     Settings
		wantAcli bool
	}{
		{
			name:     "flags win over file and acli",
			flags:    Settings{Site: "flag.atlassian.net", Email: "flag@example.com", Images: "inline"},
			file:     fullFile,
			scenario: "logged-in",
			want:     Settings{Site: "flag.atlassian.net", Email: "flag@example.com", Images: "inline"},
		},
		{
			name:     "file wins over acli",
			file:     fullFile,
			scenario: "logged-in",
			want:     Settings{Site: "file.atlassian.net", Email: "file@example.com", Images: "browser"},
		},
		{
			name:     "acli fills site and email",
			scenario: "logged-in",
			want:     Settings{Site: "acme.atlassian.net", Email: "alice@example.com", Images: "auto"},
			wantAcli: true,
		},
		{
			name:     "flag site with acli email",
			flags:    Settings{Site: "flag.atlassian.net"},
			scenario: "logged-in",
			want:     Settings{Site: "flag.atlassian.net", Email: "alice@example.com", Images: "auto"},
			wantAcli: true,
		},
		{
			name:     "partial file with acli site",
			file:     "email = \"file@example.com\"\n",
			scenario: "logged-in",
			want:     Settings{Site: "acme.atlassian.net", Email: "file@example.com", Images: "auto"},
			wantAcli: true,
		},
		{
			name:     "flag images over file images",
			flags:    Settings{Images: "preview"},
			file:     fullFile,
			scenario: "logged-in",
			want:     Settings{Site: "file.atlassian.net", Email: "file@example.com", Images: "preview"},
		},
		{
			name:     "site scheme and trailing slash dropped",
			flags:    Settings{Site: " https://flag.atlassian.net/ ", Email: " flag@example.com "},
			scenario: "logged-in",
			want:     Settings{Site: "flag.atlassian.net", Email: "flag@example.com", Images: "auto"},
		},
		{
			name:     "acli site with scheme",
			scenario: "site-with-url",
			want:     Settings{Site: "acme.atlassian.net", Email: "alice@example.com", Images: "auto"},
			wantAcli: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := absentConfig(t)

			if tt.file != "" {
				path = writeConfig(t, tt.file)
			}

			command, record := fakeCommand(tt.scenario)
			got, err := Resolve(context.Background(), tt.flags, path, command)

			if err != nil {
				t.Fatalf("Resolve() error = %v", err)
			}

			if got != tt.want {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}

			if (record.calls > 0) != tt.wantAcli {
				t.Errorf("acli calls = %d, want called %v", record.calls, tt.wantAcli)
			}
		})
	}
}

func TestResolveCallsAcliStatus(t *testing.T) {
	command, record := fakeCommand("logged-in")

	if _, err := Resolve(context.Background(), Settings{}, absentConfig(t), command); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	wantArgs := []string{"jira", "auth", "status"}

	if record.name != "acli" || !reflect.DeepEqual(record.args, wantArgs) {
		t.Errorf("acli call = %s %v, want acli %v", record.name, record.args, wantArgs)
	}
}

func TestResolveNotConfigured(t *testing.T) {
	tests := []struct {
		name    string
		flags   Settings
		command CommandFunc
		want    Settings
	}{
		{
			name:    "acli not logged in",
			command: scenarioCommand("not-logged-in"),
			want:    Settings{Images: "auto"},
		},
		{
			name:    "acli fails even with output",
			command: scenarioCommand("failed-output"),
			want:    Settings{Images: "auto"},
		},
		{
			name:    "acli prints no account",
			command: scenarioCommand("no-account"),
			want:    Settings{Images: "auto"},
		},
		{
			name:    "acli missing",
			command: missingCommand,
			want:    Settings{Images: "auto"},
		},
		{
			name:    "site only",
			flags:   Settings{Site: "acme.atlassian.net"},
			command: missingCommand,
			want:    Settings{Site: "acme.atlassian.net", Images: "auto"},
		},
		{
			name:    "email only",
			flags:   Settings{Email: "alice@example.com", Images: "inline"},
			command: missingCommand,
			want:    Settings{Email: "alice@example.com", Images: "inline"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(context.Background(), tt.flags, absentConfig(t), tt.command)

			if !errors.Is(err, ErrNotConfigured) {
				t.Fatalf("Resolve() error = %v, want ErrNotConfigured", err)
			}

			if got != tt.want {
				t.Errorf("Resolve() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func scenarioCommand(scenario string) CommandFunc {
	command, _ := fakeCommand(scenario)

	return command
}

func TestResolveImagesNeverFromAcli(t *testing.T) {
	command, _ := fakeCommand("logged-in")
	got, err := Resolve(context.Background(), Settings{}, absentConfig(t), command)

	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if got.Images != "auto" {
		t.Errorf("Images = %q, want auto", got.Images)
	}
}

func TestResolveConfigFileErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "invalid toml", content: "site = \n", want: "config.toml"},
		{name: "wrong type", content: "site = 12\n", want: "config.toml"},
		{name: "invalid images", content: "images = \"sixel\"\n", want: `invalid images "sixel"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, record := fakeCommand("logged-in")
			_, err := Resolve(context.Background(), Settings{}, writeConfig(t, tt.content), command)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Resolve() error = %v, want it to mention %q", err, tt.want)
			}

			if errors.Is(err, ErrNotConfigured) {
				t.Errorf("Resolve() error = %v, must not be ErrNotConfigured", err)
			}

			if record.calls != 0 {
				t.Errorf("acli calls = %d, want 0", record.calls)
			}
		})
	}
}

func TestResolveMissingConfigFile(t *testing.T) {
	command, _ := fakeCommand("logged-in")
	got, err := Resolve(context.Background(), Settings{}, filepath.Join(t.TempDir(), "absent", "config.toml"), command)

	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	want := Settings{Site: "acme.atlassian.net", Email: "alice@example.com", Images: "auto"}

	if got != want {
		t.Errorf("Resolve() = %+v, want %+v", got, want)
	}
}

func TestResolveUserConfigFallback(t *testing.T) {
	userDir := t.TempDir()
	dir := filepath.Join(userDir, "herdr-jira")

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	content := "site = \"home.atlassian.net\"\nemail = \"home@example.com\"\nimages = \"preview\"\n"

	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	path := FilePath(envWith(nil), userConfigDirAt(userDir, nil))
	got, err := Resolve(context.Background(), Settings{}, path, missingCommand)

	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	want := Settings{Site: "home.atlassian.net", Email: "home@example.com", Images: "preview"}

	if got != want {
		t.Errorf("Resolve() = %+v, want %+v", got, want)
	}
}

func TestFilePath(t *testing.T) {
	userDir := filepath.Join("home", "alice", "config")
	tests := []struct {
		name    string
		vars    map[string]string
		userDir func() (string, error)
		want    string
	}{
		{
			name:    "plugin config dir",
			vars:    map[string]string{configDirEnv: filepath.Join("srv", "herdr", "config")},
			userDir: userConfigDirAt(userDir, nil),
			want:    filepath.Join("srv", "herdr", "config", "config.toml"),
		},
		{name: "user config dir fallback", userDir: userConfigDirAt(userDir, nil), want: filepath.Join(userDir, "herdr-jira", "config.toml")},
		{name: "blank plugin config dir", vars: map[string]string{configDirEnv: "  "}, userDir: userConfigDirAt(userDir, nil), want: filepath.Join(userDir, "herdr-jira", "config.toml")},
		{name: "no user config dir", userDir: userConfigDirAt("", errors.New("$HOME is not defined")), want: ""},
		{name: "empty user config dir", userDir: userConfigDirAt("", nil), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := FilePath(envWith(tt.vars), tt.userDir); got != tt.want {
				t.Errorf("FilePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseAcliStatus(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   acliAccount
	}{
		{name: "logged in", output: helperScenarios["logged-in"].stdout, want: acliAccount{site: "acme.atlassian.net", email: "alice@example.com"}},
		{name: "not logged in", output: helperScenarios["not-logged-in"].stderr, want: acliAccount{}},
		{name: "empty", output: "", want: acliAccount{}},
		{name: "values with extra spaces", output: "Site:   acme.atlassian.net  \nEmail:\talice@example.com\n", want: acliAccount{site: "acme.atlassian.net", email: "alice@example.com"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseAcliStatus(tt.output); got != tt.want {
				t.Errorf("parseAcliStatus() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestNormalizeSite(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"acme.atlassian.net", "acme.atlassian.net"},
		{" https://acme.atlassian.net/ ", "acme.atlassian.net"},
		{"HTTPS://Acme.Atlassian.net", "acme.atlassian.net"},
		{"http://acme.atlassian.net", "acme.atlassian.net"},
		{"acme.atlassian.net/jira", "acme.atlassian.net"},
		{"https://acme.atlassian.net/jira/your-work?x=1#y", "acme.atlassian.net"},
		{"", ""},
		{"https://", ""},
		{"https://acme atlassian", ""},
	}

	for _, tt := range tests {
		if got := normalizeSite(tt.raw); got != tt.want {
			t.Errorf("normalizeSite(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestResolveGivesUpOnHangingAcli(t *testing.T) {
	command, _ := fakeCommand("block")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()

	_, err := Resolve(ctx, Settings{}, absentConfig(t), command)

	if !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("Resolve() error = %v, want ErrNotConfigured", err)
	}

	if elapsed := time.Since(start); elapsed > acliTimeout {
		t.Fatalf("Resolve() took %v with a hanging acli, want the context to stop it", elapsed)
	}
}
