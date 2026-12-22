package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Scenario 1 — init on a seeded canonical.
func TestInitFreshOnSeededCanonical(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})

	out := w.initWorkspace()
	requireContains(t, "init output", out.stdout, "workspace initialized")

	// Canonical content became this workspace's docs.
	if got := readFile(t, w.appPath("docs", "api.md")); got != "canonical api\n" {
		t.Fatalf("docs/api.md = %q, want canonical content", got)
	}

	// v2 config and base file.
	config := readFile(t, w.appPath(".sanho.json"))
	requireContains(t, "config", config, `"schema_version": 2`)
	requireContains(t, "config", config, `"docs_repo_url"`)
	requireNotContains(t, "config", config, "socket_path")

	base := readFile(t, w.appPath(".sanho_base.json"))
	requireContains(t, "base file", base, `"version": 2`)
	requireContains(t, "base file", base, w.canonicalHead())

	// The six hooks, one line each; post-commit is gone in v0.2.
	wantHooks := map[string]string{
		"pre-commit":    "hook pre-commit",
		"commit-msg":    `hook commit-msg "$1"`,
		"pre-push":      `hook pre-push "$@"`,
		"post-checkout": `hook post-checkout "$@"`,
		"post-merge":    "hook post-merge",
		"post-rewrite":  `hook post-rewrite "$@"`,
	}
	for name, line := range wantHooks {
		content := readFile(t, w.hookPath(name))
		requireContains(t, "hook "+name, content, line)
		requireNotContains(t, "hook "+name, content, "sanho "+line)
	}
	if fileExists(t, w.hookPath("post-commit")) {
		t.Error("a post-commit hook was installed; v0.2 has none")
	}

	// .gitignore carries the v2 and legacy names.
	gitignore := readFile(t, w.appPath(".gitignore"))
	for _, entry := range []string{".sanho.json", ".sanho.json.bak", ".sanho_base.json", ".sanho_docs_hash", ".sanho_docs_hash.bak"} {
		requireContains(t, ".gitignore", gitignore, entry)
	}

	// The private clone lives under the git common dir (the private-clone contract).
	if !fileExists(t, w.appPath(".git", "sanho", "canonical")) {
		t.Fatal("the private canonical clone was not created")
	}

	// The registry knows the project and this workspace.
	state := w.sanho(w.app, "state", "--json").stdout
	requireContains(t, "state", state, `"project": "product"`)
	requireContains(t, "state", state, w.origin)
}

func TestInitRefusesCustomHooksPathBeforeMutation(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	custom := w.appPath(".githooks")
	mkdirAll(t, custom)
	foreign := "#!/bin/sh\necho foreign\n"
	writeFile(t, filepath.Join(custom, "pre-commit"), foreign)
	w.git(w.app, "config", "core.hooksPath", custom)

	refused := w.run(w.app, "init",
		"--project", "product",
		"--docs-repo-url", w.origin,
		"--actor-email", "author@example.test")
	if refused.exitCode != 1 {
		t.Fatalf("init exited %d, want 1\n%s", refused.exitCode, refused.combined())
	}
	requireContains(t, "init refusal", refused.stderr, "custom core.hooksPath")
	requireContains(t, "init refusal", refused.stderr, custom)
	for _, path := range []string{".sanho.json", ".sanho_base.json", ".gitignore", filepath.Join(".git", "sanho", "canonical")} {
		if fileExists(t, w.appPath(path)) {
			t.Errorf("refused init created %s", path)
		}
	}
	if got := readFile(t, filepath.Join(custom, "pre-commit")); got != foreign {
		t.Fatalf("custom hook changed from %q to %q", foreign, got)
	}
	if fileExists(t, filepath.Join(w.home, "state.json")) {
		t.Fatal("refused init wrote the registry")
	}
}

func TestInitManagesRepositoryLocalCustomHooksWithExplicitOptIn(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	custom := w.appPath(".githooks")
	mkdirAll(t, custom)
	foreign := "#!/bin/sh\necho foreign\n"
	writeFile(t, filepath.Join(custom, "pre-commit"), foreign)
	w.git(w.app, "config", "core.hooksPath", ".githooks")

	w.sanho(w.app, "init",
		"--project", "product",
		"--docs-repo-url", w.origin,
		"--actor-email", "author@example.test",
		"--manage-custom-hooks")

	config := readFile(t, w.appPath(".sanho.json"))
	requireContains(t, "config", config, `"hook_mode": "custom"`)
	requireContains(t, "config", config, `"hook_dir": ".githooks"`)
	preCommit := readFile(t, filepath.Join(custom, "pre-commit"))
	requireContains(t, "custom pre-commit", preCommit, "echo foreign")
	requireContains(t, "custom pre-commit", preCommit, "command -v sanho")
	requireNotContains(t, "custom pre-commit", preCommit, "'/")
	for _, name := range []string{"commit-msg", "pre-push", "post-checkout", "post-merge", "post-rewrite"} {
		if !fileExists(t, filepath.Join(custom, name)) {
			t.Errorf("custom hook %s was not installed", name)
		}
	}
	if fileExists(t, w.hookPath("pre-commit")) {
		t.Fatal("the default hook directory was mutated")
	}
	w.git(w.app, "add", "-A")
	w.git(w.app, "commit", "-m", "docs: adopt canonical")
	w.commitDocs("docs: custom hooks execute", map[string]string{"api.md": "custom hook update\n"})
	requireContains(t, "commit message", w.headMessage(), "docs-base:")
	push := w.push()
	if push.exitCode != 0 {
		t.Fatalf("push through custom pre-push failed\n%s", push.combined())
	}
	if got := w.canonicalFile(w.canonicalHead(), "api.md"); got != "custom hook update\n" {
		t.Fatalf("canonical api.md = %q", got)
	}
	doctor := w.sanho(w.app, "doctor", "--json").stdout
	requireContains(t, "doctor", doctor, `"warnings": 0`)

	prePush := filepath.Join(custom, "pre-push")
	writeFile(t, prePush, "#!/bin/sh\n# keep this comment\n")
	w.sanho(w.app, "doctor", "--fix")
	requireContains(t, "repaired custom pre-push", readFile(t, prePush), `sanho hook pre-push "$@"`)

	w.sanho(w.app, "clean", "-y")
	cleanedPreCommit := readFile(t, filepath.Join(custom, "pre-commit"))
	requireContains(t, "cleaned pre-commit", cleanedPreCommit, "echo foreign")
	requireNotContains(t, "cleaned pre-commit", cleanedPreCommit, "sanho hook")
	requireContains(t, "cleaned pre-push", readFile(t, prePush), "# keep this comment")
	requireNotContains(t, "cleaned pre-push", readFile(t, prePush), "sanho hook")
}

