package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/infra/fsx"
	"github.com/irootkernel/sanho/internal/infra/registry"
)

func TestRunWithEnvVersionParity(t *testing.T) {
	t.Parallel()
	info := BuildInfo{Version: "v0.2.10-seam", GitSHA: "0123456789abcdef0123456789abcdef01234567"}
	cases := [][]string{
		{"version", "--json"},
		{"version", "--verbose", "--json"},
		{"version", "--contract", "--json"},
	}
	for _, args := range cases {
		var out1, err1, out2, err2 bytes.Buffer
		c1 := Run(info, args, &out1, &err1)
		c2 := RunWithEnv(info, Env{}, args, &out2, &err2)
		if c1 != exitSuccess || c2 != exitSuccess {
			t.Fatalf("%v codes = (%d, %d), stderr = (%q, %q)", args, c1, c2, err1.String(), err2.String())
		}
		if !bytes.Equal(out1.Bytes(), out2.Bytes()) {
			t.Fatalf("%v stdout mismatch:\nRun:        %s\nRunWithEnv: %s", args, out1.String(), out2.String())
		}
		if !bytes.Equal(err1.Bytes(), err2.Bytes()) {
			t.Fatalf("%v stderr mismatch: %q vs %q", args, err1.String(), err2.String())
		}
	}
}

func TestOpenWorkspaceWithPolicyFailsFastWithoutGit(t *testing.T) {
	t.Parallel()
	nonRepo := t.TempDir()
	home := filepath.Join(t.TempDir(), "home")
	var stdout, stderr bytes.Buffer
	env := Env{
		WorkDir: nonRepo,
		LookupEnv: func(key string) (string, bool) {
			if key == "SANHO_HOME" {
				return home, true
			}
			return "", false
		},
		Environ: func() []string { return []string{"PATH=/nonexistent"} },
	}
	code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env, []string{"status"}, &stdout, &stderr)
	if code != exitUser {
		t.Fatalf("status exit = %d, want %d; stderr = %q", code, exitUser, stderr.String())
	}
	if !strings.Contains(stderr.String(), msgNotInWorkspace) {
		t.Fatalf("stderr = %q, want %q", stderr.String(), msgNotInWorkspace)
	}
}

func TestEnvLookupEnvAndLockTimeout(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(context.Background(), invocationKey{}, &cliState{
		env: Env{
			LookupEnv: func(key string) (string, bool) {
				if key == envAllowDocsDeletion {
					return "1", true
				}
				return "", false
			},
		},
	})
	if !allowEmptyPublish(ctx) {
		t.Fatalf("allowEmptyPublish did not honor Env.LookupEnv")
	}

	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	// ObserveWithOptions acquires the lock when state.json exists.
	if err := os.WriteFile(filepath.Join(home, "state.json"), []byte(`{"version":2,"projects":{},"workspaces":{}}`), 0600); err != nil {
		t.Fatalf("write state.json: %v", err)
	}
	held := make(chan struct{})
	release := make(chan struct{})
	holderErr := make(chan error, 1)
	go func() {
		holderErr <- fsx.WithFlock(context.Background(), filepath.Join(home, registry.LockFileName), func() error {
			close(held)
			<-release
			return nil
		})
	}()
	select {
	case <-held:
	case hErr := <-holderErr:
		t.Fatalf("holder failed before acquiring lock: %v", hErr)
	}

	var stdout, stderr bytes.Buffer
	env := Env{
		WorkDir: t.TempDir(),
		LookupEnv: func(key string) (string, bool) {
			if key == "SANHO_HOME" {
				return home, true
			}
			return "", false
		},
		LockTimeout: 40 * time.Millisecond,
	}
	code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env, []string{"state"}, &stdout, &stderr)
	close(release)
	if hErr := <-holderErr; hErr != nil {
		t.Fatalf("holder failed: %v", hErr)
	}
	if code != exitUser {
		t.Fatalf("state with held lock exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "lock") {
		t.Fatalf("state with held lock stderr = %q, want lock timeout message", stderr.String())
	}
}
