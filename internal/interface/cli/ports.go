package cli

// Workspace discovery and port wiring — the one place adapters are
// built (docs/architecture.md "Package boundaries").
//
// Sanho operates on the selected worktree root. Most commands require its
// own configuration or the main checkout's configuration when borrowing.
//
// The adapters below exist here rather than in a use case because the
// architecture gate forbids a usecase package from importing infra and
// an infra package from importing usecase. interface/cli may see both,
// so it is where canonical.Link, appgit.Repo, wsstate and registry are
// bound to the declared ports.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"

	"github.com/irootkernel/sanho/internal/domain/provenance"
	"github.com/irootkernel/sanho/internal/infra/appgit"
	"github.com/irootkernel/sanho/internal/infra/canonical"
	"github.com/irootkernel/sanho/internal/infra/gitx"
	"github.com/irootkernel/sanho/internal/infra/registry"
	"github.com/irootkernel/sanho/internal/infra/wsstate"
	"github.com/irootkernel/sanho/internal/usecase/docsync"
)

// defaultHomeDirName is the sanho home directory name under the user's
// home directory when SANHO_HOME is not set.
const defaultHomeDirName = ".sanho"

// errV1Workspace is the legacy-workspace contract pre-migration degradation signal: the
// workspace is a v0.1 one, and only `sanho migrate` can act on it.
var errV1Workspace = errors.New(msgMigrateRequired)

// errNotWorkspace is raised when a command cannot locate a managed workspace.
var errNotWorkspace = errors.New(msgNotInWorkspace)

// workspace binds the adapters for one resolved managed checkout.
type workspace struct {
	workspaceLocation
	config         wsstate.Config
	repo           *appgit.Repo
	observationGit *gitx.Runner
	env            Env
	// homeDir is the sanho home (~/.sanho unless SANHO_HOME).
	homeDir string
}

func newGitRunner(ctx context.Context, dir string, opts ...gitx.Option) *gitx.Runner {
	env := envFromContext(ctx)
	if env.Environ != nil {
		all := make([]gitx.Option, 0, len(opts)+1)
		all = append(all, gitx.WithBaseEnv(env.Environ()))
		all = append(all, opts...)
		opts = all
	}
	return gitx.New(dir, opts...)
}

func newInspectionRunner(ctx context.Context, dir string, opts ...gitx.Option) (*gitx.Runner, error) {
	env := envFromContext(ctx)
	if env.Environ != nil {
		all := make([]gitx.Option, 0, len(opts)+1)
		all = append(all, gitx.WithBaseEnv(env.Environ()))
		all = append(all, opts...)
		opts = all
	}
	return gitx.NewInspection(ctx, dir, opts...)
}

func newAppRepo(ctx context.Context, workDir, docsDir string, run *gitx.Runner) *appgit.Repo {
	if run == nil {
		run = newGitRunner(ctx, workDir)
	}
	return appgit.New(workDir, docsDir, run).WithExecutable(envFromContext(ctx).Executable)
}

func newObservationAppRepo(ctx context.Context, workDir, docsDir string, run *gitx.Runner) *appgit.Repo {
	return appgit.NewObservation(workDir, docsDir, run).WithExecutable(envFromContext(ctx).Executable)
}

func newInspectionAppRepo(ctx context.Context, workDir, docsDir string) (*appgit.Repo, error) {
	var opts []gitx.Option
	env := envFromContext(ctx)
	if env.Environ != nil {
		opts = append(opts, gitx.WithBaseEnv(env.Environ()))
	}
	repo, err := appgit.NewInspection(ctx, workDir, docsDir, opts...)
	if err != nil {
		return nil, err
	}
	return repo.WithExecutable(env.Executable), nil
}

func openCanonicalStore(ctx context.Context, commonDir, url string, observation *gitx.Runner) (*canonical.Store, error) {
	opts := envFromContext(ctx).canonicalOptions()
	if observation != nil {
		return canonical.OpenObservationWithOptions(commonDir, url, observation, opts)
	}
	return canonical.OpenWithOptions(commonDir, url, opts)
}

func ensureCanonicalStore(ctx context.Context, commonDir, url string) (*canonical.Store, error) {
	return canonical.EnsureWithOptions(ctx, commonDir, url, envFromContext(ctx).canonicalOptions())
}

func mergeCanonicalTree(ctx context.Context, repoDir, baseTree, oursTree, theirsTree string) (canonical.MergeResult, error) {
	return canonical.MergeTreeWithOptions(ctx, repoDir, baseTree, oursTree, theirsTree, envFromContext(ctx).canonicalOptions())
}