func TestDoctorRefusesToRepairManagedHooksAfterCorePathChanges(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	custom := w.appPath(".githooks")
	mkdirAll(t, custom)
	w.git(w.app, "config", "core.hooksPath", ".githooks")
	w.sanho(w.app, "init",
		"--project", "product",
		"--docs-repo-url", w.origin,
		"--actor-email", "author@example.test",
		"--manage-custom-hooks")
	before := readFile(t, filepath.Join(custom, "pre-commit"))
	mkdirAll(t, w.appPath(".other-hooks"))
	w.git(w.app, "config", "core.hooksPath", ".other-hooks")

	out := w.sanho(w.app, "doctor", "--fix", "--json").stdout
	requireContains(t, "doctor", out, "core.hooksPath no longer matches")
	if got := readFile(t, filepath.Join(custom, "pre-commit")); got != before {
		t.Fatalf("doctor changed the configured hook after core.hooksPath moved")
	}
	if fileExists(t, w.appPath(".other-hooks", "pre-commit")) {
		t.Fatal("doctor wrote the new unapproved custom hook directory")
	}
}

func TestDoctorDoesNotRepairCustomHooksPath(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()
	custom := w.appPath(".githooks")
	mkdirAll(t, custom)
	foreign := "#!/bin/sh\necho foreign\n"
	writeFile(t, filepath.Join(custom, "pre-commit"), foreign)
	w.git(w.app, "config", "core.hooksPath", custom)
	defaultBefore := readFile(t, w.appPath(".git", "hooks", "pre-commit"))

	for _, args := range [][]string{{"doctor"}, {"doctor", "--fix"}} {
		out := w.sanho(w.app, args...)
		requireContains(t, strings.Join(args, " "), out.stdout, "custom core.hooksPath")
		if got := readFile(t, filepath.Join(custom, "pre-commit")); got != foreign {
			t.Fatalf("%s changed custom hook from %q to %q", strings.Join(args, " "), foreign, got)
		}
		if got := readFile(t, w.appPath(".git", "hooks", "pre-commit")); got != defaultBefore {
			t.Fatalf("%s changed the default hook", strings.Join(args, " "))
		}
	}
}

func TestStatusAndDoctorExposePublicationMissedDuringHookOutage(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()
	canonicalBefore := w.canonicalHead()
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push", "post-checkout", "post-merge", "post-rewrite"} {
		if err := os.Chmod(w.hookPath(name), 0644); err != nil {
			t.Fatalf("disable hook %s: %v", name, err)
		}
	}

	w.commitDocs("docs: committed during hook outage", map[string]string{"api.md": "outage edit\n"})
	if pushed := w.push(); pushed.exitCode != 0 {
		t.Fatalf("app push during hook outage failed\n%s", pushed.combined())
	}
	if got := w.canonicalHead(); got != canonicalBefore {
		t.Fatalf("canonical moved during hook outage from %s to %s", canonicalBefore, got)
	}
	requireContains(t, "status", w.sanho(w.app, "status").stdout, "publish   : committed docs changes are pending publication")

	var status struct {
		Publication struct {
			Known   bool `json:"known"`
			Pending bool `json:"pending"`
		} `json:"publication"`
	}
	statusJSON := w.sanho(w.app, "status", "--json").stdout
	if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
		t.Fatalf("parse status JSON: %v\n%s", err, statusJSON)
	}
	if !status.Publication.Known || !status.Publication.Pending {
		t.Fatalf("publication = %+v, want known and pending", status.Publication)
	}

	fixed := w.sanho(w.app, "doctor", "--fix")
	requireContains(t, "doctor --fix", fixed.stdout, "make another docs-changing commit, then run 'git push'")
	if noUpdate := w.push(); noUpdate.exitCode != 0 {
		t.Fatalf("no-op push after repair failed\n%s", noUpdate.combined())
	}
	if got := w.canonicalHead(); got != canonicalBefore {
		t.Fatalf("a no-op app push unexpectedly republished docs: %s", got)
	}

	w.commitDocs("docs: republish after hook repair", map[string]string{"api.md": "republished edit\n"})
	if pushed := w.push(); pushed.exitCode != 0 {
		t.Fatalf("push after the advised commit failed\n%s", pushed.combined())
	}
	if got := w.canonicalFile(w.canonicalHead(), "api.md"); got != "republished edit\n" {
		t.Fatalf("canonical api.md = %q, want republished content", got)
	}
	statusJSON = w.sanho(w.app, "status", "--json").stdout
	if err := json.Unmarshal([]byte(statusJSON), &status); err != nil {
		t.Fatalf("parse converged status JSON: %v\n%s", err, statusJSON)
	}
	if !status.Publication.Known || status.Publication.Pending {
		t.Fatalf("converged publication = %+v, want known and not pending", status.Publication)
	}
}

