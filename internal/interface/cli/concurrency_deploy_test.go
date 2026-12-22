package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// TestDeployConcurrentRunWithEnvStress exercises subprocess-free RunWithEnv
// invocations and lazy Catalog() access concurrently under -race with
// alternating BuildInfo, Env, and --verbose flags.
func TestDeployConcurrentRunWithEnvStress(t *testing.T) {
	t.Parallel()

	const workers = 16
	const iterations = 25

	var wg sync.WaitGroup
	errs := make(chan string, workers)

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for iter := range iterations {
				useVerbose := (idx+iter)%2 == 0
				version := fmt.Sprintf("v0.0.%d-%d", idx, iter)
				sha := fmt.Sprintf("%040x", idx*1000+iter)
				info := BuildInfo{Version: version, GitSHA: sha}
				env := Env{
					WorkDir: fmt.Sprintf("/nonexistent/worker-%d/%d", idx, iter),
					LookupEnv: func(key string) (string, bool) {
						if key == "SANHO_HOME" {
							return fmt.Sprintf("/nonexistent/home-%d", idx), true
						}
						return "", false
					},
					Environ: func() []string { return []string{"PATH=/nonexistent"} },
				}

				args := []string{"version", "--json"}
				if useVerbose {
					args = []string{"--verbose", "version", "--json"}
				}
				var out, errBuf bytes.Buffer
				if code := RunWithEnv(info, env, args, &out, &errBuf); code != exitSuccess || errBuf.Len() != 0 {
					errs <- fmt.Sprintf("worker %d iter %d version exit=%d stderr=%q", idx, iter, code, errBuf.String())
					return
				}
				var doc map[string]any
				if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
					errs <- fmt.Sprintf("worker %d iter %d version json: %v", idx, iter, err)
					return
				}
				if doc["version"] != version {
					errs <- fmt.Sprintf("worker %d iter %d version=%v want %q", idx, iter, doc["version"], version)
					return
				}
				_, hasSHA := doc["git_sha"]
				if hasSHA != useVerbose {
					errs <- fmt.Sprintf("worker %d iter %d git_sha present=%v want %v", idx, iter, hasSHA, useVerbose)
					return
				}
				if useVerbose && doc["git_sha"] != sha {
					errs <- fmt.Sprintf("worker %d iter %d git_sha=%v want %q", idx, iter, doc["git_sha"], sha)
					return
				}

				if iter%5 == 0 {
					out.Reset()
					errBuf.Reset()
					if code := RunWithEnv(info, env, []string{"version", "--contract", "--json"}, &out, &errBuf); code != exitSuccess || errBuf.Len() != 0 {
						errs <- fmt.Sprintf("worker %d iter %d contract exit=%d stderr=%q", idx, iter, code, errBuf.String())
						return
					}
					if !strings.Contains(out.String(), `"observation_reads_hardened": true`) {
						errs <- fmt.Sprintf("worker %d iter %d contract missing hardened flag", idx, iter)
						return
					}
					if len(Catalog()) == 0 {
						errs <- fmt.Sprintf("worker %d iter %d empty catalog", idx, iter)
						return
					}
				}
			}
		}(i)
	}

	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
}
