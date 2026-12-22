// Package testsupport provides stdlib-only helpers for test failure
// artifacts, hermetic Git environments, and reusable golden seed directories.
// It intentionally imports only the Go standard library (no os/exec and no
// internal/infra/* packages) so every test package can depend on it without
// import cycles or depguard violations.
package testsupport

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// ArtifactsDirEnv overrides the root directory where failure artifacts are
// written. When unset, PreserveOnFailure writes under
// <repoRoot>/tmp/test-failures/.
const ArtifactsDirEnv = "SANHO_TEST_ARTIFACTS_DIR"

const maxArtifactFileBytes = 1 << 20 // 1 MiB per copied file

var (
	quotedSecretPattern = regexp.MustCompile(
		`(?i)((?:extraheader|authorization|token|api[_-]?key|password)"?\s*[:=]\s*")[^"\r\n]*`,
	)
	singleQuotedSecretPattern = regexp.MustCompile(
		`(?i)((?:extraheader|authorization|token|api[_-]?key|password)\s*[:=]\s*')[^'\r\n]*`,
	)
	unquotedHeaderPattern = regexp.MustCompile(
		`(?i)((?:extraheader|authorization)\s*[:=]\s*)[^'"\r\n][^\r\n]*`,
	)
	unquotedSecretPattern = regexp.MustCompile(
		`(?i)((?:token|api[_-]?key|password)\s*[:=]\s*)[^'"\s,}\r\n][^\s"',}\r\n]*`,
	)
	urlCredsPattern = regexp.MustCompile(
		`(?i)(https?://)[^/@\s]+@`,
	)
	unsafeSegmentPattern = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

// FailureOptions selects the state files and diagnostic text preserved when a
// test fails. All filesystem reads are direct and ignore symlinks so no
// subprocess is spawned and nothing outside the selected directories is read.
type FailureOptions struct {
	WorkspaceDir string
	GitDir       string
	HookDirs     []string
	CommandsLog  func() string
	Summary      func() string
	PackageName  string
	ExtraFiles   map[string]string
}

// Redact replaces credential values in text before it is written to disk.
func Redact(text string) string {
	out := quotedSecretPattern.ReplaceAllString(text, `${1}[REDACTED]`)
	out = singleQuotedSecretPattern.ReplaceAllString(out, `${1}[REDACTED]`)
	out = unquotedHeaderPattern.ReplaceAllString(out, `${1}[REDACTED]`)
	out = unquotedSecretPattern.ReplaceAllString(out, `${1}[REDACTED]`)
	return urlCredsPattern.ReplaceAllString(out, `${1}[REDACTED]@`)
}

// PreserveOnFailure registers a cleanup hook that writes redacted failure
// artifacts if and only if t has failed. When t passes, no files or
// directories are created.
func PreserveOnFailure(t testing.TB, opts FailureOptions) {
	t.Helper()

	testName := t.Name()
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		dir, err := preserveFailureArtifacts(testName, opts)
		if err != nil {
			t.Logf("testsupport: preserve failure artifacts failed: %v", err)
			return
		}
		t.Logf("testsupport: failure artifacts saved to %s", dir)
	})
}

func preserveFailureArtifacts(testName string, opts FailureOptions) (string, error) {
	root := artifactRoot()
	pkgName := opts.PackageName
	if pkgName == "" {
		pkgName = defaultPackageName()
	}
	destDir := filepath.Join(root, sanitizeSegment(pkgName), sanitizeSegment(testName))
	return writeFailureBundle(destDir, testName, pkgName, opts)
}