// Scenario 2 — init on an empty canonical, then the first push
// bootstraps it (the publication contract bootstrap).
func TestInitOnEmptyCanonicalThenFirstPushPublishes(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)

	out := w.initWorkspace()
	requireContains(t, "init output", out.combined(),
		"canonical repository is empty; your first push will publish docs")
	if fileExists(t, w.appPath(".sanho_base.json")) {
		t.Fatal("a base file was written against an empty canonical")
	}

	// Sync has nothing to do and says so, rather than failing.
	sync := w.sanho(w.app, "sync")
	requireContains(t, "sync output", sync.stdout, "no commits yet")

	// The first push creates canonical's root commit.
	w.commitDocs("docs: first draft", map[string]string{"api.md": "first draft\n"})
	push := w.push()
	if push.exitCode != 0 {
		t.Fatalf("the bootstrap push failed\n%s", push.combined())
	}
	requireContains(t, "push output", push.combined(), "published docs")

	head := w.canonicalHead()
	if got := w.canonicalFile(head, "api.md"); got != "first draft\n" {
		t.Fatalf("canonical api.md = %q, want the published draft", got)
	}
	// A root commit: nothing before it.
	if parents := strings.TrimSpace(w.git(w.origin, "rev-list", "--count", head).stdout); parents != "1" {
		t.Fatalf("canonical history has %s commits, want 1 root commit", parents)
	}

	// The base advanced to what was published (the publication contract step 6).
	requireContains(t, "base file", readFile(t, w.appPath(".sanho_base.json")), head)
}

// Scenario 3 — the P2 principle at CLI level: a code-only commit
// succeeds while canonical is unreachable. The audit's Critical C1 was
// exactly this failing.
func TestCommitSucceedsWhileCanonicalIsUnreachable(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	// Point the private clone at a path that does not exist. This is the
	// offline state as the clone experiences it, and it is permanent, so
	// a hook that reaches for the network cannot accidentally pass.
	clone := w.appPath(".git", "sanho", "canonical")
	w.git(clone, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "vanished.git"))

	// A sync-state read failure that is not corruption is equally unable
	// to veto a commit. A directory at the note path makes os.ReadFile
	// fail before JSON parsing, driving the distinct fail-open branch.
	mkdirAll(t, w.appPath(".git", "sanho", "sync.json"))

	writeFile(t, w.appPath("src", "main.go"), "package main\n")
	w.git(w.app, "add", "-A")
	commit := w.gitExit(w.app, "commit", "-m", "feat: add main")
	if commit.exitCode != 0 {
		t.Fatalf("a code-only commit failed with canonical unreachable (exit %d)\n%s",
			commit.exitCode, commit.combined())
	}
	requireContains(t, "commit diagnostic", commit.combined(), "skipped the sync-state check")

	// And a docs commit too: the commit path never opens a connection.
	docs := w.commitDocs("docs: local edit", map[string]string{"api.md": "local edit\n"})
	if docs.exitCode != 0 {
		t.Fatalf("a docs commit failed with canonical unreachable\n%s", docs.combined())
	}
}

// Scenario 4 — commit-msg stamps the trailer pair (the provenance contract).
func TestDocsCommitIsStampedWithProvenanceTrailers(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()
	head := w.canonicalHead()

	w.commitDocs("docs: local edit", map[string]string{"api.md": "local edit\n"})

	message := w.headMessage()
	requireContains(t, "commit message", message, "docs-base: "+head)
	requireContains(t, "commit message", message, "docs-base-tree: ")

	// Both keys appear exactly once.
	if got := strings.Count(message, "docs-base:"); got != 1 {
		t.Fatalf("docs-base appears %d times, want 1:\n%s", got, message)
	}
}

// Scenario 5 — an out-of-band canonical advance shows up as a pre-commit
// warning and in status (the commit-hook contract).
func TestOutOfBandAdvanceWarnsOnCommitAndShowsInStatus(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	w.advanceCanonical(map[string]string{
		"api.md":   "canonical api\n",
		"guide.md": "new upstream guide\n",
	}, "canonical: add guide")

	// Nothing is known until a fetch: the commit path never fetches.
	refreshed := w.sanho(w.app, "status", "--refresh")
	requireContains(t, "status", refreshed.stdout, "behind 1")
	requireContains(t, "status", refreshed.stdout, "will merge cleanly")

	// The next commit carries the one-line warning and still succeeds.
	writeFile(t, w.appPath("src", "main.go"), "package main\n")
	w.git(w.app, "add", "-A")
	commit := w.gitExit(w.app, "commit", "-m", "feat: unrelated code")
	if commit.exitCode != 0 {
		t.Fatalf("commit failed on a stale base (exit %d)\n%s", commit.exitCode, commit.combined())
	}
	requireContains(t, "pre-commit warning", commit.combined(),
		"sanho: docs base is 1 commits behind")
	requireContains(t, "pre-commit warning", commit.combined(), "'sanho sync' will merge cleanly")
}

// Scenario 6 — a clean sync creates the user-authored sync commit.
func TestCleanSyncCreatesTheSyncCommit(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	target := w.advanceCanonical(map[string]string{
		"api.md":   "canonical api\n",
		"guide.md": "new upstream guide\n",
	}, "canonical: add guide")

	out := w.sanho(w.app, "sync")
	requireContains(t, "sync output", out.stdout, "synced docs to "+target[:12])

	if got := readFile(t, w.appPath("docs", "guide.md")); got != "new upstream guide\n" {
		t.Fatalf("docs/guide.md = %q, want the upstream content", got)
	}
	subject := strings.TrimSpace(w.git(w.app, "log", "-1", "--format=%s").stdout)
	if subject != "[SANHO] Sync docs to "+target[:12] {
		t.Fatalf("sync commit subject = %q, want '[SANHO] Sync docs to %s'", subject, target[:12])
	}
	// Sync creates an ordinary commit authored by the user under the
	// company-wide Sanho subject convention.
	requireContains(t, "sync commit subject", subject, "[SANHO]")
}

