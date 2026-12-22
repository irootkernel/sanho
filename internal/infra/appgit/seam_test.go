package appgit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irootkernel/sanho/internal/domain/markers"
	"github.com/irootkernel/sanho/internal/infra/gitx"
)

func initSeamRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	baseEnv := append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.test",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.test",
	)
	run := gitx.New(dir, gitx.WithBaseEnv(baseEnv))
	for _, args := range [][]string{
		{"init", "--quiet", "-b", "main"},
		{"config", "user.name", "Test"},
		{"config", "user.email", "test@example.test"},
		{"-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial"},
	} {
		if _, err := run.Run(context.Background(), args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	return dir
}

func gitRunSeam(t *testing.T, dir string, args ...string) {
	t.Helper()
	baseEnv := append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
	)
	if _, err := gitx.New(dir, gitx.WithBaseEnv(baseEnv)).Run(context.Background(), args...); err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
}

func TestRepoWithExecutableAndMaxScanSizeSeam(t *testing.T) {
	t.Parallel()
	dir := initSeamRepo(t)
	customBin := filepath.Join(t.TempDir(), "custom bin", "sanho")
	if err := os.MkdirAll(filepath.Dir(customBin), 0755); err != nil {
		t.Fatalf("mkdir customBin: %v", err)
	}
	if err := os.WriteFile(customBin, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatalf("write customBin: %v", err)
	}

	repo := New(dir, "docs", gitx.New(dir)).WithExecutable(func() (string, error) {
		return customBin, nil
	})
	if repo.scanSizeLimit() != markers.MaxScanSize {
		t.Fatalf("default scanSizeLimit = %d, want %d", repo.scanSizeLimit(), markers.MaxScanSize)
	}
	if err := repo.InstallHooks(context.Background()); err != nil {
		t.Fatalf("InstallHooks: %v", err)
	}
	states, err := repo.HooksStatus(context.Background())
	if err != nil {
		t.Fatalf("HooksStatus: %v", err)
	}
	if len(states) != len(Hooks()) {
		t.Fatalf("HooksStatus count = %d, want %d", len(states), len(Hooks()))
	}
	for _, state := range states {
		if !state.Installed || state.Occurrences != 1 {
			t.Errorf("hook %s state = %+v", state.Name, state)
		}
		data, err := os.ReadFile(state.Path)
		if err != nil {
			t.Fatalf("read hook %s: %v", state.Name, err)
		}
		if !strings.Contains(string(data), customBin) {
			t.Errorf("hook %s missing custom executable %q:\n%s", state.Name, customBin, string(data))
		}
	}
	if err := repo.RemoveHooks(context.Background()); err != nil {
		t.Fatalf("RemoveHooks: %v", err)
	}
	states, err = repo.HooksStatus(context.Background())
	if err != nil {
		t.Fatalf("HooksStatus after remove: %v", err)
	}
	for _, state := range states {
		if state.Installed {
			t.Errorf("hook %s still installed after RemoveHooks", state.Name)
		}
	}

	// Nil executable and non-positive maxScanSize restore defaults.
	repo.WithExecutable(nil).WithMaxScanSize(0)
	if repo.scanSizeLimit() != markers.MaxScanSize {
		t.Fatalf("reset scanSizeLimit = %d, want %d", repo.scanSizeLimit(), markers.MaxScanSize)
	}

	// Small maxScanSize fails closed on both worktree and staged scans.
	repo.WithMaxScanSize(1024)
	docsPath := filepath.Join(dir, "docs")
	if err := os.MkdirAll(docsPath, 0755); err != nil {
		t.Fatalf("mkdir docs: %v", err)
	}
	if err := os.WriteFile(filepath.Join(docsPath, "big.md"), []byte(strings.Repeat("a", 2048)), 0644); err != nil {
		t.Fatalf("write big.md: %v", err)
	}
	if _, err := repo.ScanWorktreeDocsForMarkers(context.Background()); !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("ScanWorktreeDocsForMarkers err = %v, want ErrTooLarge", err)
	}
	gitRunSeam(t, dir, "add", "docs/big.md")
	if _, err := repo.ScanStagedDocsForMarkers(context.Background()); !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("ScanStagedDocsForMarkers err = %v, want ErrTooLarge", err)
	}
}

func TestNewInspectionForwardsGitxOptions(t *testing.T) {
	t.Parallel()
	dir := initSeamRepo(t)
	if _, err := NewInspection(context.Background(), dir, "docs"); err != nil {
		t.Fatalf("expected default NewInspection to succeed: %v", err)
	}

	cfgPath := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(cfgPath, []byte("[sanho]\n\tseam = forwarded\n"), 0644); err != nil {
		t.Fatalf("write gitconfig: %v", err)
	}
	baseEnv := append([]string(nil), os.Environ()...)
	baseEnv = append(baseEnv, "GIT_CONFIG_GLOBAL="+cfgPath, "GIT_CONFIG_SYSTEM="+os.DevNull)
	repo, err := NewInspection(context.Background(), dir, "docs", gitx.WithBaseEnv(baseEnv))
	if err != nil {
		t.Fatalf("NewInspection with WithBaseEnv: %v", err)
	}
	cfg, err := repo.git.EffectiveConfig(context.Background())
	if err != nil {
		t.Fatalf("EffectiveConfig: %v", err)
	}
	if cfg["sanho.seam"] != "forwarded" {
		t.Fatalf("EffectiveConfig sanho.seam = %q, want %q", cfg["sanho.seam"], "forwarded")
	}
}
