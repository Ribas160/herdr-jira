package main

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/Ribas160/herdr-jira/internal/jira"
)

type memoryStore struct {
	secrets map[string]string
	setErr  error
	calls   []string
}

func (s *memoryStore) Get(service, user string) (string, error) {
	s.calls = append(s.calls, "get "+service+" "+user)
	secret, ok := s.secrets[service+"/"+user]

	if !ok {
		return "", keyring.ErrNotFound
	}

	return secret, nil
}

func (s *memoryStore) Set(service, user, secret string) error {
	s.calls = append(s.calls, "set "+service+" "+user)

	if s.setErr != nil {
		return s.setErr
	}

	if s.secrets == nil {
		s.secrets = map[string]string{}
	}

	s.secrets[service+"/"+user] = secret

	return nil
}

type loginRun struct {
	store  *memoryStore
	stdout bytes.Buffer
	stderr bytes.Buffer
	code   int
}

func runLogin(t *testing.T, args []string, configure func(*environment)) *loginRun {
	t.Helper()
	run := &loginRun{store: &memoryStore{}}
	dir := writeConfig(t, "site = \"acme.atlassian.net\"\nemail = \"dana@example.com\"\n")
	env := testEnv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": dir}, &uiRecorder{})
	env.tokens = run.store
	env.stdout = &run.stdout

	if configure != nil {
		configure(&env)
	}

	run.code = runMain(args, &run.stderr, env)

	if strings.Contains(run.stdout.String()+run.stderr.String(), helperToken) {
		t.Fatalf("token printed: stdout %q stderr %q", run.stdout.String(), run.stderr.String())
	}

	return run
}

func (r *loginRun) stored(t *testing.T, email string) string {
	t.Helper()

	return r.store.secrets["jira-herdr/"+email]
}

func TestParseOptionsLogin(t *testing.T) {
	got, err := parseOptions([]string{"--email", "dana@example.com", "login"}, testGetenv(nil))

	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}

	if want := (options{email: "dana@example.com", command: commandLogin}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	var usageErr usageError

	if _, err := parseOptions([]string{"login", "token"}, testGetenv(nil)); !errors.As(err, &usageErr) {
		t.Fatalf("login with an argument: got %v, want usage error", err)
	}
}

func TestLoginFromTerminal(t *testing.T) {
	run := runLogin(t, []string{"login"}, func(env *environment) {
		env.isTerminal = func() bool { return true }
		env.readHidden = func() ([]byte, error) { return []byte(helperToken), nil }
		env.stdin = strings.NewReader("ignored-stdin-value\n")
	})

	if run.code != 0 {
		t.Fatalf("exit %d, stderr %q", run.code, run.stderr.String())
	}

	if run.stored(t, "dana@example.com") != helperToken {
		t.Fatalf("stored %v, want the token read from the terminal", run.store.calls)
	}

	want := "Jira API token for dana@example.com (input hidden): \nstored the Jira API token for dana@example.com\n"

	if run.stdout.String() != want {
		t.Fatalf("stdout %q, want %q", run.stdout.String(), want)
	}
}

func TestLoginFromStdin(t *testing.T) {
	run := runLogin(t, []string{"login"}, func(env *environment) {
		env.stdin = strings.NewReader("  " + helperToken + "\nsecond line\n")
		env.readHidden = func() ([]byte, error) { panic("terminal read without a terminal") }
	})

	if run.code != 0 {
		t.Fatalf("exit %d, stderr %q", run.code, run.stderr.String())
	}

	if run.stored(t, "dana@example.com") != helperToken {
		t.Fatalf("stored %v, want the first stdin line", run.store.calls)
	}

	if run.stdout.String() != "stored the Jira API token for dana@example.com\n" {
		t.Fatalf("stdout %q", run.stdout.String())
	}
}

func TestLoginStdinWithoutNewline(t *testing.T) {
	run := runLogin(t, []string{"login"}, func(env *environment) {
		env.stdin = strings.NewReader(helperToken)
	})

	if run.code != 0 || run.stored(t, "dana@example.com") != helperToken {
		t.Fatalf("exit %d, calls %v, stderr %q", run.code, run.store.calls, run.stderr.String())
	}
}

func TestLoginEmailFlag(t *testing.T) {
	run := runLogin(t, []string{"--email", "erin@example.com", "login"}, func(env *environment) {
		env.stdin = strings.NewReader(helperToken + "\n")
	})

	if run.code != 0 || run.stored(t, "erin@example.com") != helperToken {
		t.Fatalf("exit %d, calls %v, stderr %q", run.code, run.store.calls, run.stderr.String())
	}
}

