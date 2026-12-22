package e2e

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestObservationContract(t *testing.T) {
	t.Parallel()
	t.Run("C01", testObservationTargetParity)
	t.Run("C02", testObservationTargetRefusals)
	t.Run("C03", testObservationLinkedTarget)
	t.Run("C05", testObservationHandshake)
	t.Run("C06", testObservationHandshakeRefusals)
	t.Run("C11", testOfflineObservation)
	t.Run("C12", testObservationErrorExits)
	t.Run("C13", testObservationLegacyClients)
}

// newObservationWorld isolates child subprocesses from ambient user Git/Sanho
// configuration, HOME, and XDG_CONFIG_HOME without mutating process env.
func newObservationWorld(t *testing.T, docsFiles map[string]string) *world {
	t.Helper()
	w := newWorld(t, docsFiles)
	w.cleanAmbient = true
	w.extraEnv = []string{
		"HOME=" + t.TempDir(),
		"XDG_CONFIG_HOME=" + t.TempDir(),
	}
	return w
}

func observationObject(t *testing.T, out result) map[string]any {
	t.Helper()
	requireExit(t, "observation", out, 0)
	requireEqual(t, "observation stderr", out.stderr, "")
	return decodeObservationObject(t, out.stdout)
}

func decodeObservationObject(t *testing.T, stdout string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil || doc == nil {
		t.Fatalf("want one JSON object: %v: %q", err, stdout)
	}
	return doc
}

func requireObservationRefusal(t *testing.T, out result, code string, asJSON bool) {
	t.Helper()
	requireExit(t, code, out, 1)
	if strings.TrimSpace(out.stderr) == "" {
		t.Fatal("refusal left stderr empty")
	}
	if !asJSON {
		requireEqual(t, "refusal stdout", out.stdout, "")
		return
	}
	doc := decodeObservationObject(t, out.stdout)
	body, _ := doc["error"].(map[string]any)
	message, _ := body["message"].(string)
	if len(doc) != 1 || body["code"] != code || message == "" {
		t.Fatalf("want %s in a native error envelope: %s", code, out.stdout)
	}
}

func testObservationTargetParity(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, defaultCanonicalDocs())
	ws := w.setup("app résumé")
	alias := filepath.Join(w.root, "alias")
	if err := os.Symlink(ws.dir, alias); err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(w.root, ws.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"status", "--json"}, {"log", "--json"}, {"preview", "--json"},
		{"sync", "--inspect", "--json"}, {"show", "refs/remotes/origin/main", "--json"},
	} {
		t.Run(strings.Join(args[:len(args)-1], " "), func(t *testing.T) {
			want := observationObject(t, ws.run(args...))
			omitObservationAge(want)
			for _, selected := range [][]string{
				append([]string{"-C", ws.dir}, args...),
				append(append([]string{}, args...), "-C", relative),
				append(append([]string{}, args...), "--directory", alias),
			} {
				got := observationObject(t, execute(t, w.root, ws.env(), cliBinary, selected...))
				omitObservationAge(got)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%q = %v, want %v", selected, got, want)
				}
			}
		})
	}
}

func omitObservationAge(doc map[string]any) {
	delete(doc, "data_age_seconds")
	if canonical, ok := doc["canonical"].(map[string]any); ok {
		delete(canonical, "data_age_seconds")
	}
}

