// Package integration drives the Sanho CLI in-process via cli.RunWithEnv
// against real git repositories (AGENTS.md testing rules), re-executing the
// -race-instrumented test binary via <binDir>/sanho for real git hook callbacks
// and PATH git-shim tests.
//
// Every test builds its own world: a bare canonical origin, an
// application repository, an isolated SANHO_HOME, and its own hermetic git
// configuration and identity. Nothing here reaches the developer's
// ~/.gitconfig or ~/.sanho, so a run is reproducible and leaves no trace.
package integration

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/buildinfo"
	"github.com/irootkernel/sanho/internal/infra/testsupport"
	"github.com/irootkernel/sanho/internal/interface/cli"
)

var (
	testBuildInfo        = cli.BuildInfo{Version: buildinfo.ResolveVersion(buildinfo.CurrentVersion)}
	testBinary           string
	sharedHermeticConfig string

	goldenBareTemplate = testsupport.NewGoldenTemplate(func(dir string) error {
		return runBootstrapGit(dir, "init", "--quiet", "-b", "main", "--bare")
	})
	goldenEmptyRepoTemplate = testsupport.NewGoldenTemplate(func(dir string) error {
		return runBootstrapGit(dir, "init", "--quiet", "-b", "main")
	})
	goldenAppTemplate = testsupport.NewGoldenTemplate(func(dir string) error {
		if err := runBootstrapGit(dir, "init", "--quiet", "-b", "main"); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("readme\n"), 0644); err != nil {
			return err
		}
		if err := runBootstrapGit(dir, "add", "-A"); err != nil {
			return err
		}
		return runBootstrapGit(dir, "commit", "--quiet", "-m", "chore: seed repository")
	})
)

func TestMain(m *testing.M) {
	if os.Getenv("SANHO_INTEGRATION_HELPER") == "1" {
		os.Exit(cli.Run(testBuildInfo, os.Args[1:], os.Stdout, os.Stderr))
	}

	var err error
	testBinary, err = os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve test executable: %v\n", err)
		os.Exit(1)
	}
	cfgDir, err := os.MkdirTemp("", "sanho-integration-cfg-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create hermetic config dir: %v\n", err)
		os.Exit(1)
	}
	sharedHermeticConfig, err = testsupport.HermeticGitConfig(cfgDir)
	if err != nil {
		_ = os.RemoveAll(cfgDir)
		fmt.Fprintf(os.Stderr, "write hermetic gitconfig: %v\n", err)
		os.Exit(1)
	}

	code := m.Run()
	_ = goldenBareTemplate.Cleanup()
	_ = goldenEmptyRepoTemplate.Cleanup()
	_ = goldenAppTemplate.Cleanup()
	_ = os.RemoveAll(cfgDir)
	os.Exit(code)
}

func runBootstrapGit(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + sharedHermeticConfig,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=author@example.test",
		"GIT_COMMITTER_NAME=Test Committer",
		"GIT_COMMITTER_EMAIL=committer@example.test",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s in %s: %w\n%s", strings.Join(args, " "), dir, err, out)
	}
	return nil
}

type commandLog struct {
	mu    sync.Mutex
	lines []string
}

func (l *commandLog) add(line string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.lines = append(l.lines, line)
	l.mu.Unlock()
}

func (l *commandLog) text() string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// world is one isolated fixture: a canonical origin, an app repository
// with a <binDir>/sanho wrapper on PATH, a private SANHO_HOME, and a
// per-test hermetic global git config.
type world struct {
	t *testing.T
	// origin is the bare canonical docs repository.
	origin string
	// codeOrigin is the application repository's own remote. Pushing the
	// app there — rather than into the docs repository — is what a real
	// workspace does, and it keeps canonical history free of app commits.
	codeOrigin string
	// app is the application repository's worktree root.
	app string
	// home is this test's SANHO_HOME.
	home string
	// userHome isolates os.UserHomeDir for in-process CLI calls.
	userHome string
	// binDir holds the `sanho` re-exec wrapper (and optional test git shims).
	binDir       string
	globalConfig string
	// extraEnv holds fixture-scoped KEY=VALUE overrides appended last.
	extraEnv []string
	// lockTimeout overrides the CLI's registry/canonical lock wait when > 0.
	lockTimeout time.Duration
	cmdLog      *commandLog
}

