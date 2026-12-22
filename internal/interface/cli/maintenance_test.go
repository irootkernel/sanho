package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestCloneMaintenanceFailureIsVerboseOnly(t *testing.T) {
	t.Parallel()
	cmd := &cobra.Command{}
	var stderr bytes.Buffer
	cmd.SetErr(&stderr)
	err := errors.New("gc unavailable")

	state := &cliState{}
	cmd.SetContext(context.WithValue(context.Background(), invocationKey{}, state))

	state.verbose = false
	reportCloneMaintenance(cmd, err)
	if stderr.Len() != 0 {
		t.Fatalf("non-verbose diagnostic = %q, want silence", stderr.String())
	}

	state.verbose = true
	reportCloneMaintenance(cmd, err)
	if got := stderr.String(); !strings.Contains(got, "gc unavailable") {
		t.Fatalf("verbose diagnostic = %q, want injected cause %q", got, "gc unavailable")
	}
}
