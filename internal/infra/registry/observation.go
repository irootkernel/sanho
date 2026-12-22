package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/irootkernel/sanho/internal/infra/fsx"
)

// ObservationSource identifies the file supplying the in-memory view.
type ObservationSource int

const (
	ObservationPrimary ObservationSource = iota // Includes an empty view.
	ObservationBackup
	ObservationLegacy
)

// Observe reads without opening the registry for repair. With a primary
// present it uses the same lock as writers, including their bounded wait.
func Observe(ctx context.Context, home string) (state State, source ObservationSource, err error) {
	return ObserveWithOptions(ctx, home, Options{})
}

// ObserveWithOptions reads without opening the registry for repair using opts
// for lock acquisition when a primary file is present.
func ObserveWithOptions(ctx context.Context, home string, opts Options) (state State, source ObservationSource, err error) {
	f := File{homeDir: home, lock: opts.Lock}
	// Lstat distinguishes a missing primary from a dangling link, which is
	// a present but unreadable primary.
	if _, err := os.Lstat(f.statePath()); errors.Is(err, os.ErrNotExist) {
		return emptyState(), ObservationPrimary, nil
	}
	err = fsx.WithFlockOptions(ctx, f.lockPath(), f.lock, func() error {
		state, source, err = f.observeLocked()
		return err
	})
	return state, source, err
}

func (f File) observeLocked() (State, ObservationSource, error) {
	data, primaryErr := readObservationFile(f.statePath())
	switch {
	case errors.Is(primaryErr, os.ErrNotExist):
		return emptyState(), ObservationPrimary, nil
	case primaryErr == nil:
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) == nil {
			_, hasVersion := fields["version"]
			if _, repos := fields["docs_repos"]; !hasVersion && (repos || fields["project_to_docs_repo"] != nil) {
				var legacy LegacyState
				if json.Unmarshal(data, &legacy) == nil {
					return convertLegacyState(legacy), ObservationLegacy, nil
				}
			}
		}
		var state State
		state, primaryErr = decodeObservationV2(data)
		if primaryErr == nil {
			return state, ObservationPrimary, nil
		}
	}

	backup, backupErr := readObservationFile(f.backupPath())
	if backupErr == nil {
		var state State
		state, backupErr = decodeObservationV2(backup)
		if backupErr == nil {
			return state, ObservationBackup, nil
		}
	}
	return State{}, ObservationPrimary, fmt.Errorf("%w: primary %s (%v), backup %s (%v)",
		ErrRegistryUnreadable, f.statePath(), primaryErr, f.backupPath(), backupErr)
}

func readObservationFile(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		info, err = os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("resolve registry file %s: %v", path, err)
		}
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("registry file %s is not a regular file", path)
	}
	return os.ReadFile(path)
}

func decodeObservationV2(data []byte) (State, error) {
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, err
	}
	if state.Version != currentStateVersion {
		return State{}, fmt.Errorf("unsupported registry version %d", state.Version)
	}
	ensureMaps(&state)
	return state, nil
}