// newWorld seeds a canonical repository with docsFiles (nil means an
// empty canonical with no commits at all) and an application repository
// with a README and no docs directory.
func newWorld(t *testing.T, docsFiles map[string]string) *world {
	t.Helper()

	root := t.TempDir()
	globalCfg, err := testsupport.HermeticGitConfig(filepath.Join(root, "gitcfg"))
	if err != nil {
		t.Fatalf("write hermetic gitconfig: %v", err)
	}
	w := &world{
		t:            t,
		origin:       filepath.Join(root, "origin.git"),
		codeOrigin:   filepath.Join(root, "code.git"),
		app:          filepath.Join(root, "app"),
		home:         filepath.Join(root, "sanho-home"),
		userHome:     filepath.Join(root, "user-home"),
		binDir:       filepath.Join(root, "bin"),
		globalConfig: globalCfg,
		cmdLog:       &commandLog{},
	}
	for _, dir := range []string{w.home, w.userHome, w.binDir} {
		mkdirAll(t, dir)
	}
	testsupport.PreserveOnFailure(t, testsupport.FailureOptions{
		WorkspaceDir: w.app,
		HookDirs:     []string{w.binDir},
		CommandsLog:  w.cmdLog.text,
		Summary: func() string {
			return fmt.Sprintf("origin: %s\ncode_origin: %s\nsanho_home: %s\n", w.origin, w.codeOrigin, w.home)
		},
	})

	goldenBareTemplate.CopyTo(t, w.origin)
	goldenBareTemplate.CopyTo(t, w.codeOrigin)
	goldenAppTemplate.CopyTo(t, w.app)
	// macOS puts t.TempDir() under /var, a symlink to /private/var. sanho
	// resolves symlinks when it records absolute paths, so the fixture
	// resolves them too — otherwise every path comparison against the
	// registry would silently never match.
	w.app = resolvePath(t, w.app)

	if docsFiles != nil {
		w.seedCanonical(docsFiles)
	}
	w.git(w.app, "remote", "add", "origin", w.codeOrigin)
	w.installShim()
	return w
}

// clone returns a shallow copy of w bound to t with an independent extraEnv slice.
func (w *world) clone(t *testing.T) *world {
	t.Helper()
	cp := *w
	cp.t = t
	cp.extraEnv = append([]string(nil), w.extraEnv...)
	return &cp
}

// setEnv appends a fixture-scoped KEY=VALUE override without touching process env.
func (w *world) setEnv(key, value string) {
	w.extraEnv = append(w.extraEnv, key+"="+value)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func installSanhoWrapper(t *testing.T, binDir string) string {
	t.Helper()
	mkdirAll(t, binDir)
	shim := filepath.Join(binDir, "sanho")
	script := "#!/bin/sh\nSANHO_INTEGRATION_HELPER=1 exec " + shellQuote(testBinary) + " \"$@\"\n"
	writeFile(t, shim, script)
	if err := os.Chmod(shim, 0755); err != nil {
		t.Fatalf("chmod shim: %v", err)
	}
	return shim
}

// installShim puts a `sanho` executable in w.binDir that re-execs the
// -race-instrumented test binary with SANHO_INTEGRATION_HELPER=1 so hooks
// satisfy hooks.go's basename == "sanho" check and PATH git-shim tests
// execute with the test's modified PATH.
func (w *world) installShim() {
	w.t.Helper()
	installSanhoWrapper(w.t, w.binDir)
}

// env is the isolated environment every command in this world runs with.
func (w *world) env() []string {
	base := testsupport.HermeticGitEnv(w.t, nil)
	env := make([]string, 0, len(base)+len(w.extraEnv)+10)
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "SANHO_HOME", "SANHO_ALLOW_DOCS_DELETION", "SANHO_INTEGRATION_HELPER",
			"PATH", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM":
			continue
		}
		env = append(env, entry)
	}
	env = append(env,
		"SANHO_HOME="+w.home,
		"PATH="+w.binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+w.globalConfig,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Test Author",
		"GIT_AUTHOR_EMAIL=author@example.test",
		"GIT_COMMITTER_NAME=Test Committer",
		"GIT_COMMITTER_EMAIL=committer@example.test",
	)
	env = append(env, w.extraEnv...)
	return env
}

func envLookupLast(env []string, key string) (string, bool) {
	prefix := key + "="
	for i := len(env) - 1; i >= 0; i-- {
		if val, ok := strings.CutPrefix(env[i], prefix); ok {
			return val, true
		}
	}
	return "", false
}

func (w *world) cliEnv(dir string) cli.Env {
	environ := w.env()
	sanhoBin := filepath.Join(w.binDir, "sanho")
	return cli.Env{
		WorkDir:     dir,
		LookupEnv:   func(key string) (string, bool) { return envLookupLast(environ, key) },
		Environ:     func() []string { return append([]string(nil), environ...) },
		Executable:  func() (string, error) { return sanhoBin, nil },
		UserHomeDir: func() (string, error) { return w.userHome, nil },
		LockTimeout: w.lockTimeout,
	}
}

