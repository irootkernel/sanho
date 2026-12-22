package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type observedStatus struct {
	SyncPreview struct {
		Known bool `json:"known"`
		Clean bool `json:"clean"`
	} `json:"sync_preview"`
	WorkingCopy struct {
		Known     bool `json:"known"`
		DocsClean bool `json:"docs_clean"`
	} `json:"working_copy"`
	LocalReadiness struct {
		Sync struct {
			BlockedBy []string `json:"blocked_by"`
		} `json:"sync"`
		Pull struct {
			Ready bool `json:"ready"`
		} `json:"pull"`
	} `json:"local_readiness"`
	Siblings       []json.RawMessage `json:"siblings"`
	SiblingsStatus json.RawMessage   `json:"siblings_status"`
}

func readObservedStatus(t *testing.T, w *world) (observedStatus, map[string]json.RawMessage) {
	t.Helper()
	out := w.sanho(w.app, "status", "--json")
	var status observedStatus
	var fields map[string]json.RawMessage
	parseObservationJSON(t, out.stdout, &status)
	parseObservationJSON(t, out.stdout, &fields)
	return status, fields
}

func parseObservationJSON(t *testing.T, data string, target any) {
	t.Helper()
	if err := json.Unmarshal([]byte(data), target); err != nil {
		t.Fatalf("decode observation JSON: %v\n%s", err, data)
	}
}

func requireObservationError(t *testing.T, out result, code string) {
	t.Helper()
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if out.exitCode != 1 {
		t.Fatalf("exit = %d, want 1: %s", out.exitCode, out.combined())
	}
	parseObservationJSON(t, out.stdout, &envelope)
	if envelope.Error.Code != code {
		t.Fatalf("error code = %q, want %q: %s", envelope.Error.Code, code, out.combined())
	}
}

func requireAbsentObservationFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s should be absent: %v", path, err)
	}
}

func observationFileMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestObservationRegistryPrecedence(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical\n"})
	w.initAndAdoptDocs()
	absentHome := filepath.Join(t.TempDir(), "absent")
	backupHome := filepath.Join(t.TempDir(), "backup-only")
	mkdirAll(t, backupHome)
	backup := `{"version":2,"projects":{"backup":{"docs_repo_url":"local"}},"workspaces":{"product:/sibling":{"project":"product","local_path":"/sibling","actor_email":"sibling@example.test","last_updated_at":"2026-01-02T03:04:05Z"}}}`
	neutralDir := t.TempDir()
	writeFile(t, filepath.Join(backupHome, "state.json.bak"), backup)
	const (
		known   = `{"known":true,"reason":null}`
		fromBak = `{"known":true,"reason":"registry_backup"}`
		unknown = `{"known":false,"reason":"registry_unreadable"}`
		timeout = `{"known":false,"reason":"registry_lock_timeout"}`
	)
	_, baseFields := readObservedStatus(t, w)
	for _, tc := range []struct {
		name, home, primary, backup, siblingStatus, project, stateError string
		siblings                                                        int
		lock, unreadable                                                bool
	}{
		{name: "absent home", home: absentHome, siblingStatus: known},
		{name: "backup alone", home: backupHome, siblingStatus: known},
		{name: "v2 primary", primary: `{"version":2,"projects":{"primary":{"docs_repo_url":"local"}}}`, backup: backup, siblingStatus: known, project: "primary"},
		{name: "legacy wins over backup", primary: `{"docs_repos":{"docs":{"RepoURL":"local"}},"project_to_docs_repo":{"legacy":"docs"}}`, backup: backup, siblingStatus: unknown, project: "legacy"},
		{name: "explicit version zero", primary: `{"version":0,"docs_repos":{}}`, backup: backup, siblingStatus: fromBak, project: "backup", siblings: 1},
		{name: "corrupt with backup", primary: "broken", backup: backup, siblingStatus: fromBak, project: "backup", siblings: 1},
		{name: "unreadable with backup", unreadable: true, backup: backup, siblingStatus: fromBak, project: "backup", siblings: 1},
		{name: "unusable primary and backup", primary: "broken", backup: `{"version":3}`, siblingStatus: unknown, stateError: "internal"},
		{name: "lock timeout", primary: `{"version":2}`, lock: true, siblingStatus: timeout, stateError: "registry_lock_timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := w.clone(t)
			fixture.home = tc.home
			if tc.lock {
				fixture.lockTimeout = 50 * time.Millisecond
			}
			if tc.home == "" {
				fixture.home = t.TempDir()
				if err := os.Chmod(fixture.home, 0755); err != nil {
					t.Fatal(err)
				}
			}
			primary := filepath.Join(fixture.home, "state.json")
			backupPath := primary + ".bak"
			lock := filepath.Join(fixture.home, "state.lock")
			if tc.primary != "" {
				writeFile(t, primary, tc.primary)
			}
			if tc.unreadable {
				mkdirAll(t, primary)
			}
			if tc.backup != "" {
				writeFile(t, backupPath, tc.backup)
			}
			if tc.lock {
				holdRegistryLock(t, lock)
			}
			status, fields := readObservedStatus(t, fixture)
			var compact bytes.Buffer
			if err := json.Compact(&compact, status.SiblingsStatus); err != nil || compact.String() != tc.siblingStatus {
				t.Fatalf("siblings_status = %s, want %s", status.SiblingsStatus, tc.siblingStatus)
			}
			if status.Siblings == nil || len(status.Siblings) != tc.siblings {
				t.Fatalf("siblings = %s, want %d rows in an array", fields["siblings"], tc.siblings)
			}
			if tc.siblings == 1 {
				var row map[string]any
				parseObservationJSON(t, string(status.Siblings[0]), &row)
				want := map[string]any{
					"workspace_id": "product:/sibling", "base_commit": "", "base_tree": "",
					"vs_mine": "unknown", "vs_head": "unknown", "actor_email": "sibling@example.test",
					"last_updated_at": "2026-01-02T03:04:05Z",
				}
				if !reflect.DeepEqual(row, want) {
					t.Fatalf("backup sibling = %s, want %v", status.Siblings[0], want)
				}
			}
			for _, key := range []string{"base", "relation", "publication", "sync_preview", "working_copy", "local_readiness"} {
				if !bytes.Equal(fields[key], baseFields[key]) {
					t.Errorf("registry outcome changed %s: %s", key, fields[key])
				}
			}
			state := fixture.run(neutralDir, "state", "--all", "--json")
			if tc.stateError != "" {
				requireObservationError(t, state, tc.stateError)
			} else {
				assertObservedProjects(t, state, tc.project)
			}
			switch tc.home {
			case absentHome:
				requireAbsentObservationFile(t, fixture.home)
				requireAbsentObservationFile(t, lock)
			case backupHome:
				requireAbsentObservationFile(t, primary)
				requireAbsentObservationFile(t, lock)
				if readFile(t, backupPath) != backup {
					t.Fatal("observation changed the lone backup")
				}
			default:
				if observationFileMode(t, fixture.home) != 0755 {
					t.Fatal("observation changed the home mode")
				}
				for path, expected := range map[string]string{primary: tc.primary, backupPath: tc.backup} {
					if expected != "" && (readFile(t, path) != expected || observationFileMode(t, path) != 0644) {
						t.Fatalf("observation changed bytes or mode of %s", path)
					}
				}
			}
			if tc.name == "corrupt with backup" {
				fixture.sanho(fixture.app, "project", "add", "writer", "--docs-repo-url", "local-writer")
				if observationFileMode(t, fixture.home) != 0700 || observationFileMode(t, primary) != 0600 || observationFileMode(t, backupPath) != 0600 {
					t.Fatal("writer failed to secure the home and registry files")
				}
				if readFile(t, primary) != readFile(t, backupPath) {
					t.Fatal("writer left different registry copies after restoration")
				}
				assertObservedProjects(t, fixture.sanho(neutralDir, "state", "--all", "--json"), "backup", "writer")
			}
		})
	}
}

func assertObservedProjects(t *testing.T, out result, names ...string) {
	t.Helper()
	if out.exitCode != 0 {
		t.Fatalf("state failed: %s", out.combined())
	}
	want := names
	if len(want) == 1 && want[0] == "" {
		want = nil
	}
	var state struct {
		Projects []struct{ Name string } `json:"projects"`
	}
	parseObservationJSON(t, out.stdout, &state)
	var got []string
	for _, project := range state.Projects {
		got = append(got, project.Name)
	}
	if state.Projects == nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("state projects = %v, want %v: %s", got, want, out.stdout)
	}
}

func holdRegistryLock(t *testing.T, path string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("hold registry lock: %v", err)
	}
}

