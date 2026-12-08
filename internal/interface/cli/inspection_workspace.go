package cli

import (
	"context"

	"github.com/irootkernel/sanho/internal/infra/appgit"
	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/usecase/docsync"
)

type inspectionWorkspace struct {
	repo   docsync.CompletionReader
	gitDir string
}

// Inspection establishes its Git policy before discovery, including discovery
// of a linked worktree's configuration. It needs no home, registry or clone.
func openInspectionWorkspace(ctx context.Context) (*inspectionWorkspace, error) {
	target, err := resolveWorkspaceTarget(ctx)
	if err != nil {
		return nil, err
	}
	run, err := gitx.NewInspection(ctx, target.root)
	if err != nil {
		return nil, err
	}
	loc, err := discoverWorkspace(ctx, target, run, strictInspection)
	if err != nil {
		return nil, err
	}
	cfg, err := loc.loadConfig()
	if err != nil {
		return nil, err
	}
	if cfg.SchemaVersion == 1 {
		return nil, loc.legacyError()
	}
	if err := loc.readGitDirs(ctx, run, false); err != nil {
		return nil, err
	}
	repo, err := appgit.NewInspection(ctx, loc.root, cfg.DocsDir)
	if err != nil {
		return nil, err
	}
	return &inspectionWorkspace{gitDir: loc.gitDir, repo: repo}, nil
}
