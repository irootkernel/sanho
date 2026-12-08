package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

const directoryFlag = "directory"

type workspaceTargetKey struct{}

func explicitWorkspacePath(ctx context.Context) (string, bool) {
	path, ok := ctx.Value(workspaceTargetKey{}).(string)
	return path, ok
}

// bindWorkspaceTarget installs the flag and returns the error slot for the
// help of non-runnable commands. Cobra calls HelpFunc for these commands.
func bindWorkspaceTarget(root *cobra.Command, argv []string) *error {
	var path string
	flagSet := root.PersistentFlags()
	flagSet.StringVarP(&path, directoryFlag, "C", "", "Select the exact Git worktree root")
	targetFlag := flagSet.Lookup(directoryFlag)
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if !targetFlag.Changed {
			return nil
		}
		if path == "" || (len(path) > 1 && strings.HasPrefix(path, "-")) || hasEmptyDirectoryArg(argv) {
			return newArgumentError(errors.New("-C requires a path"))
		}
		if !acceptsWorkspaceTarget(cmd) {
			return newArgumentError(fmt.Errorf("-C is unavailable for %s", cmd.CommandPath()))
		}
		cmd.SetContext(context.WithValue(cmd.Context(), workspaceTargetKey{}, path))
		return nil
	}

	var helpErr error
	help := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		explicitHelp, _ := cmd.Flags().GetBool("help")
		if !cmd.Runnable() && targetFlag.Changed && !explicitHelp {
			helpErr = newArgumentError(errors.New("-C requires a workspace command"))
			return
		}
		if cmd == root {
			// Keep the legacy root help bytes. Command help lists the flag.
			targetFlag.Hidden = true
			defer func() { targetFlag.Hidden = false }()
		}
		help(cmd, args)
	})
	return &helpErr
}

func acceptsWorkspaceTarget(cmd *cobra.Command) bool {
	if cmd.Parent() != cmd.Root() {
		return false
	}
	switch cmd.Name() {
	case "state":
		all, _ := cmd.Flags().GetBool("all")
		return !all
	case "init", "status", "diff", "log", "show", "preview", "check", "sync", "pull", "clean", "doctor", "migrate":
		return true
	default:
		return false
	}
}

// pflag treats -C= as the path "=", which is valid when passed as -C '='.
func hasEmptyDirectoryArg(argv []string) bool {
	for _, arg := range argv {
		switch arg {
		case "--":
			return false
		case "-C=", "--directory=":
			return true
		}
	}
	return false
}
