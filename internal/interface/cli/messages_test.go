package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/irootkernel/sanho/internal/usecase/publish"
)

// Message tests assert structural contracts (counts, configured docsDir,
// 12-char OIDs, ordered command tokens, rejection trailer, absence of
// forbidden tokens) rather than locking non-normative English prose.

func TestCommitWarningMatchesTemplate1(t *testing.T) {
	t.Parallel()
	got := commitBehindClean(2)
	for _, token := range []string{"2", "sanho sync"} {
		if !strings.Contains(got, token) {
			t.Errorf("commitBehindClean(2) = %q, missing token %q", got, token)
		}
	}
}

func TestCommitWarningConflictVariantSaysWhatHappensIfIgnored(t *testing.T) {
	t.Parallel()
	got := commitBehindConflicts(3, []string{"docs/api.md", "docs/schema.md"})
	for _, token := range []string{"3", "docs/api.md", "docs/schema.md", "sanho sync"} {
		if !strings.Contains(got, token) {
			t.Errorf("commitBehindConflicts = %q, missing token %q", got, token)
		}
	}
}

func TestSyncConflictMatchesTemplate2(t *testing.T) {
	t.Parallel()
	got := syncConflictMessage("docs", []string{"docs/api.md", "docs/schema.md"})
	for _, token := range []string{
		"2",
		"docs/api.md",
		"docs/schema.md",
		"git add docs/ && git commit",
		"sanho sync --continue",
		"sanho sync --abort",
	} {
		if !strings.Contains(got, token) {
			t.Errorf("syncConflictMessage =\n%s\nmissing token %q", got, token)
		}
	}
}

// The docs directory is the workspace's configured one; `docs/` is the
// default, not a hardcoded path.
func TestSyncConflictUsesTheConfiguredDocsDirectory(t *testing.T) {
	t.Parallel()
	got := syncConflictMessage("documentation", []string{"documentation/api.md"})
	if !strings.Contains(got, "git add documentation/ && git commit") {
		t.Fatalf("syncConflictMessage =\n%s\nwant it to name the configured docs directory", got)
	}
}

func TestPushRejectionMatchesTemplate3(t *testing.T) {
	t.Parallel()
	base := "67c4bbfeada37f5dda8fb79aa43216ef062cd8df"
	head := "9a41f2cbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	got := pushConflictMessage(base, head, []string{"docs/api.md", "docs/schema.md"})
	baseShort := shortOID(base)
	headShort := shortOID(head)
	for _, token := range []string{
		baseShort,
		headShort,
		"docs/api.md",
		"docs/schema.md",
		"sanho sync",
	} {
		if !strings.Contains(got, token) {
			t.Errorf("pushConflictMessage =\n%s\nmissing token %q", got, token)
		}
	}
	if strings.Index(got, baseShort) >= strings.Index(got, headShort) {
		t.Errorf("pushConflictMessage =\n%s\nwant base OID %q before head OID %q", got, baseShort, headShort)
	}
	if !strings.HasSuffix(got, msgPushRejectedTrailer) {
		t.Errorf("pushConflictMessage =\n%s\nwant suffix %q", got, msgPushRejectedTrailer)
	}
}

func TestPushRejectionWithoutFileDetailIsTheBareTemplate(t *testing.T) {
	t.Parallel()
	baseShort := shortOID(sampleBaseOID)
	headShort := shortOID(sampleHeadOID)
	got := pushConflictMessage(sampleBaseOID, sampleHeadOID, nil)
	for _, token := range []string{baseShort, headShort, "sanho sync"} {
		if !strings.Contains(got, token) {
			t.Errorf("pushConflictMessage =\n%s\nmissing token %q", got, token)
		}
	}
	if strings.Index(got, baseShort) >= strings.Index(got, headShort) {
		t.Errorf("pushConflictMessage =\n%s\nwant base OID %q before head OID %q", got, baseShort, headShort)
	}
	if !strings.HasSuffix(got, msgPushRejectedTrailer) {
		t.Errorf("pushConflictMessage =\n%s\nwant suffix %q", got, msgPushRejectedTrailer)
	}
}

func TestSyncNotCommittedNamesEveryWayOut(t *testing.T) {
	t.Parallel()
	got := syncNotCommittedMessage(sampleBaseOID, sampleHeadOID)
	for _, token := range []string{
		"sanho sync --abort",
		"sanho sync --continue",
		"67c4bbfeada3",
		"9a41f2c0e1d2",
	} {
		if !strings.Contains(got, token) {
			t.Errorf("syncNotCommittedMessage =\n%s\nwant token %q", got, token)
		}
	}
	if strings.Contains(got, "git add") {
		t.Errorf("syncNotCommittedMessage =\n%s\nnames a commit that has nothing to commit", got)
	}
}

