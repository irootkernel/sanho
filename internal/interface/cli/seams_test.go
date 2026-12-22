package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/infra/appgit"
	"github.com/irootkernel/sanho/internal/infra/fsx"
	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/infra/registry"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
)

func hermeticSeamEnv() []string {
	env := make([]string, 0, len(os.Environ())+6)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "SANHO_") || strings.HasPrefix(kv, "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=Seam Test",
		"GIT_AUTHOR_EMAIL=seam@example.test",
		"GIT_COMMITTER_NAME=Seam Test",
		"GIT_COMMITTER_EMAIL=seam@example.test",
	)
}

func seamGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	res, err := gitx.New(dir, gitx.WithBaseEnv(env)).Run(context.Background(), args...)
	if err != nil {
		t.Fatalf("git %v in %s: %v", args, dir, err)
	}
	return strings.TrimSpace(string(res.Stdout))
}

func makeSeamEnv(workDir, home, executable string, now time.Time) Env {
	baseEnv := hermeticSeamEnv()
	return Env{
		WorkDir: workDir,
		LookupEnv: func(key string) (string, bool) {
			if key == "SANHO_HOME" {
				return home, true
			}
			return "", false
		},
		Environ: func() []string { return baseEnv },
		Executable: func() (string, error) {
			return executable, nil
		},
		Now: func() time.Time { return now },
	}
}

func makeCustomExecutable(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name, "sanho")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir custom exe: %v", err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatalf("write custom exe: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved
	}
	return path
}

func initAppAndCanonical(t *testing.T, env []string) (appDir, remoteDir, seedCommit string) {
	t.Helper()
	remoteDir = filepath.Join(t.TempDir(), "canonical.git")
	seamGit(t, t.TempDir(), env, "init", "--bare", "--quiet", "-b", "main", remoteDir)

	seedDir := t.TempDir()
	seamGit(t, seedDir, env, "init", "--quiet", "-b", "main")
	if err := os.WriteFile(filepath.Join(seedDir, "guide.md"), []byte("hello\n"), 0644); err != nil {
		t.Fatalf("write guide.md: %v", err)
	}
	seamGit(t, seedDir, env, "add", "guide.md")
	seamGit(t, seedDir, env, "-c", "commit.gpgsign=false", "commit", "--quiet", "-m", "seed docs")
	seedCommit = seamGit(t, seedDir, env, "rev-parse", "HEAD")
	seamGit(t, seedDir, env, "remote", "add", "origin", remoteDir)
	seamGit(t, seedDir, env, "push", "--quiet", "origin", "main")

	appDir = t.TempDir()
	seamGit(t, appDir, env, "init", "--quiet", "-b", "main")
	seamGit(t, appDir, env, "config", "user.name", "Seam Test")
	seamGit(t, appDir, env, "config", "user.email", "seam@example.test")
	seamGit(t, appDir, env, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "--quiet", "-m", "init app")
	return appDir, remoteDir, seedCommit
}

func assertDefaultHooksUseExecutable(t *testing.T, appDir, expectedExe string) {
	t.Helper()
	hooksDir := filepath.Join(appDir, ".git", "hooks")
	for _, hook := range appgit.Hooks() {
		hookPath := filepath.Join(hooksDir, hook.Name)
		data, err := os.ReadFile(hookPath)
		if err != nil {
			t.Fatalf("read hook %s: %v", hook.Name, err)
		}
		if !strings.Contains(string(data), "'"+expectedExe+"'") {
			t.Errorf("hook %s does not reference %q:\n%s", hook.Name, expectedExe, string(data))
		}
	}
}

