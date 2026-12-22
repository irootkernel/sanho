"""Unit tests for scripts/docs-check.py against isolated temporary trees."""
from __future__ import annotations

import importlib.util
from pathlib import Path
import tempfile
import unittest
from unittest import mock

SCRIPT_PATH = Path(__file__).resolve().parent / "docs-check.py"


def load_module():
    spec = importlib.util.spec_from_file_location("docs_check", SCRIPT_PATH)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class DocsCheckTests(unittest.TestCase):
    def setUp(self):
        self.mod = load_module()
        self.temp = tempfile.TemporaryDirectory(prefix="sanho-docs-check-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        for rel in self.mod.CANONICAL_FILES:
            target = self.root / rel
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text("# Doc\n", encoding="utf-8")

    def run_check(self) -> list[str]:
        errors: list[str] = []
        with mock.patch.object(self.mod, "ROOT", self.root):
            self.mod.check_canonical_files(errors)
            self.mod.check_language_and_stale_refs(errors)
            self.mod.check_deleted_design_record(errors)
            self.mod.check_markdown_links(errors)
        return errors

    def test_utf8_punctuation_and_binary_files_pass(self):
        (self.root / "README.md").write_text(
            "# Title\n\nDash — arrow → and [valid](docs/README.md#doc).\n",
            encoding="utf-8",
        )
        (self.root / "docs" / "diagram.png").write_bytes(b"\x89PNG\r\n\x1a\n\xff\xfe")
        (self.root / "docs" / ".DS_Store").write_bytes(b"\x00\xff\xfe")
        self.assertEqual(self.run_check(), [])

    def test_hangul_fails(self):
        (self.root / "README.md").write_text("# Title\n\n한글 text\n", encoding="utf-8")
        errors = self.run_check()
        self.assertTrue(any("English-only" in e for e in errors), errors)

    def test_broken_link_and_anchor_fail(self):
        (self.root / "README.md").write_text(
            "# Title\n\n[missing](docs/nope.md) [anchor](docs/README.md#missing)\n",
            encoding="utf-8",
        )
        errors = self.run_check()
        self.assertTrue(any("broken link target" in e for e in errors), errors)
        self.assertTrue(any("broken heading anchor" in e for e in errors), errors)

    def test_retired_refs_fail(self):
        (self.root / "docs" / "architecture.md").write_text(
            "# Arch\n\nSee sanho-v0.2.md and WEB_DIST_DIR.\n",
            encoding="utf-8",
        )
        errors = self.run_check()
        self.assertTrue(any("deleted design-record" in e for e in errors), errors)
        self.assertTrue(any("stale documentation reference" in e for e in errors), errors)

    def test_invalid_utf8_markdown_reports_error_without_traceback(self):
        (self.root / "docs" / "bad.md").write_bytes(b"\xff\xfeinvalid")
        errors = self.run_check()
        self.assertTrue(any("invalid UTF-8" in e for e in errors), errors)


if __name__ == "__main__":
    unittest.main()
