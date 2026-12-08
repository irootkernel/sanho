package canonical

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"github.com/irootkernel/sanho/internal/domain/publish"
	"github.com/irootkernel/sanho/internal/infra/gitx"
)

func (s *Store) fetchObservationTip(ctx context.Context, appGitDir, ref string) error {
	run := s.observationGit.WithOptions(
		gitx.WithConfig("protocol.allow=never", "protocol.file.allow=always"),
		gitx.WithEnv("GIT_ALLOW_PROTOCOL=file"),
	)
	if !filepath.IsAbs(appGitDir) {
		return fmt.Errorf("canonical: observation import requires an absolute application Git directory")
	}
	res, err := run.Run(ctx, "ls-remote", "--get-url", "--", appGitDir)
	if err != nil {
		return fmt.Errorf("canonical: resolve observation import source: %w", err)
	}
	if strings.TrimSuffix(string(res.Stdout), "\n") != appGitDir {
		return fmt.Errorf("canonical: observation import source was rewritten by Git configuration")
	}
	// The local transport starts upload-pack in the application Git directory.
	// Inspect both ends before it can run any configured pack helper.
	for _, endpoint := range []*gitx.Runner{run, run.InDir(appGitDir)} {
		config, err := endpoint.EffectiveConfig(ctx)
		if err != nil {
			return fmt.Errorf("canonical: read observation import configuration: %w", err)
		}
		for key, value := range config {
			hook := strings.HasPrefix(key, "uploadpack.") && strings.HasSuffix(key, "hook")
			uploadPack := strings.HasPrefix(key, "remote.") && strings.HasSuffix(key, ".uploadpack")
			if value != "" && (hook || uploadPack) {
				return fmt.Errorf("canonical: observation import refuses configured Git helper %s", key)
			}
		}
	}
	if _, err := run.Run(ctx, "fetch", "--no-tags", "--no-recurse-submodules", "--no-prune", "--quiet", "--", appGitDir, ref); err != nil {
		return fmt.Errorf("canonical: import %s from app repository %s: %w", ref, appGitDir, err)
	}
	return nil
}

func admitObservationMerge(ctx context.Context, run *gitx.Runner, trees ...string) error {
	config, err := run.EffectiveConfig(ctx)
	if err != nil {
		return fmt.Errorf("%w: read Git configuration: %v", publish.ErrObservationMergeRefused, err)
	}
	if _, configured := config["merge.renormalize"]; configured {
		value, err := run.Line(ctx, "config", "--type=bool", "--get", "merge.renormalize")
		if err != nil || value != "false" {
			return fmt.Errorf("%w: merge.renormalize must be disabled", publish.ErrObservationMergeRefused)
		}
	}
	drivers := make(map[string]bool)
	for key := range config {
		if rest, ok := strings.CutPrefix(key, "merge."); ok {
			if name, ok := strings.CutSuffix(rest, ".driver"); ok {
				drivers[name] = true
			}
		}
	}
	if len(drivers) == 0 {
		return nil
	}

	var paths strings.Builder
	for _, tree := range trees {
		res, err := run.Run(ctx, "ls-tree", "-r", "-z", "--name-only", tree)
		if err != nil {
			return fmt.Errorf("%w: enumerate docs paths: %v", publish.ErrObservationMergeRefused, err)
		}
		paths.Write(res.Stdout)
	}
	// Git can obtain attributes from the bare repository as well as the
	// merge inputs. Check the union of paths in each attribute context.
	for _, source := range append([]string{""}, trees...) {
		values, err := run.AttributeValues(ctx, "merge", source, paths.String())
		if err != nil {
			return fmt.Errorf("%w: resolve merge attributes: %v", publish.ErrObservationMergeRefused, err)
		}
		for _, value := range values {
			if value == "unspecified" && !drivers[value] {
				value = config["merge.default"]
			}
			if drivers[value] {
				return fmt.Errorf("%w: external driver %q applies to docs", publish.ErrObservationMergeRefused, value)
			}
		}
	}
	current, err := run.EffectiveConfig(ctx)
	if err != nil || !maps.Equal(config, current) {
		return fmt.Errorf("%w: effective Git configuration changed during admission", publish.ErrObservationMergeRefused)
	}
	return nil
}
