"""Exercise toolchain failure boundaries and the actual CI checkout script."""
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parent.parent


class ToolchainTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="sanho-toolchain-test-")
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        shutil.copytree(ROOT / "scripts", self.root / "scripts")
        for name in ("mise.toml", "mise.lock"):
            shutil.copy(ROOT / name, self.root / name)
        runtime = self.root / "bin/.toolchains"
        runtime.mkdir(parents=True)
        for name in ("mise", "data"):
            (runtime / name).symlink_to(ROOT / "bin/.toolchains" / name)
        for name in ("home", "config", "system", "cache", "state"):
            (runtime / name).mkdir()

    def run_tool(self, *args, **kwargs):
        return subprocess.run([str(self.root / "scripts/toolchain"), *args],
                              text=True, capture_output=True, **kwargs)

    def test_identity_and_hostile_environment(self):
        env = dict(os.environ, GOTOOLCHAIN="go0.0.0", GOROOT="/missing",
                   MISE_GO_VERSION="0.0.0", PYTHONHOME="/missing")
        result = self.run_tool("check", "json", env=env)
        self.assertEqual(result.returncode, 0, result.stderr)
        identity = json.loads(result.stdout)
        self.assertEqual(identity["go"]["actual"], "go" + identity["go"]["expected"])
        self.assertEqual(identity["python"]["actual"], identity["python"]["expected"])

    def test_missing_pin_never_falls_back(self):
        config = self.root / "mise.toml"
        config.write_text(config.read_text().replace('go = "1.27.4"', 'go = "0.0.0"'))
        result = self.run_tool("go", "version")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("differs from lock", result.stderr)

    def test_missing_manager_never_falls_back(self):
        (self.root / "bin/.toolchains/mise").unlink()
        result = self.run_tool("go", "version")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("missing", result.stderr)
        diagnostic = self.run_tool("check", "json")
        self.assertNotEqual(diagnostic.returncode, 0)
        self.assertEqual(json.loads(diagnostic.stdout)["status"], "error")

    def test_wrong_installed_version_fails(self):
        data = self.root / "bin/.toolchains/data"
        data.unlink()
        executable = data / "installs/go/1.27.4/bin/go"
        executable.parent.mkdir(parents=True)
        executable.write_text("#!/bin/sh\necho go0.0.0\n")
        executable.chmod(0o755)
        result = self.run_tool("go", "version")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("observed go0.0.0", result.stderr)

    def test_missing_language_never_falls_back(self):
        data = self.root / "bin/.toolchains/data"
        data.unlink()
        data.mkdir()
        result = self.run_tool("go", "version")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("missing", result.stderr)

    def test_version_update_rejects_ranges_without_changes(self):
        before = (self.root / "mise.toml").read_bytes()
        self.assertNotEqual(self.run_tool("update", "go", "latest").returncode, 0)
        self.assertEqual((self.root / "mise.toml").read_bytes(), before)

    def test_install_is_idempotent_and_preserves_lock(self):
        # Replace the shared data symlink with a local directory so running
        # `install` cannot rewrite shims or metadata under the real checkout.
        data = self.root / "bin/.toolchains/data"
        real_data = ROOT / "bin/.toolchains/data"
        data.unlink()
        (data / "downloads").mkdir(parents=True)
        (data / "shims").mkdir(parents=True)
        real_installs = real_data / "installs"
        local_installs = data / "installs"
        local_installs.mkdir(parents=True)
        installs_toml = real_installs / ".mise-installs.toml"
        if installs_toml.is_file():
            shutil.copy2(installs_toml, local_installs / ".mise-installs.toml")
        for tool_dir in real_installs.iterdir():
            if not tool_dir.is_dir():
                continue
            dst_tool = local_installs / tool_dir.name
            dst_tool.mkdir()
            for entry in tool_dir.iterdir():
                dst_entry = dst_tool / entry.name
                if entry.is_symlink():
                    dst_entry.symlink_to(os.readlink(entry))
                elif entry.is_dir():
                    dst_entry.symlink_to(entry.resolve())
                else:
                    shutil.copy2(entry, dst_entry)
        before = (self.root / "mise.lock").read_bytes()
        result = self.run_tool("install")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual((self.root / "mise.lock").read_bytes(), before)

    def test_child_go_uses_selected_path(self):
        probe = self.root / "probe.go"
        probe.write_text('package main\nimport("fmt";"os/exec")\n'
                         'func main(){ p,e:=exec.LookPath("go"); if e!=nil {panic(e)}; fmt.Println(p) }\n')
        result = self.run_tool("go", "run", str(probe), env=dict(os.environ, GOROOT="/wrong"))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("bin/.toolchains/data/installs/go/", result.stdout)

    def test_checkout_fetches_event_history_and_tags_without_credentials(self):
        source = self.root / "source"
        source.mkdir()
        def git(*args, cwd=source):
            return subprocess.check_output(["git", *args], cwd=cwd, text=True).strip()
        git("init", "-q", "-b", "main")
        git("config", "user.name", "test")
        git("config", "user.email", "test@example.test")
        git("commit", "--allow-empty", "-qm", "first")
        first = git("rev-parse", "HEAD")
        git("tag", "v-test")
        git("checkout", "-qb", "feature")
        git("commit", "--allow-empty", "-qm", "event")
        event = git("rev-parse", "HEAD")
        checkout = self.root / "checkout"
        checkout.mkdir()
        workflow = (ROOT / ".github/workflows/test.yml").read_text()
        begin_marker = "# ci-checkout:begin"
        end_marker = "# ci-checkout:end"
        start = workflow.index(begin_marker)
        line_start = workflow.rfind("\n", 0, start) + 1
        end = workflow.index(end_marker, start)
        block = workflow[line_start:end + len(end_marker)]
        script = textwrap.dedent(block)
        env = dict(os.environ, GITHUB_SERVER_URL=str(self.root), GITHUB_REPOSITORY="source",
                   GITHUB_SHA=first, CHECKOUT_TOKEN="fixture-secret")
        subprocess.run(["bash", "-c", script], cwd=checkout, env=env, check=True,
                       stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.assertEqual(git("rev-parse", "HEAD", cwd=checkout), first)
        self.assertEqual(git("rev-parse", "refs/remotes/origin/feature", cwd=checkout), event)
        self.assertEqual(git("rev-parse", "v-test", cwd=checkout), first)
        self.assertNotIn("fixture-secret", (checkout / ".git/config").read_text())
        self.assertNotIn("extraheader", (checkout / ".git/config").read_text())


if __name__ == "__main__":
    unittest.main()
