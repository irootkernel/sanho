package testsupport

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeTB struct {
	testing.TB
	name     string
	failed   bool
	mu       sync.Mutex
	cleanups []func()
	logs     []string
	fatals   []string
	goexit   bool
}

func (f *fakeTB) Helper() {}

func (f *fakeTB) Name() string { return f.name }

func (f *fakeTB) Failed() bool { return f.failed }

func (f *fakeTB) Cleanup(fn func()) {
	f.mu.Lock()
	f.cleanups = append(f.cleanups, fn)
	f.mu.Unlock()
}

func (f *fakeTB) Logf(format string, args ...any) {
	f.mu.Lock()
	f.logs = append(f.logs, fmt.Sprintf(format, args...))
	f.mu.Unlock()
}

func (f *fakeTB) Fatalf(format string, args ...any) {
	f.mu.Lock()
	f.failed = true
	f.fatals = append(f.fatals, fmt.Sprintf(format, args...))
	exit := f.goexit
	f.mu.Unlock()
	if exit {
		runtime.Goexit()
	}
}

func (f *fakeTB) runCleanups() {
	for i := len(f.cleanups) - 1; i >= 0; i-- {
		f.cleanups[i]()
	}
}

func TestStdlibOnlyImports(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", name, err)
			}
			if importPath == "os/exec" {
				t.Errorf("%s must not import os/exec", name)
			}
			if strings.HasPrefix(importPath, "github.com/irootkernel/sanho/internal/infra/") {
				t.Errorf("%s must not import %s", name, importPath)
			}
			first, _, _ := strings.Cut(importPath, "/")
			if strings.Contains(first, ".") {
				t.Errorf("%s imports non-stdlib package %s", name, importPath)
			}
		}
	}
}

