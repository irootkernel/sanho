"""Validate repository documentation files, links, anchors, language, and hygiene."""
from __future__ import annotations

from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import unquote

ROOT = Path(__file__).resolve().parent.parent

CANONICAL_FILES = (
    "README.md",
    "CHANGELOG.md",
    "docs/README.md",
    "docs/architecture.md",
    "docs/architecture/README.md",
    "docs/architecture-decision-records/README.md",
    "docs/cli-json.md",
    "docs/deferred-feedback/README.md",
    "docs/deployment.md",
    "docs/hands-on-testing.md",
    "docs/implementation-tips/README.md",
    "docs/implementation-tips/agent-skill-verification.md",
    "docs/ops/README.md",
    "docs/operations.md",
    "docs/recovery.md",
    "docs/roadmap/README.md",
    "docs/specs/README.md",
    "docs/todo/README.md",
    "skills/use-sanho/SKILL.md",
    "skills/use-sanho/references/lifecycle.md",
    "skills/use-sanho/references/authoring.md",
    "skills/use-sanho/references/recovery.md",
    "skills/use-sanho/references/inspection.md",
)

DOCS_SCAN_ROOTS = ("README.md", "docs", "skills")

DESIGN_RECORD_PATTERN = re.compile(r"sanho-v0\.2\.md")
DESIGN_RECORD_ROOTS = ("AGENTS.md", "README.md", "docs", "skills", "cmd", "internal", "test")

STALE_DOC_PATTERN = re.compile(
    r"docs/requirement\.md"
    r"|build-server-with-web"
    r"|run-web-local"
    r"|run-local-dev-with-web"
    r"|WEB_DIST_DIR"
    r"|PTY_"
    r"|aquarium-dev-(describe|build|realconsumer)"
    r"|AQUARIUM_DEV_OUTPUT"
    r"|SANHO_AQUARIUM_(ROOT|REVISION)"
    r"|SANHO_REALCONSUMER"
)

HANGUL_PATTERN = re.compile(r"[\uac00-\ud7a3]")
BINARY_SUFFIXES = frozenset({".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip"})
IGNORED_FILENAMES = frozenset({".DS_Store"})
FENCE_PATTERN = re.compile(r"^ {0,3}(`{3,}|~{3,})")
HEADING_PATTERN = re.compile(r"^ {0,3}#{1,6}[ \t]+(.+?)[ \t]*#*[ \t]*$")
INLINE_CODE_PATTERN = re.compile(r"(`+)(.+?)\1")
SCHEME_PATTERN = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")
LINK_PATTERN = re.compile(r"!?\[[^\]]*\]\(([^)]+)\)")
HTML_TAG_PATTERN = re.compile(r"<[^>]+>")


def iter_files(roots: tuple[str, ...]) -> list[Path]:
    files: list[Path] = []
    for rel in roots:
        target = ROOT / rel
        if target.is_file():
            files.append(target)
        elif target.is_dir():
            for path in sorted(target.rglob("*")):
                if path.is_file():
                    files.append(path)
    return files


def strip_fenced_blocks(text: str) -> list[tuple[int, str]]:
    """Return (1-based line number, line) tuples outside fenced code blocks."""
    out: list[tuple[int, str]] = []
    fence_char = ""
    fence_len = 0
    for lineno, line in enumerate(text.splitlines(), 1):
        match = FENCE_PATTERN.match(line)
        if match:
            marker = match.group(1)
            if not fence_char:
                fence_char = marker[0]
                fence_len = len(marker)
                continue
            if marker[0] == fence_char and len(marker) >= fence_len and line.strip() == marker:
                fence_char = ""
                fence_len = 0
                continue
        if not fence_char:
            out.append((lineno, line))
    return out


def strip_inline_code(line: str) -> str:
    return INLINE_CODE_PATTERN.sub(lambda m: " " * len(m.group(0)), line)


def heading_to_slug(raw: str) -> str:
    # Remove inline links (keep label text), code backticks, HTML tags, and emphasis.
    text = re.sub(r"\[([^\]]+)\]\([^)]*\)", r"\1", raw)
    text = text.replace("`", "")
    text = HTML_TAG_PATTERN.sub("", text)
    text = text.lower().strip()
    chars: list[str] = []
    for ch in text:
        if ch.isalnum() or ch in ("-", "_"):
            chars.append(ch)
        elif ch.isspace():
            chars.append("-")
    return "".join(chars)


def collect_anchors(path: Path) -> set[str]:
    try:
        text = path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return set()
    anchors: set[str] = set()
    counts: dict[str, int] = {}
    for _, line in strip_fenced_blocks(text):
        match = HEADING_PATTERN.match(line)
        if not match:
            continue
        base = heading_to_slug(match.group(1))
        if not base:
            continue
        seen = counts.get(base, 0)
        counts[base] = seen + 1
        anchors.add(base if seen == 0 else f"{base}-{seen}")
    return anchors


