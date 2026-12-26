package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/infra/appgit"
	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/infra/registry"
	"github.com/irootkernel/sanho/internal/infra/testsupport"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
	"github.com/irootkernel/sanho/internal/interface/cli"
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
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=file:ext",
		"GIT_SSH_COMMAND=/usr/bin/false",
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

func makeSeamEnv(workDir, home, executable string, now time.Time) cli.Env {
	baseEnv := hermeticSeamEnv()
	return cli.Env{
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
	return resolvePath(t, path)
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
	testsupport.PreserveOnFailure(t, testsupport.FailureOptions{
		WorkspaceDir: appDir,
		Summary: func() string {
			return fmt.Sprintf("remote: %s\nseed_commit: %s\n", remoteDir, seedCommit)
		},
	})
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

func TestRunWithEnvExecutableInDefaultHooks(t *testing.T) {
	t.Parallel()
	baseEnv := hermeticSeamEnv()
	fixedNow := time.Date(2026, 6, 1, 9, 30, 0, 0, time.UTC)

	t.Run("init", func(t *testing.T) {
		appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
		home := filepath.Join(t.TempDir(), "home")
		exe := makeCustomExecutable(t, "init-bin")
		env := makeSeamEnv(appDir, home, exe, fixedNow)

		var stdout, stderr bytes.Buffer
		code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, env,
			[]string{"init", "--project", "demo", "--docs-repo-url", remoteDir},
			&stdout, &stderr)
		if code != 0 {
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
		code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, env,
			[]string{"init", "--project", "demo-env", "--docs-repo-url", remoteDir},
			&stdout, &stderr)
		if code != 0 {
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
		if code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, initExe, fixedNow),
			[]string{"init", "--project", "demo", "--docs-repo-url", remoteDir},
			&stdout, &stderr); code != 0 {
			t.Fatalf("init exit = %d, stderr = %q", code, stderr.String())
		}
		if err := os.Remove(filepath.Join(appDir, ".git", "hooks", "pre-commit")); err != nil {
			t.Fatalf("remove pre-commit hook: %v", err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, fixExe, fixedNow),
			[]string{"doctor", "--fix"},
			&stdout, &stderr); code != 0 {
			t.Fatalf("doctor --fix exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
		}
		assertDefaultHooksUseExecutable(t, appDir, fixExe)
	})

	t.Run("migrate", func(t *testing.T) {
		appDir, remoteDir, seedCommit := initAppAndCanonical(t, baseEnv)
		home := filepath.Join(t.TempDir(), "home")
		exe := makeCustomExecutable(t, "migrate-bin")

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
		preCommit := filepath.Join(appDir, ".git", "hooks", "pre-commit")
		if err := os.MkdirAll(filepath.Dir(preCommit), 0755); err != nil {
			t.Fatalf("mkdir hooks: %v", err)
		}
		if err := os.WriteFile(preCommit, []byte("#!/bin/sh\nsanho hook pre-commit\n"), 0755); err != nil {
			t.Fatalf("write legacy hook: %v", err)
		}

		var stdout, stderr bytes.Buffer
		if code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, exe, fixedNow),
			[]string{"migrate", "--docs-repo-url", remoteDir},
			&stdout, &stderr); code != 0 {
			t.Fatalf("migrate exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
		}
		assertDefaultHooksUseExecutable(t, appDir, exe)
	})
}

