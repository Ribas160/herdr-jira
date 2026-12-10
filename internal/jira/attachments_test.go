package jira

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const downloadLimit = 16

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("disk full")
}

func TestDownloadRequestAndBytes(t *testing.T) {
	var got *http.Request

	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		w.Header().Set("Content-Type", "image/png;charset=UTF-8")
		io.WriteString(w, "png-bytes")
	})

	var dst bytes.Buffer

	if err := client.Download(context.Background(), "20001", &dst, downloadLimit); err != nil {
		t.Fatalf("Download() error = %v", err)
	}

	if dst.String() != "png-bytes" {
		t.Errorf("downloaded %q, want png-bytes", dst.String())
	}

	if got.Method != http.MethodGet || got.URL.Path != "/rest/api/3/attachment/content/20001" || got.URL.RawQuery != "redirect=false" {
		t.Errorf("request = %s %s?%s", got.Method, got.URL.Path, got.URL.RawQuery)
	}

	if got.Header.Get("Authorization") != "Basic "+basicCredentials() || got.Header.Get("Accept") != "*/*" {
		t.Errorf("headers = Authorization set %v, Accept %q", got.Header.Get("Authorization") != "", got.Header.Get("Accept"))
	}
}

func TestDownloadNeverFollowsRedirect(t *testing.T) {
	var mediaHits atomic.Int32

	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaHits.Add(1)
		io.WriteString(w, "png-bytes")
	}))
	t.Cleanup(media.Close)

	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, media.URL+"/file/5f1c2a9e/binary", http.StatusSeeOther)
	})

	var dst bytes.Buffer
	err := client.Download(context.Background(), "20001", &dst, downloadLimit)

	var apiErr *APIError

	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusSeeOther {
		t.Fatalf("Download() error = %v, want APIError 303", err)
	}

	if mediaHits.Load() != 0 || dst.Len() != 0 {
		t.Errorf("redirect followed: media hits %d, bytes %d", mediaHits.Load(), dst.Len())
	}
}

func TestDownloadLimit(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		chunked bool
		wantErr error
	}{
		{name: "exactly the limit", body: strings.Repeat("a", downloadLimit)},
		{name: "declared length over the limit", body: strings.Repeat("a", downloadLimit+1), wantErr: ErrTooLarge},
		{name: "streamed body over the limit", body: strings.Repeat("a", downloadLimit*4), chunked: true, wantErr: ErrTooLarge},
		{name: "streamed body within the limit", body: "small", chunked: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				writeBody(w, tt.body, tt.chunked)
			})

			var dst bytes.Buffer
			err := client.Download(context.Background(), "20001", &dst, downloadLimit)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Download() error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantErr == nil && dst.String() != tt.body {
				t.Errorf("downloaded %d bytes, want %d", dst.Len(), len(tt.body))
			}
		})
	}
}

func TestDownloadNotFound(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"errorMessages":["The attachment with id '99999' does not exist"],"errors":{}}`)
	})

	var dst bytes.Buffer
	err := client.Download(context.Background(), "99999", &dst, downloadLimit)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Download() error = %v, want ErrNotFound", err)
	}

	if err.Error() != "The attachment with id '99999' does not exist" || dst.Len() != 0 {
		t.Errorf("error = %q, bytes %d", err.Error(), dst.Len())
	}

	assertNoSecrets(t, err)
}

func TestDownloadUnauthorized(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	err := client.Download(context.Background(), "20001", io.Discard, downloadLimit)

	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Download() error = %v, want ErrUnauthorized", err)
	}

	assertNoSecrets(t, err)
}

func TestDownloadErrorStatusesDoNotRetry(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway} {
		var hits atomic.Int32
		client, recorder := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(status)
		})

		err := client.Download(context.Background(), "20001", io.Discard, downloadLimit)

		var apiErr *APIError

		if !errors.As(err, &apiErr) || apiErr.Status != status {
			t.Fatalf("status %d: Download() error = %v, want an APIError", status, err)
		}

		if hits.Load() != 1 || len(recorder.recorded()) != 0 {
			t.Fatalf("status %d: %d requests, waits %v; want one request and no retry", status, hits.Load(), recorder.recorded())
		}
	}
}

func TestDownloadTimeout(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "64")
		io.WriteString(w, "partial")
		w.(http.Flusher).Flush()

		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	client.downloadTimeout = 100 * time.Millisecond

	err := client.Download(context.Background(), "20001", io.Discard, 128)

	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("Download() error = %v, want ErrTimeout", err)
	}
}

func TestDownloadUsesDownloadTimeoutNotRequestTimeout(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		io.WriteString(w, "png-bytes")
	})
	client.timeout = 50 * time.Millisecond

	if err := client.Download(context.Background(), "20001", io.Discard, downloadLimit); err != nil {
		t.Fatalf("Download() error = %v, want success within the download timeout", err)
	}
}

func TestDownloadCallerCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "png-bytes")
	})

	err := client.Download(ctx, "20001", io.Discard, downloadLimit)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Download() error = %v, want context.Canceled", err)
	}
}

func TestDownloadWriteError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "png-bytes")
	})

	err := client.Download(context.Background(), "20001", failingWriter{}, downloadLimit)

	if err == nil || errors.Is(err, ErrNetwork) || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("Download() error = %v, want a write error", err)
	}
}

func TestDownloadNetworkError(t *testing.T) {
	client, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {})
	client.baseURL = "http://127.0.0.1:1" + apiPath

	err := client.Download(context.Background(), "20001", io.Discard, downloadLimit)

	if !errors.Is(err, ErrNetwork) {
		t.Fatalf("Download() error = %v, want ErrNetwork", err)
	}

	assertNoSecrets(t, err)
}

func writeBody(w http.ResponseWriter, body string, chunked bool) {
	if !chunked {
		io.WriteString(w, body)

		return
	}

	for _, chunk := range []string{body[:len(body)/2], body[len(body)/2:]} {
		io.WriteString(w, chunk)
		w.(http.Flusher).Flush()
	}
}
