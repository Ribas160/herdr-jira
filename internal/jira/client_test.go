package jira

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const sampleEmail = "alice@example.com"

type waitRecorder struct {
	mu    sync.Mutex
	waits []time.Duration
	sleep time.Duration
}

func (w *waitRecorder) wait(ctx context.Context, d time.Duration) error {
	w.mu.Lock()
	w.waits = append(w.waits, d)
	w.mu.Unlock()

	return sleep(ctx, w.sleep)
}

func (w *waitRecorder) recorded() []time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()

	return append([]time.Duration(nil), w.waits...)
}

func newTestClient(t *testing.T, handler http.HandlerFunc) (*Client, *waitRecorder) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	recorder := &waitRecorder{}
	client := NewClient("acme.atlassian.net", sampleEmail, sampleToken)
	client.baseURL = server.URL + apiPath
	client.timeout = 2 * time.Second
	client.wait = recorder.wait

	return client, recorder
}

func basicCredentials() string {
	return base64.StdEncoding.EncodeToString([]byte(sampleEmail + ":" + sampleToken))
}

func assertNoSecrets(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		return
	}

	text := err.Error()

	if strings.Contains(text, sampleToken) || strings.Contains(text, basicCredentials()) {
		t.Errorf("error text leaks credentials: %q", text)
	}
}

func TestNewClientDefaults(t *testing.T) {
	client := NewClient("acme.atlassian.net", sampleEmail, sampleToken)

	if client.baseURL != "https://acme.atlassian.net/rest/api/3" {
		t.Errorf("baseURL = %q", client.baseURL)
	}

	if client.timeout != 15*time.Second || client.wait == nil || client.http == nil {
		t.Errorf("NewClient() = timeout %v, wait set %v, http set %v", client.timeout, client.wait != nil, client.http != nil)
	}

	if client.downloadTimeout != 60*time.Second {
		t.Errorf("downloadTimeout = %v, want 60s", client.downloadTimeout)
	}
}

func TestDoSendsAuthAndQuery(t *testing.T) {
	var got *http.Request

	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		io.WriteString(w, `{"accountId":"5b10ac8d82e05b22cc7d4ef5","displayName":"Alice Example"}`)
	})

	var out struct {
		AccountID   string `json:"accountId"`
		DisplayName string `json:"displayName"`
	}

	query := url.Values{"orderBy": {"-created"}, "maxResults": {"100"}}

	if err := client.do(context.Background(), http.MethodGet, "/issue/SHOP-1/comment", query, nil, &out); err != nil {
		t.Fatalf("do() error = %v", err)
	}

	if got.Method != http.MethodGet || got.URL.Path != "/rest/api/3/issue/SHOP-1/comment" {
		t.Errorf("request = %s %s", got.Method, got.URL.Path)
	}

	if got.URL.Query().Get("orderBy") != "-created" || got.URL.Query().Get("maxResults") != "100" {
		t.Errorf("query = %q", got.URL.RawQuery)
	}

	if got.Header.Get("Authorization") != "Basic "+basicCredentials() {
		t.Errorf("Authorization header is not Basic email:token")
	}

	if got.Header.Get("Accept") != "application/json" || got.Header.Get("Content-Type") != "" {
		t.Errorf("Accept = %q, Content-Type = %q", got.Header.Get("Accept"), got.Header.Get("Content-Type"))
	}

	if out.AccountID != "5b10ac8d82e05b22cc7d4ef5" || out.DisplayName != "Alice Example" {
		t.Errorf("decoded = %+v", out)
	}
}

func TestDoSendsJSONBody(t *testing.T) {
	var gotBody map[string]any
	var gotContentType string

	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")

		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}

		io.WriteString(w, `{"count":42}`)
	})

	body := map[string]any{"jql": `project in (SHOP) AND statusCategory != Done`, "maxResults": 50}

	var out struct {
		Count int `json:"count"`
	}

	if err := client.do(context.Background(), http.MethodPost, "/search/approximate-count", nil, body, &out); err != nil {
		t.Fatalf("do() error = %v", err)
	}

	want := map[string]any{"jql": `project in (SHOP) AND statusCategory != Done`, "maxResults": float64(50)}

	if !reflect.DeepEqual(gotBody, want) {
		t.Errorf("body = %v, want %v", gotBody, want)
	}

	if gotContentType != "application/json" || out.Count != 42 {
		t.Errorf("Content-Type = %q, count = %d", gotContentType, out.Count)
	}
}

func TestDoEmptyBodyIsSuccess(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	out := map[string]any{"kept": true}
	body := map[string]any{"transition": map[string]string{"id": "31"}}

	if err := client.do(context.Background(), http.MethodPost, "/issue/SHOP-1/transitions", nil, body, &out); err != nil {
		t.Fatalf("do() error = %v", err)
	}

	if out["kept"] != true {
		t.Errorf("out changed on an empty body: %v", out)
	}
}