// result is one command invocation's outcome.
type result struct {
	stdout   string
	stderr   string
	exitCode int
}

// combined is stdout and stderr together, for assertions that do not
// care which stream a line arrived on.
func (r result) combined() string { return r.stdout + r.stderr }

// run invokes the CLI in-process in dir using cli.RunWithEnv.
func (w *world) run(dir string, args ...string) result {
	w.t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.RunWithEnv(testBuildInfo, w.cliEnv(dir), args, &stdout, &stderr)
	w.cmdLog.add(fmt.Sprintf("sanho(inproc) %s [dir=%s] -> exit %d", strings.Join(args, " "), dir, code))
	return result{stdout: stdout.String(), stderr: stderr.String(), exitCode: code}
}

// runChild invokes <binDir>/sanho as a child process with w.env() so tests
// that substitute a custom <binDir>/git shim on PATH intercept git calls.
func (w *world) runChild(dir string, args ...string) result {
	w.t.Helper()
	sanhoBin := filepath.Join(w.binDir, "sanho")
	res := w.exec(dir, sanhoBin, args...)
	return res
}

// sanho invokes the CLI and fails the test on a non-zero exit.
func (w *world) sanho(dir string, args ...string) result {
	w.t.Helper()
	res := w.run(dir, args...)
	if res.exitCode != 0 {
		w.t.Fatalf("sanho %s failed with exit %d\nstdout:\n%s\nstderr:\n%s",
			strings.Join(args, " "), res.exitCode, res.stdout, res.stderr)
	}
	return res
}

// git runs git in dir and fails the test on a non-zero exit.
func (w *world) git(dir string, args ...string) result {
	w.t.Helper()
	res := w.gitExit(dir, args...)
	if res.exitCode != 0 {
		w.t.Fatalf("git %s in %s failed with exit %d\nstdout:\n%s\nstderr:\n%s",
			strings.Join(args, " "), dir, res.exitCode, res.stdout, res.stderr)
	}
	return res
}

// gitExit runs git and returns whatever it did, including a failure.
func (w *world) gitExit(dir string, args ...string) result {
	w.t.Helper()
	return w.exec(dir, "git", args...)
}

func (w *world) exec(dir, program string, args ...string) result {
	w.t.Helper()

	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	cmd.Env = w.env()

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !asExitError(err, &exitErr) {
			w.t.Fatalf("run %s %s: %v", program, strings.Join(args, " "), err)
		}
		code = exitErr.ExitCode()
	}
	w.cmdLog.add(fmt.Sprintf("%s %s [dir=%s] -> exit %d", filepath.Base(program), strings.Join(args, " "), dir, code))
	return result{stdout: stdout.String(), stderr: stderr.String(), exitCode: code}
}

func asExitError(err error, target **exec.ExitError) bool {
	if exitErr, ok := err.(*exec.ExitError); ok {
		*target = exitErr
		return true
	}
	return false
}

func (w *world) gitInit(dir string, extra ...string) {
	w.t.Helper()
	args := append([]string{"init", "--quiet", "-b", "main"}, extra...)
	w.git(dir, args...)
}

// seedCanonical publishes an initial commit into the bare origin.
func (w *world) seedCanonical(files map[string]string) {
	w.t.Helper()

	seed := filepath.Join(filepath.Dir(w.origin), "seed")
	goldenEmptyRepoTemplate.CopyTo(w.t, seed)
	replaceContent(w.t, seed, files)
	w.git(seed, "add", "-A")
	w.git(seed, "commit", "-m", "canonical: seed")
	w.git(seed, "push", "--quiet", w.origin, "main")
}

// advanceCanonical lands one commit on origin out of band, the way
// another workspace's push would. files replaces canonical's whole
// content, so an omitted path is a deletion.
func (w *world) advanceCanonical(files map[string]string, message string) string {
	w.t.Helper()

	work := filepath.Join(w.t.TempDir(), "upstream")
	mkdirAll(w.t, work)
	w.git(work, "clone", "--quiet", w.origin, ".")
	replaceContent(w.t, work, files)
	w.git(work, "add", "-A")
	w.git(work, "commit", "-m", message)
	w.git(work, "push", "--quiet", "origin", "HEAD:main")

	return strings.TrimSpace(w.git(work, "rev-parse", "HEAD").stdout)
}

