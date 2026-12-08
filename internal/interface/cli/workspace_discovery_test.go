package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
)

func TestWorkspaceTargetArguments(t *testing.T) {
	_, help, _ := runCLI("--help")
	if !strings.Contains(help, "sanho [command]") || strings.Contains(help, "--directory") {
		t.Fatalf("unexpected root help: %s", help)
	}
	for _, args := range [][]string{{}, {"help"}, {"-C", "missing", "--help"}} {
		if code, out, stderr := runCLI(args...); code != 0 || out != help || stderr != "" {
			t.Errorf("%q: expected root help at exit 0, got %d\n%s\n%s", args, code, out, stderr)
		}
	}
	if code, out, stderr := runCLI("-C", "missing"); code != 1 || out != "" || !strings.Contains(stderr, "invalid arguments") {
		t.Fatalf("bare target: %d %q %q", code, out, stderr)
	}
	if code, out, stderr := runCLI("-C", "/dev/null", "completion"); code != 1 || out != "" || !strings.Contains(stderr, "invalid arguments") {
		t.Fatalf("completion target: %d %q %q", code, out, stderr)
	}
	if code, out, stderr := runCLI("-C", "/dev/null", "completion", "--help"); code != 0 || !strings.Contains(out, "Generate the autocompletion script") || stderr != "" {
		t.Fatalf("completion help: %d %q %q", code, out, stderr)
	}

	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.Mkdir("=", 0755); err != nil {
		t.Fatal(err)
	}
	before, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code string
	}{
		{[]string{"-C", "=", "check", "--require-clean", "--json"}, codeNotInWorkspace},
		{[]string{"check", "-C", "=", "--require-clean", "--json"}, codeNotInWorkspace},
		{[]string{"-C=", "check", "--json"}, codeInvalidArguments},
		{[]string{"check", "-C=", "--json"}, codeInvalidArguments},
		{[]string{"check", "-C", "--json"}, codeInvalidArguments},
		{[]string{"check", "--json", "-C"}, codeInvalidArguments},
		{[]string{"check", "--directory=", "--json"}, codeInvalidArguments},
		{[]string{"version", "-C", "=", "--json"}, codeInvalidArguments},
		{[]string{"-C", "=", "state", "--all", "--json"}, codeInvalidArguments},
		{[]string{"status", "--bogus", "--json"}, codeInvalidArguments},
		{[]string{"log", "--path", "--json", "-C", ""}, codeInvalidArguments},
		{[]string{"log", "--bogus", "--path", "--json", "-C", ""}, codeInvalidArguments},
	} {
		code, out, stderr := runCLI(tc.args...)
		if code != 1 || stderr == "" || requireEnvelope(t, strings.Join(tc.args, " "), out) != tc.code {
			t.Errorf("%q: got %d %q %q, want %s", tc.args, code, out, stderr, tc.code)
		}
	}
	if code, out, stderr := runCLI("log", "--path", "-C=", "--bogus"); code != 1 || out != "" || stderr == "" {
		t.Errorf("argument failure without JSON: got %d %q %q, want prose error", code, out, stderr)
	}
	if after, err := os.Getwd(); err != nil || after != before {
		t.Fatalf("Run changed cwd from %q to %q: %v", before, after, err)
	}
	if code, out, stderr := runCLI("version", "--json"); code != 0 || !strings.Contains(out, `"name":"sanho"`) || stderr != "" {
		t.Fatalf("target carried into the next Run: %d %q %q", code, out, stderr)
	}
}

type discoveryGitFunc func(context.Context, ...string) (gitx.Result, error)

func (f discoveryGitFunc) Run(ctx context.Context, args ...string) (gitx.Result, error) {
	return f(ctx, args...)
}

