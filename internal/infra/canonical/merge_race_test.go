package canonical

import (
	"context"
	"strings"
	"testing"
)

// TestMergeTreeRecoversFromStaleRefs: a crashed or killed merge leaves
// refs/sanho-ours behind. Refusing on it would wedge the workspace
// permanently — every later merge, sync and push would fail — so the
// first thing done under the lock is to clear the leftovers.
func TestMergeTreeRecoversFromStaleRefs(t *testing.T) {
	t.Parallel()
	factory := newTreeFactory(t)
	ctx := context.Background()

	base := factory.tree(t, map[string]entry{"a.md": text("base\n")})
	ours := factory.tree(t, map[string]entry{"a.md": text("base\n"), "ours.md": text("ours\n")})
	theirs := factory.tree(t, map[string]entry{"a.md": text("base\n"), "theirs.md": text("theirs\n")})
	want := mustMerge(t, ctx, factory.dir, base, ours, theirs)

	// Leave both temp refs pointing at unrelated content, exactly as an
	// interrupted merge would.
	stale := factory.tree(t, map[string]entry{"stale.md": text("stale\n")})
	staleCommit := gitLine(t, factory.dir, "commit-tree", stale, "-m", "stale")
	gitRun(t, factory.dir, "update-ref", refOurs, staleCommit)
	gitRun(t, factory.dir, "update-ref", refUpstream, staleCommit)

	got, err := MergeTree(ctx, factory.dir, base, ours, theirs)
	if err != nil {
		t.Fatalf("MergeTree over stale refs: %v", err)
	}
	if got.Tree != want {
		t.Fatalf("result = %s, want %s: the stale refs were reused instead of cleared", got.Tree, want)
	}

	// And it cleaned up after itself.
	for _, ref := range []string{refOurs, refUpstream} {
		if out := gitRun(t, factory.dir, "for-each-ref", "--format=%(refname)", ref); strings.TrimSpace(out) != "" {
			t.Errorf("%s survived the merge", ref)
		}
	}
}

func mustMerge(t *testing.T, ctx context.Context, dir, base, ours, theirs string) string {
	t.Helper()
	res, err := MergeTree(ctx, dir, base, ours, theirs)
	if err != nil {
		t.Fatalf("MergeTree: %v", err)
	}
	if !res.Clean {
		t.Fatalf("MergeTree reported conflicts %v; this fixture must merge cleanly", res.Conflicts)
	}
	return res.Tree
}
