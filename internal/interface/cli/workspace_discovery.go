package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
)

type workspaceTarget struct {
	root     string
	explicit bool
}

// The selected root owns the base and private Git directory. configRoot owns
// configuration and registration, so borrowing worktrees share the main
// checkout's registration (F-H3).
type workspaceLocation struct {
	workspaceTarget
	configRoot string
	gitDir     string
	commonDir  string
}

type discoveryMode int

const (
	managedWorkspace discoveryMode = iota
	strictInspection
	localWorktree
)

type discoveryGit interface {
	Run(context.Context, ...string) (gitx.Result, error)
}

func discoverLocalWorktree(ctx context.Context) (workspaceLocation, error) {
	target, err := resolveWorkspaceTarget(ctx)
	if err != nil {
		return workspaceLocation{}, err
	}
	return discoverWorkspace(ctx, target, newGitRunner(ctx, target.root), localWorktree)
}

func resolveWorkspaceTarget(ctx context.Context) (workspaceTarget, error) {
	path, explicit := explicitWorkspacePath(ctx)
	if !filepath.IsAbs(path) {
		cwd, err := envFromContext(ctx).workDir()
		if err != nil {
			return workspaceTarget{}, fmt.Errorf("resolve the current directory: %w", err)
		}
		if !explicit {
			root, err := canonicalFilesystemPath(cwd)
			return workspaceTarget{root: root}, err
		}
		// Resolve symlinks before interpreting any following parent component.
		path = cwd + string(filepath.Separator) + path
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return workspaceTarget{}, explicitTargetRefusal()
		}
		return workspaceTarget{}, fmt.Errorf("resolve the workspace target: %w", err)
	}
	if err := requireCheckoutEntry(root, explicitTargetRefusal()); err != nil {
		return workspaceTarget{}, err
	}
	return workspaceTarget{root: root, explicit: true}, nil
}

func explicitTargetRefusal() error {
	return &wordedError{message: "the selected path is not an exact worktree root with the required configuration", sentinel: errNotWorkspace}
}

func requireCheckoutEntry(root string, absent error) error {
	if _, err := os.Lstat(filepath.Join(root, ".git")); err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return absent
		}
		return fmt.Errorf("read checkout Git entry: %w", err)
	}
	return nil
}

// discoverWorkspace resolves the governing config root without opening a
// registry or clone. Callers load the config before resolving Git dirs when
// config errors take precedence. Only a listed worktree root can borrow the
// main checkout's config (M6).
func discoverWorkspace(ctx context.Context, target workspaceTarget, run discoveryGit, mode discoveryMode) (workspaceLocation, error) {
	loc := workspaceLocation{workspaceTarget: target, configRoot: target.root}
	if target.explicit || mode == localWorktree {
		if err := requireExactWorktree(ctx, target, run); err != nil {
			return workspaceLocation{}, err
		}
	}
	if mode == localWorktree {
		return loc, nil
	}
	if found, err := hasConfig(target.root); found || err != nil {
		return loc, err
	}
	if mode == strictInspection && !target.explicit {
		if err := requireCheckoutEntry(target.root, errNotWorkspace); err != nil {
			return workspaceLocation{}, err
		}
	}
	worktrees, err := worktreeRoots(ctx, run)
	if err != nil {
		if mode == strictInspection {
			return workspaceLocation{}, fmt.Errorf("locate workspace configuration: %w", err)
		}
		if mode == managedWorkspace && !target.explicit {
			return workspaceLocation{}, errNotWorkspace
		}
		return workspaceLocation{}, fmt.Errorf("list git worktrees: %w", err)
	}
	absent := errNotWorkspace
	if target.explicit {
		absent = explicitTargetRefusal()
	}
	if len(worktrees) == 0 || sameFilesystemPath(worktrees[0], target.root) {
		return workspaceLocation{}, absent
	}
	for _, root := range worktrees[1:] {
		if sameFilesystemPath(root, target.root) {
			main, err := canonicalFilesystemPath(worktrees[0])
			if err != nil {
				return workspaceLocation{}, err
			}
			if found, err := hasConfig(main); err != nil {
				return workspaceLocation{}, err
			} else if found {
				loc.configRoot = main
				return loc, nil
			}
			break
		}
	}
	return workspaceLocation{}, absent
}