// Scenario 7 — push publishes, with the publication contract canonical subject format.
func TestPushPublishesWithTheCanonicalSubjectFormat(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	w.commitDocs("docs: local edit", map[string]string{"api.md": "local edit\n"})
	push := w.push()
	if push.exitCode != 0 {
		t.Fatalf("push failed\n%s", push.combined())
	}
	requireContains(t, "push output", push.combined(), "published docs")

	head := w.canonicalHead()
	if got := w.canonicalFile(head, "api.md"); got != "local edit\n" {
		t.Fatalf("canonical api.md = %q, want the pushed content", got)
	}

	// [SANHO] Publish docs from <repo>/<branch> (<N> app commits)
	subject := w.canonicalSubject(head)
	if !strings.HasPrefix(subject, "[SANHO] Publish docs from code/main (") || !strings.HasSuffix(subject, " app commits)") {
		t.Fatalf("canonical subject = %q, want '[SANHO] Publish docs from code/main (<N> app commits)'", subject)
	}
	body := w.git(w.origin, "log", "-1", "--format=%b", head).stdout
	requireContains(t, "canonical body", body, "source: ")
	requireContains(t, "canonical body", body, "commits:")
	requireContains(t, "canonical body", body, "docs: local edit")
}

// Scenario 8 — the full conflict route: push rejected (template 3) →
// sync (template 2) → resolve → add → commit → push succeeds. This is
// the guidance-closure path in miniature: every command the tool names
// actually works in the state it was named.
func TestConflictRouteFromPushRejectionToSuccessfulPush(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "line one\nline two\n"})
	w.initAndAdoptDocs()

	w.commitDocs("docs: my edit", map[string]string{"api.md": "line one\nMINE\n"})
	w.advanceCanonical(map[string]string{"api.md": "line one\nTHEIRS\n"}, "canonical: their edit")

	// Push is rejected with the guidance contract template 3.
	push := w.push()
	if push.exitCode == 0 {
		t.Fatal("the conflicting push succeeded, want a rejection")
	}
	rejected := push.combined()
	requireContains(t, "push rejection", rejected, "sanho: your docs changes conflict with upstream (base ")
	requireContains(t, "push rejection", rejected, "Run 'sanho sync', resolve, commit, then push again.")
	requireContains(t, "push rejection", rejected, "error: push rejected")

	// Nothing was published.
	if head := w.canonicalHead(); w.canonicalFile(head, "api.md") != "line one\nTHEIRS\n" {
		t.Fatal("the rejected push changed canonical")
	}

	// The advised command runs, and reports the guidance contract template 2.
	sync := w.sanho(w.app, "sync")
	conflictOutput := sync.stdout
	requireContains(t, "sync conflict", conflictOutput, "sanho: merged docs with upstream — 1 files have conflicts:")
	requireContains(t, "sync conflict", conflictOutput, "  docs/api.md")
	requireContains(t, "sync conflict", conflictOutput, "Resolve the markers, then:  git add docs/ && git commit")
	requireContains(t, "sync conflict", conflictOutput, "Then complete the sync:     sanho sync --continue")
	requireContains(t, "sync conflict", conflictOutput, "To undo this sync:          sanho sync --abort")

	// The markers carry the merge contract labels, not temp paths (audit L1).
	conflicted := readFile(t, w.appPath("docs", "api.md"))
	requireContains(t, "conflict markers", conflicted, "<<<<<<< sanho-ours")
	requireContains(t, "conflict markers", conflicted, ">>>>>>> sanho-upstream")

	// Committing while markers remain is blocked. The sync-note gate
	// answers first, on purpose: an unresolved sync leaves markers by
	// construction, so "finish or abort the sync" is the useful reading
	// of the state, not "you have markers" (the commit-hook contract).
	w.git(w.app, "add", "docs/api.md")
	blocked := w.gitExit(w.app, "commit", "-m", "docs: resolve")
	if blocked.exitCode == 0 {
		t.Fatal("a commit with staged conflict markers succeeded, want it blocked")
	}
	reminder := blocked.combined()
	requireContains(t, "marker gate", reminder, "sanho: a sync is in progress — 1 files still have conflicts:")
	requireContains(t, "marker gate", reminder, "  docs/api.md")
	requireContains(t, "marker gate", reminder, "Resolve the markers, then:  git add docs/ && git commit")
	requireContains(t, "marker gate", reminder, "Then complete the sync:     sanho sync --continue")
	requireContains(t, "marker gate", reminder, "To undo this sync:          sanho sync --abort")

	// Resolve the standard way, and then say so. The commit is ordinary
	// git work; the sync ends when the user completes it, which is the
	// step template 2 named two lines above.
	writeFile(t, w.appPath("docs", "api.md"), "line one\nRESOLVED\n")
	w.git(w.app, "add", "docs/api.md")
	w.git(w.app, "commit", "-m", "docs: resolve the conflict")

	early := w.push()
	if early.exitCode == 0 {
		t.Fatal("the push succeeded before the sync was completed, want a rejection")
	}
	requireContains(t, "rejection", early.combined(), "sanho sync --continue")

	completed := w.sanho(w.app, "sync", "--continue")
	requireContains(t, "completion", completed.stdout, "sync completed")

	// And the push now succeeds.
	final := w.push()
	if final.exitCode != 0 {
		t.Fatalf("the post-resolution push failed\n%s", final.combined())
	}
	requireContains(t, "push output", final.combined(), "published docs")
	if got := w.canonicalFile(w.canonicalHead(), "api.md"); got != "line one\nRESOLVED\n" {
		t.Fatalf("canonical api.md = %q, want the resolved content", got)
	}
}