func TestRunWithEnvVersionParity(t *testing.T) {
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

func TestRunWithEnvExecutableInDefaultHooks(t *testing.T) {
	baseEnv := hermeticSeamEnv()
	fixedNow := time.Date(2026, 6, 1, 9, 30, 0, 0, time.UTC)

	t.Run("init", func(t *testing.T) {
		appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
		home := filepath.Join(t.TempDir(), "home")
		exe := makeCustomExecutable(t, "init-bin")
		env := makeSeamEnv(appDir, home, exe, fixedNow)

		var stdout, stderr bytes.Buffer
		code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env,
			[]string{"init", "--project", "demo", "--docs-repo-url", remoteDir},
			&stdout, &stderr)
		if code != exitSuccess {
			t.Fatalf("init exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
		}
		assertDefaultHooksUseExecutable(t, appDir, exe)

		file, err := registry.Open(home)
		if err != nil {
			t.Fatalf("registry.Open: %v", err)
		}
		st, err := file.Read(context.Background())
		if err != nil {
			t.Fatalf("registry.Read: %v", err)
		}
		for _, ws := range st.Workspaces {
			if !ws.LastUpdatedAt.Equal(fixedNow) {
				t.Errorf("init LastUpdatedAt = %v, want %v", ws.LastUpdatedAt, fixedNow)
			}
		}
	})

	t.Run("init uses BaseEnv GIT_CONFIG_GLOBAL", func(t *testing.T) {
		appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
		seamGit(t, appDir, baseEnv, "config", "--unset", "user.email")

		globalCfg := filepath.Join(t.TempDir(), "gitconfig")
		const wantEmail = "seam-global@example.test"
		if err := os.WriteFile(globalCfg, []byte("[user]\n\temail = "+wantEmail+"\n"), 0644); err != nil {
			t.Fatalf("write global gitconfig: %v", err)
		}
		customEnv := make([]string, 0, len(baseEnv)+2)
		for _, kv := range baseEnv {
			if strings.HasPrefix(kv, "GIT_CONFIG_") || strings.HasPrefix(kv, "GIT_AUTHOR_") || strings.HasPrefix(kv, "GIT_COMMITTER_") {
				continue
			}
			customEnv = append(customEnv, kv)
		}
		customEnv = append(customEnv,
			"GIT_CONFIG_GLOBAL="+globalCfg,
			"GIT_CONFIG_NOSYSTEM=1",
		)

		home := filepath.Join(t.TempDir(), "home")
		exe := makeCustomExecutable(t, "init-baseenv-bin")
		env := makeSeamEnv(appDir, home, exe, fixedNow)
		env.Environ = func() []string { return customEnv }

		var stdout, stderr bytes.Buffer
		code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env,
			[]string{"init", "--project", "demo-env", "--docs-repo-url", remoteDir},
			&stdout, &stderr)
		if code != exitSuccess {
			t.Fatalf("init exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
		}

		file, err := registry.Open(home)
		if err != nil {
			t.Fatalf("registry.Open: %v", err)
		}
		st, err := file.Read(context.Background())
		if err != nil {
			t.Fatalf("registry.Read: %v", err)
		}
		if len(st.Workspaces) != 1 {
			t.Fatalf("registered workspaces = %d, want 1", len(st.Workspaces))
		}
		for _, ws := range st.Workspaces {
			if ws.ActorEmail != wantEmail {
				t.Fatalf("ActorEmail = %q, want %q", ws.ActorEmail, wantEmail)
			}
		}
	})

	t.Run("doctor --fix", func(t *testing.T) {
		appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
		home := filepath.Join(t.TempDir(), "home")
		initExe := makeCustomExecutable(t, "init-bin")
		fixExe := makeCustomExecutable(t, "fix-bin")

		var stdout, stderr bytes.Buffer
		if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, initExe, fixedNow),
			[]string{"init", "--project", "demo", "--docs-repo-url", remoteDir},
			&stdout, &stderr); code != exitSuccess {
			t.Fatalf("init exit = %d, stderr = %q", code, stderr.String())
		}
		// Remove one hook file so doctor --fix reinstalls hooks.
		if err := os.Remove(filepath.Join(appDir, ".git", "hooks", "pre-commit")); err != nil {
			t.Fatalf("remove pre-commit hook: %v", err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, fixExe, fixedNow),
			[]string{"doctor", "--fix"},
			&stdout, &stderr); code != exitSuccess {
			t.Fatalf("doctor --fix exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
		}
		assertDefaultHooksUseExecutable(t, appDir, fixExe)
	})

	t.Run("migrate", func(t *testing.T) {
		appDir, remoteDir, seedCommit := initAppAndCanonical(t, baseEnv)
		home := filepath.Join(t.TempDir(), "home")
		exe := makeCustomExecutable(t, "migrate-bin")

		// Create a minimal v0.1 workspace config and legacy hash file.
		v1Cfg := map[string]string{
			"socket_path":  filepath.Join(home, "sanho.sock"),
			"workspace_id": "demo:" + appDir,
			"project":      "demo",
			"actor_email":  "seam@example.test",
			"docs_dir":     "docs",
		}
		data, err := json.Marshal(v1Cfg)
		if err != nil {
			t.Fatalf("marshal v1 config: %v", err)
		}
		if err := os.WriteFile(filepath.Join(appDir, wsstate.ConfigFileName), data, 0600); err != nil {
			t.Fatalf("write v1 config: %v", err)
		}
		if err := os.WriteFile(filepath.Join(appDir, wsstate.LegacyHashFileName), []byte(seedCommit+"\n"), 0644); err != nil {
			t.Fatalf("write legacy hash: %v", err)
		}
		// Add a v0.1 hook line to confirm swapHooks removes old and writes new exe.
		preCommit := filepath.Join(appDir, ".git", "hooks", "pre-commit")
		if err := os.MkdirAll(filepath.Dir(preCommit), 0755); err != nil {
			t.Fatalf("mkdir hooks: %v", err)
		}
		if err := os.WriteFile(preCommit, []byte("#!/bin/sh\nsanho hook pre-commit\n"), 0755); err != nil {
			t.Fatalf("write legacy hook: %v", err)
		}

		var stdout, stderr bytes.Buffer
		if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, exe, fixedNow),
			[]string{"migrate", "--docs-repo-url", remoteDir},
			&stdout, &stderr); code != exitSuccess {
			t.Fatalf("migrate exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
		}
		assertDefaultHooksUseExecutable(t, appDir, exe)
	})
}