func testObservationTargetRefusals(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, defaultCanonicalDocs())
	ws := w.setup("managed")
	unmanaged := w.newWorkspace("unmanaged")
	ws.home = filepath.Join(w.root, "absent-home")
	before := protectedObservationState(t, ws)
	for _, target := range []string{ws.docsPath(), w.origin, unmanaged.dir,
		ws.path("README.md"), filepath.Join(w.root, "missing")} {
		out := execute(t, w.root, ws.env(), cliBinary, "-C", target, "status", "--json")
		requireObservationRefusal(t, out, "not_in_workspace", true)
	}

	marker := filepath.Join(w.binDir, "git-called")
	writeExecutable(t, filepath.Join(w.binDir, "git"), "#!/bin/sh\n: > "+inspectionShellQuote(marker)+"\nexit 73\n")
	for _, args := range [][]string{
		{"status", "--json", "-C"}, {"status", "--json", "-C", ""},
		{"-C", ws.dir, "version", "--json"}, {"-C", ws.dir, "state", "--all", "--json"},
	} {
		requireObservationRefusal(t, execute(t, w.root, ws.env(), cliBinary, args...), "invalid_arguments", true)
	}
	for _, args := range [][]string{{"project"}, {"workspace"}, {"hook", "pre-commit"}} {
		out := execute(t, w.root, ws.env(), cliBinary, append([]string{"-C", ws.dir}, args...)...)
		requireObservationRefusal(t, out, "invalid_arguments", false)
		requireContains(t, "argument diagnostic", out.stderr, "invalid arguments")
	}
	if fileExists(t, ws.home) || fileExists(t, marker) || !reflect.DeepEqual(before, protectedObservationState(t, ws)) {
		t.Fatal("target refusal ran Git for a malformed argument, created a registry, or changed the workspace")
	}
}

func testObservationLinkedTarget(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, defaultCanonicalDocs())
	main := w.setup("primary")
	old := recordedBase(t, main)
	linked := &workspace{w: w, dir: filepath.Join(w.root, "linked résumé"), name: "linked"}
	main.git("worktree", "add", "-b", "linked", linked.dir)
	linked.dir = resolvePath(t, linked.dir)
	writeFile(t, linked.basePath(), readFile(t, main.basePath()))
	linked.commitDocs("docs: linked edit", map[string]string{"api.md": "line one\nlocal edit\n"})
	newHead := w.advanceCanonical(map[string]string{"api.md": "line one\nupstream edit\n"}, "canonical: advance")
	main.sanho("sync")
	run := func(root string, args ...string) result {
		return execute(t, w.root, main.env(), cliBinary, append([]string{"-C", root}, args...)...)
	}
	if doc := observationObject(t, run(linked.dir, "sync", "--json")); doc["status"] != "conflicts" {
		t.Fatalf("linked fixture never started a conflicted sync: %v", doc)
	}
	for _, tc := range []struct{ root, base, noteState string }{
		{main.dir, newHead, "none"}, {linked.dir, old, "active"},
	} {
		out := run(tc.root, "sync", "--inspect", "--json")
		observationObject(t, out)
		var inspection inspectionReport
		if err := json.Unmarshal([]byte(out.stdout), &inspection); err != nil || inspection.State != tc.noteState {
			t.Fatalf("%s inspection: %v: %s", tc.root, err, out.stdout)
		}
		if tc.noteState == "active" && (inspection.Note == nil || inspection.Note.Target.Commit == nil || *inspection.Note.Target.Commit != newHead) {
			t.Fatalf("linked note did not name its target: %s", out.stdout)
		}
		status := observationObject(t, run(tc.root, "status", "--json"))
		base, _ := status["base"].(map[string]any)
		canonical, _ := status["canonical"].(map[string]any)
		if base["commit"] != tc.base || canonical["head"] != newHead || status["workspace_id"] != projectName+":"+main.dir {
			t.Fatalf("%s returned the wrong base, canonical tip, or registry identity: %v", tc.root, status)
		}
	}
	state := observationObject(t, run(linked.dir, "state", "--json"))
	rows, _ := state["workspaces"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["local_path"] != main.dir {
		t.Fatalf("linked target did not borrow the primary registry row: %v", rows)
	}
}

