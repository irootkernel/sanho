package canonical

// M3, and the race the first cut of its fix still had.
//
// Two things close it, and both are pinned here deterministically: the clone
// is built out of place and renamed in, so the final path is never partial;
// and Open refuses a directory git resolves to somebody else's repository.
// Heavy concurrent watcher/racer loops live in race_deploy_test.go.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenRefusesADirectoryThatResolvesToAnotherRepository is the root
// cause, pinned deterministically.
//
// It needs no race at all: an empty `…/.git/sanho/canonical` inside a
// real repository is exactly the state the loser observed, and opening
// it used to succeed — against the application repository.
func TestOpenRefusesADirectoryThatResolvesToAnotherRepository(t *testing.T) {
	t.Parallel()
	app := newWorkRepo(t, "app")
	gitRun(t, app, "commit", "--quiet", "--allow-empty", "-m", "seed")
	gitRun(t, app, "remote", "add", "origin", "/somewhere/the/user/owns.git")

	appGitDir := filepath.Join(app, ".git")
	cloneDir := CloneDir(appGitDir)
	if err := os.MkdirAll(cloneDir, 0700); err != nil {
		t.Fatalf("create the clone directory: %v", err)
	}

	// Sanity: this really is the confusing state — git resolves the empty
	// directory to the application repository.
	resolved := gitLine(t, cloneDir, "rev-parse", "--absolute-git-dir")
	if samePath(resolved, cloneDir) {
		t.Fatalf("the fixture is not reproducing upward resolution: %s resolved to itself", cloneDir)
	}

	store, err := Open(appGitDir, "/the/canonical/docs.git")
	if err == nil {
		t.Fatalf("Open succeeded on a directory that is not its own repository (bound to %s)", store.dir)
	}
	if !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("error = %v, want it to name the directory as not a repository of its own", err)
	}

	// And the application repository's own remote is untouched, which is
	// what the old binding went on to rewrite.
	if got := gitLine(t, app, "config", "--get", "remote.origin.url"); got != "/somewhere/the/user/owns.git" {
		t.Fatalf("the application repository's origin is now %q", got)
	}
}

// describePartialClone returns a non-empty description when the clone
// directory exists but is not a finished clone. The three checks are the
// three states the old in-place construction passed through.
func describePartialClone(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err != nil {
		return "the directory exists but is not a git repository yet"
	}
	config, err := os.ReadFile(filepath.Join(dir, "config"))
	if err != nil {
		return "the repository has no config yet"
	}
	text := string(config)
	if !strings.Contains(text, `[remote "`+remoteName+`"]`) {
		return "the repository has no " + remoteName + " remote yet"
	}
	if !strings.Contains(text, branchConfigKey[len("sanho."):]) {
		return "the publication branch has not been resolved yet"
	}
	return ""
}

// TestBuildCloneRemovesStagingLeftovers covers the crash path: a process
// killed mid-build leaves a staging directory, and the next builder —
// which holds the lock, so nothing else can be using it — clears it
// rather than accumulating one per crash.
func TestBuildCloneRemovesStagingLeftovers(t *testing.T) {
	t.Parallel()
	origin := newOrigin(t, "main", map[string]entry{"a.md": text("a\n")})
	commonDir := t.TempDir()
	cloneDir := CloneDir(commonDir)

	parent := filepath.Dir(cloneDir)
	if err := os.MkdirAll(parent, 0700); err != nil {
		t.Fatalf("create the clone parent: %v", err)
	}
	leftover := filepath.Join(parent, cloneStagingPrefix+"crashed")
	if err := os.MkdirAll(filepath.Join(leftover, "objects"), 0700); err != nil {
		t.Fatalf("create the leftover: %v", err)
	}

	if _, err := Ensure(context.Background(), commonDir, origin); err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if _, err := os.Stat(leftover); !os.IsNotExist(err) {
		t.Fatalf("the leftover staging directory survived (%v)", err)
	}
}
