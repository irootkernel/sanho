package provenance

import "strings"

// CommitRecordSeparator terminates each commit record emitted by
// `git log --format=%H%n%B%x00`.
const CommitRecordSeparator = "\x00"

// trailerKeys are the keys ParseCommitTrailerLog accepts, in priority order.
var trailerKeys = []string{
	TrailerBase,
	TrailerBaseTree,
	LegacyTrailerVersion,
}

// ParseCommitTrailerLog turns NUL-terminated `git log --format=%H%n%B%x00`
// output into one CommitTrailers per commit, newest first.
//
// The parse is deliberately simple: a trailer is a line that starts with
// one of the three keys followed by a colon. Git's own trailer rules are
// richer (block detection, folding, separators), but a stricter parser
// would reject trailers that a looser one accepts, and these values are
// a recovery source rather than a gate input (the provenance contract) —
// reading one that git would not call a trailer is harmless, while missing
// one that git would costs a recoverable base.
func ParseCommitTrailerLog(out string) []CommitTrailers {
	var commits []CommitTrailers

	for _, record := range strings.Split(out, CommitRecordSeparator) {
		record = strings.TrimLeft(record, "\n")
		if strings.TrimSpace(record) == "" {
			continue
		}
		header, body, _ := strings.Cut(record, "\n")

		commit := CommitTrailers{
			Commit: strings.TrimSpace(header),
			Values: map[string][]string{},
		}
		for _, line := range strings.Split(body, "\n") {
			line = strings.TrimRight(line, "\r")
			for _, key := range trailerKeys {
				value, ok := strings.CutPrefix(line, key+":")
				if !ok {
					continue
				}
				commit.Values[key] = append(commit.Values[key], strings.TrimSpace(value))
				break
			}
		}
		commits = append(commits, commit)
	}
	return commits
}