func testObservationHandshake(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, nil)
	w.home = filepath.Join(w.root, "absent-home")
	version := observationObject(t, execute(t, w.root, w.env(), cliBinary, "version", "--json"))
	out := execute(t, w.root, w.env(), cliBinary, "version", "--contract", "--json")
	got := observationObject(t, out)
	// The literal rows are the Rev 1.5.0 expectations in docs/cli-json.md.
	want := decodeObservationObject(t, `{
	  "name":"sanho", "version":null, "observation_reads_hardened":true,
	  "read_schemas":[
	    {"command":"status","schema":"sanho.status/v1","target":"worktree","remote":true,"network_flags":["--refresh"],"local_flags":[],"local_effects":["cache","lock"]},
	    {"command":"log","schema":"sanho.log/v1","target":"worktree","remote":true,"network_flags":["--refresh"],"local_flags":["--path","--workspace"],"local_effects":[]},
	    {"command":"preview","schema":"sanho.preview/v1","target":"worktree","remote":true,"network_flags":["--refresh"],"local_flags":[],"local_effects":["cache","lock"]},
	    {"command":"sync --inspect","schema":"sanho.sync-inspect/v1","target":"worktree","remote":true,"network_flags":[],"local_flags":[],"local_effects":["cache"]},
	    {"command":"version","schema":"sanho.version/v1","target":"none","remote":true,"network_flags":[],"local_flags":[],"local_effects":[]},
	    {"command":"state --all","schema":"sanho.state/v1","target":"none","remote":false,"network_flags":[],"local_flags":[],"local_effects":["lock"]},
	    {"command":"show","schema":"sanho.show/v1","target":"worktree","remote":false,"network_flags":["--refresh"],"local_flags":["--path"],"local_effects":[]}
	  ],
	  "errors":[
	    {"code":"not_in_workspace","exit_code":1,"action_class":"empty","retryable":false},
	    {"code":"v1_workspace","exit_code":1,"action_class":"target_incompatible","retryable":false},
	    {"code":"registry_lock_timeout","exit_code":1,"action_class":"retry","retryable":true},
	    {"code":"clone_missing","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"config_corrupt","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"base_corrupt","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"too_large","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"canonical_unreachable","exit_code":1,"action_class":"unavailable","retryable":false},
	    {"code":"inspection_unavailable","exit_code":1,"action_class":"unavailable","retryable":false},
	    {"code":"invalid_arguments","exit_code":1,"action_class":"fix_request","retryable":false},
	    {"code":"unknown_target","exit_code":1,"action_class":"fix_request","retryable":false},
	    {"code":"internal","exit_code":2,"action_class":"operator_repair","retryable":false},
	    {"code":"sync_in_progress","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"sync_required","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"docs_dirty","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"history_rewritten","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"markers_present","exit_code":1,"action_class":"operator_repair","retryable":false},
	    {"code":"base_not_corroborated","exit_code":1,"action_class":"operator_repair","retryable":false}
	  ]
	}`)
	want["version"] = version["version"]
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("handshake differs from the five root keys, seven read rows, or 18 error rows: %s", out.stdout)
	}
	var compact, formatted bytes.Buffer
	if err := json.Compact(&compact, []byte(out.stdout)); err != nil {
		t.Fatal(err)
	}
	if err := json.Indent(&formatted, compact.Bytes(), "", "  "); err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(out.stdout) || out.stdout != formatted.String()+"\n" || fileExists(t, w.home) {
		t.Fatal("handshake changed wire formatting or opened the registry")
	}
}

func testObservationHandshakeRefusals(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, nil)
	for _, args := range [][]string{{"version", "--contract"}, {"version", "--contract", "--json=false"}} {
		out := execute(t, w.root, w.env(), cliBinary, args...)
		requireObservationRefusal(t, out, "invalid_arguments", false)
		requireContains(t, "selector diagnostic", out.stderr, "--contract requires --json")
	}
	for _, args := range [][]string{
		{"--verbose", "version", "--contract", "--json"}, {"-v", "version", "--contract", "--json"},
		{"version", "--verbose=false", "--contract", "--json"}, {"version", "--contract", "--json", "-v"},
		{"-C", w.root, "version", "--contract", "--json"},
	} {
		requireObservationRefusal(t, execute(t, w.root, w.env(), cliBinary, args...), "invalid_arguments", true)
	}
}