def extract_link_target(raw: str) -> str:
    target = raw.strip()
    if target.startswith("<"):
        end = target.find(">")
        if end != -1:
            return target[1:end].strip()
    # Drop optional link title separated by whitespace.
    for sep in (' "', " '"):
        idx = target.find(sep)
        if idx != -1:
            target = target[:idx].strip()
            break
    return target.split()[0] if target else ""


def check_canonical_files(errors: list[str]) -> None:
    for rel in CANONICAL_FILES:
        if not (ROOT / rel).is_file():
            errors.append(f"Error: missing canonical file: {rel}")


def check_language_and_stale_refs(errors: list[str]) -> None:
    for path in iter_files(DOCS_SCAN_ROOTS):
        if path.name in IGNORED_FILENAMES or path.suffix.lower() in BINARY_SUFFIXES:
            continue
        rel = path.relative_to(ROOT).as_posix()
        try:
            text = path.read_text(encoding="utf-8")
        except UnicodeDecodeError as exc:
            errors.append(f"Error: {rel}: invalid UTF-8: {exc}")
            continue
        for lineno, line in enumerate(text.splitlines(), 1):
            if HANGUL_PATTERN.search(line):
                errors.append(f"Error: {rel}:{lineno}: repository documentation must be English-only.")
            if STALE_DOC_PATTERN.search(line):
                errors.append(f"Error: {rel}:{lineno}: stale documentation reference found.")


def check_deleted_design_record(errors: list[str]) -> None:
    for path in iter_files(DESIGN_RECORD_ROOTS):
        rel = path.relative_to(ROOT).as_posix()
        try:
            text = path.read_text(encoding="utf-8")
        except UnicodeDecodeError:
            continue
        for lineno, line in enumerate(text.splitlines(), 1):
            if DESIGN_RECORD_PATTERN.search(line):
                errors.append(f"Error: {rel}:{lineno}: deleted design-record reference found.")


def check_markdown_links(errors: list[str]) -> None:
    anchor_cache: dict[Path, set[str]] = {}

    def get_anchors(md_path: Path) -> set[str]:
        resolved = md_path.resolve()
        if resolved not in anchor_cache:
            anchor_cache[resolved] = collect_anchors(resolved)
        return anchor_cache[resolved]

    for path in iter_files(DOCS_SCAN_ROOTS):
        if path.suffix.lower() != ".md":
            continue
        rel = path.relative_to(ROOT).as_posix()
        try:
            text = path.read_text(encoding="utf-8")
        except UnicodeDecodeError as exc:
            errors.append(f"Error: {rel}: invalid UTF-8: {exc}")
            continue
        for lineno, line in strip_fenced_blocks(text):
            cleaned = strip_inline_code(line)
            for match in LINK_PATTERN.finditer(cleaned):
                target = extract_link_target(match.group(1))
                if not target or SCHEME_PATTERN.match(target):
                    continue
                if "#" in target:
                    raw_path, raw_fragment = target.split("#", 1)
                    fragment = unquote(raw_fragment).lower()
                else:
                    raw_path, fragment = target, ""
                rel_target = unquote(raw_path)
                dest = path if not rel_target else (path.parent / rel_target)
                resolved = dest.resolve()
                if not resolved.exists():
                    errors.append(f"Error: {rel}:{lineno}: broken link target {target!r}")
                    continue
                if fragment and resolved.is_file() and resolved.suffix.lower() == ".md":
                    anchors = get_anchors(resolved)
                    if fragment not in anchors:
                        errors.append(f"Error: {rel}:{lineno}: broken heading anchor {target!r}")


def check_git_diff_whitespace(errors: list[str]) -> None:
    if not (ROOT / ".git").exists():
        return
    probe = subprocess.run(
        ["git", "rev-parse", "--is-inside-work-tree"],
        cwd=ROOT,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
    )
    if probe.returncode != 0:
        return
    result = subprocess.run(
        ["git", "diff", "--check"],
        cwd=ROOT,
        text=True,
        capture_output=True,
    )
    if result.returncode != 0:
        detail = (result.stdout + result.stderr).strip()
        errors.append(f"Error: git diff --check failed:\n{detail}")


def main() -> int:
    errors: list[str] = []
    check_canonical_files(errors)
    check_language_and_stale_refs(errors)
    check_deleted_design_record(errors)
    check_markdown_links(errors)
    check_git_diff_whitespace(errors)
    if errors:
        for err in errors:
            print(err, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