func TestSyncNeedsContinueDistinguishesTheTwoStates(t *testing.T) {
	t.Parallel()
	committed := syncNeedsContinueMessage(sampleBaseOID, sampleHeadOID, true)
	uncommitted := syncNeedsContinueMessage(sampleBaseOID, sampleHeadOID, false)

	for _, message := range []string{committed, uncommitted} {
		for _, token := range []string{"sanho sync --continue", "sanho sync --abort", shortOID(sampleBaseOID), shortOID(sampleHeadOID)} {
			if !strings.Contains(message, token) {
				t.Errorf("message =\n%s\nwant token %q", message, token)
			}
		}
	}
	if committed == uncommitted {
		t.Errorf("committed and uncommitted renderings are identical:\n%s", committed)
	}
	if strings.Contains(committed, "no commit has changed the files it conflicted on") {
		t.Errorf("committed message states a reason it does not know:\n%s", committed)
	}
	if strings.Contains(uncommitted, "no commit has changed the files it conflicted on") {
		t.Errorf("uncommitted message states a reason it does not know:\n%s", uncommitted)
	}
}

// The conflict guidance names the resolution sequence in order: commit, then
// complete, or undo.
func TestConflictTemplateNamesTheWholeSequence(t *testing.T) {
	t.Parallel()
	got := syncConflictMessage("docs", []string{"docs/api.md"})
	commit := strings.Index(got, "git add docs/ && git commit")
	proceed := strings.Index(got, "sanho sync --continue")
	abort := strings.Index(got, "sanho sync --abort")

	switch {
	case commit < 0 || proceed < 0 || abort < 0:
		t.Fatalf("syncConflictMessage =\n%s\nwant it to name the commit, the completion and the undo", got)
	case commit > proceed:
		t.Errorf("syncConflictMessage =\n%s\nnames --continue before the commit it comes after", got)
	case proceed > abort:
		t.Errorf("syncConflictMessage =\n%s\nwant the undo listed last, as the alternative", got)
	}
	blocked := unresolvedSyncMessage("docs", []string{"docs/api.md"})
	for _, token := range []string{"git add docs/ && git commit", "sanho sync --continue", "sanho sync --abort"} {
		if !strings.Contains(blocked, token) {
			t.Errorf("unresolvedSyncMessage =\n%s\nwant token %q", blocked, token)
		}
	}
}

func TestRewrittenGuidanceOnlyNamesARunnableCommand(t *testing.T) {
	t.Parallel()
	base := "67c4bbfeada37f5dda8fb79aa43216ef062cd8df"
	anchor := "1111111111111111111111111111111111111111"

	withAnchor := pushRewrittenMessage(base, anchor)
	if !strings.Contains(withAnchor, "sanho sync --rebase-onto "+anchor) {
		t.Fatalf("message with an anchor =\n%s\nwant it to name the anchor commit", withAnchor)
	}
	if !strings.HasSuffix(withAnchor, msgPushRejectedTrailer) {
		t.Fatalf("message with an anchor =\n%s\nwant suffix %q", withAnchor, msgPushRejectedTrailer)
	}

	withoutAnchor := pushRewrittenMessage(base, "")
	for _, token := range []string{"sanho log", "sanho show <commit>", "sanho sync --rebase-onto <commit>"} {
		if !strings.Contains(withoutAnchor, token) {
			t.Fatalf("message without an anchor =\n%s\nmissing token %q", withoutAnchor, token)
		}
	}
	for _, forbidden := range []string{"git -C ", "refs/remotes/"} {
		if strings.Contains(withoutAnchor, forbidden) {
			t.Fatalf("message without an anchor =\n%s\nreaches past sanho's surface with %q", withoutAnchor, forbidden)
		}
	}
	if !strings.HasSuffix(withoutAnchor, msgPushRejectedTrailer) {
		t.Fatalf("message without an anchor =\n%s\nwant suffix %q", withoutAnchor, msgPushRejectedTrailer)
	}
}

