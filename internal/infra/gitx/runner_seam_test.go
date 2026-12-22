package gitx

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func envLookup(env []string, key string) (string, bool) {
	prefix := key + "="
	for i := len(env) - 1; i >= 0; i-- {
		if val, ok := strings.CutPrefix(env[i], prefix); ok {
			return val, true
		}
	}
	return "", false
}

func TestWithBaseEnvAndInheritedIndexFile(t *testing.T) {
	t.Run("nil uses os.Environ", func(t *testing.T) {
		r := New(t.TempDir(), WithBaseEnv(nil))
		env := r.env()
		if val, ok := envLookup(env, "PATH"); !ok || val != os.Getenv("PATH") {
			t.Fatalf("PATH = (%q, %v), want %q", val, ok, os.Getenv("PATH"))
		}
	})

	t.Run("empty non-nil slice stays isolated", func(t *testing.T) {
		r := New(t.TempDir(), WithBaseEnv([]string{}))
		env := r.env()
		if _, ok := envLookup(env, "PATH"); ok {
			t.Fatalf("expected isolated empty baseEnv without PATH, got %v", env)
		}
		if val, ok := envLookup(env, "GIT_TERMINAL_PROMPT"); !ok || val != "0" {
			t.Fatalf("GIT_TERMINAL_PROMPT = (%q, %v), want (\"0\", true)", val, ok)
		}
	})

	t.Run("WithInheritedIndexFile checks baseEnv before os.LookupEnv regardless of order", func(t *testing.T) {
		t.Setenv(indexFileEnvVar, "/host/index")

		custom := []string{
			"PATH=/custom/bin",
			"GIT_DIR=/should/be/scrubbed",
			indexFileEnvVar + "=/base/index",
		}
		r1 := New(t.TempDir(), WithInheritedIndexFile(), WithBaseEnv(custom))
		r2 := New(t.TempDir(), WithBaseEnv(custom), WithInheritedIndexFile())
		custom[2] = indexFileEnvVar + "=/mutated/after/new"

		for name, r := range map[string]*Runner{"inherit-first": r1, "base-first": r2} {
			env := r.env()
			if val, ok := envLookup(env, indexFileEnvVar); !ok || val != "/base/index" {
				t.Errorf("%s: %s = (%q, %v), want /base/index", name, indexFileEnvVar, val, ok)
			}
			if _, ok := envLookup(env, "GIT_DIR"); ok {
				t.Errorf("%s: GIT_DIR leaked into env: %v", name, env)
			}
		}

		// Non-nil baseEnv without GIT_INDEX_FILE does not leak the host value.
		r3 := New(t.TempDir(), WithBaseEnv([]string{"PATH=/custom/bin"}), WithInheritedIndexFile())
		if val, ok := envLookup(r3.env(), indexFileEnvVar); ok {
			t.Errorf("host %s leaked into isolated baseEnv: %q", indexFileEnvVar, val)
		}

		// Explicit WithEnv overrides inherited GIT_INDEX_FILE even if specified earlier.
		r4 := New(t.TempDir(), WithEnv(indexFileEnvVar+"=/explicit/index"), WithBaseEnv(custom), WithInheritedIndexFile())
		if val, ok := envLookup(r4.env(), indexFileEnvVar); !ok || val != "/explicit/index" {
			t.Errorf("explicit %s = (%q, %v), want /explicit/index", indexFileEnvVar, val, ok)
		}

		// WithOptions clones baseEnv.
		r5 := r1.WithOptions(WithEnv("FOO=bar"))
		if !slices.Contains(r5.env(), "FOO=bar") {
			t.Errorf("WithOptions dropped extra env")
		}
		if val, ok := envLookup(r5.env(), indexFileEnvVar); !ok || val != "/base/index" {
			t.Errorf("WithOptions lost inherited baseEnv %s = (%q, %v)", indexFileEnvVar, val, ok)
		}
	})
}

func TestNewInspectionAppliesBaseEnvBeforeProbe(t *testing.T) {
	dir := t.TempDir()
	// Zero extra opts still works.
	if _, err := NewInspection(context.Background(), dir); err != nil {
		t.Fatalf("NewInspection default: %v", err)
	}

	// Prove WithBaseEnv is applied to the git --version probe itself by
	// intercepting git on PATH and recording the sentinel env var.
	shimDir := t.TempDir()
	sentinelFile := filepath.Join(t.TempDir(), "probe.env")
	shim := filepath.Join(shimDir, "git")
	script := "#!/bin/sh\nprintf '%s' \"${SEAM_PROBE_SENTINEL:-}\" > '" + sentinelFile + "'\nexit 0\n"
	if err := os.WriteFile(shim, []byte(script), 0755); err != nil {
		t.Fatalf("write git shim: %v", err)
	}
	origPath := os.Getenv("PATH")
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+origPath)
	t.Setenv("SEAM_PROBE_SENTINEL", "from-host")

	baseEnv := []string{
		"PATH=" + shimDir + string(os.PathListSeparator) + origPath,
		"SEAM_PROBE_SENTINEL=from-base",
	}
	if _, err := NewInspection(context.Background(), dir, WithBaseEnv(baseEnv)); err != nil {
		t.Fatalf("NewInspection with shim: %v", err)
	}
	got, err := os.ReadFile(sentinelFile)
	if err != nil {
		t.Fatalf("read probe sentinel (git shim did not run): %v", err)
	}
	if string(got) != "from-base" {
		t.Fatalf("probe saw SEAM_PROBE_SENTINEL=%q, want %q", string(got), "from-base")
	}
}