// Scenario 9 — `clean --dry-run` is byte-for-byte a no-op (audit M4),
// and the real run removes everything.
func TestCleanDryRunChangesNothingThenCleanRemovesEverything(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	beforeApp := snapshotTree(t, w.app)
	beforeHome := snapshotTree(t, w.home)

	dry := w.sanho(w.app, "clean", "--dry-run")
	requireContains(t, "dry run", dry.stdout, "would remove")
	requireContains(t, "dry run", dry.stdout, "nothing was changed")

	requireSameTree(t, "workspace after --dry-run", beforeApp, snapshotTree(t, w.app))
	requireSameTree(t, "sanho home after --dry-run", beforeHome, snapshotTree(t, w.home))

	// The real run refuses without -y.
	refused := w.run(w.app, "clean")
	if refused.exitCode != 1 {
		t.Fatalf("clean without -y exited %d, want 1", refused.exitCode)
	}
	requireContains(t, "refusal", refused.stderr, "rerun with -y to confirm")
	requireSameTree(t, "workspace after a refused clean", beforeApp, snapshotTree(t, w.app))

	w.sanho(w.app, "clean", "-y")

	for _, path := range []string{
		w.appPath(".sanho.json"),
		w.appPath(".sanho_base.json"),
		w.appPath(".git", "sanho", "canonical"),
	} {
		if fileExists(t, path) {
			t.Errorf("%s survived clean", path)
		}
	}
	for _, name := range []string{"pre-commit", "commit-msg", "pre-push", "post-checkout", "post-merge", "post-rewrite"} {
		if fileExists(t, w.hookPath(name)) {
			t.Errorf("hook %s survived clean", name)
		}
	}
	// The docs directory is kept unless --remove-docs was asked for.
	if !fileExists(t, w.appPath("docs", "api.md")) {
		t.Error("clean removed the docs directory without --remove-docs")
	}

	state := w.sanho(w.app, "state", "--all", "--json").stdout
	var document struct {
		Workspaces []struct {
			LocalPath string `json:"local_path"`
		} `json:"workspaces"`
	}
	if err := json.Unmarshal([]byte(state), &document); err != nil {
		t.Fatalf("parse state JSON: %v\n%s", err, state)
	}
	for _, entry := range document.Workspaces {
		if entry.LocalPath == w.app {
			t.Fatal("the registry entry survived clean")
		}
	}
}

func TestCleanRetainsSharedResourcesUntilLastManagedWorktree(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	linked := filepath.Join(filepath.Dir(w.app), "linked")
	w.git(w.app, "worktree", "add", "--quiet", "-b", "linked", linked)
	linked = resolvePath(t, linked)
	w.sanho(linked, "init",
		"--project", "product",
		"--docs-repo-url", w.origin,
		"--actor-email", "author@example.test")

	dry := w.sanho(w.app, "clean", "--dry-run")
	requireContains(t, "dry-run shared hooks", dry.stdout, "hook file(s) retained for 1 other managed worktree")
	requireContains(t, "dry-run shared clone", dry.stdout, "shared canonical clone retained")
	requireContains(t, "dry-run survivor", dry.stdout, linked)

	w.sanho(w.app, "clean", "-y")
	if fileExists(t, w.appPath(".sanho.json")) {
		t.Fatal("cleaned main worktree kept its local config")
	}
	if !fileExists(t, filepath.Join(linked, ".sanho.json")) {
		t.Fatal("clean removed the linked worktree config")
	}
	if !fileExists(t, w.appPath(".git", "sanho", "canonical")) {
		t.Fatal("clean removed the shared canonical clone")
	}
	if !fileExists(t, w.hookPath("pre-push")) {
		t.Fatal("clean removed shared hooks")
	}

	writeFile(t, filepath.Join(linked, "docs", "api.md"), "published by linked worktree\n")
	w.git(linked, "add", "docs/api.md")
	w.git(linked, "commit", "-m", "docs: publish from surviving worktree")
	pushed := w.gitExit(linked, "push", "--quiet", "origin", "linked")
	if pushed.exitCode != 0 {
		t.Fatalf("surviving linked worktree push failed with exit %d\n%s", pushed.exitCode, pushed.combined())
	}
	if got := w.canonicalFile(w.canonicalHead(), "api.md"); got != "published by linked worktree\n" {
		t.Fatalf("canonical api.md = %q", got)
	}

	last := w.sanho(linked, "clean", "-y")
	requireNotContains(t, "last clean", last.stdout, "shared canonical clone retained")
	if fileExists(t, w.appPath(".git", "sanho", "canonical")) {
		t.Fatal("last managed worktree clean kept the shared canonical clone")
	}
	if fileExists(t, w.hookPath("pre-push")) {
		t.Fatal("last managed worktree clean kept shared hooks")
	}
}

func TestCleanDoesNotRetainSharedResourcesForPrunableWorktree(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	stale := filepath.Join(filepath.Dir(w.app), "stale")
	w.git(w.app, "worktree", "add", "--quiet", "-b", "stale", stale)
	stale = resolvePath(t, stale)
	w.sanho(stale, "init",
		"--project", "product",
		"--docs-repo-url", w.origin,
		"--actor-email", "author@example.test")
	if err := os.RemoveAll(stale); err != nil {
		t.Fatalf("remove stale worktree directory: %v", err)
	}

	out := w.sanho(w.app, "clean", "-y")
	requireNotContains(t, "clean", out.stdout, "shared canonical clone retained")
	if fileExists(t, w.appPath(".git", "sanho", "canonical")) {
		t.Fatal("prunable worktree kept the shared canonical clone alive")
	}
	if fileExists(t, w.hookPath("pre-push")) {
		t.Fatal("prunable worktree kept shared hooks alive")
	}
}

func TestCleanFromBorrowingLinkedWorktreeKeepsMainRegistration(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	linked := filepath.Join(filepath.Dir(w.app), "borrowing")
	w.git(w.app, "worktree", "add", "--quiet", "-b", "borrowing", linked)
	linked = resolvePath(t, linked)

	out := w.sanho(linked, "clean", "-y")
	requireContains(t, "clean", out.stdout, "registry entry: retained (owned by the main worktree)")
	if !fileExists(t, w.appPath(".sanho.json")) {
		t.Fatal("clean from borrowing worktree removed the main config")
	}
	if !fileExists(t, w.appPath(".git", "sanho", "canonical")) {
		t.Fatal("clean from borrowing worktree removed the shared clone")
	}
	if !fileExists(t, w.hookPath("pre-push")) {
		t.Fatal("clean from borrowing worktree removed shared hooks")
	}
	state := w.sanho(w.app, "state", "--json").stdout
	requireContains(t, "registry", state, `"workspace_id": "product:`+w.app+`"`)
}