func requireExactWorktree(ctx context.Context, target workspaceTarget, run discoveryGit) error {
	if target.explicit {
		bare, err := gitPathOutput(ctx, run, "--is-bare-repository")
		if err != nil {
			return fmt.Errorf("check whether the Git repository is bare: %w", err)
		}
		switch bare {
		case "true":
			return explicitTargetRefusal()
		case "false":
		default:
			return fmt.Errorf("unexpected Git bare repository result %q", bare)
		}
	}
	top, err := gitPathOutput(ctx, run, "--show-toplevel")
	if err != nil {
		if target.explicit {
			return fmt.Errorf("resolve the Git worktree root: %w", err)
		}
		return fmt.Errorf("%s is not inside a git repository; run 'git init' first", target.root)
	}
	if !sameFilesystemPath(top, target.root) {
		if target.explicit {
			return explicitTargetRefusal()
		}
		return fmt.Errorf("a sanho workspace must be initialized at the repository root (%s), not at %s", top, target.root)
	}
	return nil
}

func hasConfig(dir string) (bool, error) {
	switch _, err := os.Stat(filepath.Join(dir, wsstate.ConfigFileName)); {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("read %s: %w", wsstate.ConfigFileName, err)
	}
}

func (loc workspaceLocation) loadConfig() (wsstate.Config, error) {
	cfg, err := wsstate.LoadConfig(loc.configRoot)
	if loc.explicit && errors.Is(err, os.ErrNotExist) {
		return cfg, explicitTargetRefusal()
	}
	if err == nil {
		cfg.ApplyDefaults()
	}
	return cfg, err
}

func (loc workspaceLocation) legacyError() error {
	if loc.explicit {
		return &wordedError{message: "the selected workspace uses the v0.1 layout", sentinel: errV1Workspace}
	}
	return errV1Workspace
}

// Git lists the main worktree first. The first field of each record is
// "worktree <path>" and a blank NUL field separates records.
func worktreeRoots(ctx context.Context, run discoveryGit) ([]string, error) {
	result, err := run.Run(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	return parseWorktreeRoots(result.Stdout), nil
}

func parseWorktreeRoots(stdout []byte) []string {
	var roots []string
	for record := range strings.SplitSeq(string(stdout), "\x00\x00") {
		field, _, _ := strings.Cut(record, "\x00")
		if root, ok := strings.CutPrefix(field, "worktree "); ok {
			roots = append(roots, root)
		}
	}
	return roots
}

func gitPathOutput(ctx context.Context, run discoveryGit, flag string) (string, error) {
	result, err := run.Run(ctx, "rev-parse", flag)
	if err != nil {
		return "", err
	}
	value := strings.TrimSuffix(string(result.Stdout), "\n")
	if value == "" {
		return "", fmt.Errorf("git rev-parse %s returned no value", flag)
	}
	return value, nil
}

func (loc *workspaceLocation) readGitDirs(ctx context.Context, run discoveryGit, shared bool) error {
	private, err := gitPathOutput(ctx, run, "--absolute-git-dir")
	if err != nil {
		if !shared {
			return fmt.Errorf("resolve the worktree Git directory: %w", err)
		}
		return fmt.Errorf("%s is not inside a git repository: %w", loc.root, err)
	}
	loc.gitDir, err = canonicalFilesystemPath(private)
	if err != nil || !shared {
		return err
	}
	common, err := gitPathOutput(ctx, run, "--git-common-dir")
	if err != nil {
		return fmt.Errorf("resolve the git common directory of %s: %w", loc.root, err)
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(loc.root, common)
	}
	loc.commonDir, err = canonicalFilesystemPath(common)
	return err
}