func TestRunWithEnvConcurrentRace(t *testing.T) {
	baseEnv := hermeticSeamEnv()
	origCwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	origSanhoHome, hadSanhoHome := os.LookupEnv("SANHO_HOME")

	const workers = 6
	type fixture struct {
		project  string
		appDir   string
		otherDir string
		home     string
	}
	fixtures := make([]fixture, workers)
	exe := makeCustomExecutable(t, "race-bin")
	fixedNow := time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)

	for i := range workers {
		project := fmt.Sprintf("race-%d", i)
		appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
		home := filepath.Join(t.TempDir(), "home")
		var out, errBuf bytes.Buffer
		if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, exe, fixedNow),
			[]string{"init", "--project", project, "--docs-repo-url", remoteDir},
			&out, &errBuf); code != exitSuccess {
			t.Fatalf("setup init[%d] exit = %d, stderr = %q", i, code, errBuf.String())
		}
		fixtures[i] = fixture{project: project, appDir: appDir, otherDir: t.TempDir(), home: home}
	}

	var wg sync.WaitGroup
	errs := make(chan string, workers*8)
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			f := fixtures[idx]
			for iter := range 4 {
				useVerbose := (idx+iter)%2 == 0
				useExplicitTarget := iter%2 == 1
				var args []string
				if useVerbose {
					args = append(args, "--verbose")
				}
				args = append(args, "version", "--json")

				var out, errBuf bytes.Buffer
				env := makeSeamEnv(f.appDir, f.home, exe, fixedNow)
				info := BuildInfo{Version: "v0.2.10", GitSHA: "abcdef0123456789abcdef0123456789abcdef01"}
				code := RunWithEnv(info, env, args, &out, &errBuf)
				if code != exitSuccess {
					errs <- "version failed: " + errBuf.String()
					return
				}
				hasSHA := strings.Contains(out.String(), "git_sha")
				if useVerbose != hasSHA {
					errs <- "verbose flag leaked across goroutines: " + out.String()
					return
				}

				// Also exercise status/state concurrently with WorkDir vs -C and distinct SANHO_HOME.
				out.Reset()
				errBuf.Reset()
				stateArgs := []string{"state", "--json"}
				if useExplicitTarget {
					stateArgs = []string{"-C", f.appDir, "state", "--json"}
					env.WorkDir = f.otherDir
				}
				code = RunWithEnv(info, env, stateArgs, &out, &errBuf)
				if code != exitSuccess {
					errs <- "state failed: " + errBuf.String()
					return
				}
				var doc stateJSON
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					errs <- "state json parse failed: " + err.Error()
					return
				}
				if doc.Home != filepath.Clean(f.home) {
					errs <- "state home mismatch: got " + doc.Home + ", want " + f.home
					return
				}
				if doc.Scope != f.project {
					errs <- "state scope mismatch: got " + doc.Scope + ", want " + f.project
					return
				}
				if len(doc.Workspaces) != 1 || doc.Workspaces[0].Project != f.project || !sameFilesystemPath(doc.Workspaces[0].LocalPath, f.appDir) {
					errs <- fmt.Sprintf("state workspace mismatch: got %+v, want project %s at %s", doc.Workspaces, f.project, f.appDir)
					return
				}
				if len(Catalog()) == 0 {
					errs <- "Catalog() returned empty slice"
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}

	afterCwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd after: %v", err)
	}
	if afterCwd != origCwd {
		t.Fatalf("host cwd mutated: %q -> %q", origCwd, afterCwd)
	}
	afterHome, hasHome := os.LookupEnv("SANHO_HOME")
	if hasHome != hadSanhoHome || afterHome != origSanhoHome {
		t.Fatalf("host SANHO_HOME mutated: (%q, %v) -> (%q, %v)", origSanhoHome, hadSanhoHome, afterHome, hasHome)
	}
}

