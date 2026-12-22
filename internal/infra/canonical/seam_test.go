package canonical

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/domain/markers"
	"github.com/irootkernel/sanho/internal/infra/fsx"
)

func TestOptionsDefaultsAndSeams(t *testing.T) {
	t.Parallel()
	if (Options{}).scanSizeLimit() != markers.MaxScanSize {
		t.Fatalf("default scanSizeLimit = %d, want %d", (Options{}).scanSizeLimit(), markers.MaxScanSize)
	}

	remote := filepath.Join(t.TempDir(), "remote.git")
	gitRun(t, t.TempDir(), "init", "--bare", "--quiet", "-b", "main", remote)
	work := newWorkRepo(t, "seed")
	materialize(t, work, map[string]entry{
		"guide.md": text(strings.Repeat("x", 2048)),
	})
	gitRun(t, work, "add", "-A")
	gitRun(t, work, "commit", "--quiet", "-m", "seed")
	gitRun(t, work, "remote", "add", "origin", remote)
	gitRun(t, work, "push", "--quiet", "origin", "main")

	appRepo := newWorkRepo(t, "app")
	commonDir := gitLine(t, appRepo, "rev-parse", "--git-common-dir")
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(appRepo, commonDir)
	}

	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	opts := Options{
		Now:         func() time.Time { return now },
		MaxScanSize: 1024,
		Lock:        fsx.LockOptions{Timeout: 40 * time.Millisecond, PollInterval: 5 * time.Millisecond},
	}

	// EnsureWithOptions honors Lock timeout when cloneLockName is held.
	held := make(chan struct{})
	release := make(chan struct{})
	holderErr := make(chan error, 1)
	go func() {
		holderErr <- fsx.WithFlock(context.Background(), filepath.Join(commonDir, cloneLockName), func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	if _, err := EnsureWithOptions(context.Background(), commonDir, remote, opts); err == nil {
		t.Fatalf("expected EnsureWithOptions to fail while clone lock is held")
	}
	close(release)
	if hErr := <-holderErr; hErr != nil {
		t.Fatalf("holder failed: %v", hErr)
	}

	// EnsureWithOptions uses Now for recordFetch() and Age().
	store, err := EnsureWithOptions(context.Background(), commonDir, remote, opts)
	if err != nil {
		t.Fatalf("EnsureWithOptions: %v", err)
	}
	if age, ok := store.Age(); !ok || age != 0 {
		t.Fatalf("initial Age = (%v, %v), want (0, true)", age, ok)
	}
	now = now.Add(25 * time.Hour)
	if age, ok := store.Age(); !ok || age != 25*time.Hour {
		t.Fatalf("advanced Age = (%v, %v), want (25h, true)", age, ok)
	}

	// OpenWithOptions honors MaxScanSize in ReadDocument.
	opened, err := OpenWithOptions(commonDir, remote, opts)
	if err != nil {
		t.Fatalf("OpenWithOptions: %v", err)
	}
	head, _, err := opened.Head(context.Background())
	if err != nil {
		t.Fatalf("Head: %v", err)
	}
	if _, err := opened.ReadDocument(context.Background(), head, "guide.md"); !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("ReadDocument err = %v, want ErrTooLarge", err)
	}

	// OpenWithOptions honors BaseEnv on internal gitx calls.
	badCfg := filepath.Join(t.TempDir(), "bad.gitconfig")
	if err := os.WriteFile(badCfg, []byte("[broken\n"), 0644); err != nil {
		t.Fatalf("write bad gitconfig: %v", err)
	}
	badEnv := append([]string(nil), os.Environ()...)
	badEnv = append(badEnv, "GIT_CONFIG_GLOBAL="+badCfg, "GIT_CONFIG_SYSTEM="+os.DevNull)
	if _, err := OpenWithOptions(commonDir, remote, Options{BaseEnv: badEnv}); err == nil {
		t.Fatalf("expected OpenWithOptions with malformed GIT_CONFIG_GLOBAL in BaseEnv to fail")
	}

	// MergeTreeWithOptions honors Lock timeout when mergeLockName is held.
	mergeLock := filepath.Join(commonDir, mergeLockName)
	held = make(chan struct{})
	release = make(chan struct{})
	go func() {
		holderErr <- fsx.WithFlock(context.Background(), mergeLock, func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	empty := gitLine(t, appRepo, "hash-object", "-t", "tree", os.DevNull)
	if _, err := MergeTreeWithOptions(context.Background(), appRepo, empty, empty, empty, opts); !errors.Is(err, ErrMergeFailed) {
		t.Errorf("MergeTreeWithOptions err = %v, want ErrMergeFailed", err)
	}
	close(release)
	if hErr := <-holderErr; hErr != nil {
		t.Fatalf("merge holder failed: %v", hErr)
	}
}
