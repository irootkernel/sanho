package canonical

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/irootkernel/sanho/internal/domain/markers"
)

func TestDeployMergeTreeIsSerializedWithinOneRepository(t *testing.T) {
	t.Parallel()
	const iterations = 20

	factory := newTreeFactory(t)
	ctx := context.Background()

	base := factory.tree(t, map[string]entry{"a.md": text("base\n")})
	oursA := factory.tree(t, map[string]entry{"a.md": text("base\n"), "alpha.md": text("alpha\n")})
	theirsA := factory.tree(t, map[string]entry{"a.md": text("base\n"), "one.md": text("one\n")})
	oursB := factory.tree(t, map[string]entry{"a.md": text("base\n"), "bravo.md": text("bravo\n")})
	theirsB := factory.tree(t, map[string]entry{"a.md": text("base\n"), "two.md": text("two\n")})

	wantA := mustMerge(t, ctx, factory.dir, base, oursA, theirsA)
	wantB := mustMerge(t, ctx, factory.dir, base, oursB, theirsB)
	if wantA == wantB {
		t.Fatal("the two merges must produce distinguishable trees for this test to mean anything")
	}

	for i := 0; i < iterations; i++ {
		var wg sync.WaitGroup
		var gotA, gotB string
		var errA, errB error

		wg.Add(2)
		go func() {
			defer wg.Done()
			var res MergeResult
			res, errA = MergeTree(ctx, factory.dir, base, oursA, theirsA)
			gotA = res.Tree
		}()
		go func() {
			defer wg.Done()
			var res MergeResult
			res, errB = MergeTree(ctx, factory.dir, base, oursB, theirsB)
			gotB = res.Tree
		}()
		wg.Wait()

		if errA != nil || errB != nil {
			t.Fatalf("iteration %d: merges failed: A=%v B=%v", i, errA, errB)
		}
		if gotA != wantA {
			t.Fatalf("iteration %d: merge A produced %s, want its own result %s (it read the other merge's refs)",
				i, gotA, wantA)
		}
		if gotB != wantB {
			t.Fatalf("iteration %d: merge B produced %s, want its own result %s (it read the other merge's refs)",
				i, gotB, wantB)
		}
	}
}

func TestDeployMergeTreeIsSerializedAcrossLinkedWorktrees(t *testing.T) {
	t.Parallel()
	const iterations = 20

	factory := newTreeFactory(t)
	ctx := context.Background()

	gitRun(t, factory.dir, "commit", "--quiet", "--allow-empty", "-m", "seed")
	linked := filepath.Join(t.TempDir(), "linked")
	gitRun(t, factory.dir, "worktree", "add", "--quiet", "--detach", linked)
	t.Cleanup(func() { gitRun(t, factory.dir, "worktree", "remove", "--force", linked) })

	base := factory.tree(t, map[string]entry{"a.md": text("base\n")})
	oursA := factory.tree(t, map[string]entry{"a.md": text("base\n"), "alpha.md": text("alpha\n")})
	theirsA := factory.tree(t, map[string]entry{"a.md": text("base\n"), "one.md": text("one\n")})
	oursB := factory.tree(t, map[string]entry{"a.md": text("base\n"), "bravo.md": text("bravo\n")})
	theirsB := factory.tree(t, map[string]entry{"a.md": text("base\n"), "two.md": text("two\n")})

	wantA := mustMerge(t, ctx, factory.dir, base, oursA, theirsA)
	wantB := mustMerge(t, ctx, linked, base, oursB, theirsB)
	if wantA == wantB {
		t.Fatal("the two merges must produce distinguishable trees for this test to mean anything")
	}

	for i := 0; i < iterations; i++ {
		var wg sync.WaitGroup
		var gotA, gotB string
		var errA, errB error

		wg.Add(2)
		go func() {
			defer wg.Done()
			var res MergeResult
			res, errA = MergeTree(ctx, factory.dir, base, oursA, theirsA)
			gotA = res.Tree
		}()
		go func() {
			defer wg.Done()
			var res MergeResult
			res, errB = MergeTree(ctx, linked, base, oursB, theirsB)
			gotB = res.Tree
		}()
		wg.Wait()

		for _, check := range []struct {
			label     string
			err       error
			got, want string
		}{
			{"main worktree", errA, gotA, wantA},
			{"linked worktree", errB, gotB, wantB},
		} {
			if check.err != nil {
				if strings.Contains(check.err.Error(), "another sanho process holds") {
					continue
				}
				t.Fatalf("iteration %d: %s: MergeTree: %v", i, check.label, check.err)
			}
			if check.got != check.want {
				t.Fatalf("iteration %d: %s merged into %s, want %s — two worktrees shared one ref store "+
					"and one merge read the other's inputs", i, check.label, check.got, check.want)
			}
		}
	}
}