// rewriteCanonical replaces canonical history wholesale: an orphan
// commit, force-pushed, so nothing previously published stays reachable.
// It is the state `--rebase-onto` exists for.
func (w *world) rewriteCanonical(files map[string]string, message string) string {
	w.t.Helper()

	work := filepath.Join(w.t.TempDir(), "rewrite")
	mkdirAll(w.t, work)
	w.git(work, "clone", "--quiet", w.origin, ".")
	w.git(work, "checkout", "--quiet", "--orphan", "rewritten")
	replaceContent(w.t, work, files)
	w.git(work, "add", "-A")
	w.git(work, "commit", "-m", message)
	w.git(work, "push", "--quiet", "--force", "origin", "HEAD:main")

	return strings.TrimSpace(w.git(work, "rev-parse", "HEAD").stdout)
}

// initWorkspace runs `sanho init` with this world's canonical origin.
func (w *world) initWorkspace(extra ...string) result {
	w.t.Helper()
	args := append([]string{
		"init",
		"--project", "product",
		"--docs-repo-url", w.origin,
		"--actor-email", "author@example.test",
	}, extra...)
	return w.sanho(w.app, args...)
}

// initAndAdoptDocs is initWorkspace followed by the commit init tells
// the user to make: fresh mode stages canonical's docs, and P3 leaves
// the commit to the user.
func (w *world) initAndAdoptDocs(extra ...string) result {
	w.t.Helper()
	out := w.initWorkspace(extra...)
	w.git(w.app, "commit", "-m", "docs: adopt canonical docs")
	return out
}

// push sends the current branch to the app's own remote, which is what
// fires the pre-push hook.
func (w *world) push() result {
	w.t.Helper()
	return w.gitExit(w.app, "push", "--quiet", "origin", "main")
}

// commitDocs writes docs files in the app repository and commits them.
func (w *world) commitDocs(message string, files map[string]string) result {
	w.t.Helper()
	for name, content := range files {
		writeFile(w.t, filepath.Join(w.app, "docs", filepath.FromSlash(name)), content)
	}
	w.git(w.app, "add", "-A")
	return w.git(w.app, "commit", "-m", message)
}

// canonicalHead reads origin's published head directly, so assertions
// never depend on any clone being fresh.
func (w *world) canonicalHead() string {
	w.t.Helper()
	return strings.TrimSpace(w.git(w.origin, "rev-parse", "refs/heads/main").stdout)
}

func (w *world) canonicalSubject(rev string) string {
	w.t.Helper()
	return strings.TrimSpace(w.git(w.origin, "log", "-1", "--format=%s", rev).stdout)
}

func (w *world) canonicalFile(rev, path string) string {
	w.t.Helper()
	return w.git(w.origin, "show", rev+":"+path).stdout
}

func (w *world) headMessage() string {
	w.t.Helper()
	return w.git(w.app, "log", "-1", "--format=%B").stdout
}

func (w *world) appPath(parts ...string) string {
	return filepath.Join(append([]string{w.app}, parts...)...)
}

func (w *world) hookPath(name string) string {
	return filepath.Join(w.app, ".git", "hooks", name)
}

// --- filesystem helpers ------------------------------------------------

func resolvePath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolve %s: %v", path, err)
	}
	return resolved
}

func mkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	mkdirAll(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func fileExists(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Stat(path)
	if err == nil {
		return true
	}
	if os.IsNotExist(err) {
		return false
	}
	t.Fatalf("stat %s: %v", path, err)
	return false
}

// replaceContent makes dir hold exactly files, leaving .git alone.
func replaceContent(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	for _, entry := range entries {
		if entry.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			t.Fatalf("clear %s: %v", entry.Name(), err)
		}
	}
	for name, content := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}
}

// snapshotTree records every file's path and content under root, for the
// byte-for-byte no-op assertions.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()

	files := map[string]string{}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return files
	}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(relative)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return files
}

func requireSameTree(t *testing.T, label string, before, after map[string]string) {
	t.Helper()

	for name, content := range before {
		got, ok := after[name]
		if !ok {
			t.Errorf("%s: %s disappeared", label, name)
			continue
		}
		if got != content {
			t.Errorf("%s: %s changed\nbefore:\n%s\nafter:\n%s", label, name, content, got)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s: %s appeared", label, name)
		}
	}
}

func requireContains(t *testing.T, label, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("%s: expected to contain %q, got:\n%s", label, needle, haystack)
	}
}

func requireNotContains(t *testing.T, label, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("%s: expected NOT to contain %q, got:\n%s", label, needle, haystack)
	}
}