// openWorkspace resolves the selected managed workspace.
//
// A v0.1 config is not an error here — LoadConfig reports it as
// SchemaVersion 1 and this returns errV1Workspace, which each entry
// point routes according to the legacy-workspace contract: hooks degrade, commands refuse, and
// `sanho migrate` proceeds.
func openWorkspace(ctx context.Context) (*workspace, error) {
	return openWorkspaceWithPolicy(ctx, false)
}

func openObservationWorkspace(ctx context.Context) (*workspace, error) {
	return openWorkspaceWithPolicy(ctx, true)
}

func openWorkspaceWithPolicy(ctx context.Context, observe bool) (*workspace, error) {
	target, err := resolveWorkspaceTarget(ctx)
	if err != nil {
		return nil, err
	}
	if !target.explicit {
		found, err := hasConfig(target.root)
		if err != nil {
			return nil, err
		}
		if !found {
			if err := requireCheckoutEntry(target.root, errNotWorkspace); err != nil {
				return nil, err
			}
		}
	}
	var run *gitx.Runner
	if observe {
		run, err = newInspectionRunner(ctx, target.root)
		if err != nil {
			return nil, err
		}
	} else {
		run = newGitRunner(ctx, target.root)
	}
	loc, err := discoverWorkspace(ctx, target, run, managedWorkspace)
	if err != nil {
		return nil, err
	}
	cfg, err := loc.loadConfig()
	if err != nil {
		if errors.Is(err, wsstate.ErrConfigCorrupt) {
			return &workspace{workspaceLocation: loc, env: envFromContext(ctx)}, err
		}
		return nil, err
	}
	if err := loc.readGitDirs(ctx, run, true); err != nil {
		return nil, err
	}
	if observe {
		return bindWorkspaceWithPolicy(ctx, loc, cfg, run)
	}
	return bindWorkspace(ctx, loc, cfg)
}

func bindWorkspace(ctx context.Context, loc workspaceLocation, cfg wsstate.Config) (*workspace, error) {
	return bindWorkspaceWithPolicy(ctx, loc, cfg, nil)
}

func bindWorkspaceWithPolicy(ctx context.Context, loc workspaceLocation, cfg wsstate.Config, observation *gitx.Runner) (*workspace, error) {
	ws := &workspace{workspaceLocation: loc, config: cfg, observationGit: observation, env: envFromContext(ctx)}
	var err error
	if ws.homeDir, err = resolveHome(ctx); err != nil {
		return nil, err
	}
	hooks, err := workspaceHookConfig(cfg)
	if err != nil {
		return ws, err
	}
	if observation != nil {
		ws.repo = newObservationAppRepo(ctx, loc.root, cfg.DocsDir, observation)
	} else {
		run := newGitRunner(ctx, loc.root)
		if !loc.explicit {
			// Hooks still read the index inherited from a partial commit.
			run = run.WithOptions(gitx.WithInheritedIndexFile())
		}
		ws.repo = newAppRepo(ctx, loc.root, cfg.DocsDir, run).WithHooks(hooks)
	}

	if cfg.SchemaVersion == 1 {
		return ws, loc.legacyError()
	}
	return ws, nil
}

func workspaceHookConfig(cfg wsstate.Config) (appgit.HookConfig, error) {
	mode := appgit.HookMode(cfg.HookMode)
	switch mode {
	case appgit.HookModeDefault:
		if cfg.HookDir != "" {
			return appgit.HookConfig{}, fmt.Errorf("%w: hook_dir requires hook_mode", wsstate.ErrConfigCorrupt)
		}
	case appgit.HookModeCustom, appgit.HookModeHusky:
		if cfg.HookDir == "" {
			return appgit.HookConfig{}, fmt.Errorf("%w: hook_mode %q requires hook_dir", wsstate.ErrConfigCorrupt, cfg.HookMode)
		}
	default:
		return appgit.HookConfig{}, fmt.Errorf("%w: unknown hook_mode %q", wsstate.ErrConfigCorrupt, cfg.HookMode)
	}
	return appgit.HookConfig{Mode: mode, Dir: cfg.HookDir}, nil
}

// canonicalFilesystemPath returns the stable identity used for workspace
// roots. Abs is required; EvalSymlinks is best effort so callers can still
// name a path whose final component disappeared between discovery and use.
func canonicalFilesystemPath(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real), nil
	}
	return abs, nil
}

// sameFilesystemPath compares existing absolute paths by their real path.
// Registry paths are absolute by contract; refusing relative values avoids
// interpreting corrupt observational state relative to the caller's cwd.
func sameFilesystemPath(left, right string) bool {
	if !filepath.IsAbs(left) || !filepath.IsAbs(right) {
		return false
	}
	leftCanonical, leftErr := canonicalFilesystemPath(left)
	rightCanonical, rightErr := canonicalFilesystemPath(right)
	return leftErr == nil && rightErr == nil && leftCanonical == rightCanonical
}

