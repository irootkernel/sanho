//go:build darwin || linux

package install_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// v0.2 is daemonless (docs/architecture.md "Product boundary"): only the sanho CLI is
// installed. The v0.1 sanhod expectation this test carried is retired
// with the daemon itself (the package-boundary contract).
func TestDeployGoInstallProducesTheCLIBinary(t *testing.T) {
	repoRoot := repositoryRoot(t)
	binDir := t.TempDir()

	install := exec.Command("go", "install", "./cmd/sanho")
	install.Dir = repoRoot
	install.Env = append(os.Environ(), "GOBIN="+binDir)
	if output, err := install.CombinedOutput(); err != nil {
		t.Fatalf("go install failed: %v\n%s", err, output)
	}

	binary := filepath.Join(binDir, "sanho")
	info, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("installed binary sanho: %v", err)
	}
	if info.Mode()&0111 == 0 {
		t.Fatal("installed binary sanho is not executable")
	}
	output, err := exec.Command(binary, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("sanho version command failed: %v\n%s", err, output)
	}
	line, ok := strings.CutSuffix(string(output), "\n")
	if !ok {
		t.Fatalf("sanho output = %q, want one trailing newline", output)
	}
	prefix, version, ok := strings.Cut(line, " ")
	if !ok || prefix != "sanho" || version == "" || strings.Contains(version, " ") {
		t.Fatalf("sanho output = %q, want %q", output, "sanho <version>\\n")
	}
}

func TestDeployMakeCLIBuildPreservesVersionOverrides(t *testing.T) {
	const version = "v1.2.3"
	const gitSHA = "0123456789abcdef0123456789abcdef01234567"
	for _, testCase := range []struct {
		name      string
		linkFlags string
		gitSHA    string
	}{
		{name: "version override"},
		{
			name:      "version and commit override",
			linkFlags: `-ldflags "-X main.version=` + version + ` -X main.gitSHA=` + gitSHA + `"`,
			gitSHA:    gitSHA,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			binary := filepath.Join(t.TempDir(), "sanho")
			arguments := []string{"cli-build", "VERSION=" + version, "CLI_BINARY=" + binary}
			if testCase.linkFlags != "" {
				arguments = append(arguments, "LDFLAGS="+testCase.linkFlags)
			}
			build := exec.Command("make", arguments...)
			build.Dir = repositoryRoot(t)
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("make cli-build failed: %v\n%s", err, output)
			}

			textSHA, jsonSHA := testCase.gitSHA, fmt.Sprintf("%q", testCase.gitSHA)
			if testCase.gitSHA == "" {
				textSHA, jsonSHA = "unknown", "null"
			}
			for _, outputCase := range []struct {
				arguments []string
				want      string
			}{
				{[]string{"version"}, "sanho " + version + "\n"},
				{[]string{"version", "--json"}, fmt.Sprintf("{\"name\":\"sanho\",\"version\":%q}\n", version)},
				{[]string{"version", "--verbose"}, fmt.Sprintf("sanho %s (git_sha %s)\n", version, textSHA)},
				{[]string{"version", "--verbose", "--json"}, fmt.Sprintf("{\"name\":\"sanho\",\"version\":%q,\"git_sha\":%s}\n", version, jsonSHA)},
			} {
				output, err := exec.Command(binary, outputCase.arguments...).CombinedOutput()
				if err != nil {
					t.Fatalf("sanho %v failed: %v\n%s", outputCase.arguments, err, output)
				}
				if string(output) != outputCase.want {
					t.Fatalf("sanho %v output = %q, want %q", outputCase.arguments, output, outputCase.want)
				}
			}
		})
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(filename), "..", ".."))
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}