func TestRunWithEnvConcurrentRace(t *testing.T) {
	t.Parallel()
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
		if code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, exe, fixedNow),
			[]string{"init", "--project", project, "--docs-repo-url", remoteDir},
			&out, &errBuf); code != 0 {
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
				info := cli.BuildInfo{Version: "v0.2.10", GitSHA: "abcdef0123456789abcdef0123456789abcdef01"}
				code := cli.RunWithEnv(info, env, args, &out, &errBuf)
				if code != 0 {
					errs <- "version failed: " + errBuf.String()
					return
				}
				hasSHA := strings.Contains(out.String(), "git_sha")
				if useVerbose != hasSHA {
					errs <- "verbose flag leaked across goroutines: " + out.String()
					return
				}

				out.Reset()
				errBuf.Reset()
				stateArgs := []string{"state", "--json"}
				if useExplicitTarget {
					stateArgs = []string{"-C", f.appDir, "state", "--json"}
					env.WorkDir = f.otherDir
				}
				code = cli.RunWithEnv(info, env, stateArgs, &out, &errBuf)
				if code != 0 {
					errs <- "state failed: " + errBuf.String()
					return
				}
				var doc struct {
					Home       string `json:"home"`
					Scope      string `json:"scope"`
					Workspaces []struct {
						Project   string `json:"project"`
						LocalPath string `json:"local_path"`
					} `json:"workspaces"`
				}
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
				if len(doc.Workspaces) != 1 || doc.Workspaces[0].Project != f.project || resolvePath(t, doc.Workspaces[0].LocalPath) != resolvePath(t, f.appDir) {
					errs <- fmt.Sprintf("state workspace mismatch: got %+v, want project %s at %s", doc.Workspaces, f.project, f.appDir)
					return
				}
				if len(cli.Catalog()) == 0 {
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

func TestOpenWorkspaceWithPolicyExplicitTargetInvokesGit(t *testing.T) {
	t.Parallel()
	shimDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "git.log")
	shim := filepath.Join(shimDir, "git")
	script := "#!/bin/sh\necho \"$@\" >> '" + logFile + "'\nexit 1\n"
	if err := os.WriteFile(shim, []byte(script), 0755); err != nil {
		t.Fatalf("write git shim: %v", err)
	}
	sanhoBin := installSanhoWrapper(t, shimDir)
	origPath := os.Getenv("PATH")
	home := filepath.Join(t.TempDir(), "home")
	childEnv := []string{
		"PATH=" + shimDir + string(os.PathListSeparator) + origPath,
		"SANHO_HOME=" + home,
	}

	runChild := func(dir string, args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(sanhoBin, args...)
		cmd.Dir = dir
		cmd.Env = childEnv
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if !asExitError(err, &exitErr) {
				t.Fatalf("run %s %v: %v", sanhoBin, args, err)
			}
			code = exitErr.ExitCode()
		}
		return code, stdout.String(), stderr.String()
	}

	nonRepoDir := t.TempDir()
	code, _, stderr := runChild(nonRepoDir, "status")
	if code != 1 {
		t.Fatalf("implicit non-repo status exit = %d, want 1; stderr = %q", code, stderr)
	}
	if logged, err := os.ReadFile(logFile); err == nil && len(logged) > 0 {
		t.Fatalf("implicit non-repo status unexpectedly invoked git:\n%s", string(logged))
	}

	explicitDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(explicitDir, ".git"), []byte("gitdir: /nonexistent\n"), 0644); err != nil {
		t.Fatalf("write .git marker: %v", err)
	}
	code, _, _ = runChild(nonRepoDir, "-C", explicitDir, "status")
	if code != 1 {
		t.Fatalf("-C status exit = %d, want 1", code)
	}
	logged, err := os.ReadFile(logFile)
	if err != nil || len(logged) == 0 {
		t.Fatalf("explicit -C status did not invoke git (err=%v, log=%q)", err, string(logged))
	}
}

