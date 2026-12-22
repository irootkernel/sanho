package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"unicode/utf8"

	"github.com/irootkernel/sanho/internal/domain/markers"
	pubdom "github.com/irootkernel/sanho/internal/domain/publish"
	"github.com/irootkernel/sanho/internal/infra/canonical"
	"github.com/irootkernel/sanho/internal/infra/fsx"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
	"github.com/irootkernel/sanho/internal/usecase/docsync"
	"github.com/irootkernel/sanho/internal/usecase/publish"
)

// Literal fixtures follow the two tables in docs/cli-json.md. Keeping the
// wire keys here catches changes to the production structs' JSON tags.
const documentedReadRows = `[
  {"command":"status","schema":"sanho.status/v1","target":"worktree","remote":true,"network_flags":["--refresh"],"local_flags":[],"local_effects":["cache","lock"]},
  {"command":"log","schema":"sanho.log/v1","target":"worktree","remote":true,"network_flags":["--refresh"],"local_flags":["--path","--workspace"],"local_effects":[]},
  {"command":"preview","schema":"sanho.preview/v1","target":"worktree","remote":true,"network_flags":["--refresh"],"local_flags":[],"local_effects":["cache","lock"]},
  {"command":"sync --inspect","schema":"sanho.sync-inspect/v1","target":"worktree","remote":true,"network_flags":[],"local_flags":[],"local_effects":["cache"]},
  {"command":"version","schema":"sanho.version/v1","target":"none","remote":true,"network_flags":[],"local_flags":[],"local_effects":[]},
  {"command":"state --all","schema":"sanho.state/v1","target":"none","remote":false,"network_flags":[],"local_flags":[],"local_effects":["lock"]},
  {"command":"show","schema":"sanho.show/v1","target":"worktree","remote":false,"network_flags":["--refresh"],"local_flags":["--path"],"local_effects":[]}
]`

const documentedErrorRows = `[
  {"code":"not_in_workspace","exit_code":1,"action_class":"empty","retryable":false},
  {"code":"v1_workspace","exit_code":1,"action_class":"target_incompatible","retryable":false},
  {"code":"registry_lock_timeout","exit_code":1,"action_class":"retry","retryable":true},
  {"code":"clone_missing","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"config_corrupt","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"base_corrupt","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"too_large","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"canonical_unreachable","exit_code":1,"action_class":"unavailable","retryable":false},
  {"code":"inspection_unavailable","exit_code":1,"action_class":"unavailable","retryable":false},
  {"code":"invalid_arguments","exit_code":1,"action_class":"fix_request","retryable":false},
  {"code":"unknown_target","exit_code":1,"action_class":"fix_request","retryable":false},
  {"code":"internal","exit_code":2,"action_class":"operator_repair","retryable":false},
  {"code":"sync_in_progress","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"sync_required","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"docs_dirty","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"history_rewritten","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"markers_present","exit_code":1,"action_class":"operator_repair","retryable":false},
  {"code":"base_not_corroborated","exit_code":1,"action_class":"operator_repair","retryable":false}
]`

func TestVersionContractJSON(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	home := filepath.Join(dir, "unused-sanho-home")
	env := Env{
		WorkDir: dir,
		LookupEnv: func(key string) (string, bool) {
			if key == "SANHO_HOME" {
				return home, true
			}
			return "", false
		},
	}

	var stdout, stderr bytes.Buffer
	if code := RunWithEnv(BuildInfo{Version: "v1.2.3"}, env, []string{"version", "--contract", "--json"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("contract exited %d, stderr = %q", code, stderr.String())
	}
	if _, err := os.Lstat(home); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("SANHO_HOME should be absent: %v", err)
	}
	if !utf8.Valid(stdout.Bytes()) {
		t.Fatal("contract stdout is not UTF-8")
	}
	var compact, formatted bytes.Buffer
	if err := json.Compact(&compact, stdout.Bytes()); err != nil {
		t.Fatalf("expected one JSON value: %v", err)
	}
	if err := json.Indent(&formatted, compact.Bytes(), "", "  "); err != nil {
		t.Fatal(err)
	}
	formatted.WriteByte('\n')
	if !bytes.Equal(stdout.Bytes(), formatted.Bytes()) {
		t.Fatalf("expected two-space indentation and one trailing LF: %q", stdout.String())
	}

	wantJSON := `{"name":"sanho","version":"v1.2.3","observation_reads_hardened":true,` +
		`"read_schemas":` + documentedReadRows + `,"errors":` + documentedErrorRows + `}`
	var got, want map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatal(err)
	}
	// Map comparison checks the exact key sets and value types, and slice
	// comparison checks row order and distinguishes [] from null.
	for key, value := range want {
		if !reflect.DeepEqual(got[key], value) {
			t.Errorf("contract %s = %+v, want %+v", key, got[key], value)
		}
	}
	if len(got) != len(want) {
		t.Errorf("contract contains unexpected keys: %v", got)
	}
}

