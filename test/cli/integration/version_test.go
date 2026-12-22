package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irootkernel/sanho/internal/interface/cli"
)

func TestVersionJSONSchema(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	home := filepath.Join(dir, "unused-sanho-home")
	env := cli.Env{
		WorkDir: dir,
		LookupEnv: func(key string) (string, bool) {
			if key == "SANHO_HOME" {
				return home, true
			}
			return "", false
		},
		Environ: func() []string { return []string{"SANHO_HOME=" + home} },
	}

	for _, tc := range []struct {
		name    string
		info    cli.BuildInfo
		wantVer string
		wantSHA string
	}{
		{name: "checkout", info: testBuildInfo, wantVer: testBuildInfo.Version, wantSHA: "null"},
		{name: "release", info: cli.BuildInfo{Version: "v9.8.7"}, wantVer: "v9.8.7", wantSHA: "null"},
		{name: "development_sha", info: cli.BuildInfo{Version: "v1.2.3", GitSHA: "abc123def456"}, wantVer: "v1.2.3", wantSHA: `"abc123def456"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := runVersionWithEnv(t, tc.info, env, "version")
			value, hasPrefix := strings.CutPrefix(text, "sanho ")
			value, hasLF := strings.CutSuffix(value, "\n")
			if !hasPrefix || !hasLF || value != tc.wantVer {
				t.Fatalf("version = %q, want %q", text, "sanho "+tc.wantVer+"\n")
			}

			encodedVersion, err := json.Marshal(tc.wantVer)
			if err != nil {
				t.Fatal(err)
			}
			wantCompact := fmt.Sprintf("{\"name\":\"sanho\",\"version\":%s}\n", encodedVersion)
			if got := runVersionWithEnv(t, tc.info, env, "version", "--json"); got != wantCompact {
				t.Errorf("version --json = %q, want %q", got, wantCompact)
			}
			wantVerbose := fmt.Sprintf("{\"name\":\"sanho\",\"version\":%s,\"git_sha\":%s}\n", encodedVersion, tc.wantSHA)
			if got := runVersionWithEnv(t, tc.info, env, "version", "--verbose", "--json"); got != wantVerbose {
				t.Errorf("version --verbose --json = %q, want %q", got, wantVerbose)
			}
			var contract struct {
				Version string `json:"version"`
			}
			out := runVersionWithEnv(t, tc.info, env, "version", "--contract", "--json")
			if err := json.Unmarshal([]byte(out), &contract); err != nil {
				t.Fatalf("parse handshake: %v", err)
			}
			if contract.Version != tc.wantVer {
				t.Errorf("handshake version = %q, want %q", contract.Version, tc.wantVer)
			}
		})
	}
}

func runVersionWithEnv(t *testing.T, info cli.BuildInfo, env cli.Env, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cli.RunWithEnv(info, env, args, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("%v: exit=%d, stderr=%q", args, code, stderr.String())
	}
	return stdout.String()
}