func testOfflineObservation(t *testing.T) {
	t.Parallel()
	t.Run("published", func(t *testing.T) {
		t.Parallel()
		w := newObservationWorld(t, defaultCanonicalDocs())
		ws := w.setup("published")
		ws.commitDocs("docs: publish API", map[string]string{"api.md": "published contents\n"})
		requireExit(t, "fixture publication", ws.push(), 0)
		head := w.canonicalHead()
		tip := strings.TrimSpace(ws.git("rev-parse", "HEAD").stdout)
		w.takeCanonicalOffline()
		probe := newObservationGitProbe(t, ws, tip)
		before := protectedObservationState(t, ws)
		for _, tc := range []struct {
			name string
			args []string
		}{
			{"status", []string{"-C", ws.dir, "status", "--json"}},
			{"log", []string{"-C", ws.dir, "log", "--json", "--max-count", "50"}},
			{"preview", []string{"-C", ws.dir, "preview", "--json"}},
			{"inspect", []string{"-C", ws.dir, "sync", "--inspect", "--json"}},
			{"version", []string{"version", "--json"}},
			{"state", []string{"state", "--all", "--json"}},
			{"show", []string{"-C", ws.dir, "show", "refs/remotes/origin/main", "--json"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				doc := probe.read(t, tc.args...)
				switch tc.name {
				case "status":
					requireObservationFields(t, doc, map[string]any{"project": projectName, "workspace_id": projectName + ":" + ws.dir})
					requireObservationFields(t, doc["canonical"], map[string]any{"head": head, "fetched_ever": true})
				case "log":
					requireObservationFields(t, doc, map[string]any{"branch": "main", "fetched_ever": true})
					entries, _ := doc["entries"].([]any)
					if len(entries) != 2 {
						t.Fatalf("cached history should contain the seed and publication: %v", doc)
					}
					requireObservationFields(t, entries[0], map[string]any{"commit": head, "kind": "publication"})
				case "preview":
					requireObservationFields(t, doc, map[string]any{"tip": tip, "verdict": "up_to_date", "publishes": false, "blocked": false})
				case "inspect":
					requireObservationFields(t, doc, map[string]any{"state": "none", "head": tip, "note": nil})
				case "version":
					version, _ := doc["version"].(string)
					if doc["name"] != "sanho" || len(doc) != 2 || version == "" {
						t.Fatalf("legacy version document: %v", doc)
					}
				case "state":
					requireObservationFields(t, doc, map[string]any{"scope": "all", "home": w.home})
					projects, _ := doc["projects"].([]any)
					rows, _ := doc["workspaces"].([]any)
					if len(projects) != 1 || len(rows) != 1 {
						t.Fatalf("neutral inventory: %v", doc)
					}
					requireObservationFields(t, projects[0], map[string]any{"name": projectName, "docs_repo_url": w.origin})
					if _, ok := projects[0].(map[string]any)["head"]; ok {
						t.Fatalf("neutral state invented a workspace-derived head: %v", doc)
					}
					requireObservationFields(t, rows[0], map[string]any{"workspace_id": projectName + ":" + ws.dir})
				case "show":
					requireObservationFields(t, doc, map[string]any{"commit": head, "path": nil, "document": nil})
					entries, _ := doc["entries"].([]any)
					if len(entries) != 1 {
						t.Fatalf("cached published tree: %v", doc)
					}
					requireObservationFields(t, entries[0], map[string]any{"path": "api.md"})
				}
				if !reflect.DeepEqual(before, protectedObservationState(t, ws)) {
					t.Fatal("offline observation changed protected application state or publication cache metadata")
				}
			})
		}
	})

	for _, command := range []string{"status", "preview"} {
		t.Run("diverged/"+command, func(t *testing.T) {
			t.Parallel()
			const middle = "first context\nsecond context\nthird context\nfourth context\n"
			w := newObservationWorld(t, map[string]string{"api.md": "base start\n" + middle + "base end\n"})
			ws := w.setup("diverged")
			ws.commitDocs("docs: change beginning", map[string]string{"api.md": "local start\n" + middle + "base end\n"})
			head := w.advanceCanonical(map[string]string{"api.md": "base start\n" + middle + "upstream end\n"}, "docs: change ending")
			w.git(ws.cloneDir(), "fetch", "--quiet", "origin", "refs/heads/main:refs/remotes/origin/main")
			tip := strings.TrimSpace(ws.git("rev-parse", "HEAD").stdout)
			if out := execute(t, ws.cloneDir(), ws.env(), "git", "cat-file", "-e", tip); out.exitCode == 0 {
				t.Fatal("fixture clone already contains the application tip")
			}
			w.takeCanonicalOffline()
			probe := newObservationGitProbe(t, ws, tip)
			before := protectedObservationState(t, ws)
			doc := probe.read(t, "-C", ws.dir, command, "--json")
			requireObservationFields(t, doc["canonical"], map[string]any{"head": head})
			importRef := tip
			if command == "status" {
				importRef = "HEAD"
				requireObservationFields(t, doc["sync_preview"], map[string]any{"known": true, "clean": true})
			} else {
				requireObservationFields(t, doc, map[string]any{"tip": tip, "verdict": "auto_merge", "publishes": true})
			}
			trace := readFile(t, filepath.Join(probe.dir, "git-trace"))
			requireContains(t, "local import", trace, "fetch\t"+ws.cloneDir()+"\t"+ws.path(".git")+"\t"+importRef+"\tfile\n")
			requireContains(t, "clone-local merge", trace, "merge-tree --write-tree\t"+ws.cloneDir()+"\n")
			w.git(ws.cloneDir(), "cat-file", "-e", tip+"^{commit}")
			if !reflect.DeepEqual(before, protectedObservationState(t, ws)) {
				t.Fatal("diverged observation changed protected application state or publication cache metadata")
			}
		})
	}
}