func TestVersionContractRefusals(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args     []string
		wantJSON bool
	}{
		{[]string{"version", "--contract"}, false},
		{[]string{"version", "--contract", "--json=false"}, false},
		{[]string{"--verbose", "version", "--contract", "--json"}, true},
		{[]string{"-v", "version", "--contract", "--json"}, true},
		{[]string{"version", "--verbose", "--contract", "--json"}, true},
		{[]string{"version", "--contract", "--json", "-v"}, true},
		{[]string{"version", "--contract", "--verbose=false", "--json"}, true},
		{[]string{"-C", ".", "version", "--contract", "--json"}, true},
		{[]string{"version", "--contract", "--json", "-C", "."}, true},
	}
	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(BuildInfo{}, tc.args, &stdout, &stderr); code != 1 || stderr.Len() == 0 {
			t.Errorf("%v exited %d with stderr %q", tc.args, code, stderr.String())
		}
		if !tc.wantJSON {
			if stdout.Len() != 0 {
				t.Errorf("%v produced stdout %q", tc.args, stdout.String())
			}
			continue
		}
		var envelope errorJSON
		if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
			t.Errorf("%v: expected one JSON error object, got %q: %v", tc.args, stdout.String(), err)
			continue
		}
		if envelope.Error.Code != "invalid_arguments" || envelope.Error.Message == "" {
			t.Errorf("%v returned unexpected error envelope: %+v", tc.args, envelope.Error)
		}
	}
}

func TestContractErrorBehavior(t *testing.T) {
	t.Parallel()
	inputs := map[string]error{
		"not_in_workspace":       errNotWorkspace,
		"v1_workspace":           errV1Workspace,
		"registry_lock_timeout":  fsx.ErrLockTimeout,
		"clone_missing":          errCloneMissing,
		"config_corrupt":         wsstate.ErrConfigCorrupt,
		"base_corrupt":           wsstate.ErrBaseCorrupt,
		"too_large":              markers.ErrTooLarge,
		"canonical_unreachable":  pubdom.ErrUnreachable,
		"inspection_unavailable": &inspectionUnavailableError{message: "inspection unavailable"},
		"invalid_arguments":      newArgumentError(errors.New("invalid flag")),
		"unknown_target":         canonical.ErrUnknownObject,
		"internal":               errInternal,
		"sync_in_progress":       docsync.ErrSyncInProgress,
		"sync_required":          docsync.ErrPullNeedsSync,
		"docs_dirty":             docsync.ErrDocsDirty,
		"history_rewritten":      docsync.ErrUnknownBase,
		"markers_present":        publish.ErrMarkersPresent,
		"base_not_corroborated":  docsync.ErrBaseNotCorroborated,
	}
	var documented []errorMetadata
	if err := json.Unmarshal([]byte(documentedErrorRows), &documented); err != nil {
		t.Fatal(err)
	}
	for i, row := range documented {
		t.Run(row.Code, func(t *testing.T) {
			if got := contractErrorMetadata[i]; got != row {
				t.Fatalf("error metadata = %+v, want %+v", got, row)
			}
			input := inputs[row.Code]
			if input == nil {
				t.Fatalf("missing representative error for %s", row.Code)
			}
			assertContractError(t, input, row.Code, row.ExitCode)
		})
	}
	t.Run("internal fallback", func(t *testing.T) {
		input := &os.PathError{Op: "read", Path: "fixture", Err: os.ErrPermission}
		assertContractError(t, input, "internal", 1)
		for _, row := range contractErrorMetadata {
			if row.Code == "internal" {
				if row.ActionClass != "operator_repair" || row.Retryable {
					t.Errorf("fallback metadata = %+v", row)
				}
				return
			}
		}
		t.Fatal("missing internal metadata for the fallback")
	})
	t.Run("observation merge refusal", func(t *testing.T) {
		assertContractError(t, pubdom.ErrObservationMergeRefused, "canonical_unreachable", 1)
	})
}

func assertContractError(t *testing.T, input error, wantCode string, wantExit int) {
	t.Helper()
	if code := machineErrorCode(input); code != wantCode {
		t.Errorf("machineErrorCode(%v) = %q, want %q", input, code, wantCode)
	}
	var stdout, stderr bytes.Buffer
	writeJSONError(&stdout, input)
	var envelope errorJSON
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.Error.Code != wantCode {
		t.Errorf("envelope code = %q, want %q", envelope.Error.Code, wantCode)
	}
	if exit := renderError(&stderr, input); exit != wantExit {
		t.Errorf("exit = %d, want %d (stderr %q)", exit, wantExit, stderr.String())
	}
}
