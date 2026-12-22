package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
)

func runCLIWithEnv(env Env, args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	code = RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, env, args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestWorkspaceTargetArguments(t *testing.T) {
	t.Parallel()
	code, help, stderr := runCLI("--help")
	if code != 0 || stderr != "" || strings.TrimSpace(help) == "" {
		t.Fatalf("root help: code=%d stderr=%q stdout=%q", code, stderr, help)
	}
	if strings.Contains(help, "--directory") {
		t.Fatalf("root help unexpectedly advertises --directory:\n%s", help)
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
	if code, out, stderr := runCLI("-C", "/dev/null", "completion", "--help"); code != 0 || strings.TrimSpace(out) == "" || stderr != "" {
		t.Fatalf("completion help: %d %q %q", code, out, stderr)
	}

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "="), 0755); err != nil {
		t.Fatal(err)
	}
	env := Env{WorkDir: dir}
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
		code, out, stderr := runCLIWithEnv(env, tc.args...)
		if code != 1 || stderr == "" || requireEnvelope(t, strings.Join(tc.args, " "), out) != tc.code {
			t.Errorf("%q: got %d %q %q, want %s", tc.args, code, out, stderr, tc.code)
		}
	}
	if code, out, stderr := runCLIWithEnv(env, "log", "--path", "-C=", "--bogus"); code != 1 || out != "" || stderr == "" {
		t.Errorf("argument failure without JSON: got %d %q %q, want prose error", code, out, stderr)
	}
	if after, err := os.Getwd(); err != nil || after != before {
		t.Fatalf("RunWithEnv changed cwd from %q to %q: %v", before, after, err)
	}
	if code, out, stderr := runCLIWithEnv(env, "version", "--json"); code != 0 || !strings.Contains(out, `"name":"sanho"`) || stderr != "" {
		t.Fatalf("target carried into the next RunWithEnv: %d %q %q", code, out, stderr)
	}
}

func TestParseWorktreeRoots(t *testing.T) {
	t.Parallel()
	main := "/tmp/main "
	linked := "/tmp/\u00e9 worktree\n\t"
	bare := "/tmp/bare.git"

	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "empty output",
			input: "",
			want:  nil,
		},
		{
			name:  "spaces, unicode, tabs, newlines, and locked reason containing worktree prefix",
			input: "worktree " + main + "\x00HEAD main\x00\x00worktree " + linked + "\x00locked reason\nworktree ignore\x00\x00",
			want:  []string{main, linked},
		},
		{
			name:  "single bare entry without trailing double NUL",
			input: "worktree " + bare + "\x00bare\x00",
			want:  []string{bare},
		},
		{
			name:  "non-worktree leading record ignored",
			input: "HEAD abcdef\x00\x00worktree " + main + "\x00\x00",
			want:  []string{main},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := parseWorktreeRoots([]byte(tc.input)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseWorktreeRoots() = %q, want %q", got, tc.want)
			}
		})
	}
}

type failOnCallGit struct{ t *testing.T }

func (f failOnCallGit) Run(_ context.Context, args ...string) (gitx.Result, error) {
	f.t.Fatalf("unexpected git invocation: %q", args)
	return gitx.Result{}, errors.New("unexpected git call")
}

func TestResolveWorkspaceTargetAndStrictNoGit(t *testing.T) {
	t.Parallel()
	root, err := canonicalFilesystemPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(root, "\u00e9 worktree\n\t")
	if err := os.Mkdir(linked, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, ".git"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, wsstate.ConfigFileName), []byte(`{"schema_version":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(linked, alias); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(t.Context(), workspaceTargetKey{}, alias)
	target, err := resolveWorkspaceTarget(ctx)
	if err != nil || target.root != linked || !target.explicit {
		t.Fatalf("selected target = %+v, error = %v", target, err)
	}

	plain := filepath.Join(root, "plain")
	if err := os.Mkdir(plain, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := discoverWorkspace(t.Context(), workspaceTarget{root: plain}, failOnCallGit{t: t}, strictInspection); !errors.Is(err, errNotWorkspace) {
		t.Fatalf("strict discovery without .git: %v, want %v", err, errNotWorkspace)
	}

	file := filepath.Join(linked, ".git")
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		code string
	}{
		{filepath.Join(file, "sub"), codeNotInWorkspace},
		{loop, codeInternal},
	} {
		_, err := resolveWorkspaceTarget(context.WithValue(t.Context(), workspaceTargetKey{}, tc.path))
		if err == nil || machineErrorCode(err) != tc.code {
			t.Errorf("resolve %q: %v, want %s", tc.path, err, tc.code)
		}
	}
}