func TestDeployEnsureNeverExposesAPartialClone(t *testing.T) {
	t.Parallel()
	origin := newOrigin(t, "main", map[string]entry{"a.md": text("a\n")})
	app := newWorkRepo(t, "app")
	gitRun(t, app, "commit", "--quiet", "--allow-empty", "-m", "seed")
	gitRun(t, app, "remote", "add", "origin", "/somewhere/the/user/owns.git")

	appGitDir := filepath.Join(app, ".git")
	cloneDir := CloneDir(appGitDir)

	started := make(chan struct{})
	done := make(chan struct{})
	var observations int
	var problems []string
	var mu sync.Mutex

	observe := func() {
		info, err := os.Stat(cloneDir)
		if err != nil || !info.IsDir() {
			return
		}
		mu.Lock()
		observations++
		if problem := describePartialClone(cloneDir); problem != "" {
			problems = append(problems, problem)
		}
		mu.Unlock()
	}

	var watcher sync.WaitGroup
	watcher.Add(1)
	go func() {
		defer watcher.Done()
		close(started)
		for {
			select {
			case <-done:
				observe()
				return
			default:
			}
			observe()
		}
	}()

	<-started
	store, err := Ensure(context.Background(), appGitDir, origin)
	close(done)
	watcher.Wait()

	if err != nil {
		t.Fatalf("Ensure: %v", err)
	}
	if store.Branch() != "main" {
		t.Fatalf("branch = %q, want main", store.Branch())
	}

	mu.Lock()
	defer mu.Unlock()
	if observations == 0 {
		t.Fatal("the watcher never saw the clone directory; the test proves nothing")
	}
	if len(problems) > 0 {
		t.Fatalf("the clone directory was observable in %d partial state(s) out of %d looks; first: %s",
			len(problems), observations, problems[0])
	}
	t.Logf("%d observations of the clone directory, all complete", observations)
}

func TestDeployEnsureAdoptsAConcurrentWinnersClone(t *testing.T) {
	t.Parallel()
	const racers = 4

	origin := newOrigin(t, "main", map[string]entry{"a.md": text("a\n")})
	app := newWorkRepo(t, "app")
	gitRun(t, app, "commit", "--quiet", "--allow-empty", "-m", "seed")
	gitRun(t, app, "remote", "add", "origin", "/somewhere/the/user/owns.git")
	appGitDir := filepath.Join(app, ".git")

	var wg sync.WaitGroup
	stores := make([]*Store, racers)
	errs := make([]error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stores[i], errs[i] = Ensure(context.Background(), appGitDir, origin)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("racer %d: Ensure: %v", i, err)
		}
		if stores[i].Branch() != "main" {
			t.Fatalf("racer %d: branch = %q, want main", i, stores[i].Branch())
		}
	}

	built := 0
	for _, store := range stores {
		if store.Fresh() {
			built++
		}
	}
	if built != 1 {
		t.Fatalf("%d of %d racers built a clone, want exactly 1", built, racers)
	}

	cloneDir := CloneDir(appGitDir)
	if err := requireOwnRepository(context.Background(), cloneDir, stores[0].readRunner()); err != nil {
		t.Fatalf("the surviving clone is not a repository of its own: %v", err)
	}
	if _, _, err := stores[0].Head(context.Background()); err != nil {
		t.Fatalf("the surviving clone has no canonical head: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(cloneDir))
	if err != nil {
		t.Fatalf("read the clone parent: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), cloneStagingPrefix) {
			t.Errorf("a staging directory survived: %s", entry.Name())
		}
	}

	if got := gitLine(t, app, "config", "--get", "remote.origin.url"); got != "/somewhere/the/user/owns.git" {
		t.Fatalf("the application repository's origin is now %q", got)
	}
}

func TestDeployReadDocumentAppliesTheSizeCapAfterSniffing(t *testing.T) {
	t.Parallel()
	oversizedText := strings.Repeat("a", int(markers.MaxScanSize)+1)
	oversizedBinary := make([]byte, markers.MaxScanSize+1)
	oversizedBinary[7] = 0

	origin := newOrigin(t, "main", map[string]entry{
		"huge.md":  text(oversizedText),
		"huge.bin": {content: oversizedBinary},
	})
	store := ensureStore(t, origin)
	ctx := context.Background()

	head, _, err := store.Head(ctx)
	if err != nil {
		t.Fatalf("Head: %v", err)
	}

	image, err := store.ReadDocument(ctx, head, "huge.bin")
	if err != nil {
		t.Fatalf("ReadDocument over oversized binary content: %v", err)
	}
	if !image.Binary || image.Content != nil {
		t.Errorf("oversized binary = %+v, want it classified binary with no content", image)
	}

	_, err = store.ReadDocument(ctx, head, "huge.md")
	if !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("ReadDocument over oversized text error = %v, want markers.ErrTooLarge", err)
	}
	var tooLarge *TooLargeError
	if !errors.As(err, &tooLarge) {
		t.Fatalf("error = %v, want a *TooLargeError the CLI can word", err)
	}
	if tooLarge.Path != "huge.md" || tooLarge.Size != int64(len(oversizedText)) {
		t.Errorf("TooLargeError = %+v, want huge.md at %d bytes", tooLarge, len(oversizedText))
	}
}