func TestWorkspaceDiscoveryFailures(t *testing.T) {
	t.Parallel()
	origPath := os.Getenv("PATH")

	runWithShim := func(t *testing.T, script, workDir string, args ...string) (int, string, string) {
		t.Helper()
		shimDir := t.TempDir()
		calledMarker := filepath.Join(t.TempDir(), "git-called")
		shim := filepath.Join(shimDir, "git")
		wrapped := "#!/bin/sh\n: > " + shellQuote(calledMarker) + "\n" + script + "\n"
		if err := os.WriteFile(shim, []byte(wrapped), 0755); err != nil {
			t.Fatalf("write git shim: %v", err)
		}
		sanhoBin := installSanhoWrapper(t, shimDir)
		home := filepath.Join(t.TempDir(), "home")
		cmd := exec.Command(sanhoBin, args...)
		cmd.Dir = workDir
		cmd.Env = []string{
			"PATH=" + shimDir + string(os.PathListSeparator) + origPath,
			"SANHO_HOME=" + home,
		}
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if !asExitError(err, &exitErr) {
				t.Fatalf("run %s %v: %v", sanhoBin, args, err)
			}
			code = exitErr.ExitCode()
		}
		if !fileExists(t, calledMarker) {
			t.Fatalf("positive control failed: <shimDir>/sanho did not invoke git shim for %v", args)
		}
		return code, stdout.String(), stderr.String()
	}

	errorCode := func(t *testing.T, label string, code int, stdout, stderr string) string {
		t.Helper()
		var envelope struct {
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if code != 1 || json.Unmarshal([]byte(stdout), &envelope) != nil || envelope.Error.Code == "" {
			t.Fatalf("%s: exit=%d stdout=%q stderr=%q, want exit 1 JSON error envelope", label, code, stdout, stderr)
		}
		return envelope.Error.Code
	}

	root := resolvePath(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(root, ".git"), nil, 0600); err != nil {
		t.Fatal(err)
	}

	t.Run("bare explicit target", func(t *testing.T) {
		script := `case "$*" in
  *"--version"*) echo "git version 2.45.0"; exit 0 ;;
  *"rev-parse --is-bare-repository"*) echo "true"; exit 0 ;;
  *) echo "unexpected git call: $*" >&2; exit 99 ;;
esac`
		code, out, errOut := runWithShim(t, script, t.TempDir(), "-C", root, "status", "--json")
		if got := errorCode(t, "bare explicit status", code, out, errOut); got != "not_in_workspace" {
			t.Fatalf("bare explicit status code = %q, want not_in_workspace", got)
		}
	})

	t.Run("git operational failure classification", func(t *testing.T) {
		script := fmt.Sprintf(`case "$*" in
  *"--version"*) echo "git version 2.45.0"; exit 0 ;;
  *"rev-parse --is-bare-repository"*) echo "false"; exit 0 ;;
  *"rev-parse --show-toplevel"*) echo %q; exit 0 ;;
  *"worktree list --porcelain -z"*) echo "fatal: simulated discovery failure" >&2; exit 73 ;;
  *) echo "unexpected git call: $*" >&2; exit 73 ;;
esac`, root)

		cases := []struct {
			name       string
			args       []string
			wantCode   string
			forbidCode string
		}{
			{
				name:     "implicit managed status falls back to not_in_workspace",
				args:     []string{"status", "--json"},
				wantCode: "not_in_workspace",
			},
			{
				name:       "explicit managed status preserves operational error",
				args:       []string{"-C", root, "status", "--json"},
				forbidCode: "not_in_workspace",
			},
			{
				name:       "implicit strict inspection preserves operational error",
				args:       []string{"sync", "--inspect", "--json"},
				forbidCode: "not_in_workspace",
			},
			{
				name:       "explicit strict inspection preserves operational error",
				args:       []string{"-C", root, "sync", "--inspect", "--json"},
				forbidCode: "not_in_workspace",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				code, out, errOut := runWithShim(t, script, root, tc.args...)
				got := errorCode(t, tc.name, code, out, errOut)
				if tc.wantCode != "" && got != tc.wantCode {
					t.Fatalf("code = %q, want %q (stderr=%q)", got, tc.wantCode, errOut)
				}
				if tc.forbidCode != "" && got == tc.forbidCode {
					t.Fatalf("operational error misclassified as %q (stderr=%q)", got, errOut)
				}
			})
		}
	})
}

