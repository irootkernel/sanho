package fsx

import (
	"context"
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestLockOptionsZeroDefaults(t *testing.T) {
	t.Parallel()
	timeout, poll := (LockOptions{}).resolve()
	if timeout != DefaultLockTimeout {
		t.Fatalf("default timeout = %v, want %v", timeout, DefaultLockTimeout)
	}
	if poll != lockPollInterval {
		t.Fatalf("default poll interval = %v, want %v", poll, lockPollInterval)
	}

	timeout, poll = (LockOptions{Timeout: -1, PollInterval: -1}).resolve()
	if timeout != DefaultLockTimeout || poll != lockPollInterval {
		t.Fatalf("non-positive options resolved to (%v, %v), want (%v, %v)", timeout, poll, DefaultLockTimeout, lockPollInterval)
	}

	timeout, poll = (LockOptions{Timeout: 120 * time.Millisecond, PollInterval: 7 * time.Millisecond}).resolve()
	if timeout != 120*time.Millisecond || poll != 7*time.Millisecond {
		t.Fatalf("explicit positive options resolved to (%v, %v), want (120ms, 7ms)", timeout, poll)
	}

	timeout, poll = (LockOptions{Timeout: 80 * time.Millisecond}).resolve()
	if timeout != 80*time.Millisecond || poll != lockPollInterval {
		t.Fatalf("partial options resolved to (%v, %v), want (80ms, %v)", timeout, poll, lockPollInterval)
	}
}

func TestWithFlockOptionsHonorsCustomTimeout(t *testing.T) {
	t.Parallel()
	lockPath := filepath.Join(t.TempDir(), "state.lock")
	held := make(chan struct{})
	release := make(chan struct{})
	holderErr := make(chan error, 1)

	go func() {
		holderErr <- WithFlock(context.Background(), lockPath, func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held

	err := WithFlockOptions(
		context.Background(),
		lockPath,
		LockOptions{Timeout: 40 * time.Millisecond, PollInterval: 5 * time.Millisecond},
		func() error { return errors.New("unexpected lock acquisition") },
	)
	close(release)
	if hErr := <-holderErr; hErr != nil {
		t.Fatalf("holder failed: %v", hErr)
	}
	if !errors.Is(err, ErrLockTimeout) {
		t.Fatalf("WithFlockOptions err = %v, want ErrLockTimeout", err)
	}

	// Verify lock is released cleanly and acquires again via default WithFlock.
	if err := WithFlock(context.Background(), lockPath, func() error { return nil }); err != nil {
		t.Fatalf("re-acquire failed: %v", err)
	}
	if err := syscall.Access(lockPath, 0); err != nil {
		t.Fatalf("lock file missing after run: %v", err)
	}
}
