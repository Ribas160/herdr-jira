//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package herdr

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestListenLockedByUnresponsiveInstance(t *testing.T) {
	path := shortSocketPath(t)
	listen(t, path, "w1:p2")

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	server, err := Listen(path, "w1:p5", nil)

	var running AlreadyRunningError

	if server != nil || err == nil || errors.As(err, &running) || !strings.Contains(err.Error(), "does not answer") {
		t.Fatalf("server %v, err %v", server, err)
	}

	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("locked listen must not create a socket: %v", statErr)
	}
}

func TestListenWaitsForLockHolderToAnswer(t *testing.T) {
	path := shortSocketPath(t)
	lock, err := lockSocket(path)

	if err != nil {
		t.Fatal(err)
	}

	go func() {
		time.Sleep(100 * time.Millisecond)
		listener, _ := replaceSocket(path)
		server := &Server{paneID: "w1:p2", listener: listener, lock: lock}
		server.wg.Add(1)
		t.Cleanup(func() { server.Close() })

		go server.serve()
	}()

	_, err = Listen(path, "w1:p5", nil)

	var running AlreadyRunningError

	if !errors.As(err, &running) || running.PaneID != "w1:p2" {
		t.Fatalf("Listen() error = %v, want AlreadyRunningError for w1:p2", err)
	}
}

func TestConcurrentListenHasOneWinner(t *testing.T) {
	path := shortSocketPath(t)
	results := make(chan error, 2)

	for _, paneID := range []string{"w1:p2", "w1:p5"} {
		go func() {
			server, err := Listen(path, paneID, nil)

			if server != nil {
				t.Cleanup(func() { server.Close() })
			}

			results <- err
		}()
	}

	var failures []error

	for range 2 {
		if err := <-results; err != nil {
			failures = append(failures, err)
		}
	}

	var running AlreadyRunningError

	if len(failures) != 1 || !errors.As(failures[0], &running) {
		t.Fatalf("failed listens %v, want exactly one AlreadyRunningError", failures)
	}

	if _, err := Ping(path); err != nil {
		t.Fatalf("winner must answer: %v", err)
	}
}