// The staged-marker gate on its own (the commit-hook contract step 1), outside a sync: a
// commit that stages conflict markers is blocked whether or not sanho
// put them there.
func TestStagedConflictMarkersBlockACommit(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	writeFile(t, w.appPath("docs", "api.md"),
		"<<<<<<< sanho-ours\nmine\n=======\ntheirs\n>>>>>>> sanho-upstream\n")
	w.git(w.app, "add", "docs/api.md")

	blocked := w.gitExit(w.app, "commit", "-m", "docs: oops")
	if blocked.exitCode == 0 {
		t.Fatal("a commit with staged conflict markers succeeded, want it blocked")
	}
	requireContains(t, "marker gate", blocked.combined(), "sanho: staged docs contain conflict markers:")
	requireContains(t, "marker gate", blocked.combined(), "  docs/api.md")

	// Resolving makes the same commit succeed — the advised next step
	// actually works (D3 guidance closure).
	writeFile(t, w.appPath("docs", "api.md"), "resolved\n")
	w.git(w.app, "add", "docs/api.md")
	w.git(w.app, "commit", "-m", "docs: resolved")
}

func TestCompleteConflictMarkerTrioAfterLongLineBlocksACommit(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	content := strings.Repeat("x", 1<<20) + "\n" +
		"<<<<<<< sanho-ours\nmine\n=======\ntheirs\n>>>>>>> sanho-upstream\n"
	writeFile(t, w.appPath("docs", "long.md"), content)
	w.git(w.app, "add", "docs/long.md")

	blocked := w.gitExit(w.app, "commit", "-m", "docs: markers after long line")
	if blocked.exitCode == 0 {
		t.Fatal("a complete marker trio after a 1 MiB line was committed")
	}
	requireContains(t, "marker gate", blocked.combined(), "staged docs contain conflict markers")
	requireContains(t, "marker gate", blocked.combined(), "docs/long.md")
}

// `sanho sync --abort` restores the pre-sync state and cannot fail once
// a sync note exists (the synchronization contract).
func TestSyncAbortRestoresThePreSyncState(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "line one\nline two\n"})
	w.initAndAdoptDocs()

	w.commitDocs("docs: my edit", map[string]string{"api.md": "line one\nMINE\n"})
	baseBefore := readFile(t, w.appPath(".sanho_base.json"))
	w.advanceCanonical(map[string]string{"api.md": "line one\nTHEIRS\n"}, "canonical: their edit")

	sync := w.sanho(w.app, "sync")
	requireContains(t, "sync", sync.stdout, "have conflicts")

	abort := w.sanho(w.app, "sync", "--abort")
	requireContains(t, "abort", abort.stdout, "sync aborted")

	if got := readFile(t, w.appPath("docs", "api.md")); got != "line one\nMINE\n" {
		t.Fatalf("docs/api.md = %q, want the pre-sync content restored", got)
	}
	if got := readFile(t, w.appPath(".sanho_base.json")); got != baseBefore {
		t.Fatalf("base file = %q, want it restored to %q", got, baseBefore)
	}
	if status := strings.TrimSpace(w.git(w.app, "status", "--porcelain", "--", "docs").stdout); status != "" {
		t.Fatalf("docs status after abort = %q, want clean", status)
	}
}

// `sanho doctor` reports and `--fix` re-derives a lost base from the
// trailers already in history (the hook contract, audit H4).
func TestDoctorFixReDerivesTheBase(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()
	w.commitDocs("docs: local edit", map[string]string{"api.md": "local edit\n"})

	head := w.canonicalHead()
	if err := os.Remove(w.appPath(".sanho_base.json")); err != nil {
		t.Fatalf("remove the base file: %v", err)
	}

	before := w.sanho(w.app, "doctor")
	requireContains(t, "doctor", before.stdout, "no docs base is recorded")

	fixed := w.sanho(w.app, "doctor", "--fix")
	requireContains(t, "doctor --fix", fixed.stdout, "re-derived the base as "+head[:12])
	requireContains(t, "base file", readFile(t, w.appPath(".sanho_base.json")), head)
}

// `sanho pull` fast-forwards docs and refuses when there are local edits
// it would overwrite (the synchronization contract).
func TestPullFastForwardsAndRefusesOnLocalEdits(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	w.advanceCanonical(map[string]string{
		"api.md":   "canonical api\n",
		"guide.md": "upstream guide\n",
	}, "canonical: add guide")

	pulled := w.sanho(w.app, "pull")
	requireContains(t, "pull", pulled.stdout, "pulled docs to ")
	if got := readFile(t, w.appPath("docs", "guide.md")); got != "upstream guide\n" {
		t.Fatalf("docs/guide.md = %q, want the pulled content", got)
	}

	// With local docs edits, pull refuses and names sync.
	w.commitDocs("docs: local edit", map[string]string{"api.md": "local edit\n"})
	w.advanceCanonical(map[string]string{
		"api.md":   "canonical api\n",
		"guide.md": "upstream guide v2\n",
	}, "canonical: revise guide")

	refused := w.run(w.app, "pull")
	if refused.exitCode != 1 {
		t.Fatalf("pull with local edits exited %d, want 1", refused.exitCode)
	}
	requireContains(t, "pull refusal", refused.stderr, "sanho sync")
}

