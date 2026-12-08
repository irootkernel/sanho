package gitx

import (
	"context"
	"fmt"
	"strings"
)

// EffectiveConfig returns the last effective value of each Git config key.
func (r *Runner) EffectiveConfig(ctx context.Context) (map[string]string, error) {
	res, err := r.Run(ctx, "config", "--null", "--list", "--includes")
	if err != nil {
		return nil, err
	}
	config := make(map[string]string)
	for record := range strings.SplitSeq(string(res.Stdout), "\x00") {
		if record != "" {
			key, value, _ := strings.Cut(record, "\n")
			config[key] = value
		}
	}
	return config, nil
}

// AttributeValues asks Git to resolve an attribute for NUL-delimited paths.
// A nonempty source selects a tree instead of the current index/worktree.
func (r *Runner) AttributeValues(ctx context.Context, attribute, source, paths string) ([]string, error) {
	if paths == "" {
		return nil, nil
	}
	args := []string{"check-attr", "-z", "--stdin"}
	if source != "" {
		args = append(args, "--source="+source)
	}
	res, err := r.RunWithStdin(ctx, strings.NewReader(paths), append(args, attribute)...)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(res.Stdout), "\x00")
	if fields[len(fields)-1] != "" || len(fields)-1 != 3*strings.Count(paths, "\x00") {
		return nil, fmt.Errorf("git check-attr returned an incomplete %s result", attribute)
	}
	values := make([]string, 0, (len(fields)-1)/3)
	for i := 1; i < len(fields)-1; i += 3 {
		if fields[i] != attribute {
			return nil, fmt.Errorf("git check-attr returned an unexpected attribute %q", fields[i])
		}
		values = append(values, fields[i+1])
	}
	return values, nil
}
