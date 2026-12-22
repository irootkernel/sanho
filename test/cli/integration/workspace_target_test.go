package integration

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestExplicitTargetReadParity(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	caller := t.TempDir()
	relative, err := filepath.Rel(resolvePath(t, caller), w.app)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(caller, "alias")
	if err := os.Symlink(w.app, alias); err != nil {
		t.Fatal(err)
	}
	w.sanho(caller, "-C", relative, "init", "--project", "product", "--docs-repo-url", w.origin, "--actor-email", "author@example.test")
	if fileExists(t, filepath.Join(caller, ".sanho.json")) || !fileExists(t, w.appPath(".sanho.json")) {
		t.Fatal("init wrote config outside the selected worktree")
	}
	w.git(w.app, "commit", "-m", "docs: adopt canonical docs")

	for _, command := range [][]string{{"status"}, {"log"}, {"preview"}, {"sync", "--inspect"}, {"state"}} {
		args := append(append([]string{}, command...), "--json")
		want := targetReadDocument(t, w.sanho(w.app, args...).stdout)
		for _, selected := range [][]string{
			append([]string{"-C", w.app}, args...),
			append(append([]string{}, args...), "-C", relative),
			append(append([]string{}, args...), "--directory", alias),
		} {
			got := targetReadDocument(t, w.sanho(caller, selected...).stdout)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%q from unrelated cwd differs from the implicit target\ngot %v\nwant %v", selected, got, want)
			}
		}
	}
}

func targetReadDocument(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("read CLI document: %v: %s", err, stdout)
	}
	delete(doc, "data_age_seconds")
	if canonical, ok := doc["canonical"].(map[string]any); ok {
		delete(canonical, "data_age_seconds")
	}
	return doc
}

func TestExplicitTargetRefusals(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()
	caller := t.TempDir()
	plain := filepath.Join(caller, "plain")
	file := filepath.Join(caller, "file")
	plainRepo := filepath.Join(caller, "unconfigured")
	mkdirAll(t, plain)
	mkdirAll(t, plainRepo)
	w.gitInit(plainRepo)
	writeFile(t, file, "ordinary file\n")
	w.home = filepath.Join(caller, "absent-home")
	before := snapshotTree(t, w.app)
	for _, target := range []string{filepath.Join(caller, "missing"), file, filepath.Join(file, "sub"), plain, plainRepo, w.codeOrigin, w.appPath("docs")} {
		for _, command := range [][]string{{"state", "--json"}, {"sync", "--inspect", "--json"}} {
			res := w.run(caller, append([]string{"-C", target}, command...)...)
			assertTargetRefusal(t, res, "not_in_workspace")
		}
	}

	probe := filepath.Join(w.binDir, "git")
	writeFile(t, probe, "#!/bin/sh\n: > \"$0.called\"\nexit 75\n")
	if err := os.Chmod(probe, 0755); err != nil {
		t.Fatal(err)
	}
	// Positive control: confirm <binDir>/sanho resolves git through w.binDir.
	_ = w.runChild(caller, "-C", w.app, "status", "--json")
	if !fileExists(t, probe+".called") {
		t.Fatal("positive control failed: <binDir>/sanho did not invoke git probe on PATH")
	}
	if err := os.Remove(probe + ".called"); err != nil {
		t.Fatalf("remove probe marker: %v", err)
	}
	for _, command := range [][]string{{"version", "--json"}, {"state", "--all", "--json"}} {
		assertTargetRefusal(t, w.runChild(caller, append([]string{"-C", w.app}, command...)...), "invalid_arguments")
	}
	for _, command := range [][]string{
		{"project"}, {"project", "add", "extra", "--docs-repo-url", w.origin}, {"workspace"}, {"hook", "pre-commit"},
	} {
		out := w.runChild(caller, append([]string{"-C", w.app}, command...)...)
		if out.exitCode != 1 || out.stdout != "" || !strings.Contains(out.stderr, "invalid arguments") {
			t.Errorf("%q: target-less refusal = %+v", command, out)
		}
	}
	assertTargetRefusal(t, w.runChild(caller, "state", "-C", "", "--json"), "invalid_arguments")
	if fileExists(t, w.home) || fileExists(t, probe+".called") {
		t.Fatal("refusal created a Sanho home or invoked Git on an invalid argument")
	}
	requireSameTree(t, "workspace/index/clone", before, snapshotTree(t, w.app))
}