func TestDoStatusKinds(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		kind         error
		wantMessages []string
		wantFields   map[string]string
		wantText     string
	}{
		{
			name:         "bad request",
			status:       http.StatusBadRequest,
			body:         `{"errorMessages":["Unbounded JQL queries are not allowed here."],"errors":{}}`,
			wantMessages: []string{"Unbounded JQL queries are not allowed here."},
			wantText:     "Unbounded JQL queries are not allowed here.",
		},
		{
			name:       "field errors",
			status:     http.StatusBadRequest,
			body:       `{"errorMessages":[],"errors":{"resolution":"Resolution is required.","customfield_10010":"Pick a value."}}`,
			wantFields: map[string]string{"resolution": "Resolution is required.", "customfield_10010": "Pick a value."},
			wantText:   "customfield_10010: Pick a value.; resolution: Resolution is required.",
		},
		{
			name:     "unauthorized",
			status:   http.StatusUnauthorized,
			body:     "Client must be authenticated to access this resource.",
			kind:     ErrUnauthorized,
			wantText: "jira returned 401 Unauthorized",
		},
		{
			name:     "forbidden",
			status:   http.StatusForbidden,
			body:     `{"errorMessages":["You do not have permission to see this issue."]}`,
			kind:     ErrForbidden,
			wantText: "You do not have permission to see this issue.",
			wantMessages: []string{
				"You do not have permission to see this issue.",
			},
		},
		{
			name:         "not found",
			status:       http.StatusNotFound,
			body:         `{"errorMessages":["The attachment with id '10999' does not exist"],"errors":{}}`,
			kind:         ErrNotFound,
			wantMessages: []string{"The attachment with id '10999' does not exist"},
			wantText:     "The attachment with id '10999' does not exist",
		},
		{
			name:     "server error with html body",
			status:   http.StatusBadGateway,
			body:     "<html>bad gateway</html>",
			wantText: "jira returned 502 Bad Gateway",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				io.WriteString(w, tt.body)
			})

			err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, &struct{}{})

			var apiErr *APIError

			if !errors.As(err, &apiErr) {
				t.Fatalf("do() error = %v, want *APIError", err)
			}

			if apiErr.Status != tt.status || !reflect.DeepEqual(apiErr.Messages, tt.wantMessages) || !reflect.DeepEqual(apiErr.FieldErrors, tt.wantFields) {
				t.Errorf("APIError = %+v", apiErr)
			}

			if err.Error() != tt.wantText {
				t.Errorf("Error() = %q, want %q", err.Error(), tt.wantText)
			}

			if tt.kind != nil && !errors.Is(err, tt.kind) {
				t.Errorf("errors.Is(%v, %v) = false", err, tt.kind)
			}

			for _, other := range []error{ErrUnauthorized, ErrForbidden, ErrNotFound, ErrRateLimited} {
				if other != tt.kind && errors.Is(err, other) {
					t.Errorf("errors.Is(%v, %v) = true, want false", err, other)
				}
			}
		})
	}
}

func TestDoDoesNotFollowRedirects(t *testing.T) {
	followed := false

	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/media" {
			followed = true
			return
		}

		http.Redirect(w, r, "/media", http.StatusSeeOther)
	})

	err := client.do(context.Background(), http.MethodGet, "/attachment/content/10001", nil, nil, nil)

	var apiErr *APIError

	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusSeeOther {
		t.Fatalf("do() error = %v, want APIError 303", err)
	}

	if followed {
		t.Error("redirect was followed")
	}
}

func TestDoRetriesAfterRateLimit(t *testing.T) {
	calls := 0

	client, recorder := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++

		if calls == 1 {
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}

		body, _ := io.ReadAll(r.Body)

		if string(body) != `{"jql":"assignee = currentUser()"}` {
			t.Errorf("retried body = %q", body)
		}

		io.WriteString(w, `{"count":3}`)
	})
	client.timeout = 100 * time.Millisecond
	recorder.sleep = 250 * time.Millisecond

	var out struct {
		Count int `json:"count"`
	}

	body := map[string]string{"jql": "assignee = currentUser()"}

	if err := client.do(context.Background(), http.MethodPost, "/search/approximate-count", nil, body, &out); err != nil {
		t.Fatalf("do() error = %v", err)
	}

	if calls != 2 || out.Count != 3 {
		t.Errorf("calls = %d, count = %d", calls, out.Count)
	}

	if got := recorder.recorded(); !reflect.DeepEqual(got, []time.Duration{10 * time.Second}) {
		t.Errorf("waits = %v, want [10s]", got)
	}
}

