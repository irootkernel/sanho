package appgit

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/irootkernel/sanho/internal/infra/gitx"
)

// NewObservation binds the CLI observation runner and docs-scoped admission.
func NewObservation(workDir, docsDir string, run *gitx.Runner) *Repo {
	repo := New(workDir, docsDir, run)
	repo.observation = &inspectionPolicy{}
	return repo
}

func (r *Repo) worktreeReader(ctx context.Context, run *gitx.Runner) (*gitx.Runner, error) {
	if r.observation == nil {
		return run, r.admitWorktreeRead(ctx, run)
	}
	policy := r.observation
	policy.mu.Lock()
	defer policy.mu.Unlock()

	config, err := run.EffectiveConfig(ctx)
	if err != nil {
		return nil, err
	}
	if policy.configuration != nil && !maps.Equal(policy.configuration, config) {
		return nil, fmt.Errorf("%w: effective configuration changed during observation", gitx.ErrInspectionPolicyUnavailable)
	}
	policy.configuration = config
	paths, err := r.observationPaths(ctx, run)
	if err != nil {
		return nil, err
	}

	drivers := make(map[string]bool)
	for key, value := range config {
		if name, ok := strings.CutPrefix(key, "filter."); ok && value != "" {
			if driver, field, ok := splitFilterKey(name); ok && (field == "clean" || field == "process") {
				drivers[driver] = true
			}
		}
	}
	if len(drivers) == 0 {
		return run, nil
	}
	values, err := run.AttributeValues(ctx, "filter", "", paths)
	if err != nil {
		return nil, err
	}
	for _, value := range values {
		if drivers[value] {
			return nil, fmt.Errorf("%w: filter %q applies to docs", ErrExternalFilterConfigured, value)
		}
	}
	// Git can refresh stat information outside the pathspec. Keep those
	// filters inert, including the required bit used by git-lfs.
	var overrides []string
	for _, driver := range slices.Sorted(maps.Keys(drivers)) {
		if strings.Contains(driver, "=") {
			return nil, fmt.Errorf("%w: cannot scope filter %q", gitx.ErrInspectionPolicyUnavailable, driver)
		}
		prefix := "filter." + driver
		overrides = append(overrides, prefix+".clean=", prefix+".process=", prefix+".required=false")
	}
	return run.WithOptions(gitx.WithConfig(overrides...)), nil
}

func splitFilterKey(key string) (name, field string, ok bool) {
	i := strings.LastIndexByte(key, '.')
	if i < 0 {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}

func (r *Repo) observationPaths(ctx context.Context, run *gitx.Runner) (string, error) {
	pathspec := literalPathspec(r.docsDir)
	index, err := run.Run(ctx, "ls-files", "--stage", "-z", "--", pathspec)
	if err != nil {
		return "", err
	}
	var paths strings.Builder
	for entry := range strings.SplitSeq(string(index.Stdout), "\x00") {
		if entry == "" {
			continue
		}
		if strings.HasPrefix(entry, "160000 ") {
			return "", fmt.Errorf("%w: docs contain an indexed gitlink", gitx.ErrInspectionPolicyUnavailable)
		}
		_, name, ok := strings.Cut(entry, "\t")
		if !ok {
			return "", fmt.Errorf("git ls-files returned an invalid index entry")
		}
		paths.WriteString(name)
		paths.WriteByte(0)
	}

	docs := filepath.Join(r.workDir, filepath.FromSlash(r.docsDir))
	if _, err := os.Lstat(docs); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return "", err
		}
		if err := filepath.WalkDir(docs, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && strings.EqualFold(entry.Name(), ".git") {
				return fmt.Errorf("%w: docs contain a nested Git repository at %s", gitx.ErrInspectionPolicyUnavailable, path)
			}
			return err
		}); err != nil {
			return "", err
		}
	}
	untracked, err := run.Run(ctx, "ls-files", "--others", "--exclude-standard", "-z", "--", pathspec)
	if err != nil {
		return "", err
	}
	paths.Write(untracked.Stdout)
	return paths.String(), nil
}