func TestShortOIDAppliesTheHygieneWidth(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"":    "(none)",
		"abc": "abc",
		"67c4bbfeada37f5dda8fb79aa43216ef062cd8df": "67c4bbfeada3",
	}
	for input, want := range tests {
		if got := shortOID(input); got != want {
			t.Errorf("shortOID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestHumanizeAge(t *testing.T) {
	t.Parallel()
	tests := []struct {
		age  time.Duration
		want string
	}{
		{30 * time.Second, "less than a minute"},
		{time.Minute, "1 minute"},
		{90 * time.Minute, "1 hour"},
		{3 * time.Hour, "3 hours"},
		{50 * time.Hour, "2 days"},
	}
	for _, test := range tests {
		if got := humanizeAge(test.age); got != test.want {
			t.Errorf("humanizeAge(%v) = %q, want %q", test.age, got, test.want)
		}
	}
}

func TestStaleDataSuffix(t *testing.T) {
	t.Parallel()
	prefix := commitBehindClean(1)
	got := prefix + staleDataSuffix(50*time.Hour)
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("stale warning = %q, want prefix %q", got, prefix)
	}
	if !strings.Contains(got, humanizeAge(50*time.Hour)) {
		t.Fatalf("stale warning = %q, missing formatted age %q", got, humanizeAge(50*time.Hour))
	}
}

func TestMessagesAreEnglishOnly(t *testing.T) {
	t.Parallel()
	messages := []string{
		msgMigrateRequired,
		msgNotInWorkspace,
		msgSyncInProgressPush,
		msgMarkersBeforePush,
		msgCanonicalUnreachableAction,
		msgPushRejectedTrailer,
		msgCleanNeedsConfirmation,
		msgCleanSyncInProgress,
		msgInitNoProvenance,
		msgInitForceNeedsConfirmation,
		msgInitCanonicalEmpty,
		msgAlreadyMigrated,
		msgMigrateBlockedByTransaction,
		msgMigrateNeedsURL,
		neverFetchedLine,
		doctorFixHint,
		commitBehindClean(1),
		commitBehindConflicts(1, []string{"docs/a.md"}),
		commitBehindUnknown(1),
		syncConflictMessage("docs", []string{"docs/a.md"}),
		pushConflictMessage("a", "b", []string{"docs/a.md"}),
		pushSyncRequiredMessage("no_base", "a", "b"),
		pushSyncRequiredMessage(publish.ReasonUncorroboratedBase, sampleHeadOID, sampleHeadOID),
		pushMarkersMessage([]string{"docs/a.md"}),
		pushUnreachableMessage("git@host:docs.git", "connection refused"),
		pushRewrittenMessage("a", "b"),
		pushPublishedMessage("abc", "fast_forward"),
		syncedMessage("abc", "def"),
		upToDateMessage("abc"),
		upToDateMessage(""),
		pulledMessage("abc", ""),
		syncAbortedMessage(nil),
		syncCompletedMessage("abc", 0),
		syncCompletedMessage("abc", 3),
		syncContinueForeignHistoryMessage("it began at abc, and HEAD is def"),
		baseClearedMessage(),
		baseNotAdvancedMessage("the base file is read-only"),
		syncNeedsContinueMessage("a", "b", true),
		syncNeedsContinueMessage("a", "b", false),
		syncContinueBlockedMessage("markers remain"),
		syncContinueUnverifiedMessage("docs/guide.md changed even though it did not conflict"),
		baseRederivedMessage("abc"),
		stagedMarkersMessage([]string{"docs/a.md"}),
		unresolvedSyncMessage("docs", []string{"docs/a.md"}),
		syncNotCommittedMessage("a", "b"),
		syncNoteCorruptMessage("unexpected end of JSON input"),
		commitMsgStampWarning("no base"),
		staleCanonicalLine(time.Hour),
		registryLockHint("/home/u/.sanho/state.lock"),
	}
	messages = append(messages, daemonStopInstructions...)

	const allowed = "—→"
	for _, message := range messages {
		for _, r := range message {
			if r < 128 || strings.ContainsRune(allowed, r) {
				continue
			}
			t.Errorf("message %q carries non-English character %q (U+%04X)", message, r, r)
		}
	}
}

func TestAdvisedCommandsAreRealCommands(t *testing.T) {
	t.Parallel()
	known := map[string]bool{
		"sanho init": true, "sanho status": true, "sanho state": true,
		"sanho sync": true, "sanho pull": true, "sanho clean": true,
		"sanho doctor": true, "sanho project": true, "sanho hook": true,
		"sanho migrate": true, "sanho version": true,
	}

	advising := []string{
		msgMigrateRequired,
		msgNotInWorkspace,
		msgCleanNeedsConfirmation,
		msgCleanSyncInProgress,
		doctorFixHint,
		commitBehindClean(1),
		syncConflictMessage("docs", []string{"docs/a.md"}),
		pushConflictMessage("a", "b", []string{"docs/a.md"}),
		syncNotCommittedMessage("a", "b"),
		syncNeedsContinueMessage("a", "b", true),
		syncContinueBlockedMessage("markers remain"),
		syncNoteCorruptMessage("unexpected end of JSON input"),
		staleCanonicalLine(time.Hour),
		neverFetchedLine,
	}
	for _, message := range advising {
		found := false
		for command := range known {
			if strings.Contains(message, command) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("message %q advises no known sanho command", message)
		}
	}
}