func TestObservationStatusDuringIndexLock(t *testing.T) {
	t.Parallel()
	w := newWorld(t, map[string]string{"api.md": "canonical\n", ".gitattributes": "*.md text eol=crlf\n"})
	w.initAndAdoptDocs()
	if got := readFile(t, w.appPath("docs/api.md")); got != "canonical\r\n" {
		t.Fatalf("fixture did not apply Git's CRLF checkout conversion: %q", got)
	}
	gitDir := w.appPath(".git")
	index := filepath.Join(gitDir, "index")
	readyFIFO := filepath.Join(w.binDir, "index-ready.fifo")
	releaseFIFO := filepath.Join(w.binDir, "index-release.fifo")
	if err := syscall.Mkfifo(readyFIFO, 0o600); err != nil {
		t.Fatalf("mkfifo ready: %v", err)
	}
	if err := syscall.Mkfifo(releaseFIFO, 0o600); err != nil {
		t.Fatalf("mkfifo release: %v", err)
	}
	filter := filepath.Join(w.binDir, "hold-index")
	writeExecutable(t, filter, `#!/bin/sh
echo ready > "$SANHO_TEST_INDEX_READY_FIFO"
read -r _ < "$SANHO_TEST_INDEX_RELEASE_FIFO"
exec cat
`)
	writeFile(t, filepath.Join(gitDir, "info", "attributes"), "README.md filter=hold\n")
	writeFile(t, w.appPath("README.md"), "staged by a concurrent Git process\n")
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-c", "filter.hold.clean="+filter, "add", "README.md")
	cmd.Dir = w.app
	cmd.Env = append(w.env(),
		"SANHO_TEST_INDEX_READY_FIFO="+readyFIFO,
		"SANHO_TEST_INDEX_RELEASE_FIFO="+releaseFIFO,
	)
	// Keep releaseFIFO open read-write before spawning git so the release write
	// stays buffered even if issued before the filter opens the FIFO for reading.
	releaseFile, err := os.OpenFile(releaseFIFO, os.O_RDWR, 0)
	if err != nil {
		t.Fatalf("open release FIFO: %v", err)
	}
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			_, _ = releaseFile.WriteString("go\n")
		})
	}
	t.Cleanup(func() {
		release()
		_ = releaseFile.Close()
	})
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()

	ready := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(readyFIFO, os.O_RDWR, 0)
		if err != nil {
			ready <- err
			return
		}
		defer func() { _ = f.Close() }()
		buf := make([]byte, 1)
		_, err = f.Read(buf)
		ready <- err
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatalf("wait for ready FIFO: %v", err)
		}
	case err := <-wait:
		t.Fatalf("Git writer exited before taking the lock: %v: %s", err, &output)
	case <-ctx.Done():
		t.Fatal("Git writer did not enter the clean filter")
	}
	if _, err := os.Stat(index + ".lock"); err != nil {
		t.Fatalf("Git writer did not hold the index lock: %v", err)
	}
	before, mtime := readObservedIndex(t, index)
	status, _ := readObservedStatus(t, w)
	after, afterMtime := readObservedIndex(t, index)
	release()
	if err := <-wait; err != nil {
		t.Fatalf("Git writer failed: %v: %s", err, &output)
	}
	if !status.WorkingCopy.Known || !status.WorkingCopy.DocsClean {
		t.Fatalf("working_copy = %+v, want known and clean", status.WorkingCopy)
	}
	if !status.LocalReadiness.Pull.Ready {
		t.Fatal("normalizing the CRLF checkout did not reproduce the published tree")
	}
	if before != after || mtime != afterMtime {
		t.Fatalf("status changed index bytes or mtime (%d to %d) while Git held its lock", mtime, afterMtime)
	}
	requireAbsentObservationFile(t, index+".lock")
	if got := strings.TrimSpace(w.git(w.app, "diff", "--cached", "--name-only").stdout); got != "README.md" {
		t.Fatalf("Git writer staged %q, want README.md", got)
	}
}

func readObservedIndex(t *testing.T, path string) (string, int64) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return readFile(t, path), info.ModTime().UnixNano()
}

func writeExecutable(t *testing.T, path, source string) {
	t.Helper()
	writeFile(t, path, source)
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
}

