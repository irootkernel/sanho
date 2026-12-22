package appgit_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/irootkernel/sanho/internal/domain/markers"
)

func TestDeployScanDocsBlobsForMarkersFailsOnOversizedBlob(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	oversized := make([]byte, markers.MaxScanSize+1)
	for i := range oversized {
		oversized[i] = 'x'
	}
	writeFile(t, dir, "docs/huge.md", oversized)
	head := commitAll(t, dir, "docs: huge")

	_, err := newRepoHandle(t, dir).ScanDocsBlobsAgainst(context.Background(), "", head)
	if !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("error = %v, want it to wrap markers.ErrTooLarge", err)
	}
	if !strings.Contains(err.Error(), "docs/huge.md") {
		t.Fatalf("error = %v, want it to name the offending file", err)
	}
}

func TestDeployScanStagedDocsForMarkersErrorsOnOversizedBlob(t *testing.T) {
	t.Parallel()
	dir, _ := newRepoWithDocs(t)
	repo := newRepoHandle(t, dir)
	oversized := strings.Repeat("a", int(markers.MaxScanSize)+1)
	writeFile(t, dir, "docs/big.md", []byte(oversized))
	gitRun(t, dir, "add", "-A", "--", "docs")

	_, err := repo.ScanStagedDocsForMarkers(context.Background())
	if !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("ScanStagedDocsForMarkers() error = %v, want markers.ErrTooLarge", err)
	}
	if !strings.Contains(err.Error(), "docs/big.md") {
		t.Fatalf("ScanStagedDocsForMarkers() error = %v, want it to name docs/big.md", err)
	}
}

func TestDeployScanWorktreeDocsForMarkersErrorsOnOversizedFile(t *testing.T) {
	t.Parallel()
	dir := newRepo(t)
	oversized := make([]byte, markers.MaxScanSize+1)
	for i := range oversized {
		oversized[i] = 'x'
	}
	writeFile(t, dir, "docs/huge.md", oversized)

	_, err := newRepoHandle(t, dir).ScanWorktreeDocsForMarkers(context.Background())
	if !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("error = %v, want it to wrap markers.ErrTooLarge", err)
	}
	if !strings.Contains(err.Error(), "docs/huge.md") {
		t.Fatalf("error = %v, want it to name the offending file", err)
	}
}

func TestDeployOversizedBinaryDocsAreSkipped(t *testing.T) {
	t.Parallel()
	dir, _ := newRepoWithDocs(t)
	repo := newRepoHandle(t, dir)

	blob := make([]byte, markers.MaxScanSize+4096)
	blob[10] = 0
	for i := range blob {
		if i != 10 {
			blob[i] = 'x'
		}
	}
	writeFile(t, dir, "docs/asset.bin", blob)
	tip := commitAll(t, dir, "docs: add a large binary asset")

	conflicted, err := repo.ScanDocsBlobsAgainst(context.Background(), "", tip)
	if err != nil {
		t.Fatalf("a large BINARY doc must not fail the scan: %v", err)
	}
	if len(conflicted) != 0 {
		t.Fatalf("conflicted = %v, want none", conflicted)
	}
}

func TestDeployOversizedTextDocsStillFailClosed(t *testing.T) {
	t.Parallel()
	dir, _ := newRepoWithDocs(t)
	repo := newRepoHandle(t, dir)

	writeFile(t, dir, "docs/huge.md", []byte(strings.Repeat("a", markers.MaxScanSize+1)))
	tip := commitAll(t, dir, "docs: add a huge text file")

	_, err := repo.ScanDocsBlobsAgainst(context.Background(), "", tip)
	if !errors.Is(err, markers.ErrTooLarge) {
		t.Fatalf("error = %v, want markers.ErrTooLarge", err)
	}
	if !strings.Contains(err.Error(), "docs/huge.md") {
		t.Errorf("error = %v, want it to name the file", err)
	}
}
