package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVersionJSONSchema(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SANHO_HOME", filepath.Join(dir, "unused-sanho-home"))
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	const releaseVersion = "v9.8.7"
	releaseBinary := filepath.Join(dir, "sanho-release")
	build := exec.CommandContext(t.Context(), filepath.Join(repo, "scripts", "toolchain"), "go", "build",
		"-ldflags", "-X main.version="+releaseVersion, "-o", releaseBinary, "./cmd/sanho")
	build.Dir = repo
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build release-style sanho: %v\n%s", err, output)
	}

	for _, tc := range []struct {
		name, binary, version string
	}{
		{name: "checkout", binary: cliBinary},
		{name: "release", binary: releaseBinary, version: releaseVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			version := tc.version
			if version == "" {
				// The checkout binary can also be supplied with a VERSION override.
				text := runVersion(t, dir, tc.binary, "version")
				value, hasPrefix := strings.CutPrefix(text, "sanho ")
				value, hasLF := strings.CutSuffix(value, "\n")
				if !hasPrefix || !hasLF || value == "" || strings.Contains(value, "\n") {
					t.Fatalf("unexpected version text: %q", text)
				}
				version = value
			}

			encodedVersion, err := json.Marshal(version)
			if err != nil {
				t.Fatal(err)
			}
			wantCompact := fmt.Sprintf("{\"name\":\"sanho\",\"version\":%s}\n", encodedVersion)
			if got := runVersion(t, dir, tc.binary, "version", "--json"); got != wantCompact {
				t.Errorf("version --json = %q, want %q", got, wantCompact)
			}
			wantVerbose := fmt.Sprintf("{\"name\":\"sanho\",\"version\":%s,\"git_sha\":null}\n", encodedVersion)
			if got := runVersion(t, dir, tc.binary, "version", "--verbose", "--json"); got != wantVerbose {
				t.Errorf("version --verbose --json = %q, want %q", got, wantVerbose)
			}
			var contract struct {
				Version string `json:"version"`
			}
			out := runVersion(t, dir, tc.binary, "version", "--contract", "--json")
			if err := json.Unmarshal([]byte(out), &contract); err != nil {
				t.Fatalf("parse handshake: %v", err)
			}
			if contract.Version != version {
				t.Errorf("handshake version = %q, want %q", contract.Version, version)
			}
		})
	}
}

func runVersion(t *testing.T, dir, binary string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), binary, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("%v: %v, stderr = %q", args, err, stderr.String())
	}
	return string(stdout)
}