func TestObservationGitHelpers(t *testing.T) {
	t.Parallel()
	const attrs = "*.md text eol=lf\n"
	const middle = "first context\nsecond context\nthird context\nfourth context\n"
	base := map[string]string{".gitattributes": attrs, "api.md": "base start\n" + middle + "base end\n"}
	w := newWorld(t, base)
	app := filepath.Join(filepath.Dir(w.app), "app = résumé")
	if err := os.Rename(w.app, app); err != nil {
		t.Fatal(err)
	}
	w.app = app
	w.initAndAdoptDocs()
	localDoc := "local start\n" + middle + "base end\n"
	w.commitDocs("docs: change beginning", map[string]string{"api.md": localDoc})
	w.advanceCanonical(map[string]string{".gitattributes": attrs, "api.md": "base start\n" + middle + "upstream end\n"}, "docs: change ending")
	appGit := w.appPath(".git")
	clone := filepath.Join(appGit, "sanho", "canonical")
	w.git(clone, "fetch", "--quiet", "origin", "refs/heads/main:refs/remotes/origin/main")
	tip := strings.TrimSpace(w.git(w.app, "rev-parse", "HEAD").stdout)
	w.git(w.codeOrigin, "fetch", "--quiet", "--", appGit, "HEAD:refs/heads/main")
	if w.gitExit(clone, "cat-file", "-e", tip).exitCode == 0 {
		t.Fatal("fixture already contains the application tip, so no pack transfer is needed")
	}

	marker := filepath.Join(w.binDir, "helper-ran")
	helper := filepath.Join(w.binDir, "helper")
	writeExecutable(t, helper, `#!/bin/sh
touch "$SANHO_TEST_HELPER_MARKER"
exit 23
`)
	w.setEnv("SANHO_TEST_HELPER_MARKER", marker)
	localAttrs := filepath.Join(appGit, "info", "attributes")
	cloneAttrs := filepath.Join(clone, "info", "attributes")
	w.globalConfig = filepath.Join(w.binDir, "gitconfig")
	writeFile(t, w.globalConfig, readFile(t, sharedHermeticConfig))

	for _, tc := range []struct {
		name, previewError string
		setup              func(*testing.T, *world)
		unknownWorktree    bool
	}{
		{name: "upload-pack helper", previewError: "internal", setup: func(t *testing.T, w *world) {
			setObservationConfig(t, w, appGit, "uploadpack.packObjectsHook", helper, "--global")
		}},
		{name: "local insteadOf", previewError: "internal", setup: func(t *testing.T, w *world) {
			setObservationConfig(t, w, clone, "url."+w.codeOrigin+".insteadOf", appGit, "--local")
		}},
		{name: "remote insteadOf", previewError: "internal", setup: func(t *testing.T, w *world) {
			setObservationConfig(t, w, clone, "url.ssh://observation.invalid/other.insteadOf", appGit, "--local")
			w.setEnv("GIT_SSH_COMMAND", helper)
		}},
		{name: "renormalization", previewError: "canonical_unreachable", setup: func(t *testing.T, w *world) {
			setObservationConfig(t, w, clone, "merge.renormalize", "yes", "--local")
			setObservationConfig(t, w, clone, "filter.sentinel.clean", helper, "--local")
			setObservationFile(t, cloneAttrs, "api.md filter=sentinel\n")
		}},
		{name: "applicable merge driver", previewError: "canonical_unreachable", setup: func(t *testing.T, w *world) {
			setObservationConfig(t, w, clone, "merge.sentinel.driver", helper, "--local")
			setObservationFile(t, cloneAttrs, "api.md merge=sentinel\n")
		}},
		{name: "tracked clean filter", unknownWorktree: true, setup: func(t *testing.T, w *world) {
			setObservationFile(t, localAttrs, "api.md filter=sentinel\n")
			setObservationConfig(t, w, w.app, "filter.sentinel.clean", helper, "--local")
			setObservationFile(t, w.appPath("docs/api.md"), localDoc+"uncommitted\n")
		}},
		{name: "untracked process filter", unknownWorktree: true, setup: func(t *testing.T, w *world) {
			setObservationFile(t, localAttrs, "draft.md filter=sentinel\n")
			setObservationConfig(t, w, w.app, "filter.sentinel.process", helper, "--local")
			setObservationFile(t, w.appPath("docs/draft.md"), "untracked\n")
		}},
		{name: "untracked nested repository", unknownWorktree: true, setup: func(t *testing.T, w *world) {
			nested := w.appPath("docs/nested")
			mkdirAll(t, nested)
			w.gitInit(nested)
			t.Cleanup(func() { _ = os.RemoveAll(nested) })
		}},
		{name: "indexed gitlink", unknownWorktree: true, setup: func(t *testing.T, w *world) {
			w.git(w.app, "update-index", "--add", "--cacheinfo", "160000,"+tip+",docs/link")
			t.Cleanup(func() { w.git(w.app, "update-index", "--force-remove", "--", "docs/link") })
		}},
		{name: "fsmonitor hooks and tracing", setup: func(t *testing.T, w *world) {
			setObservationConfig(t, w, w.app, "core.fsmonitor", helper, "--local")
			hookDir := filepath.Join(w.binDir, "observation-hooks")
			writeExecutable(t, filepath.Join(hookDir, "reference-transaction"), "#!/bin/sh\nexec "+helper+"\n")
			setObservationConfig(t, w, clone, "core.hooksPath", hookDir, "--local")
			trace := filepath.Join(w.binDir, "trace")
			w.setEnv("GIT_TRACE", trace)
			w.setEnv("GIT_TRACE2_EVENT", trace)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := w.clone(t)
			tc.setup(t, fixture)
			status, _ := readObservedStatus(t, fixture)
			if tc.unknownWorktree {
				if status.WorkingCopy.Known || !reflect.DeepEqual(status.LocalReadiness.Sync.BlockedBy, []string{"working_copy_unknown"}) {
					t.Fatalf("working_copy = %+v, readiness = %+v", status.WorkingCopy, status.LocalReadiness)
				}
			} else if !status.WorkingCopy.Known || !status.WorkingCopy.DocsClean {
				t.Fatalf("working_copy = %+v, want known and clean", status.WorkingCopy)
			}
			if tc.previewError != "" {
				if status.SyncPreview.Known {
					t.Fatalf("sync preview = %+v, want unknown", status.SyncPreview)
				}
				requireObservationError(t, fixture.run(fixture.app, "preview", "--json"), tc.previewError)
				if tc.previewError == "internal" && fixture.gitExit(clone, "cat-file", "-e", tip).exitCode == 0 {
					t.Fatal("a refused import transferred the application tip")
				}
			} else if !status.SyncPreview.Known || !status.SyncPreview.Clean {
				t.Fatalf("sync preview = %+v, want known and clean", status.SyncPreview)
			}
			requireAbsentObservationFile(t, marker)
			requireAbsentObservationFile(t, filepath.Join(w.binDir, "trace"))
		})
	}

	t.Run("required global LFS outside docs and native check", func(t *testing.T) {
		fixture := w.clone(t)
		setObservationConfig(t, fixture, w.app, "filter.lfs.clean", helper, "--global")
		setObservationConfig(t, fixture, w.app, "filter.lfs.process", helper, "--global")
		setObservationConfig(t, fixture, w.app, "filter.lfs.required", "true", "--global")
		globalAttrs := filepath.Join(w.binDir, "git-attributes")
		setObservationFile(t, globalAttrs, "README.md filter=lfs\n")
		setObservationConfig(t, fixture, w.app, "core.attributesFile", globalAttrs, "--global")
		setObservationFile(t, w.appPath("README.md"), "stat-dirty outside docs\n")
		index := filepath.Join(appGit, "index")
		doc := w.appPath("docs/api.md")
		statChange := time.Unix(77, 1234)
		if err := os.Chtimes(doc, statChange, statChange); err != nil {
			t.Fatal(err)
		}
		indexBefore, mtime := readObservedIndex(t, index)
		status, _ := readObservedStatus(t, fixture)
		verdict := previewVerdict(t, fixture)
		if !status.WorkingCopy.Known || !status.WorkingCopy.DocsClean || verdict.Verdict != "auto_merge" || !verdict.Publishes {
			t.Fatalf("working_copy = %+v, preview = %+v", status.WorkingCopy, verdict)
		}
		if indexAfter, afterMtime := readObservedIndex(t, index); indexBefore != indexAfter || mtime != afterMtime {
			t.Fatal("observation refreshed the real index")
		}
		fixture.git(clone, "cat-file", "-e", tip)
		requireAbsentObservationFile(t, marker)

		writeFile(t, globalAttrs, "api.md filter=lfs\n")
		setObservationFile(t, doc, strings.Replace(localDoc, "local", "other", 1))
		native := fixture.run(fixture.app, "check", "--require-clean", "--json")
		requireObservationError(t, native, "internal")
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("check did not invoke its native Git filter: %v", err)
		}
	})
}

func setObservationConfig(t *testing.T, w *world, dir, key, value, scope string) {
	t.Helper()
	w.git(dir, "config", scope, key, value)
	t.Cleanup(func() { w.git(dir, "config", scope, "--unset", key) })
}

func setObservationFile(t *testing.T, path, contents string) {
	t.Helper()
	old, err := os.ReadFile(path)
	switch {
	case err == nil:
		t.Cleanup(func() { writeFile(t, path, string(old)) })
	case errors.Is(err, os.ErrNotExist):
		t.Cleanup(func() {
			if err := os.Remove(path); err != nil {
				t.Error(err)
			}
		})
	default:
		t.Fatal(fmt.Errorf("read fixture file: %w", err))
	}
	writeFile(t, path, contents)
}