func TestLoginFailures(t *testing.T) {
	tests := []struct {
		name       string
		configure  func(*environment)
		wantStderr string
	}{
		{
			name:       "empty stdin",
			configure:  func(env *environment) { env.stdin = strings.NewReader("\n") },
			wantStderr: "empty jira token: nothing stored",
		},
		{
			name: "empty terminal input",
			configure: func(env *environment) {
				env.isTerminal = func() bool { return true }
				env.readHidden = func() ([]byte, error) { return []byte("  "), nil }
			},
			wantStderr: "empty jira token: nothing stored",
		},
		{
			name: "terminal read error",
			configure: func(env *environment) {
				env.isTerminal = func() bool { return true }
				env.readHidden = func() ([]byte, error) { return nil, errors.New("interrupted") }
			},
			wantStderr: "read token: interrupted",
		},
		{
			name:       "stdin read error",
			configure:  func(env *environment) { env.stdin = failingReader{} },
			wantStderr: "read token from stdin: broken pipe",
		},
		{
			name: "store failure",
			configure: func(env *environment) {
				env.stdin = strings.NewReader(helperToken + "\n")
				env.tokens = &memoryStore{setErr: errors.New("no secret service")}
			},
			wantStderr: "store jira token in the system keyring: no secret service",
		},
		{
			name: "no email",
			configure: func(env *environment) {
				env.getenv = testGetenv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": t.TempDir()})
				env.stdin = strings.NewReader(helperToken + "\n")
			},
			wantStderr: "no Atlassian email: pass --email",
		},
		{
			name: "invalid config file",
			configure: func(env *environment) {
				env.getenv = testGetenv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": writeConfig(t, "site = [")})
				env.stdin = strings.NewReader(helperToken + "\n")
			},
			wantStderr: "config.toml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := runLogin(t, []string{"login"}, tt.configure)

			if run.code != 1 {
				t.Fatalf("exit %d, want 1", run.code)
			}

			if !strings.Contains(run.stderr.String(), tt.wantStderr) {
				t.Fatalf("stderr %q does not contain %q", run.stderr.String(), tt.wantStderr)
			}

			if slices.ContainsFunc(run.store.calls, func(call string) bool { return strings.HasPrefix(call, "set ") }) {
				t.Fatalf("token stored: %v", run.store.calls)
			}

			if strings.Contains(run.stdout.String(), "stored the Jira API token") {
				t.Fatalf("stdout %q reports success", run.stdout.String())
			}
		})
	}
}

func TestBinaryPath(t *testing.T) {
	if got := binaryPath(func() (string, error) { return testBinary, nil }); got != testBinary {
		t.Fatalf("got %q, want %q", got, testBinary)
	}

	if got := binaryPath(func() (string, error) { return "", errors.New("unsupported") }); got != "" {
		t.Fatalf("got %q, want empty on error", got)
	}
}

func TestConnectorKeyringFailure(t *testing.T) {
	dir := writeConfig(t, "site = \"acme.atlassian.net\"\nemail = \"dana@example.com\"\n")
	env := testEnv(map[string]string{"HERDR_PLUGIN_CONFIG_DIR": dir}, &uiRecorder{})
	env.tokens = failingStore{}

	session, err := connector(options{}, env)(t.Context())

	if err == nil || errors.Is(err, jira.ErrNoToken) || !strings.Contains(err.Error(), "keyring locked") {
		t.Fatalf("got %v, want the keyring failure", err)
	}

	if session.Client != nil {
		t.Fatal("client set without a token")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("broken pipe")
}

type failingStore struct{}

func (failingStore) Get(string, string) (string, error) {
	return "", errors.New("keyring locked")
}

func (failingStore) Set(string, string, string) error {
	return errors.New("keyring locked")
}

func TestLoginWithEmailFlagIgnoresBrokenConfig(t *testing.T) {
	run := runLogin(t, []string{"--email", "erin@example.com", "login"}, func(env *environment) {
		broken := writeConfig(t, "site = [not toml\n")
		vars := map[string]string{"HERDR_PLUGIN_CONFIG_DIR": broken}
		env.getenv = func(name string) string { return vars[name] }
		env.stdin = strings.NewReader(helperToken + "\n")
	})

	if run.code != 0 || run.stored(t, "erin@example.com") != helperToken {
		t.Fatalf("exit %d, stderr %q, calls %v", run.code, run.stderr.String(), run.store.calls)
	}
}
