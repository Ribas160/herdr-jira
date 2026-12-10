package jira

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

const sampleToken = "s3cret-sample-token"

type fakeStore struct {
	secrets map[string]string
	getErr  error
	setErr  error
	calls   []string
}

func (s *fakeStore) Get(service, user string) (string, error) {
	s.calls = append(s.calls, "get "+service+" "+user)

	if s.getErr != nil {
		return "", s.getErr
	}

	secret, ok := s.secrets[service+"/"+user]

	if !ok {
		return "", keyring.ErrNotFound
	}

	return secret, nil
}

func (s *fakeStore) Set(service, user, secret string) error {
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

func TestLoadTokenFound(t *testing.T) {
	store := &fakeStore{secrets: map[string]string{"jira-herdr/alice@example.com": sampleToken + "\n"}}
	token, err := LoadToken("alice@example.com", store)

	if err != nil {
		t.Fatalf("LoadToken() error = %v", err)
	}

	if token != sampleToken {
		t.Errorf("LoadToken() token mismatch, got %d bytes", len(token))
	}

	if len(store.calls) != 1 || store.calls[0] != "get jira-herdr alice@example.com" {
		t.Errorf("calls = %v, want one get of jira-herdr/alice@example.com", store.calls)
	}
}

func TestLoadTokenNotFound(t *testing.T) {
	tests := []struct {
		name    string
		secrets map[string]string
	}{
		{name: "missing", secrets: map[string]string{"jira-herdr/bob@example.com": sampleToken}},
		{name: "blank", secrets: map[string]string{"jira-herdr/alice@example.com": " \n"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token, err := LoadToken("alice@example.com", &fakeStore{secrets: tt.secrets})

			if !errors.Is(err, ErrNoToken) {
				t.Fatalf("LoadToken() error = %v, want ErrNoToken", err)
			}

			if token != "" {
				t.Errorf("LoadToken() token = %q, want empty", token)
			}
		})
	}
}

func TestLoadTokenStoreFailure(t *testing.T) {
	_, err := LoadToken("alice@example.com", &fakeStore{getErr: errors.New("exit status 36")})

	if err == nil || errors.Is(err, ErrNoToken) {
		t.Fatalf("LoadToken() error = %v, want a keyring failure", err)
	}

	if !strings.Contains(err.Error(), "system keyring") || !strings.Contains(err.Error(), "exit status 36") {
		t.Errorf("LoadToken() error = %q, want it to mention the keyring and the reason", err)
	}
}

func TestSaveToken(t *testing.T) {
	store := &fakeStore{}

	if err := SaveToken("alice@example.com", " "+sampleToken+"\n", store); err != nil {
		t.Fatalf("SaveToken() error = %v", err)
	}

	if got := store.secrets["jira-herdr/alice@example.com"]; got != sampleToken {
		t.Errorf("stored %d bytes, want the trimmed token", len(got))
	}
}

func TestSaveTokenRejectsEmpty(t *testing.T) {
	store := &fakeStore{}
	err := SaveToken("alice@example.com", " \n", store)

	if !errors.Is(err, ErrEmptyToken) {
		t.Fatalf("SaveToken() error = %v, want ErrEmptyToken", err)
	}

	if len(store.calls) != 0 {
		t.Errorf("calls = %v, want none", store.calls)
	}
}

func TestSaveTokenStoreFailure(t *testing.T) {
	err := SaveToken("alice@example.com", sampleToken, &fakeStore{setErr: errors.New("dbus: no secret service")})

	if err == nil || !strings.Contains(err.Error(), "no secret service") {
		t.Fatalf("SaveToken() error = %v, want the store reason", err)
	}

	if strings.Contains(err.Error(), sampleToken) {
		t.Errorf("SaveToken() error contains the token: %q", err)
	}
}

// go-keyring swaps a package-wide provider and offers no way back to the real one, so every test that
// uses Keyring{} must call this first and must never reach the system keyring.
func useMockKeyring(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		keyring.MockInitWithError(err)
	} else {
		keyring.MockInit()
	}

	t.Cleanup(keyring.MockInit)
}

func TestKeyringRoundTrip(t *testing.T) {
	useMockKeyring(t, nil)

	if err := SaveToken("alice@example.com", sampleToken, Keyring{}); err != nil {
		t.Fatalf("SaveToken() error = %v", err)
	}

	token, err := LoadToken("alice@example.com", Keyring{})

	if err != nil || token != sampleToken {
		t.Fatalf("LoadToken() = %d bytes, %v; want the stored token", len(token), err)
	}

	if _, err := LoadToken("bob@example.com", Keyring{}); !errors.Is(err, ErrNoToken) {
		t.Fatalf("LoadToken(other user) error = %v, want ErrNoToken", err)
	}
}

func TestKeyringFailure(t *testing.T) {
	useMockKeyring(t, errors.New("keyring locked"))

	if _, err := LoadToken("alice@example.com", Keyring{}); err == nil || !strings.Contains(err.Error(), "keyring locked") {
		t.Fatalf("LoadToken() error = %v, want the keyring reason", err)
	}

	if err := SaveToken("alice@example.com", sampleToken, Keyring{}); err == nil || !strings.Contains(err.Error(), "keyring locked") {
		t.Fatalf("SaveToken() error = %v, want the keyring reason", err)
	}
}
