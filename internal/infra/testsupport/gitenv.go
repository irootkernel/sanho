package testsupport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const hermeticGitConfigContent = `[gc]
	auto = 0
	autoDetach = false
[maintenance]
	auto = false
[init]
	defaultBranch = main
[user]
	name = Sanho Test
	email = test@example.test
`

// HermeticGitConfig writes a deterministic global Git configuration disabling
// background gc/maintenance inside dir and returns the config file path.
func HermeticGitConfig(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create git config directory %s: %w", dir, err)
	}
	configPath := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(configPath, []byte(hermeticGitConfigContent), 0o600); err != nil {
		return "", fmt.Errorf("write hermetic gitconfig %s: %w", configPath, err)
	}
	return configPath, nil
}

// HermeticGitEnv returns a copy of base (or os.Environ when base is nil) with
// ambient Git configuration overrides removed and a dedicated hermetic
// GIT_CONFIG_GLOBAL file in t.TempDir(). Callers that need intentional
// GIT_CONFIG_* overrides should append them to the returned slice.
func HermeticGitEnv(t testing.TB, base []string) []string {
	t.Helper()

	configPath, err := HermeticGitConfig(t.TempDir())
	if err != nil {
		t.Fatalf("testsupport: %v", err)
	}
	if base == nil {
		base = os.Environ()
	}

	env := make([]string, 0, len(base)+3)
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		switch {
		case key == "GIT_DIR",
			key == "GIT_WORK_TREE",
			key == "GIT_INDEX_FILE",
			key == "GIT_COMMON_DIR",
			key == "GIT_OBJECT_DIRECTORY",
			key == "GIT_ALTERNATE_OBJECT_DIRECTORIES",
			key == "GIT_PREFIX",
			key == "GIT_CEILING_DIRECTORIES",
			key == "GIT_QUARANTINE_PATH",
			key == "GIT_NAMESPACE",
			key == "GIT_GRAFT_FILE",
			key == "GIT_CONFIG_PARAMETERS",
			key == "GIT_CONFIG_GLOBAL",
			key == "GIT_CONFIG_NOSYSTEM",
			key == "GIT_CONFIG_SYSTEM",
			key == "GIT_CONFIG_COUNT",
			key == "GIT_TERMINAL_PROMPT",
			strings.HasPrefix(key, "GIT_CONFIG_KEY_"),
			strings.HasPrefix(key, "GIT_CONFIG_VALUE_"):
			continue
		}
		env = append(env, entry)
	}
	env = append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+configPath,
		"GIT_TERMINAL_PROMPT=0",
	)
	return env
}
