package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

// versionJSON is the stable `sanho version --json` schema, carried over
// from v0.1 unchanged so existing scripts keep working:
//
//	{"name": "sanho", "version": "<version>"}
type versionJSON struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type verboseVersionJSON struct {
	Name    string  `json:"name"`
	Version string  `json:"version"`
	GitSHA  *string `json:"git_sha"`
}

func newVersionCmd(info BuildInfo, globalVerbose *bool) *cobra.Command {
	var asJSON, versionVerbose, contract bool
	isGlobalVerbose := func() bool {
		return globalVerbose != nil && *globalVerbose
	}

	cmd := &cobra.Command{
		Use:   versionCommand,
		Short: "Print the sanho version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			resolved := withDefaults(info)
			identity := versionJSON{Name: "sanho", Version: resolved.Version}
			if contract {
				if !asJSON {
					return newArgumentError(errors.New("--contract requires --json"))
				}
				if cmd.Flags().Changed("verbose") || cmd.Root().PersistentFlags().Changed("verbose") {
					return newArgumentError(errors.New("--contract is incompatible with --verbose or -v"))
				}
				return writeJSON(cmd.OutOrStdout(), newVersionContract(identity))
			}
			if asJSON {
				if isGlobalVerbose() || versionVerbose {
					return writeCompactJSON(cmd.OutOrStdout(), verboseVersionJSON{
						Name:    "sanho",
						Version: resolved.Version,
						GitSHA:  optionalGitSHA(resolved.GitSHA),
					})
				}
				return writeCompactJSON(cmd.OutOrStdout(), identity)
			}
			if isGlobalVerbose() || versionVerbose {
				sha := resolved.GitSHA
				if sha == "" {
					sha = "unknown"
				}
				writef(cmd.OutOrStdout(), "sanho %s (git_sha %s)\n", resolved.Version, sha)
				return nil
			}
			writef(cmd.OutOrStdout(), "sanho %s\n", resolved.Version)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Print machine-readable JSON")
	cmd.Flags().BoolVarP(&versionVerbose, "verbose", "v", false, "Print the exact build commit")
	cmd.Flags().BoolVar(&contract, "contract", false, "Print the cockpit observation contract with --json")
	return cmd
}

// withDefaults ensures a build without version information stays explicit.
func withDefaults(info BuildInfo) BuildInfo {
	if info.Version == "" {
		info.Version = "dev"
	}
	return info
}

func optionalGitSHA(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