func requireObservationFields(t *testing.T, value any, want map[string]any) {
	t.Helper()
	doc, _ := value.(map[string]any)
	for key, expected := range want {
		got, present := doc[key]
		if !present || got != expected {
			t.Fatalf("%s = %v (present: %t), want %v in %v", key, got, present, expected, doc)
		}
	}
}

type observationGitProbe struct {
	dir, cwd string
	env      []string
}

func newObservationGitProbe(t *testing.T, ws *workspace, tip string) observationGitProbe {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := resolvePath(t, t.TempDir())
	helper := filepath.Join(dir, "configured-helper")
	marker := filepath.Join(dir, "helper-called")
	writeExecutable(t, helper, "#!/bin/sh\nprintf 'helper\\n' >> "+inspectionShellQuote(marker)+"\n")
	ws.git("config", "diff.external", helper)
	writeFile(t, ws.path("README.md"), "changed outside the docs root\n")
	ws.git("diff", "--ext-diff", "HEAD", "--", "README.md")
	requireEqual(t, "configured helper positive control", readFile(t, marker), "helper\n")
	removeFile(t, marker)

	ws.git("config", "core.fsmonitor", helper)
	ws.git("config", "diff.probe.textconv", helper)
	ws.git("config", "filter.probe.clean", helper)
	ws.git("config", "filter.probe.required", "true")
	writeFile(t, ws.path(".git", "info", "attributes"), "README.md filter=probe\ndocs/*.md diff=probe\n")
	hooks := filepath.Join(dir, "hooks")
	mkdirAll(t, hooks)
	writeExecutable(t, filepath.Join(hooks, "reference-transaction"), "#!/bin/sh\nexec "+inspectionShellQuote(helper)+"\n")
	ws.w.git(ws.cloneDir(), "config", "core.hooksPath", hooks)

	remoteMarker := filepath.Join(dir, "remote-attempted")
	writeExecutable(t, filepath.Join(dir, "ssh"), "#!/bin/sh\nprintf 'ssh\\n' >> "+inspectionShellQuote(remoteMarker)+"\nexit 73\n")
	writeExecutable(t, filepath.Join(dir, "git"), "#!/bin/sh\n"+
		"app_git="+inspectionShellQuote(ws.path(".git"))+"\n"+
		"app_tip="+inspectionShellQuote(tip)+"\n"+
		"clone="+inspectionShellQuote(ws.cloneDir())+"\n"+
		"remote="+inspectionShellQuote(remoteMarker)+"\n"+
		"trace="+inspectionShellQuote(filepath.Join(dir, "git-trace"))+"\n"+
		`inspect() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      -c|-C|--git-dir|--work-tree|--namespace|--config-env) shift 2 ;;
      --git-dir=*|--work-tree=*|--namespace=*|--config-env=*|--no-pager|--no-optional-locks|--no-lazy-fetch|--no-replace-objects|--literal-pathspecs) shift ;;
      *) break ;;
    esac
  done
  case "${1:-}" in
    fetch)
      if [ "$PWD" = "$clone" ] && [ "$#" -eq 8 ] && [ "$6" = -- ] &&
         [ "$7" = "$app_git" ] && { [ "$8" = "$app_tip" ] || [ "$8" = HEAD ]; }; then
        printf 'fetch\t%s\t%s\t%s\t%s\n' "$PWD" "$7" "$8" "${GIT_ALLOW_PROTOCOL:-}" >> "$trace"
        return
      fi ;;
    ls-remote)
      if [ "$#" -eq 4 ] && [ "$2" = --get-url ] && [ "$3" = -- ] && [ "$4" = "$app_git" ]; then
        return
      fi ;;
    merge-tree)
      for arg do
        if [ "$arg" = --write-tree ]; then
          printf 'merge-tree --write-tree\t%s\n' "$PWD" >> "$trace"
          break
        fi
      done
      return ;;
    --version) return ;;
    clone|pull|push|remote|submodule|fetch-pack|send-pack|upload-pack|receive-pack|remote-*|-*) ;;
    *) return ;;
  esac
  printf '%s\n' "$*" >> "$remote"
  exit 73
}
inspect "$@"
export GIT_ALLOW_PROTOCOL=file
exec `+inspectionShellQuote(realGit)+` "$@"
`)
	probe := observationGitProbe{dir: dir, cwd: ws.w.root,
		env: append(ws.env(), "PATH="+dir+string(os.PathListSeparator)+ws.w.binDir+string(os.PathListSeparator)+os.Getenv("PATH"))}
	// exec.Command resolves PATH in its parent. Use the shim explicitly for
	// calibration just as Sanho's child Git looks it up in the fixture PATH.
	denied := execute(t, ws.cloneDir(), probe.env, filepath.Join(dir, "git"), "fetch", "origin")
	requireExit(t, "remote attempt positive control", denied, 73)
	requireEqual(t, "remote attempt marker", readFile(t, remoteMarker), "fetch origin\n")
	removeFile(t, remoteMarker)
	return probe
}