func TestInitAuthorEmailPrecedence(t *testing.T) {
	t.Parallel()
	baseEnv := hermeticSeamEnv()
	fixedNow := time.Date(2026, 6, 4, 8, 0, 0, 0, time.UTC)

	stripGitIdentity := func(env []string) []string {
		out := make([]string, 0, len(env))
		for _, kv := range env {
			if strings.HasPrefix(kv, "GIT_AUTHOR_") || strings.HasPrefix(kv, "GIT_COMMITTER_") {
				continue
			}
			out = append(out, kv)
		}
		return out
	}

	readActorEmail := func(t *testing.T, appDir string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(appDir, wsstate.ConfigFileName))
		if err != nil {
			t.Fatalf("read %s: %v", wsstate.ConfigFileName, err)
		}
		var cfg struct {
			ActorEmail string `json:"actor_email"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatalf("unmarshal config: %v", err)
		}
		return cfg.ActorEmail
	}

	for _, tc := range []struct {
		name           string
		flagEmail      string
		envAuthorEmail string
		hasEnvAuthor   bool
		envCommitter   string
		authorCfg      string
		userCfg        string
		wantEmail      string
		wantExit       int
	}{
		{
			name:           "flag beats env and config",
			flagEmail:      "flag@example.test",
			envAuthorEmail: "env-author@example.test",
			hasEnvAuthor:   true,
			authorCfg:      "cfg-author@example.test",
			userCfg:        "cfg-user@example.test",
			wantEmail:      "flag@example.test",
		},
		{
			name:           "GIT_AUTHOR_EMAIL beats author and user config",
			envAuthorEmail: "env-author@example.test",
			hasEnvAuthor:   true,
			authorCfg:      "cfg-author@example.test",
			userCfg:        "cfg-user@example.test",
			wantEmail:      "env-author@example.test",
		},
		{
			name:           "GIT_AUTHOR_EMAIL works with no git config email",
			envAuthorEmail: "env-only@example.test",
			hasEnvAuthor:   true,
			wantEmail:      "env-only@example.test",
		},
		{
			name:           "blank GIT_AUTHOR_EMAIL falls back to author.email",
			envAuthorEmail: "   ",
			hasEnvAuthor:   true,
			authorCfg:      "cfg-author@example.test",
			userCfg:        "cfg-user@example.test",
			wantEmail:      "cfg-author@example.test",
		},
		{
			name:           "blank GIT_AUTHOR_EMAIL falls back to user.email",
			envAuthorEmail: "",
			hasEnvAuthor:   true,
			userCfg:        "cfg-user@example.test",
			wantEmail:      "cfg-user@example.test",
		},
		{
			name:      "author.email beats user.email",
			authorCfg: "cfg-author@example.test",
			userCfg:   "cfg-user@example.test",
			wantEmail: "cfg-author@example.test",
		},
		{
			name:      "user.email used when author.email unset",
			userCfg:   "cfg-user@example.test",
			wantEmail: "cfg-user@example.test",
		},
		{
			name:         "fail closed with only GIT_COMMITTER_EMAIL set",
			envCommitter: "committer@example.test",
			wantExit:     1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
			seamGit(t, appDir, baseEnv, "config", "--unset", "user.email")
			if tc.authorCfg != "" {
				seamGit(t, appDir, baseEnv, "config", "author.email", tc.authorCfg)
			}
			if tc.userCfg != "" {
				seamGit(t, appDir, baseEnv, "config", "user.email", tc.userCfg)
			}

			customEnv := stripGitIdentity(baseEnv)
			if tc.hasEnvAuthor {
				customEnv = append(customEnv, "GIT_AUTHOR_EMAIL="+tc.envAuthorEmail)
			}
			if tc.envCommitter != "" {
				customEnv = append(customEnv, "GIT_COMMITTER_EMAIL="+tc.envCommitter)
			}

			home := filepath.Join(t.TempDir(), "home")
			exe := makeCustomExecutable(t, "email-bin")
			env := makeSeamEnv(appDir, home, exe, fixedNow)
			env.Environ = func() []string { return customEnv }
			env.LookupEnv = func(key string) (string, bool) {
				switch key {
				case "SANHO_HOME":
					return home, true
				case "GIT_AUTHOR_EMAIL":
					return tc.envAuthorEmail, tc.hasEnvAuthor
				case "GIT_COMMITTER_EMAIL":
					return tc.envCommitter, tc.envCommitter != ""
				default:
					return "", false
				}
			}

			args := []string{"init", "--project", "email-proj", "--docs-repo-url", remoteDir}
			if tc.flagEmail != "" {
				args = append(args, "--actor-email", tc.flagEmail)
			}
			var stdout, stderr bytes.Buffer
			code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, env, args, &stdout, &stderr)
			if code != tc.wantExit {
				t.Fatalf("init exit = %d, want %d; stdout=%q stderr=%q", code, tc.wantExit, stdout.String(), stderr.String())
			}
			if tc.wantExit != 0 {
				if _, err := os.Stat(filepath.Join(appDir, wsstate.ConfigFileName)); !os.IsNotExist(err) {
					t.Fatalf("failed init created %s: %v", wsstate.ConfigFileName, err)
				}
				return
			}
			if got := readActorEmail(t, appDir); got != tc.wantEmail {
				t.Fatalf("actor_email = %q, want %q", got, tc.wantEmail)
			}
		})
	}
}

func TestEnvStdinInHookPrePush(t *testing.T) {
	t.Parallel()
	baseEnv := hermeticSeamEnv()
	appDir, remoteDir, _ := initAppAndCanonical(t, baseEnv)
	home := filepath.Join(t.TempDir(), "home")
	exe := makeCustomExecutable(t, "stdin-bin")
	fixedNow := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)

	var initOut, initErr bytes.Buffer
	if code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, makeSeamEnv(appDir, home, exe, fixedNow),
		[]string{"init", "--project", "stdin", "--docs-repo-url", remoteDir},
		&initOut, &initErr); code != 0 {
		t.Fatalf("init exit = %d, stderr = %q", code, initErr.String())
	}

	stdinRead := &countingReader{Reader: strings.NewReader("refs/tags/v1 0000000000000000000000000000000000000000 refs/tags/v1 0000000000000000000000000000000000000000\n")}
	hookEnv := makeSeamEnv(appDir, home, exe, fixedNow)
	hookEnv.Stdin = stdinRead
	var hookOut, hookErr bytes.Buffer
	if code := cli.RunWithEnv(cli.BuildInfo{Version: "v0.0.0-test"}, hookEnv, []string{"hook", "pre-push"}, &hookOut, &hookErr); code != 0 {
		t.Fatalf("hook pre-push exit = %d, stderr = %q", code, hookErr.String())
	}
	if stdinRead.bytesRead == 0 {
		t.Fatalf("expected hook pre-push to read from Env.Stdin")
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
