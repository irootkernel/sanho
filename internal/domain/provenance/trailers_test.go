package provenance_test

import (
	"reflect"
	"testing"

	"github.com/irootkernel/sanho/internal/domain/provenance"
)

// ParseCommitTrailerLog reads `git log --format=%H%n%B%x00`. Its inputs
// are commit messages, which users write, so the cases below are the
// ones a message can produce rather than the ones a formatter would.

const (
	trailerCommitA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	trailerCommitB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	trailerBaseX   = "1111111111111111111111111111111111111111"
	trailerTreeX   = "2222222222222222222222222222222222222222"
	trailerLegacyY = "3333333333333333333333333333333333333333"
)

// trailerRecord renders one commit the way the log format does.
func trailerRecord(commit, message string) string {
	return commit + "\n" + message + provenance.CommitRecordSeparator
}

func TestParseCommitTrailersReadsBothKeys(t *testing.T) {
	t.Parallel()

	out := trailerRecord(trailerCommitA, "docs: edit\n\ndocs-base: "+trailerBaseX+"\ndocs-base-tree: "+trailerTreeX+"\n") +
		trailerRecord(trailerCommitB, "docs: older\n\ndocs-version: "+trailerLegacyY+"\n")

	commits := provenance.ParseCommitTrailerLog(out)
	if len(commits) != 2 {
		t.Fatalf("got %d commits, want 2", len(commits))
	}
	if commits[0].Commit != trailerCommitA || commits[1].Commit != trailerCommitB {
		t.Fatalf("commit OIDs = %q, %q; want %q, %q",
			commits[0].Commit, commits[1].Commit, trailerCommitA, trailerCommitB)
	}

	wantFirst := map[string][]string{
		provenance.TrailerBase:     {trailerBaseX},
		provenance.TrailerBaseTree: {trailerTreeX},
	}
	if !reflect.DeepEqual(commits[0].Values, wantFirst) {
		t.Fatalf("first commit trailers = %v, want %v", commits[0].Values, wantFirst)
	}

	wantSecond := map[string][]string{provenance.LegacyTrailerVersion: {trailerLegacyY}}
	if !reflect.DeepEqual(commits[1].Values, wantSecond) {
		t.Fatalf("second commit trailers = %v, want %v", commits[1].Values, wantSecond)
	}
}

// The newest stamped commit wins, and a docs-free commit in between does
// not hide the one behind it (the hook contract).
func TestSelectBasePicksTheNewestStampedCommit(t *testing.T) {
	t.Parallel()

	out := trailerRecord(trailerCommitA, "feat: unrelated code\n") +
		trailerRecord(trailerCommitB, "docs: edit\n\ndocs-base: "+trailerBaseX+"\ndocs-base-tree: "+trailerTreeX+"\n")

	base, ok := provenance.SelectBase(provenance.ParseCommitTrailerLog(out))
	if !ok {
		t.Fatal("SelectBase found nothing, want the stamped commit")
	}
	if base.Commit != trailerBaseX || base.Tree != trailerTreeX {
		t.Fatalf("base = %+v, want {%s %s}", base, trailerBaseX, trailerTreeX)
	}
}

// A legacy docs-version commit is adopted as a base with no tree: the
// v0.1 trailer never carried one (the provenance contract legacy coexistence).
func TestSelectBaseAdoptsALegacyTrailer(t *testing.T) {
	t.Parallel()

	out := trailerRecord(trailerCommitA, "docs: v0.1 era\n\ndocs-version: "+trailerLegacyY+"\n")

	base, ok := provenance.SelectBase(provenance.ParseCommitTrailerLog(out))
	if !ok {
		t.Fatal("SelectBase found nothing, want the legacy commit")
	}
	if base.Commit != trailerLegacyY || base.Tree != "" {
		t.Fatalf("base = %+v, want {%s <empty tree>}", base, trailerLegacyY)
	}
}

// A trailer-looking line that is not at the start of a line is not a
// trailer, so quoting one inside a message body cannot forge a base.
func TestParseCommitTrailersIgnoresIndentedAndQuotedLines(t *testing.T) {
	t.Parallel()

	out := trailerRecord(trailerCommitA, "docs: talk about trailers\n\n"+
		"We write \"docs-base: "+trailerBaseX+"\" in commit messages.\n"+
		"  docs-base: "+trailerBaseX+"\n")

	commits := provenance.ParseCommitTrailerLog(out)
	if len(commits) != 1 {
		t.Fatalf("got %d commits, want 1", len(commits))
	}
	if values := commits[0].Values[provenance.TrailerBase]; len(values) != 0 {
		t.Fatalf("trailers = %v, want none for a quoted or indented mention", values)
	}
}

func TestParseCommitTrailersHandlesEmptyOutput(t *testing.T) {
	t.Parallel()

	if commits := provenance.ParseCommitTrailerLog(""); len(commits) != 0 {
		t.Fatalf("got %d commits for empty output, want 0", len(commits))
	}
	if _, ok := provenance.SelectBase(provenance.ParseCommitTrailerLog("")); ok {
		t.Fatal("SelectBase found a base in empty output")
	}
}

// A commit message ending without a newline still parses: git emits the
// NUL immediately after the body.
func TestParseCommitTrailersHandlesAMissingTrailingNewline(t *testing.T) {
	t.Parallel()

	out := trailerCommitA + "\ndocs: edit\n\ndocs-base: " + trailerBaseX + provenance.CommitRecordSeparator

	base, ok := provenance.SelectBase(provenance.ParseCommitTrailerLog(out))
	if !ok || base.Commit != trailerBaseX {
		t.Fatalf("SelectBase = (%+v, %v), want the base %s", base, ok, trailerBaseX)
	}
}
