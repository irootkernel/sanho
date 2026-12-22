package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/irootkernel/sanho/internal/domain/markers"
	pubdom "github.com/irootkernel/sanho/internal/domain/publish"
	"github.com/irootkernel/sanho/internal/infra/canonical"
	"github.com/irootkernel/sanho/internal/infra/fsx"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
	"github.com/irootkernel/sanho/internal/usecase/docsync"
	"github.com/irootkernel/sanho/internal/usecase/publish"
	"github.com/spf13/cobra"
)

// allMachineErrorCodes is the in-package list of declared machine error code
// constants, checked in bijection against contractErrorMetadata and exercised
// exhaustively against machineErrorCode.
var allMachineErrorCodes = []string{
	codeNotInWorkspace,
	codeV1Workspace,
	codeSyncInProgress,
	codeSyncRequired,
	codeDocsDirty,
	codeHistoryRewritten,
	codeUnknownTarget,
	codeCanonicalUnreachable,
	codeRegistryLockTimeout,
	codeCloneMissing,
	codeMarkersPresent,
	codeTooLarge,
	codeConfigCorrupt,
	codeBaseCorrupt,
	codeBaseNotCorroborated,
	codeInvalidArguments,
	codeInternal,
	codeInspectionUnavailable,
}

func TestContractDrift(t *testing.T) {
	t.Parallel()
	var readRows []readSchema
	if err := json.Unmarshal([]byte(documentedReadRows), &readRows); err != nil {
		t.Fatal(err)
	}
	contract := newVersionContract(versionJSON{})
	if err := validateContractDrift(allMachineErrorCodes, contract.Errors, contract.ReadSchemas, newRootCmd(BuildInfo{})); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := RunWithEnv(BuildInfo{Version: "v0.0.0-test"}, Env{WorkDir: t.TempDir()}, []string{"version", "--contract", "--json"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("version --contract --json exited %d, stderr=%q", code, stderr.String())
	}
	var handshake struct {
		Errors      []errorMetadata `json:"errors"`
		ReadSchemas []readSchema    `json:"read_schemas"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &handshake); err != nil {
		t.Fatalf("parse version --contract --json: %v", err)
	}
	if !reflect.DeepEqual(handshake.Errors, contractErrorMetadata[:]) {
		t.Fatalf("handshake errors mismatch:\ngot  %+v\nwant %+v", handshake.Errors, contractErrorMetadata[:])
	}
	if !reflect.DeepEqual(handshake.ReadSchemas, readRows) {
		t.Fatalf("handshake read_schemas mismatch:\ngot  %+v\nwant %+v", handshake.ReadSchemas, readRows)
	}

	t.Run("new code without metadata", func(t *testing.T) {
		codes := []string{"new_code"}
		codes = append(codes, allMachineErrorCodes...)
		assertDriftError(t, validateContractDrift(codes, contractErrorMetadata[:], readRows, newRootCmd(BuildInfo{})), "missing metadata for new_code")
	})
	t.Run("metadata for unknown code", func(t *testing.T) {
		errorRows := contractErrorMetadata
		errorRows[0].Code = "unknown_code"
		assertDriftError(t, validateContractDrift(allMachineErrorCodes, errorRows[:], readRows, newRootCmd(BuildInfo{})), "unknown code unknown_code")
	})
	for _, tc := range []struct {
		command string
		missing string
	}{
		{"sync", "selector --inspect"},
		{"state", "selector --all"},
		{"status", "flag --refresh"},
		{"show", "flag --path"},
	} {
		t.Run(tc.command+" without "+tc.missing, func(t *testing.T) {
			root := newRootCmd(BuildInfo{})
			cmd := contractReadCommand(root, tc.command)
			cmd.ResetFlags()
			cmd.Flags().Bool("json", false, "Print JSON")
			if tc.command == "show" {
				cmd.Flags().Bool("refresh", false, "Refresh")
			}
			assertDriftError(t, validateContractDrift(allMachineErrorCodes, contractErrorMetadata[:], readRows, root), "missing "+tc.missing)
		})
	}
}

func TestMachineErrorCodeExhaustive(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err  error
		want string
	}{
		{errNotWorkspace, codeNotInWorkspace},
		{errV1Workspace, codeV1Workspace},
		{errInvalidArguments, codeInvalidArguments},
		{docsync.ErrSyncInProgress, codeSyncInProgress},
		{docsync.ErrNoSyncInProgress, codeSyncInProgress},
		{docsync.ErrSyncNoteCorrupt, codeSyncInProgress},
		{docsync.ErrContinueForeignHistory, codeSyncInProgress},
		{docsync.ErrResolutionChangedNonConflicts, codeSyncInProgress},
		{docsync.ErrResolutionUnverifiable, codeSyncInProgress},
		{publish.ErrSyncInProgress, codeSyncInProgress},
		{wsstate.ErrConfigCorrupt, codeConfigCorrupt},
		{wsstate.ErrBaseCorrupt, codeBaseCorrupt},
		{wsstate.ErrLegacyBaseEmpty, codeBaseCorrupt},
		{docsync.ErrBaseNotCorroborated, codeBaseNotCorroborated},
		{docsync.ErrDocsDirty, codeDocsDirty},
		{docsync.ErrResolutionUncommitted, codeDocsDirty},
		{docsync.ErrMarkersRemain, codeMarkersPresent},
		{publish.ErrMarkersPresent, codeMarkersPresent},
		{docsync.ErrPullNeedsSync, codeSyncRequired},
		{publish.ErrSyncRequired, codeSyncRequired},
		{publish.ErrEmptyPublish, codeSyncRequired},
		{docsync.ErrUnknownBase, codeHistoryRewritten},
		{publish.ErrHistoryRewritten, codeHistoryRewritten},
		{docsync.ErrUnknownTarget, codeUnknownTarget},
		{docsync.ErrRebaseOntoHealthy, codeUnknownTarget},
		{canonical.ErrUnknownObject, codeUnknownTarget},
		{pubdom.ErrUnreachable, codeCanonicalUnreachable},
		{canonical.ErrMergeFailed, codeCanonicalUnreachable},
		{pubdom.ErrObservationMergeRefused, codeCanonicalUnreachable},
		{fsx.ErrLockTimeout, codeRegistryLockTimeout},
		{errCloneMissing, codeCloneMissing},
		{markers.ErrTooLarge, codeTooLarge},
		{&inspectionUnavailableError{message: "unavailable"}, codeInspectionUnavailable},
		{errInternal, codeInternal},
		{errors.New("unclassified"), codeInternal},
	}

	seen := make(map[string]bool, len(allMachineErrorCodes))
	for _, tc := range cases {
		got := machineErrorCode(tc.err)
		if got != tc.want {
			t.Errorf("machineErrorCode(%v) = %q, want %q", tc.err, got, tc.want)
		}
		if !slices.Contains(allMachineErrorCodes, got) {
			t.Errorf("machineErrorCode(%v) returned unlisted code %q", tc.err, got)
		}
		seen[got] = true
	}
	for _, code := range allMachineErrorCodes {
		if !seen[code] {
			t.Errorf("allMachineErrorCodes entry %q was never produced by machineErrorCode", code)
		}
	}
}

func assertDriftError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("drift validation = %v, want %q", err, want)
	}
}

func validateContractDrift(codeConstants []string, errorRows []errorMetadata, readRows []readSchema, root *cobra.Command) error {
	known := make(map[string]bool, len(codeConstants))
	for _, code := range codeConstants {
		if known[code] {
			return fmt.Errorf("duplicate code constant %s", code)
		}
		known[code] = true
	}
	listed := make(map[string]bool, len(errorRows))
	for _, row := range errorRows {
		if !known[row.Code] {
			return fmt.Errorf("metadata names unknown code %s", row.Code)
		}
		if listed[row.Code] {
			return fmt.Errorf("duplicate metadata for %s", row.Code)
		}
		listed[row.Code] = true
	}
	for _, code := range codeConstants {
		if !listed[code] {
			return fmt.Errorf("missing metadata for %s", code)
		}
	}
	for _, row := range readRows {
		if err := validateContractRead(root, row); err != nil {
			return fmt.Errorf("%s: %w", row.Command, err)
		}
	}
	return nil
}

func contractReadCommand(root *cobra.Command, name string) *cobra.Command {
	commands := root.Commands()
	i := slices.IndexFunc(commands, func(cmd *cobra.Command) bool { return cmd.Name() == name })
	if i == -1 {
		return nil
	}
	return commands[i]
}

func validateContractRead(root *cobra.Command, row readSchema) (err error) {
	name, selectors, _ := strings.Cut(row.Command, " ")
	cmd := contractReadCommand(root, name)
	if cmd == nil {
		return fmt.Errorf("unknown command %q", name)
	}
	if _, err := cmd.Flags().GetBool("json"); err != nil {
		return fmt.Errorf("missing boolean --json flag: %w", err)
	}
	for _, flags := range [][]string{row.NetworkFlags, row.LocalFlags} {
		for _, literal := range flags {
			flagName, ok := strings.CutPrefix(literal, "--")
			if !ok || cmd.Flags().Lookup(flagName) == nil {
				return fmt.Errorf("missing flag %s", literal)
			}
		}
	}
	for _, literal := range strings.Fields(selectors) {
		flagName, ok := strings.CutPrefix(literal, "--")
		flag := cmd.Flags().Lookup(flagName)
		if !ok || flag == nil || flag.Value.Type() != "bool" {
			return fmt.Errorf("missing selector %s", literal)
		}
		// Apply the fixed value and restore it before returning so probes can
		// reuse a tree without changing the defaults or any Changed bits.
		original := flag.Value.String()
		defer func() { err = errors.Join(err, flag.Value.Set(original)) }()
		if err := flag.Value.Set("true"); err != nil {
			return fmt.Errorf("apply selector %s: %w", literal, err)
		}
	}
	actualTarget := "none"
	if acceptsWorkspaceTarget(cmd) {
		actualTarget = "worktree"
	}
	if row.Target != actualTarget {
		return fmt.Errorf("target = %s, Cobra accepts %s", row.Target, actualTarget)
	}
	return nil
}