func assertTargetRefusal(t *testing.T, res result, code string) {
	t.Helper()
	var doc map[string]json.RawMessage
	var body struct{ Code, Message string }
	if res.exitCode != 1 || res.stderr == "" || json.Unmarshal([]byte(res.stdout), &doc) != nil || len(doc) != 1 ||
		json.Unmarshal(doc["error"], &body) != nil || body.Code != code || body.Message == "" {
		t.Fatalf("wanted %s at exit 1 in a native error envelope, got %+v", code, res)
	}
}

func TestExplicitLinkedTarget(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "shared\ninitial\n"})
	w.initAndAdoptDocs()
	oldBase := w.canonicalHead()
	linked := filepath.Join(filepath.Dir(w.app), "caf\u00e9 \t")
	w.git(w.app, "worktree", "add", "-b", "linked", linked)
	linked = resolvePath(t, linked)
	writeFile(t, filepath.Join(linked, ".sanho_base.json"), readFile(t, w.appPath(".sanho_base.json")))

	// The staged marker is outside the partial commit. Only Git's temporary
	// index offers the hook the exact set of paths being committed.
	const markers = "<<<<<<< sanho-ours\nmine\n=======\ntheirs\n>>>>>>> sanho-upstream\n"
	api := filepath.Join(linked, "docs", "api.md")
	writeFile(t, filepath.Join(linked, "docs", "excluded.md"), markers)
	w.git(linked, "add", "docs/excluded.md")
	writeFile(t, api, "shared\nlinked edit\n")
	w.git(linked, "commit", "-m", "docs: partial edit", "--", "docs/api.md")
	message := w.git(linked, "log", "-1", "--format=%B").stdout
	requireContains(t, "partial commit provenance", message, "docs-base: "+oldBase)
	requireContains(t, "partial commit tree", message, "docs-base-tree: ")
	w.git(linked, "rm", "-f", "docs/excluded.md")
	writeFile(t, api, markers)
	blocked := w.gitExit(linked, "commit", "-m", "docs: marker", "--", "docs/api.md")
	if blocked.exitCode == 0 {
		t.Fatal("the partial commit hooked through a staged marker")
	}
	requireContains(t, "partial commit marker gate", blocked.combined(), "staged docs contain conflict markers")
	w.git(linked, "restore", "docs/api.md")

	caller := t.TempDir()
	t.Run("inherited index", func(t *testing.T) {
		index := w.appPath(".git", "index")
		before := readFile(t, index)
		indexed := w.clone(t)
		indexed.setEnv("GIT_INDEX_FILE", index)
		selected := indexed.run(caller, "-C", linked, "check", "--require-clean", "--json")
		if selected.exitCode != 0 || readFile(t, index) != before {
			t.Fatalf("explicit target did not isolate the inherited index: %+v", selected)
		}
		implicit := indexed.run(linked, "check", "--require-clean", "--json")
		if implicit.exitCode != 1 || !strings.Contains(implicit.stdout, `"reason": "docs_dirty"`) {
			t.Fatalf("implicit target did not use the inherited index: %+v", implicit)
		}
	})

	newBase := w.advanceCanonical(map[string]string{"api.md": "shared\nupstream edit\n"}, "canonical: advance")
	w.sanho(w.app, "sync")
	w.sanho(caller, "-C", linked, "sync")
	for _, test := range []struct {
		root, base, state string
	}{{w.app, newBase, "none"}, {linked, oldBase, "active"}} {
		inspect := targetReadDocument(t, w.sanho(caller, "-C", test.root, "sync", "--inspect", "--json").stdout)
		if inspect["state"] != test.state {
			t.Fatalf("%s sync note state = %v, want %s", test.root, inspect["state"], test.state)
		}
		if test.state == "active" {
			note, _ := inspect["note"].(map[string]any)
			target, _ := note["target"].(map[string]any)
			if target["commit"] != newBase {
				t.Fatalf("selected worktree's note does not name the advanced base: %v", inspect["note"])
			}
		}
		var status struct {
			WorkspaceID string `json:"workspace_id"`
			Base        struct{ Commit string }
			Canonical   struct{ Head string }
		}
		out := w.sanho(caller, "-C", test.root, "status", "--json")
		if err := json.Unmarshal([]byte(out.stdout), &status); err != nil || status.Base.Commit != test.base ||
			status.WorkspaceID != "product:"+w.app || status.Canonical.Head != newBase {
			t.Fatalf("%s target status: %v %s", test.root, err, out.stdout)
		}
	}
	state := targetReadDocument(t, w.sanho(caller, "-C", linked, "state", "--json").stdout)
	rows, ok := state["workspaces"].([]any)
	if !ok || len(rows) != 1 || rows[0].(map[string]any)["local_path"] != w.app {
		t.Fatalf("borrowed config did not retain the main registry row: %v", state["workspaces"])
	}
	writeFile(t, w.appPath(".sanho.json"), `{}`)
	doctor := w.sanho(caller, "-C", linked, "doctor", "--json")
	if report := targetReadDocument(t, doctor.stdout); report["workspace"] != linked {
		t.Fatalf("degraded doctor used the wrong worktree: %s", doctor.stdout)
	}
	requireContains(t, "degraded doctor used borrowed config", doctor.stdout, w.appPath(".sanho.json"))
}