func writeFailureBundle(destDir, testName, pkgName string, opts FailureOptions) (string, error) {
	// Clear any prior bundle for this test so reruns never mix old and new files.
	_ = os.RemoveAll(destDir)
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return "", fmt.Errorf("create artifact directory %s: %w", destDir, err)
	}

	var copied []string
	var skipped []string

	recordCopy := func(src, relDst string) {
		ok, note, err := copyRegularRedacted(src, filepath.Join(destDir, filepath.FromSlash(relDst)))
		if err != nil {
			skipped = append(skipped, fmt.Sprintf("%s (error: %v)", relDst, err))
			return
		}
		if note != "" {
			skipped = append(skipped, fmt.Sprintf("%s (%s)", relDst, note))
			return
		}
		if ok {
			copied = append(copied, relDst)
		}
	}

	gitDir := resolveGitDir(opts.WorkspaceDir, opts.GitDir)
	commonDir := resolveCommonGitDir(gitDir, &skipped)
	if opts.WorkspaceDir != "" {
		for _, name := range []string{".sanho.json", ".sanho_base.json", ".sanho_docs_hash"} {
			recordCopy(filepath.Join(opts.WorkspaceDir, name), "workspace/"+name)
		}
	}
	if gitDir != "" {
		recordCopy(filepath.Join(gitDir, "sanho", "sync.json"), "git/sanho/sync.json")
		recordCopy(filepath.Join(gitDir, "HEAD"), "git/HEAD")
		recordCopy(filepath.Join(gitDir, "packed-refs"), "git/packed-refs")
		copyDirRegularFiles(filepath.Join(gitDir, "refs"), "git/refs", recordCopy, &skipped)
		copyDirRegularFiles(filepath.Join(gitDir, "hooks"), "hooks", recordCopy, &skipped)
	}
	if commonDir != "" && filepath.Clean(commonDir) != filepath.Clean(gitDir) {
		recordCopy(filepath.Join(commonDir, "packed-refs"), "common-git/packed-refs")
		copyDirRegularFiles(filepath.Join(commonDir, "refs"), "common-git/refs", recordCopy, &skipped)
		copyDirRegularFiles(filepath.Join(commonDir, "hooks"), "common-hooks", recordCopy, &skipped)
	}
	for i, hookDir := range opts.HookDirs {
		prefix := fmt.Sprintf("extra-hooks/%d-%s", i, sanitizeSegment(filepath.Base(hookDir)))
		copyDirRegularFiles(hookDir, prefix, recordCopy, &skipped)
	}
	extraKeys := make([]string, 0, len(opts.ExtraFiles))
	for k := range opts.ExtraFiles {
		extraKeys = append(extraKeys, k)
	}
	sort.Strings(extraKeys)
	for _, rel := range extraKeys {
		cleanRel := filepath.ToSlash(filepath.Clean(rel))
		if cleanRel == "." || strings.HasPrefix(cleanRel, "../") || strings.HasPrefix(cleanRel, "/") {
			skipped = append(skipped, fmt.Sprintf("%s (invalid relative path)", rel))
			continue
		}
		recordCopy(opts.ExtraFiles[rel], "extra/"+cleanRel)
	}

	var commandsLog string
	if opts.CommandsLog != nil {
		commandsLog = opts.CommandsLog()
	}
	if commandsLog != "" {
		if err := writeArtifactFile(filepath.Join(destDir, "commands.log"), []byte(Redact(commandsLog))); err != nil {
			return "", fmt.Errorf("write commands.log: %w", err)
		}
		copied = append(copied, "commands.log")
	}

	var extraSummary string
	if opts.Summary != nil {
		extraSummary = opts.Summary()
	}

	sort.Strings(copied)
	sort.Strings(skipped)

	var summary strings.Builder
	fmt.Fprintf(&summary, "test: %s\n", testName)
	fmt.Fprintf(&summary, "package: %s\n", pkgName)
	if opts.WorkspaceDir != "" {
		fmt.Fprintf(&summary, "workspace: %s\n", opts.WorkspaceDir)
	}
	if gitDir != "" {
		fmt.Fprintf(&summary, "git_dir: %s\n", gitDir)
	}
	if commonDir != "" && filepath.Clean(commonDir) != filepath.Clean(gitDir) {
		fmt.Fprintf(&summary, "common_git_dir: %s\n", commonDir)
	}
	summary.WriteString("files:\n")
	for _, f := range copied {
		fmt.Fprintf(&summary, "  - %s\n", f)
	}
	if len(skipped) > 0 {
		summary.WriteString("skipped:\n")
		for _, s := range skipped {
			fmt.Fprintf(&summary, "  - %s\n", s)
		}
	}
	if extraSummary != "" {
		summary.WriteString("details:\n")
		summary.WriteString(extraSummary)
		if !strings.HasSuffix(extraSummary, "\n") {
			summary.WriteByte('\n')
		}
	}

	if err := writeArtifactFile(filepath.Join(destDir, "failure-summary.txt"), []byte(Redact(summary.String()))); err != nil {
		return "", fmt.Errorf("write failure-summary.txt: %w", err)
	}
	return destDir, nil
}