// TestPreviewPredictsWhatThePushThenDoes is the claim `sanho preview`
// makes, so it is tested against the real push rather than asserted.
//
// Each leg previews, reads the verdict, then performs the push and
// requires the outcome the preview named — including the leg where the
// preview says the push would be rejected, which must still exit 0
// because a verdict is an answer.
func TestPreviewPredictsWhatThePushThenDoes(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	// 1. Nothing local to publish.
	upToDate := previewVerdict(t, w, "--refresh")
	if upToDate.Verdict != "up_to_date" || upToDate.Publishes || upToDate.Blocked {
		t.Fatalf("preview = %+v, want a non-publishing up_to_date verdict", upToDate)
	}
	if upToDate.Branch != "main" || upToDate.Tip == "" {
		t.Errorf("preview = %+v, want the current branch and its tip", upToDate)
	}

	// 2. A local docs commit, canonical unmoved.
	w.commitDocs("docs: local update", map[string]string{"api.md": "local api\n"})
	fastForward := previewVerdict(t, w, "--refresh")
	if fastForward.Verdict != "fast_forward" || !fastForward.Publishes || fastForward.Blocked {
		t.Fatalf("preview = %+v, want a publishing fast_forward verdict", fastForward)
	}
	before := w.canonicalHead()
	if fastForward.Canonical.Head != before {
		t.Errorf("preview head = %q, want the canonical head %q", fastForward.Canonical.Head, before)
	}

	push := w.push()
	if push.exitCode != 0 {
		t.Fatalf("the push the preview said would succeed exited %d:\n%s", push.exitCode, push.combined())
	}
	requireContains(t, "push output", push.combined(), "published docs")
	requireContains(t, "push case", push.combined(), "(fast_forward)")
	if w.canonicalHead() == before {
		t.Error("the push the preview said would publish moved nothing")
	}

	// 3. Both sides moved incompatibly: the push would be rejected, and
	//    the preview says so at exit 0 while naming the document.
	w.commitDocs("docs: my edit", map[string]string{"api.md": "line one\nMINE\n"})
	w.advanceCanonical(map[string]string{"api.md": "line one\nTHEIRS\n"}, "canonical: their edit")

	blocked := previewVerdict(t, w, "--refresh")
	if blocked.Verdict != "sync_required" || !blocked.Blocked || blocked.Publishes {
		t.Fatalf("preview = %+v, want a blocked sync_required verdict", blocked)
	}
	if !reflect.DeepEqual(blocked.Conflicts, []string{"docs/api.md"}) {
		t.Errorf("conflicts = %v, want the conflicted document", blocked.Conflicts)
	}

	rejected := w.push()
	if rejected.exitCode == 0 {
		t.Fatalf("the push the preview said would be rejected succeeded:\n%s", rejected.combined())
	}
	requireContains(t, "push rejection", rejected.combined(), "sanho sync")
}

// TestPreviewIsReadOnlyAndSurvivesItsRefusals covers the properties that
// make the command safe to run at any time, and the two arguments it
// refuses.
func TestPreviewIsReadOnlyAndSurvivesItsRefusals(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()
	w.commitDocs("docs: local update", map[string]string{"api.md": "local api\n"})

	// The contract is what preview must not change: no application ref,
	// index, worktree, base, or registry state, and no canonical ref.
	// The private clone is deliberately not in that list — --refresh
	// fetches into it, and importing the pushed tip is how the verdict is
	// computed at all.
	canonicalBefore := w.canonicalHead()
	statusBefore := w.git(w.app, "status", "--porcelain=v1").stdout
	refsBefore := w.git(w.app, "show-ref").stdout
	baseBefore := readFile(t, w.appPath(".sanho_base.json"))
	registryBefore := readFile(t, filepath.Join(w.home, "state.json"))

	out := w.sanho(w.app, "preview", "--refresh")
	requireContains(t, "preview", out.stdout, "would publish docs to canonical")

	if after := w.git(w.app, "status", "--porcelain=v1").stdout; after != statusBefore {
		t.Errorf("git status changed after preview:\nbefore %q\nafter  %q", statusBefore, after)
	}
	if after := w.git(w.app, "show-ref").stdout; after != refsBefore {
		t.Errorf("application refs moved after preview:\nbefore %q\nafter  %q", refsBefore, after)
	}
	if after := readFile(t, w.appPath(".sanho_base.json")); after != baseBefore {
		t.Error("the docs base changed after preview")
	}
	if after := readFile(t, filepath.Join(w.home, "state.json")); after != registryBefore {
		t.Error("the registry changed after preview")
	}
	if w.canonicalHead() != canonicalBefore {
		t.Error("preview moved the canonical head")
	}

	// --branch names a branch this repository has, or it is refused.
	w.git(w.app, "branch", "release")
	named := previewVerdict(t, w, "--branch", "release")
	if named.Branch != "release" {
		t.Errorf("preview --branch reported %q, want release", named.Branch)
	}

	for _, args := range [][]string{
		{"preview", "--json", "--branch", "no-such-branch"},
		{"preview", "--json", "--branch", ""},
		{"preview", "--json", "extra"},
	} {
		refused := w.run(w.app, args...)
		if refused.exitCode != 1 {
			t.Fatalf("%v exit = %d, want 1", args, refused.exitCode)
		}
		if !strings.Contains(refused.stdout, `"code": "unknown_target"`) &&
			!strings.Contains(refused.stdout, `"code": "invalid_arguments"`) {
			t.Fatalf("%v envelope = %s, want unknown_target or invalid_arguments", args, refused.stdout)
		}
	}
}

// previewVerdict runs `sanho preview --json`, requires exit 0, and
// decodes the document. Exit 0 is part of the assertion: a preview that
// failed because the answer was unwelcome could not be used to ask.
func previewVerdict(t *testing.T, w *world, args ...string) previewDocument {
	t.Helper()

	out := w.run(w.app, append([]string{"preview", "--json"}, args...)...)
	if out.exitCode != 0 {
		t.Fatalf("preview %v exit = %d, want 0:\n%s", args, out.exitCode, out.combined())
	}
	var document previewDocument
	if err := json.Unmarshal([]byte(out.stdout), &document); err != nil {
		t.Fatalf("decode preview JSON: %v\n%s", err, out.stdout)
	}
	return document
}

