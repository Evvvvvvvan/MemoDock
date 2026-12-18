"""Check a packaged MemoDock desktop app with a disposable profile."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time


def verify(executable, launch):
    resources = executable.parent / "Resources" if os.name == "nt" else executable.parent.parent / "Resources"
    platforms = resources / "assets" / "platforms"
    for name in ("codex", "antigravity", "deepseek_harness", "claude_code"):
        if (platforms / (name + ".bgra")).stat().st_size != 40 * 40 * 4:
            raise RuntimeError(f"Invalid icon for {name}")

    with tempfile.TemporaryDirectory(prefix="MemoDock QA ") as temp:
        home = Path(temp)
        data = home / "测试"
        env = dict(os.environ, HOME=temp, USERPROFILE=temp, MEMODOCK_DATA_DIR=str(data),
                   APPDATA=str(home / "Roaming"), LOCALAPPDATA=str(home / "Local"),
                   CODEX_HOME=str(home / ".codex"))
        requests = [{"jsonrpc": "2.0", "id": i, "method": method, "params": {}}
                    for i, method in enumerate(("initialize", "tools/list"), 1)]
        output = subprocess.run([executable, "--stdio"], cwd=home, env=env, capture_output=True,
                                input="".join(json.dumps(r) + "\n" for r in requests).encode(),
                                timeout=30, check=True)
        results = {r["id"]: r["result"] for r in map(json.loads, output.stdout.splitlines())}
        tools = {tool["name"] for tool in results[2]["tools"]}
        if not results[1]["protocolVersion"] or not {"read_project_memory", "propose_project_memory"} <= tools:
            raise RuntimeError("Incomplete MCP handshake or tool list")
        print("Stdio OK,", len(tools), "tools")
        if not launch:
            return
        if os.name != "nt":
            raise RuntimeError("--launch is for a Windows test runner")
        with subprocess.Popen([executable], cwd=home, env=env) as app:
            try:
                for _ in range(150):
                    if app.poll() is not None:
                        raise RuntimeError("Desktop exited during startup")
                    state = data / "runtime.json"
                    if state.exists() and json.loads(state.read_text(encoding="utf-8"))["pid"] == app.pid:
                        break
                    time.sleep(0.2)
                else:
                    raise RuntimeError("Desktop service did not start")
                time.sleep(3)
                if app.poll() is not None:
                    raise RuntimeError("Desktop exited after startup")
                print("Desktop service stayed up for three seconds")
            finally:
                if app.poll() is None:
                    app.terminate()
                app.wait(timeout=10)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("executable", type=Path)
    parser.add_argument("--launch", action="store_true", help="Check desktop service startup on a Windows runner")
    args = parser.parse_args()
    verify(args.executable.resolve(strict=True), args.launch)