func TestRedact(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		in        string
		forbidden []string
		wantSub   string
	}{
		{
			name:      "token assignment",
			in:        "token=super-secret-value",
			forbidden: []string{"super-secret-value"},
			wantSub:   "token=[REDACTED]",
		},
		{
			name:      "json api key",
			in:        `{"api_key": "k-123456"}`,
			forbidden: []string{"k-123456"},
			wantSub:   `"api_key": "[REDACTED]"`,
		},
		{
			name:      "authorization basic header",
			in:        "AUTHORIZATION: basic Zml4dHVyZS1zZWNyZXQ=",
			forbidden: []string{"Zml4dHVyZS1zZWNyZXQ="},
			wantSub:   "AUTHORIZATION: [REDACTED]",
		},
		{
			name:      "authorization token header",
			in:        "Authorization: token ghp_x12345",
			forbidden: []string{"ghp_x12345"},
			wantSub:   "Authorization: [REDACTED]",
		},
		{
			name:      "url credentials",
			in:        "remote=https://alice:hunter2@example.test/repo.git",
			forbidden: []string{"alice", "hunter2"},
			wantSub:   "https://[REDACTED]@example.test/repo.git",
		},
		{
			name:      "url token only credentials",
			in:        "remote=https://ghp_x@github.com/o/r.git",
			forbidden: []string{"ghp_x"},
			wantSub:   "https://[REDACTED]@github.com/o/r.git",
		},
		{
			name:      "extraheader env unquoted",
			in:        "http.extraheader=AUTHORIZATION: basic c2VjcmV0",
			forbidden: []string{"c2VjcmV0"},
			wantSub:   "http.extraheader=[REDACTED]",
		},
		{
			name:      "extraheader env single quoted",
			in:        "http.extraheader='AUTHORIZATION: basic c2Vj' --verbose",
			forbidden: []string{"c2Vj"},
			wantSub:   "http.extraheader='[REDACTED]' --verbose",
		},
		{
			name:      "extraheader env double quoted",
			in:        `http.extraheader="AUTHORIZATION: basic c2Vj"`,
			forbidden: []string{"c2Vj"},
			wantSub:   `http.extraheader="[REDACTED]"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Redact(tc.in)
			for _, bad := range tc.forbidden {
				if strings.Contains(got, bad) {
					t.Errorf("Redact(%q) = %q still contains %q", tc.in, got, bad)
				}
			}
			if !strings.Contains(got, tc.wantSub) {
				t.Errorf("Redact(%q) = %q missing %q", tc.in, got, tc.wantSub)
			}
		})
	}
}

func TestPreserveOnFailurePassingWritesNothing(t *testing.T) {
	artifactsDir := filepath.Join(t.TempDir(), "artifacts")
	t.Setenv(ArtifactsDirEnv, artifactsDir)

	workDir := t.TempDir()
	mustWriteFile(t, filepath.Join(workDir, ".sanho.json"), `{"schema_version":2}`, 0o644)

	// Cleanups run LIFO, so register the assertion before PreserveOnFailure.
	t.Cleanup(func() {
		if _, err := os.Stat(artifactsDir); !os.IsNotExist(err) {
			t.Errorf("expected no artifacts directory for passing test, stat err = %v", err)
		}
	})
	PreserveOnFailure(t, FailureOptions{
		WorkspaceDir: workDir,
		CommandsLog:  func() string { return "git status" },
		Summary:      func() string { return "should not be written" },
	})
}

func TestPreserveOnFailurePublicAPIWithLazyCallbacksAndDefaultRoot(t *testing.T) {
	t.Run("explicit artifacts dir captures late logs and clears stale files", func(t *testing.T) {
		artifactsDir := filepath.Join(t.TempDir(), "artifacts")
		t.Setenv(ArtifactsDirEnv, artifactsDir)

		workDir := t.TempDir()
		mustWriteFile(t, filepath.Join(workDir, ".sanho.json"), `{"schema_version":2}`, 0o644)

		stalePath := filepath.Join(artifactsDir, "internal_infra_testsupport", "TestFakeFail_late_log", "stale.txt")
		mustWriteFile(t, stalePath, "old-bundle", 0o600)

		var cmdLog strings.Builder
		var summary strings.Builder
		ft := &fakeTB{name: "TestFakeFail/late log", failed: true}
		PreserveOnFailure(ft, FailureOptions{
			WorkspaceDir: workDir,
			PackageName:  "internal/infra/testsupport",
			CommandsLog:  func() string { return cmdLog.String() },
			Summary:      func() string { return summary.String() },
		})

		// Append after registration to prove callbacks run lazily inside Cleanup.
		cmdLog.WriteString("git push https://ghp_late@github.com/o/r.git\n")
		summary.WriteString("late failure detail token=late-secret\n")
		ft.runCleanups()

		destDir := filepath.Join(artifactsDir, "internal_infra_testsupport", "TestFakeFail_late_log")
		if _, err := os.Stat(filepath.Join(destDir, "stale.txt")); !os.IsNotExist(err) {
			t.Errorf("expected stale file removed on rerun, stat err = %v", err)
		}
		gotCmd := mustReadFile(t, filepath.Join(destDir, "commands.log"))
		if !strings.Contains(gotCmd, "git push") || strings.Contains(gotCmd, "ghp_late") {
			t.Errorf("unexpected commands.log: %q", gotCmd)
		}
		gotSummary := mustReadFile(t, filepath.Join(destDir, "failure-summary.txt"))
		if !strings.Contains(gotSummary, "late failure detail") || strings.Contains(gotSummary, "late-secret") {
			t.Errorf("unexpected failure-summary.txt: %q", gotSummary)
		}
	})

	t.Run("default root writes under repo tmp test-failures", func(t *testing.T) {
		t.Setenv(ArtifactsDirEnv, "")
		repoRoot := findRepoRoot()
		if repoRoot == "" {
			t.Fatalf("expected repo root with go.mod")
		}
		pkgName := "internal/infra/testsupport"
		testName := "TestDefaultRootVerify"
		destDir := filepath.Join(repoRoot, "tmp", "test-failures", sanitizeSegment(pkgName), sanitizeSegment(testName))
		t.Cleanup(func() {
			_ = os.RemoveAll(destDir)
			// Remove empty parent dirs if this test created them.
			_ = os.Remove(filepath.Dir(destDir))
			_ = os.Remove(filepath.Join(repoRoot, "tmp", "test-failures"))
		})

		ft := &fakeTB{name: testName, failed: true}
		PreserveOnFailure(ft, FailureOptions{
			PackageName: pkgName,
			Summary:     func() string { return "default path ok" },
		})
		ft.runCleanups()

		summary := mustReadFile(t, filepath.Join(destDir, "failure-summary.txt"))
		if !strings.Contains(summary, "default path ok") {
			t.Errorf("unexpected default summary: %q", summary)
		}
	})
}

func TestPreserveFailureArtifactsLinkedWorktreeAndTruncation(t *testing.T) {
	artifactsDir := filepath.Join(t.TempDir(), "artifacts")
	t.Setenv(ArtifactsDirEnv, artifactsDir)

	commonDir := filepath.Join(t.TempDir(), "common.git")
	wtGitDir := filepath.Join(commonDir, "worktrees", "wt1")
	workDir := t.TempDir()

	mustWriteFile(t, filepath.Join(workDir, ".git"), "gitdir: "+wtGitDir+"\n", 0o644)
	mustWriteFile(t, filepath.Join(wtGitDir, "HEAD"), "ref: refs/heads/wt\n", 0o644)
	mustWriteFile(t, filepath.Join(wtGitDir, "commondir"), "../..\n", 0o644)
	mustWriteFile(t, filepath.Join(wtGitDir, "packed-refs"), "# wt packed\n", 0o644)
	mustWriteFile(t, filepath.Join(commonDir, "packed-refs"), "# common packed\n", 0o644)
	mustWriteFile(t, filepath.Join(commonDir, "refs", "heads", "main"), "11111111\n", 0o644)
	mustWriteFile(t, filepath.Join(commonDir, "hooks", "pre-push"), "#!/bin/sh\n", 0o755)

	oversized := filepath.Join(t.TempDir(), "big.log")
	mustWriteFile(t, oversized, strings.Repeat("a", maxArtifactFileBytes+128), 0o644)

	destDir, err := preserveFailureArtifacts("TestLinkedWorktree", FailureOptions{
		WorkspaceDir: workDir,
		PackageName:  "internal/infra/testsupport",
		ExtraFiles:   map[string]string{"big.log": oversized},
	})
	if err != nil {
		t.Fatalf("preserveFailureArtifacts: %v", err)
	}

	for _, rel := range []string{
		"git/HEAD",
		"git/packed-refs",
		"common-git/packed-refs",
		"common-git/refs/heads/main",
		"common-hooks/pre-push",
		"extra/big.log",
		"failure-summary.txt",
	} {
		if _, statErr := os.Stat(filepath.Join(destDir, filepath.FromSlash(rel))); statErr != nil {
			t.Errorf("missing preserved file %s: %v", rel, statErr)
		}
	}
	gotBig := mustReadFile(t, filepath.Join(destDir, "extra", "big.log"))
	if !strings.HasSuffix(gotBig, "\n[TRUNCATED]\n") {
		t.Errorf("expected oversized file truncation marker, got len=%d", len(gotBig))
	}
}

func TestPreserveFailureArtifactsWritesRedactedBundle(t *testing.T) {
	artifactsDir := filepath.Join(t.TempDir(), "artifacts")
	t.Setenv(ArtifactsDirEnv, artifactsDir)

	workDir := t.TempDir()
	gitDir := filepath.Join(workDir, ".git")
	outsideFile := filepath.Join(t.TempDir(), "outside-secret.txt")
	mustWriteFile(t, outsideFile, "do-not-follow", 0o600)

	mustWriteFile(t, filepath.Join(workDir, ".sanho.json"), `{"docs_repo_url":"https://u:pw@example.test/docs.git"}`, 0o644)
	mustWriteFile(t, filepath.Join(workDir, ".sanho_base.json"), `{"version":2,"commit":"abc","tree":"def"}`, 0o644)
	mustWriteFile(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/main\n", 0o644)
	mustWriteFile(t, filepath.Join(gitDir, "refs", "heads", "main"), "0123456789abcdef\n", 0o644)
	mustWriteFile(t, filepath.Join(gitDir, "sanho", "sync.json"), `{"entry_head":"abc"}`, 0o644)
	mustWriteFile(t, filepath.Join(gitDir, "hooks", "pre-commit"), "#!/bin/sh\necho ok\n", 0o755)
	if err := os.Symlink(outsideFile, filepath.Join(gitDir, "hooks", "escape-link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	destDir, err := preserveFailureArtifacts("TestExample/sub case", FailureOptions{
		WorkspaceDir: workDir,
		PackageName:  "internal/infra/testsupport",
		CommandsLog:  func() string { return "git fetch AUTHORIZATION: basic c2VjcmV0\ntoken=tok-999\n" },
		Summary:      func() string { return "password=pass-123\n" },
	})
	if err != nil {
		t.Fatalf("preserveFailureArtifacts: %v", err)
	}

	for _, rel := range []string{
		"workspace/.sanho.json",
		"workspace/.sanho_base.json",
		"git/HEAD",
		"git/refs/heads/main",
		"git/sanho/sync.json",
		"hooks/pre-commit",
		"commands.log",
		"failure-summary.txt",
	} {
		if _, statErr := os.Stat(filepath.Join(destDir, filepath.FromSlash(rel))); statErr != nil {
			t.Errorf("missing preserved file %s: %v", rel, statErr)
		}
	}
	if _, statErr := os.Stat(filepath.Join(destDir, "hooks", "escape-link")); !os.IsNotExist(statErr) {
		t.Errorf("expected symlinked hook to be skipped, stat err = %v", statErr)
	}

	sanhoCfg := mustReadFile(t, filepath.Join(destDir, "workspace", ".sanho.json"))
	if strings.Contains(sanhoCfg, "u:pw@") {
		t.Errorf(".sanho.json leaked URL credentials: %s", sanhoCfg)
	}
	cmdLog := mustReadFile(t, filepath.Join(destDir, "commands.log"))
	if strings.Contains(cmdLog, "c2VjcmV0") || strings.Contains(cmdLog, "tok-999") {
		t.Errorf("commands.log leaked credentials: %s", cmdLog)
	}
	summary := mustReadFile(t, filepath.Join(destDir, "failure-summary.txt"))
	if strings.Contains(summary, "pass-123") {
		t.Errorf("failure-summary.txt leaked password: %s", summary)
	}
	if !strings.Contains(summary, "symlink skipped") {
		t.Errorf("failure-summary.txt did not note skipped symlink: %s", summary)
	}
}

func TestHermeticGitEnv(t *testing.T) {
	t.Parallel()
	base := []string{
		"PATH=/usr/bin:/bin",
		"GIT_DIR=/tmp/repo/.git",
		"GIT_WORK_TREE=/tmp/repo",
		"GIT_INDEX_FILE=/tmp/repo/.git/index",
		"GIT_COMMON_DIR=/tmp/common/.git",
		"GIT_OBJECT_DIRECTORY=/tmp/obj",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=/tmp/alt",
		"GIT_PREFIX=sub/",
		"GIT_CEILING_DIRECTORIES=/tmp",
		"GIT_QUARANTINE_PATH=/tmp/quarantine",
		"GIT_NAMESPACE=ns",
		"GIT_GRAFT_FILE=/tmp/grafts",
		"GIT_CONFIG_PARAMETERS='core.pager=cat'",
		"GIT_CONFIG_GLOBAL=/tmp/ambient-global",
		"GIT_CONFIG_NOSYSTEM=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=core.pager",
		"GIT_CONFIG_VALUE_0=cat",
		"GIT_TERMINAL_PROMPT=1",
	}
	env := HermeticGitEnv(t, base)

	vals := map[string][]string{}
	for _, entry := range env {
		k, v, _ := strings.Cut(entry, "=")
		vals[k] = append(vals[k], v)
	}
	for _, stripped := range []string{
		"GIT_DIR",
		"GIT_WORK_TREE",
		"GIT_INDEX_FILE",
		"GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY",
		"GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_PREFIX",
		"GIT_CEILING_DIRECTORIES",
		"GIT_QUARANTINE_PATH",
		"GIT_NAMESPACE",
		"GIT_GRAFT_FILE",
		"GIT_CONFIG_PARAMETERS",
		"GIT_CONFIG_COUNT",
		"GIT_CONFIG_KEY_0",
		"GIT_CONFIG_VALUE_0",
	} {
		if _, exists := vals[stripped]; exists {
			t.Errorf("expected %s stripped, got %v", stripped, vals[stripped])
		}
	}
	if got := vals["GIT_CONFIG_NOSYSTEM"]; len(got) != 1 || got[0] != "1" {
		t.Fatalf("GIT_CONFIG_NOSYSTEM = %v, want [1]", got)
	}
	if got := vals["GIT_TERMINAL_PROMPT"]; len(got) != 1 || got[0] != "0" {
		t.Fatalf("GIT_TERMINAL_PROMPT = %v, want [0]", got)
	}
	if got := vals["GIT_CONFIG_GLOBAL"]; len(got) != 1 {
		t.Fatalf("GIT_CONFIG_GLOBAL = %v, want 1 entry", got)
	} else {
		cfg := mustReadFile(t, got[0])
		for _, want := range []string{"auto = 0", "autoDetach = false", "auto = false", "defaultBranch = main"} {
			if !strings.Contains(cfg, want) {
				t.Errorf("gitconfig missing %q:\n%s", want, cfg)
			}
		}
	}
}

func TestGoldenTemplateCopyToAndCleanup(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	tpl := NewGoldenTemplate(func(dir string) error {
		builds.Add(1)
		if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "docs", "guide.md"), []byte("hello\n"), 0o644); err != nil {
			return err
		}
		if err := os.Chmod(filepath.Join(dir, "docs"), 0o775); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "bin", "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
			return err
		}
		return os.Symlink("guide.md", filepath.Join(dir, "docs", "link.md"))
	})

	dsts := make([]string, 6)
	var wg sync.WaitGroup
	for i := range dsts {
		dsts[i] = filepath.Join(t.TempDir(), fmt.Sprintf("copy-%d", i))
		wg.Add(1)
		go func(dst string) {
			defer wg.Done()
			tpl.CopyTo(t, dst)
		}(dsts[i])
	}
	wg.Wait()

	if builds.Load() != 1 {
		t.Fatalf("build called %d times, want 1", builds.Load())
	}
	seedRoot := tpl.root
	if seedRoot == "" {
		t.Fatalf("expected package-lifetime seed root to be recorded")
	}

	for _, dst := range dsts {
		if got := mustReadFile(t, filepath.Join(dst, "docs", "guide.md")); got != "hello\n" {
			t.Errorf("guide.md in %s = %q", dst, got)
		}
		docsInfo, err := os.Stat(filepath.Join(dst, "docs"))
		if err != nil {
			t.Fatalf("stat docs: %v", err)
		}
		if docsInfo.Mode().Perm() != 0o775 {
			t.Errorf("docs perm = %04o, want 0775", docsInfo.Mode().Perm())
		}
		info, err := os.Stat(filepath.Join(dst, "bin", "run.sh"))
		if err != nil {
			t.Fatalf("stat run.sh: %v", err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Errorf("run.sh lost execute bits: %v", info.Mode())
		}
		target, err := os.Readlink(filepath.Join(dst, "docs", "link.md"))
		if err != nil {
			t.Fatalf("readlink link.md: %v", err)
		}
		if target != "guide.md" {
			t.Errorf("link.md target = %q, want guide.md", target)
		}
	}

	if err := tpl.Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(seedRoot); !os.IsNotExist(err) {
		t.Fatalf("expected seed root %s removed after Cleanup, stat err = %v", seedRoot, err)
	}
	if err := tpl.Cleanup(); err != nil {
		t.Fatalf("second Cleanup: %v", err)
	}
}

func TestGoldenTemplateBuildFailureAndGoexit(t *testing.T) {
	t.Parallel()
	t.Run("build error reported and root cleaned up", func(t *testing.T) {
		var createdRoot string
		tpl := NewGoldenTemplate(func(dir string) error {
			createdRoot = dir
			return errors.New("boom")
		})
		ft := &fakeTB{name: "TestBuildErr", goexit: true}
		done := make(chan struct{})
		go func() {
			defer close(done)
			tpl.CopyTo(ft, t.TempDir())
		}()
		<-done
		if !ft.failed || len(ft.fatals) == 0 || !strings.Contains(ft.fatals[0], "boom") {
			t.Fatalf("expected fatal containing boom, got %v", ft.fatals)
		}
		if _, err := os.Stat(createdRoot); !os.IsNotExist(err) {
			t.Fatalf("expected failed root %s removed, stat err = %v", createdRoot, err)
		}
	})

	t.Run("build goexit cleans up and reports init failure", func(t *testing.T) {
		var createdRoot string
		tpl := NewGoldenTemplate(func(dir string) error {
			createdRoot = dir
			runtime.Goexit()
			return nil
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			ft := &fakeTB{name: "TestGoexit", goexit: true}
			tpl.CopyTo(ft, t.TempDir())
		}()
		<-done
		if _, err := os.Stat(createdRoot); !os.IsNotExist(err) {
			t.Fatalf("expected aborted root %s removed, stat err = %v", createdRoot, err)
		}
		ft2 := &fakeTB{name: "TestGoexitRetry", goexit: true}
		done2 := make(chan struct{})
		go func() {
			defer close(done2)
			tpl.CopyTo(ft2, t.TempDir())
		}()
		<-done2
		if !ft2.failed || len(ft2.fatals) == 0 || !strings.Contains(ft2.fatals[0], "did not complete") {
			t.Fatalf("expected init-incomplete fatal, got %v", ft2.fatals)
		}
	})
}

func mustWriteFile(t *testing.T, path, content string, perm os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