// previewDocument mirrors the `preview` schema in docs/cli-json.md.
type previewDocument struct {
	Branch    string `json:"branch"`
	Tip       string `json:"tip"`
	Canonical struct {
		Head           string `json:"head"`
		Empty          bool   `json:"empty"`
		FetchedEver    bool   `json:"fetched_ever"`
		DataAgeSeconds int64  `json:"data_age_seconds"`
	} `json:"canonical"`
	Verdict   string   `json:"verdict"`
	Publishes bool     `json:"publishes"`
	Blocked   bool     `json:"blocked"`
	Conflicts []string `json:"conflicts"`
}

// TestIdenticalTreeRewriteStillPublishes is hands-on H06 step 1, pinned.
//
// A squash or rebase in the docs repository replaces canonical history
// with an unrelated commit carrying the identical docs tree. The branch's
// stamp then names a commit canonical no longer has, and the push used to
// be refused as uncorroborated — with guidance that could not escape the
// state, because restamping copies the base file, which the re-anchor
// does not correct.
//
// The stamp's TREE is what a rewrite leaves intact, and here it is
// exactly what canonical head publishes, so the branch has proved what
// the fast-forward needs.
func TestIdenticalTreeRewriteStillPublishes(t *testing.T) {
	t.Parallel()
	docs := map[string]string{"api.md": "canonical api\n"}
	w := newWorld(t, docs)
	w.initAndAdoptDocs()
	w.commitDocs("docs: local update", map[string]string{"api.md": "canonical api\nlocal\n"})
	w.push()

	// Replace history with an unrelated commit carrying the same tree as
	// the workspace's recorded base.
	baseTreeBefore := recordedBaseTree(t, w)
	rewritten := w.rewriteCanonical(map[string]string{"api.md": "canonical api\nlocal\n"},
		"canonical: rewritten, identical tree")
	if got := strings.TrimSpace(w.git(w.origin, "rev-parse", rewritten+"^{tree}").stdout); got != baseTreeBefore {
		t.Fatalf("the replacement carries tree %s, want the recorded base tree %s", got, baseTreeBefore)
	}

	// A reader must not repair the base: re-anchoring belongs to the
	// publication path.
	baseFileBefore := readFile(t, w.appPath(".sanho_base.json"))
	w.sanho(w.app, "status", "--refresh")
	if readFile(t, w.appPath(".sanho_base.json")) != baseFileBefore {
		t.Fatal("status --refresh rewrote the base file")
	}

	w.commitDocs("docs: after the rewrite", map[string]string{"api.md": "canonical api\nlocal\nmore\n"})
	push := w.push()
	if push.exitCode != 0 {
		t.Fatalf("the push after an identical-tree rewrite exited %d:\n%s", push.exitCode, push.combined())
	}
	requireContains(t, "push output", push.combined(), "published docs")
	requireNotContains(t, "push output", push.combined(), "does not corroborate")

	// The publication re-anchored the base onto the replacement history,
	// and doctor must recognize that tree-corroborated state rather than
	// dragging the pointer back to the vanished history.
	published := w.canonicalHead()
	if got := recordedBase(t, w); got != published {
		t.Fatalf("base after publication = %s, want canonical head %s", got, published)
	}
	if w.canonicalFile(published, "api.md") != "canonical api\nlocal\nmore\n" {
		t.Errorf("canonical api.md = %q, want the published content",
			w.canonicalFile(published, "api.md"))
	}

	var doctorDocument struct {
		Checks []struct {
			Name string `json:"name"`
		} `json:"checks"`
		Warnings int `json:"warnings"`
	}
	doctor := w.sanho(w.app, "doctor", "--json")
	if err := json.Unmarshal([]byte(doctor.stdout), &doctorDocument); err != nil {
		t.Fatalf("decode doctor JSON: %v\n%s", err, doctor.stdout)
	}
	if doctorDocument.Warnings != 0 {
		t.Fatalf("doctor reported %d warnings after publication:\n%s", doctorDocument.Warnings, doctor.stdout)
	}
	for _, check := range doctorDocument.Checks {
		if check.Name == "base-derivation" {
			t.Fatalf("doctor reported base-derivation after publication:\n%s", doctor.stdout)
		}
	}

	baseFileAfterPublication := readFile(t, w.appPath(".sanho_base.json"))
	w.sanho(w.app, "doctor", "--fix")
	if got := readFile(t, w.appPath(".sanho_base.json")); got != baseFileAfterPublication {
		t.Fatalf("doctor --fix rewrote the published base:\nbefore:\n%s\nafter:\n%s", baseFileAfterPublication, got)
	}
	var status struct {
		Publication struct {
			Known   bool `json:"known"`
			Pending bool `json:"pending"`
		} `json:"publication"`
	}
	statusOut := w.sanho(w.app, "status", "--json")
	if err := json.Unmarshal([]byte(statusOut.stdout), &status); err != nil {
		t.Fatalf("decode status JSON: %v\n%s", err, statusOut.stdout)
	}
	if !status.Publication.Known || status.Publication.Pending {
		t.Fatalf("publication after doctor --fix = %+v, want known and not pending", status.Publication)
	}
}

// recordedBase and recordedBaseTree read the workspace's base pointer.
func recordedBase(t *testing.T, w *world) string {
	t.Helper()
	var base struct {
		Commit string `json:"commit"`
	}
	if err := json.Unmarshal([]byte(readFile(t, w.appPath(".sanho_base.json"))), &base); err != nil {
		t.Fatalf("decode base file: %v", err)
	}
	return base.Commit
}

func recordedBaseTree(t *testing.T, w *world) string {
	t.Helper()
	var base struct {
		Tree string `json:"tree"`
	}
	if err := json.Unmarshal([]byte(readFile(t, w.appPath(".sanho_base.json"))), &base); err != nil {
		t.Fatalf("decode base file: %v", err)
	}
	return base.Tree
}