// resolveHome resolves the sanho home: SANHO_HOME when set (must be an
// absolute path), else "~/.sanho". This is the one thing the CLI ever
// needed from the retired internal/config package (docs/architecture.md "Package boundaries"); it
// is inlined here now that the package's only other caller, the daemon,
// is gone.
func resolveHome(ctx context.Context) (string, error) {
	env := envFromContext(ctx)
	home, _ := env.lookupEnv("SANHO_HOME")
	if home == "" {
		userHome, err := env.userHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve user home: %w", err)
		}
		home = filepath.Join(userHome, defaultHomeDirName)
	}
	if !filepath.IsAbs(home) {
		return "", errors.New("SANHO_HOME must be an absolute path")
	}
	return filepath.Clean(home), nil
}

// openRegistry opens the cross-workspace registry under the sanho home.
func openRegistry(ctx context.Context) (*registry.File, error) {
	home, err := resolveHome(ctx)
	if err != nil {
		return nil, err
	}
	return registry.OpenWithOptions(home, envFromContext(ctx).registryOptions())
}

// cloneDir is where this workspace's private canonical clone lives.
func (w *workspace) cloneDir() string { return canonical.CloneDir(w.commonDir) }

// openCanonical opens the existing private clone. It never creates one
// and never touches the network, which is what makes it the right call
// for read paths and for the commit hook (the commit-hook contract: "canonical.Open, not
// Ensure").
func (w *workspace) openCanonical() (*canonical.Store, error) {
	opts := w.env.canonicalOptions()
	if w.observationGit != nil {
		return canonical.OpenObservationWithOptions(w.commonDir, w.config.DocsRepoURL, w.observationGit, opts)
	}
	return canonical.OpenWithOptions(w.commonDir, w.config.DocsRepoURL, opts)
}

// ensureCanonical opens the clone, creating and fetching it when absent.
// Write paths use it; it requires the network on first call.
func (w *workspace) ensureCanonical(ctx context.Context) (*canonical.Store, error) {
	return ensureCanonicalStore(ctx, w.commonDir, w.config.DocsRepoURL)
}

// link binds a store to this application repository.
func (w *workspace) link(store *canonical.Store) *canonical.Link {
	return canonical.NewLink(store, w.gitDir)
}

// registryKey is the `<project>:<abs-path>` key of the state contract, which is also
// the workspace id stamped into canonical commit bodies (the publication contract).
//
// It keys on configRoot, so every linked worktree of one checkout maps
// to the one registry row the user set up — the registry answers "which
// checkouts of this project exist", and five worktrees of one clone are
// one checkout by that question's own standard (F-H3).
func (w *workspace) registryKey() string { return registryKey(w.config.Project, w.configRoot) }

func registryKey(project, root string) string { return project + ":" + root }

// --- StatePort --------------------------------------------------------

// statePort adapts wsstate to the StatePort every use case declares.
// The two halves live in different places on purpose: the base file is a
// workspace-root file the user can see and a rollback can restore, while
// the sync note is `.git/`-private because it describes an in-flight
// operation, not a fact about the checkout.
// ws is what makes the base write guarded: the guard has to read the
// docs worktree, the tip's provenance and (sometimes) the canonical
// clone before it will record anything, and all three hang off the
// workspace. See basewrite.go.
type statePort struct {
	workDir, gitDir string
	ws              *workspace
}

func (s statePort) LoadBase() (provenance.Base, bool, error) { return wsstate.LoadBase(s.workDir) }

// SaveBase records a base through the state contract guard. Every path in the
// codebase that records one arrives here; nothing calls wsstate.SaveBase
// directly, and `internal/architecture` fails the build if anything
// starts to.
func (s statePort) SaveBase(ctx context.Context, base provenance.Base) error {
	return s.writeBase(ctx, base, nil)
}

// SaveSyncTargetBase records the base a `sanho sync --continue` adopts,
// offering the sync's entry head as the guard's evidence. See the
// warrant list in basewrite.go for why that one write needs evidence a
// tree comparison cannot supply.
func (s statePort) SaveSyncTargetBase(ctx context.Context, base provenance.Base, entryHead string) error {
	return s.writeBase(ctx, base, &syncCompletion{entryHead: entryHead})
}

func (s statePort) ClearBase() error { return wsstate.ClearBase(s.workDir) }

