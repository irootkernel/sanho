"""Report execution identity separately from compatibility and dependencies."""
import json
import os
from pathlib import Path
import subprocess
import sys
import tomllib

config, go, mise, output_format = sys.argv[1:]
if output_format not in {"text", "json"}:
    raise SystemExit("FORMAT must be text or json")
tools = tomllib.loads(Path(config).read_text())["tools"]
report = {
    "go": {"expected": tools["go"], "actual": subprocess.check_output(
        [go, "env", "GOVERSION"], text=True).strip(), "executable": go,
        "realpath": os.path.realpath(go)},
    "python": {"expected": tools["python"], "actual": sys.version.split()[0],
        "executable": sys.executable, "realpath": os.path.realpath(sys.executable)},
    "mise": {"actual": subprocess.check_output([mise, "--version"], text=True).strip(),
        "executable": mise, "realpath": os.path.realpath(mise)},
}
if output_format == "json":
    print(json.dumps(report))
else:
    for name, identity in report.items():
        print(f"{name}: {identity['actual']} at {identity['realpath']}")
