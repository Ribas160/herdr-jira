//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package herdr

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"
)

const (
	lockedPingWindow   = 500 * time.Millisecond
	lockedPingInterval = 25 * time.Millisecond
)

func lockSocket(path string) (io.Closer, error) {
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)

	if err != nil {
		return nil, fmt.Errorf("open socket lock: %w", err)
	}

	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)

	if err == nil {
		return lock, nil
	}

	lock.Close()

	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, fmt.Errorf("lock socket: %w", err)
	}

	return nil, runningInstance(path)
}

// The lock holder listens right after taking the lock, so a ping in that gap fails; retry briefly
// rather than starting a second tab.
func runningInstance(path string) error {
	deadline := time.Now().Add(lockedPingWindow)

	for {
		livePane, err := Ping(path)

		if err == nil {
			return AlreadyRunningError{PaneID: livePane}
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("another %s holds %s but does not answer: %w", PluginID, path, err)
		}

		time.Sleep(lockedPingInterval)
	}
}