// LoadSyncNote adapts the wsstate note to the use-case one, and
// translates the corrupt-file case across the layer boundary.
//
// A use case may not import infra, so wsstate.ErrSyncNoteCorrupt cannot
// travel as itself; this is the one place that sees both sides, so it
// re-raises the condition as docsync.ErrSyncNoteCorrupt with the file
// detail attached. exists stays true: a note that cannot be parsed is
// still a note, and `sanho sync --abort` must be able to clear it.
func (s statePort) LoadSyncNote() (docsync.SyncNote, bool, error) {
	note, ok, err := wsstate.LoadSyncNote(s.gitDir)
	return adaptSyncNote(note, ok, err)
}

func adaptSyncNote(note wsstate.SyncNote, ok bool, err error) (docsync.SyncNote, bool, error) {
	switch {
	case errors.Is(err, wsstate.ErrSyncNoteCorrupt):
		return docsync.SyncNote{}, true, fmt.Errorf("%w: %s",
			docsync.ErrSyncNoteCorrupt, errDetail(err, wsstate.ErrSyncNoteCorrupt))
	case err != nil || !ok:
		return docsync.SyncNote{}, false, err
	}
	return docsync.SyncNote{
		PrevBase:            note.PrevBase,
		Target:              note.Target,
		EntryHead:           note.EntryHead,
		EntryDocsTree:       note.EntryDocsTree,
		MergedTree:          note.MergedTree,
		Conflicts:           note.Conflicts,
		PreDatesEntryRecord: note.PreDatesEntryRecord(),
	}, true, nil
}

func (s statePort) SaveSyncNote(note docsync.SyncNote) error {
	var env Env
	if s.ws != nil {
		env = s.ws.env
	}
	return wsstate.SaveSyncNote(s.gitDir, wsstate.SyncNote{
		PrevBase:      note.PrevBase,
		Target:        note.Target,
		StartedAt:     env.now().UTC(),
		EntryHead:     note.EntryHead,
		EntryDocsTree: note.EntryDocsTree,
		MergedTree:    note.MergedTree,
		Conflicts:     note.Conflicts,
	})
}

func (s statePort) ClearSyncNote() error { return wsstate.ClearSyncNote(s.gitDir) }

// SyncInProgress is publication's slice of the same state, and it
// answers on existence alone: a note that cannot be parsed still means a
// sync owns the docs worktree, so publication must still refuse. The
// reason it cannot be read is the CLI's to report, from the richer
// LoadSyncNote above.
func (s statePort) SyncInProgress() (bool, error) {
	_, ok, err := wsstate.LoadSyncNote(s.gitDir)
	if errors.Is(err, wsstate.ErrSyncNoteCorrupt) {
		return true, nil
	}
	return ok, err
}

func (w *workspace) statePort() statePort {
	return statePort{workDir: w.root, gitDir: w.gitDir, ws: w}
}

// --- AppRepoPort ------------------------------------------------------

// appPort adapts appgit.Repo to the app-repository ports.
//
// Everything but the merge is appgit's own. MergeDocs is composed here
// because it is the one operation spanning both infra packages:
// canonical.MergeTree is told to run in the *app worktree*, which is
// where the synchronization contract puts the sync merge and where all three trees live once
// canonical objects have been imported. Conflict paths come out of the
// merge relative to the docs root, so they are prefixed with the docs
// directory — the port contract is repository-relative paths, matching
// the marker scanners and the guidance contract's `docs/api.md` rendering.
type appPort struct{ *appgit.Repo }

// NewestDocsBase is the pushed tip's own account of where its docs came
// from: the newest provenance trailer reachable from it (the hook contract's scan,
// applied to a tip rather than to HEAD). Publication's fast-forward gate
// is the caller.
func (a appPort) NewestDocsBase(ctx context.Context, tip string) (provenance.Base, bool, error) {
	commits, err := a.CommitTrailers(ctx, tip, deriveScanDepth)
	if err != nil {
		return provenance.Base{}, false, err
	}
	base, ok := provenance.SelectBase(commits)
	return base, ok, nil
}

func (a appPort) MergeDocs(ctx context.Context, baseTree, oursTree, theirsTree string) (string, []string, bool, error) {
	result, err := mergeCanonicalTree(ctx, a.WorkDir(), baseTree, oursTree, theirsTree)
	if err != nil {
		return "", nil, false, err
	}
	return result.Tree, prefixDocsPaths(a.DocsDir(), result.Conflicts), result.Clean, nil
}

func prefixDocsPaths(docsDir string, names []string) []string {
	prefixed := make([]string, 0, len(names))
	for _, name := range names {
		prefixed = append(prefixed, path.Join(docsDir, name))
	}
	return prefixed
}

func (w *workspace) appPort() appPort { return appPort{Repo: w.repo} }