func (probe observationGitProbe) read(t *testing.T, args ...string) map[string]any {
	t.Helper()
	out := execute(t, probe.cwd, probe.env, cliBinary, args...)
	for _, name := range []string{"remote-attempted", "helper-called"} {
		if path := filepath.Join(probe.dir, name); fileExists(t, path) {
			t.Fatalf("%q caused %s: %s\ncommand output: %s", args, name, readFile(t, path), out.combined())
		}
	}
	return observationObject(t, out)
}

func testObservationErrorExits(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, defaultCanonicalDocs())
	ws := w.setup("errors")
	requireObservationRefusal(t, ws.run("show", "refs/heads/missing", "--json"), "unknown_target", true)
	writeFile(t, ws.basePath(), "invalid JSON\n")
	requireObservationRefusal(t, ws.run("preview", "--json"), "base_corrupt", true)
	if err := os.Rename(ws.cloneDir(), ws.cloneDir()+".offline"); err != nil {
		t.Fatal(err)
	}
	requireObservationRefusal(t, ws.run("preview", "--json"), "clone_missing", true)
	removeFile(t, ws.path(".sanho.json"))
	mkdirAll(t, ws.path(".sanho.json"))
	requireObservationRefusal(t, ws.run("status", "--json"), "internal", true)

	readOnly, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = readOnly.Close() })
	cmd := exec.CommandContext(t.Context(), cliBinary, "version", "--json")
	cmd.Dir, cmd.Env, cmd.Stdout = w.root, w.env(), readOnly
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 2 {
		t.Fatalf("JSON write failure = %v, want exit 2: %s", err, &stderr)
	}
	requireContains(t, "JSON write diagnostic", stderr.String(), "sanho: internal error:")
	requireContains(t, "JSON write diagnostic", stderr.String(), "render JSON output")
}