func TestDoRateLimitedTwice(t *testing.T) {
	calls := 0

	client, recorder := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, nil)

	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("do() error = %v, want ErrRateLimited", err)
	}

	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}

	if got := recorder.recorded(); !reflect.DeepEqual(got, []time.Duration{maxRetryWait}) {
		t.Errorf("waits = %v, want [%v]", got, maxRetryWait)
	}
}

func TestDoAnnouncesRetryBeforeWaiting(t *testing.T) {
	calls := 0

	client, recorder := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++

		if calls == 1 {
			w.Header().Set("Retry-After", "8")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}

		io.WriteString(w, `{}`)
	})

	var announced []time.Duration
	var waitsAtNotice int
	ctx := WithRetryNotice(context.Background(), func(wait time.Duration) {
		announced = append(announced, wait)
		waitsAtNotice = len(recorder.recorded())
	})

	if err := client.do(ctx, http.MethodGet, "/myself", nil, nil, nil); err != nil {
		t.Fatalf("do() error = %v", err)
	}

	if !reflect.DeepEqual(announced, []time.Duration{8 * time.Second}) || waitsAtNotice != 0 {
		t.Errorf("announced %v with %d waits done, want [8s] before waiting", announced, waitsAtNotice)
	}
}

func TestDoWithoutRateLimitAnnouncesNothing(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{}`)
	})
	announced := false
	ctx := WithRetryNotice(context.Background(), func(time.Duration) {
		announced = true
	})

	if err := client.do(ctx, http.MethodGet, "/myself", nil, nil, nil); err != nil || announced {
		t.Errorf("do() error = %v, announced %v", err, announced)
	}
}

func TestDoRetryWaitCancelled(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	client.wait = sleep

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := client.do(ctx, http.MethodGet, "/myself", nil, nil, nil)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("do() error = %v, want the caller's context error", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	tests := []struct {
		value string
		want  time.Duration
	}{
		{value: "", want: time.Second},
		{value: "0", want: 0},
		{value: "3", want: 3 * time.Second},
		{value: "10", want: 10 * time.Second},
		{value: "120", want: 10 * time.Second},
		{value: "-1", want: time.Second},
		{value: "Wed, 21 Oct 2026 07:28:00 GMT", want: time.Second},
	}

	for _, tt := range tests {
		if got := parseRetryAfter(tt.value); got != tt.want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", tt.value, got, tt.want)
		}
	}
}

func TestDoTimeout(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	client.timeout = 50 * time.Millisecond

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, nil)

	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("do() error = %v, want ErrTimeout", err)
	}
}

func TestDoCallerCancelIsNotTimeout(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)

	err := client.do(ctx, http.MethodGet, "/myself", nil, nil, nil)

	if !errors.Is(err, context.Canceled) || errors.Is(err, ErrTimeout) {
		t.Fatalf("do() error = %v, want context.Canceled", err)
	}
}

func TestDoNetworkError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()

	client := NewClient("acme.atlassian.net", sampleEmail, sampleToken)
	client.baseURL = server.URL + apiPath

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, nil)

	if !errors.Is(err, ErrNetwork) {
		t.Fatalf("do() error = %v, want ErrNetwork", err)
	}

	assertNoSecrets(t, err)
}

func TestDoMalformedJSON(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"accountId": `)
	})

	var out map[string]any

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, &out)

	if err == nil || !strings.Contains(err.Error(), "decode jira response") {
		t.Fatalf("do() error = %v, want a decode error", err)
	}
}

func TestDoErrorTextNeverHasToken(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		echo := r.Header.Get("Authorization") + " " + sampleToken
		body, _ := json.Marshal(errorBody{ErrorMessages: []string{"rejected " + echo}, Errors: map[string]string{"token": echo}})
		w.WriteHeader(http.StatusBadRequest)
		w.Write(body)
	})

	err := client.do(context.Background(), http.MethodGet, "/myself", nil, nil, nil)

	if err == nil {
		t.Fatal("do() error = nil, want an API error")
	}

	assertNoSecrets(t, err)

	if !strings.Contains(err.Error(), redactedText) {
		t.Errorf("Error() = %q, want redacted markers", err.Error())
	}
}

func TestDoUnencodableBody(t *testing.T) {
	client := NewClient("acme.atlassian.net", sampleEmail, sampleToken)
	err := client.do(context.Background(), http.MethodPost, "/search/jql", nil, map[string]any{"bad": make(chan int)}, nil)

	if err == nil || !strings.Contains(err.Error(), "encode jira request") {
		t.Fatalf("do() error = %v, want an encode error", err)
	}
}