func resolveCommonGitDir(gitDir string, skipped *[]string) string {
	if gitDir == "" {
		return ""
	}
	commondirPath := filepath.Join(gitDir, "commondir")
	info, err := os.Lstat(commondirPath)
	if err != nil {
		if !os.IsNotExist(err) {
			*skipped = append(*skipped, fmt.Sprintf("git/commondir (error: %v)", err))
		}
		return ""
	}
	if info.Mode()&os.ModeSymlink != 0 {
		*skipped = append(*skipped, "git/commondir (symlink skipped)")
		return ""
	}
	if !info.Mode().IsRegular() {
		*skipped = append(*skipped, "git/commondir (non-regular file skipped)")
		return ""
	}
	data, err := readLimitedFile(commondirPath, 4096)
	if err != nil {
		*skipped = append(*skipped, fmt.Sprintf("git/commondir (read error: %v)", err))
		return ""
	}
	target := strings.TrimSpace(string(data))
	if target == "" {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(gitDir, target)
	}
	target = filepath.Clean(target)
	targetInfo, err := os.Lstat(target)
	if err != nil || !targetInfo.IsDir() {
		*skipped = append(*skipped, "git/commondir (target directory missing or not a directory)")
		return ""
	}
	return target
}

func resolveGitDir(workspaceDir, explicitGitDir string) string {
	if explicitGitDir != "" {
		return explicitGitDir
	}
	if workspaceDir == "" {
		return ""
	}
	dotGit := filepath.Join(workspaceDir, ".git")
	info, err := os.Lstat(dotGit)
	if err != nil {
		return ""
	}
	if info.IsDir() {
		return dotGit
	}
	if !info.Mode().IsRegular() {
		return ""
	}
	data, err := readLimitedFile(dotGit, 4096)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	rawTarget, ok := strings.CutPrefix(line, "gitdir:")
	if !ok {
		return ""
	}
	target := strings.TrimSpace(rawTarget)
	if target == "" {
		return ""
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(workspaceDir, target)
	}
	targetInfo, err := os.Lstat(target)
	if err != nil || !targetInfo.IsDir() {
		return ""
	}
	return target
}

func copyDirRegularFiles(srcDir, dstPrefix string, recordCopy func(src, relDst string), skipped *[]string) {
	info, err := os.Lstat(srcDir)
	if err != nil || !info.IsDir() {
		return
	}
	walkErr := filepath.WalkDir(srcDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			*skipped = append(*skipped, fmt.Sprintf("%s (walk error: %v)", path, err))
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			rel, relErr := filepath.Rel(srcDir, path)
			if relErr == nil {
				*skipped = append(*skipped, fmt.Sprintf("%s/%s (symlink skipped)", dstPrefix, filepath.ToSlash(rel)))
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, relErr := filepath.Rel(srcDir, path)
		if relErr != nil {
			return nil
		}
		recordCopy(path, dstPrefix+"/"+filepath.ToSlash(rel))
		return nil
	})
	if walkErr != nil {
		*skipped = append(*skipped, fmt.Sprintf("%s (walk failed: %v)", dstPrefix, walkErr))
	}
}

func copyRegularRedacted(src, dst string) (copied bool, skipNote string, err error) {
	info, err := os.Lstat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return false, "", nil
		}
		return false, "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return false, "symlink skipped", nil
	}
	if !info.Mode().IsRegular() {
		return false, "non-regular file skipped", nil
	}

	data, truncated, err := readCapped(src, maxArtifactFileBytes)
	if err != nil {
		return false, "", err
	}
	content := Redact(string(data))
	if truncated {
		content += "\n[TRUNCATED]\n"
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return false, "", err
	}
	if err := writeArtifactFile(dst, []byte(content)); err != nil {
		return false, "", err
	}
	return true, "", nil
}

func readLimitedFile(path string, limit int64) ([]byte, error) {
	data, _, err := readCapped(path, limit)
	return data, err
}

func readCapped(path string, limit int64) ([]byte, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > limit {
		return data[:limit], true, nil
	}
	return data, false, nil
}

func writeArtifactFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0o600)
}

func artifactRoot() string {
	if override := strings.TrimSpace(os.Getenv(ArtifactsDirEnv)); override != "" {
		return override
	}
	if root := findRepoRoot(); root != "" {
		return filepath.Join(root, "tmp", "test-failures")
	}
	return filepath.Join(os.TempDir(), "sanho-test-failures")
}

func findRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func defaultPackageName() string {
	wd, err := os.Getwd()
	if err != nil {
		return "package"
	}
	if root := findRepoRoot(); root != "" {
		if rel, relErr := filepath.Rel(root, wd); relErr == nil && rel != "." {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.Base(wd)
}

func sanitizeSegment(raw string) string {
	s := unsafeSegmentPattern.ReplaceAllString(strings.TrimSpace(raw), "_")
	s = strings.Trim(s, "._-")
	if s == "" {
		return "unnamed"
	}
	return s
}