func TestOpenWorkspaceWithPolicyFailsFastWithoutGit(t *testing.T) {
	shimDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "git.log")
	shim := filepath.Join(shimDir, "git")
	script := "#!/bin/sh\necho \"$@\" >> '" + logFile + "'\nexit 1\n"
	if err := os.WriteFile(shim, []byte(script), 0755); err != nil {
		t.Fatalf("write git shim: %v", err)
	}
	origPath := os.Getenv("PATH")
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+origPath)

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
		Environ: func() []string { return []string{"PATH=" + shimDir + string(os.PathListSeparator) + origPath} },
	}
	code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env, []string{"status"}, &stdout, &stderr)
	if code != exitUser {
		t.Fatalf("status exit = %d, want %d; stderr = %q", code, exitUser, stderr.String())
	}
	if !strings.Contains(stderr.String(), msgNotInWorkspace) {
		t.Fatalf("stderr = %q, want %q", stderr.String(), msgNotInWorkspace)
	}
	if logged, err := os.ReadFile(logFile); err == nil && len(logged) > 0 {
		t.Fatalf("implicit non-repo status spawned git:\n%s", string(logged))
	}

	// Explicit -C preserves git invocation semantics when .git is present.
	explicitDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(explicitDir, ".git"), []byte("gitdir: /nonexistent\n"), 0644); err != nil {
		t.Fatalf("write .git marker: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	code = RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env, []string{"-C", explicitDir, "status"}, &stdout, &stderr)
	if code != exitUser {
		t.Fatalf("-C status exit = %d, want %d", code, exitUser)
	}
	logged, err := os.ReadFile(logFile)
	if err != nil || len(logged) == 0 {
		t.Fatalf("explicit -C status did not invoke git (err=%v, log=%q)", err, string(logged))
	}
}

func TestEnvStdinLookupEnvAndLockTimeout(t *testing.T) {
	baseEnv := hermeticSeamEnv()
	appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
	home := filepath.Join(t.TempDir(), "home")
	exe := makeCustomExecutable(t, "stdin-bin")
	fixedNow := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)

	var initOut, initErr bytes.Buffer
	if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, exe, fixedNow),
		[]string{"init", "--project", "stdin", "--docs-repo-url", remoteDir},
		&initOut, &initErr); code != exitSuccess {
		t.Fatalf("init exit = %d, stderr = %q", code, initErr.String())
	}

	// Verify Env.Stdin is wired into hook pre-push via cmd.InOrStdin().
	stdinRead := &countingReader{Reader: strings.NewReader("refs/tags/v1 0000000000000000000000000000000000000000 refs/tags/v1 0000000000000000000000000000000000000000\n")}
	hookEnv := makeSeamEnv(appDir, home, exe, fixedNow)
	hookEnv.Stdin = stdinRead
	var hookOut, hookErr bytes.Buffer
	if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, hookEnv, []string{"hook", "pre-push"}, &hookOut, &hookErr); code != exitSuccess {
		t.Fatalf("hook pre-push exit = %d, stderr = %q", code, hookErr.String())
	}
	if stdinRead.bytesRead == 0 {
		t.Fatalf("expected hook pre-push to read from Env.Stdin")
	}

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
	<-held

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

type countingReader struct {
	*strings.Reader
	bytesRead int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	c.bytesRead += n
	return n, err
}