func TestWorkspaceDiscoveryPaths(t *testing.T) {
	root, err := canonicalFilesystemPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(root, "main ")
	linked := filepath.Join(root, "\u00e9 worktree\n\t")
	for _, dir := range []string{main, linked} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(main, wsstate.ConfigFileName), []byte(`{"schema_version":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, ".git"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(linked, alias); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(t.Context(), workspaceTargetKey{}, alias)
	target, err := resolveWorkspaceTarget(ctx)
	if err != nil || target.root != linked {
		t.Fatalf("selected target = %+v, error = %v", target, err)
	}
	private := filepath.Join(linked, ".git-dir\n")
	common := filepath.Join(main, ".git \t")
	list := "worktree " + main + "\x00HEAD main\x00\x00worktree " + linked + "\x00locked reason\nworktree ignore\x00\x00"
	responses := map[string]string{
		"worktree list --porcelain -z":   list,
		"rev-parse --is-bare-repository": "false\n",
		"rev-parse --show-toplevel":      linked + "\n",
		"rev-parse --absolute-git-dir":   private + "\n",
		"rev-parse --git-common-dir":     filepath.Join("..", "main ", ".git \t") + "\n",
	}
	run := discoveryGitFunc(func(_ context.Context, args ...string) (gitx.Result, error) {
		if response, ok := responses[strings.Join(args, " ")]; ok {
			return gitx.Result{Stdout: []byte(response)}, nil
		}
		return gitx.Result{}, fmt.Errorf("unexpected git call %q", args)
	})
	roots, err := worktreeRoots(ctx, run)
	if err != nil || !reflect.DeepEqual(roots, []string{main, linked}) {
		t.Fatalf("worktree roots = %q, error = %v", roots, err)
	}
	loc, err := discoverWorkspace(ctx, target, run, managedWorkspace)
	if err != nil || loc.configRoot != main {
		t.Fatalf("discovery = %+v, error = %v", loc, err)
	}
	if err := loc.readGitDirs(ctx, run, true); err != nil || loc.gitDir != private || loc.commonDir != common {
		t.Fatalf("Git dirs = %+v, error = %v", loc, err)
	}
	responses["rev-parse --show-toplevel"] = main + "\n"
	if _, err := discoverWorkspace(ctx, target, run, managedWorkspace); !errors.Is(err, errNotWorkspace) {
		t.Fatalf("different toplevel = %v", err)
	}
}

func TestWorkspaceDiscoveryFailures(t *testing.T) {
	root := t.TempDir()
	ctx := t.Context()
	var calls int
	var failure error
	run := discoveryGitFunc(func(_ context.Context, args ...string) (gitx.Result, error) {
		calls++
		switch strings.Join(args, " ") {
		case "rev-parse --is-bare-repository":
			return gitx.Result{Stdout: []byte("false\n")}, nil
		case "rev-parse --show-toplevel":
			return gitx.Result{Stdout: []byte(root + "\n")}, nil
		default:
			return gitx.Result{}, failure
		}
	})
	if _, err := discoverWorkspace(ctx, workspaceTarget{root: root}, run, strictInspection); !errors.Is(err, errNotWorkspace) || calls != 0 {
		t.Fatalf("strict discovery without .git: calls=%d error=%v", calls, err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	target, err := resolveWorkspaceTarget(context.WithValue(ctx, workspaceTargetKey{}, root))
	if err != nil {
		t.Fatal(err)
	}
	bare := discoveryGitFunc(func(_ context.Context, args ...string) (gitx.Result, error) {
		if !reflect.DeepEqual(args, []string{"rev-parse", "--is-bare-repository"}) {
			t.Fatalf("bare target issued unexpected call: %q", args)
		}
		return gitx.Result{Stdout: []byte("true\n")}, nil
	})
	if _, err := discoverWorkspace(ctx, target, bare, managedWorkspace); !errors.Is(err, errNotWorkspace) {
		t.Fatalf("bare target: %v, want %v", err, errNotWorkspace)
	}
	for _, witness := range []error{&gitx.ExitError{Result: gitx.Result{ExitCode: 73}}, os.ErrPermission, context.Canceled} {
		failure = witness
		for _, tc := range []struct {
			mode     discoveryMode
			explicit bool
			want     error
		}{
			{managedWorkspace, false, errNotWorkspace},
			{strictInspection, false, witness},
			{managedWorkspace, true, witness},
			{strictInspection, true, witness},
		} {
			_, err := discoverWorkspace(ctx, workspaceTarget{root: root, explicit: tc.explicit}, run, tc.mode)
			if !errors.Is(err, tc.want) {
				t.Errorf("mode %d, explicit=%t: %v, want %v", tc.mode, tc.explicit, err, tc.want)
			}
		}
	}
	file := filepath.Join(root, ".git")
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		code string
	}{{filepath.Join(file, "sub"), codeNotInWorkspace}, {loop, codeInternal}} {
		_, err := resolveWorkspaceTarget(context.WithValue(ctx, workspaceTargetKey{}, tc.path))
		if err == nil || machineErrorCode(err) != tc.code {
			t.Errorf("resolve %q: %v, want %s", tc.path, err, tc.code)
		}
	}
}