// TestWorkspaceDiscoveryRealGit replaces raw-argv discovery mocks with real
// gitx worktree discovery across main, Unicode linked worktree, symlink alias,
// nested subdirectory, and bare repositories.
func TestWorkspaceDiscoveryRealGit(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical api\n"})
	w.initAndAdoptDocs()

	parent := filepath.Dir(w.app)
	linked := filepath.Join(parent, "caf\u00e9 linked worktree")
	w.git(w.app, "worktree", "add", "-b", "discover-linked", linked)
	linked = resolvePath(t, linked)
	writeFile(t, filepath.Join(linked, ".sanho_base.json"), readFile(t, w.appPath(".sanho_base.json")))

	alias := filepath.Join(t.TempDir(), "linked-alias")
	if err := os.Symlink(linked, alias); err != nil {
		t.Fatalf("symlink linked worktree: %v", err)
	}
	nested := filepath.Join(linked, "docs", "sub")
	mkdirAll(t, nested)

	for _, tc := range []struct {
		name     string
		dir      string
		wantRoot string
	}{
		{name: "main", dir: w.app, wantRoot: w.app},
		{name: "linked_unicode", dir: linked, wantRoot: linked},
		{name: "symlink_to_linked", dir: alias, wantRoot: linked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var status struct {
				WorkspaceID string `json:"workspace_id"`
			}
			out := w.sanho(tc.dir, "status", "--json")
			if err := json.Unmarshal([]byte(out.stdout), &status); err != nil {
				t.Fatalf("decode status JSON: %v\n%s", err, out.stdout)
			}
			if status.WorkspaceID != "product:"+w.app {
				t.Fatalf("workspace_id = %q, want %q", status.WorkspaceID, "product:"+w.app)
			}
			doctor := w.sanho(tc.dir, "doctor", "--json")
			if report := targetReadDocument(t, doctor.stdout); report["workspace"] != tc.wantRoot {
				t.Fatalf("doctor workspace = %v, want %q", report["workspace"], tc.wantRoot)
			}
		})
	}

	assertTargetRefusal(t, w.run(nested, "status", "--json"), "not_in_workspace")
	assertTargetRefusal(t, w.run(t.TempDir(), "-C", nested, "status", "--json"), "not_in_workspace")
	assertTargetRefusal(t, w.run(t.TempDir(), "-C", w.codeOrigin, "status", "--json"), "not_in_workspace")
	assertTargetRefusal(t, w.run(w.codeOrigin, "status", "--json"), "not_in_workspace")
}