func testObservationLegacyClients(t *testing.T) {
	t.Parallel()
	w := newObservationWorld(t, defaultCanonicalDocs())
	ws := w.setup("legacy-client")
	plain := ws.sanho("status")
	requireEqual(t, "plain status stderr", plain.stderr, "")
	base := recordedBase(t, ws)
	for _, line := range []string{"workspace : " + ws.dir, "project   : " + projectName,
		"base      : " + base[:12], "relation  : behind 0, ahead 0", "working   : docs clean"} {
		requireContains(t, "plain status stdout", plain.stdout, line+"\n")
	}
	clean := observationObject(t, ws.run("check", "--require-clean", "--json"))
	if clean["passed"] != true {
		t.Fatalf("clean policy verdict: %v", clean)
	}
	writeFile(t, ws.docsPath("excluded.md"), "<<<<<<< sanho-ours\nmine\n=======\ntheirs\n>>>>>>> sanho-upstream\n")
	ws.git("add", "docs/excluded.md")
	dirty := ws.run("check", "--require-clean", "--json")
	requireExit(t, "dirty policy", dirty, 1)
	doc := decodeObservationObject(t, dirty.stdout)
	checks, _ := doc["checks"].([]any)
	if doc["passed"] != false || doc["error"] != nil || len(checks) != 1 || checks[0].(map[string]any)["reason"] != "docs_dirty" {
		t.Fatalf("dirty policy verdict: %s", dirty.stdout)
	}
	writeFile(t, ws.docsPath("api.md"), "line one\npartial edit\n")
	ws.git("commit", "-m", "docs: partial edit", "--", "docs/api.md")
	message := ws.git("log", "-1", "--format=%B").stdout
	requireContains(t, "commit provenance", message, "docs-base: "+base+"\n")
	requireContains(t, "commit provenance", message, "docs-base-tree: ")
	requireEqual(t, "remaining staged path", ws.git("diff", "--cached", "--name-only").stdout, "docs/excluded.md\n")
	head := strings.TrimSpace(ws.git("rev-parse", "HEAD").stdout)
	rejected := ws.gitExit("commit", "-m", "docs: unresolved markers", "--", "docs/excluded.md")
	requireExit(t, "pre-commit marker gate", rejected, 1)
	requireContains(t, "pre-commit stderr", rejected.stderr, "staged docs contain conflict markers")
	requireNotContains(t, "pre-commit stdout", rejected.stdout, "staged docs contain conflict markers")
	requireEqual(t, "HEAD after rejected commit", strings.TrimSpace(ws.git("rev-parse", "HEAD").stdout), head)
}

// Compare protected application state and publication cache metadata while
// allowing temporary merge refs, imported objects, and scratch objects.
func protectedObservationState(t *testing.T, ws *workspace) map[string]treeEntry {
	t.Helper()
	state := inspectionProtectedState(t, &world{root: ws.dir}, ws.path(".git", "objects"))
	clone := ws.cloneDir()
	maps.DeleteFunc(state, func(path string, _ treeEntry) bool {
		return strings.HasPrefix(path, clone+string(os.PathSeparator)) &&
			!strings.HasPrefix(path, filepath.Join(clone, "refs", "remotes")+string(os.PathSeparator)) &&
			path != filepath.Join(clone, "packed-refs") && path != filepath.Join(clone, "sanho-last-fetch")
	})
	return state
}
