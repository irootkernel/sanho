package registry

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/infra/fsx"
)

func TestOpenAndObserveWithOptionsHonorLockTimeout(t *testing.T) {
	t.Parallel()
	home := filepath.Join(t.TempDir(), "home")
	defaultFile, err := Open(home)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := defaultFile.Update(context.Background(), func(s *State) error {
		s.Projects["demo"] = Project{DocsRepoURL: "https://example.invalid/docs.git"}
		return nil
	}); err != nil {
		t.Fatalf("seed Update: %v", err)
	}

	// Zero Options preserves Open/Observe behavior.
	zeroFile, err := OpenWithOptions(home, Options{})
	if err != nil {
		t.Fatalf("OpenWithOptions zero: %v", err)
	}
	if _, _, err := ObserveWithOptions(context.Background(), home, Options{}); err != nil {
		t.Fatalf("ObserveWithOptions zero: %v", err)
	}
	if _, err := zeroFile.Read(context.Background()); err != nil {
		t.Fatalf("Read with zero options: %v", err)
	}

	opts := Options{Lock: fsx.LockOptions{Timeout: 40 * time.Millisecond, PollInterval: 5 * time.Millisecond}}
	shortFile, err := OpenWithOptions(home, opts)
	if err != nil {
		t.Fatalf("OpenWithOptions short: %v", err)
	}

	held := make(chan struct{})
	release := make(chan struct{})
	holderErr := make(chan error, 1)
	go func() {
		holderErr <- fsx.WithFlock(context.Background(), filepath.Join(home, LockFileName), func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held

	_, err = shortFile.Read(context.Background())
	if !errors.Is(err, fsx.ErrLockTimeout) {
		t.Errorf("Read err = %v, want ErrLockTimeout", err)
	}
	if err := shortFile.Update(context.Background(), func(*State) error { return nil }); !errors.Is(err, fsx.ErrLockTimeout) {
		t.Errorf("Update err = %v, want ErrLockTimeout", err)
	}
	if _, err := shortFile.ConvertLegacy(context.Background()); !errors.Is(err, fsx.ErrLockTimeout) {
		t.Errorf("ConvertLegacy err = %v, want ErrLockTimeout", err)
	}
	if _, _, err := ObserveWithOptions(context.Background(), home, opts); !errors.Is(err, fsx.ErrLockTimeout) {
		t.Errorf("ObserveWithOptions err = %v, want ErrLockTimeout", err)
	}

	close(release)
	if hErr := <-holderErr; hErr != nil {
		t.Fatalf("holder failed: %v", hErr)
	}
}
