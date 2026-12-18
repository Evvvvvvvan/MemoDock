"""Check a packaged MemoDock desktop app with a disposable profile."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time


def wait_for_main_window(app, timeout):
    import ctypes
    from ctypes import wintypes as win

    user32 = ctypes.WinDLL("user32")
    user32.FindWindowExW.argtypes = (win.HWND, win.HWND, win.LPCWSTR, win.LPCWSTR)
    user32.FindWindowExW.restype = win.HWND
    user32.GetWindowThreadProcessId.argtypes = (win.HWND, win.LPDWORD)
    user32.IsWindowVisible.argtypes = (win.HWND,)
    user32.SendMessageTimeoutW.argtypes = (win.HWND, win.UINT, win.WPARAM, win.LPARAM,
                                          win.UINT, win.UINT, ctypes.POINTER(ctypes.c_size_t))
    user32.SendMessageTimeoutW.restype = win.LPARAM
    WM_NULL, SMTO_ABORTIFHUNG, SMTO_ERRORONEXIT = 0, 0x02, 0x20
    deadline = time.monotonic() + timeout
    failure = "No visible MemoDock window"
    while time.monotonic() < deadline:
        if app.poll() is not None:
            raise RuntimeError(f"Desktop exited with code {app.returncode} while waiting for its window")
        # 窗口类排除同名错误弹框，进程号确保只向本次测试实例发送空消息。
        hwnd = None
        while hwnd := user32.FindWindowExW(None, hwnd, "VivaNativeWindow", "MemoDock"):
            owner = win.DWORD()
            user32.GetWindowThreadProcessId(hwnd, ctypes.byref(owner))
            if owner.value != app.pid or not user32.IsWindowVisible(hwnd):
                continue
            if user32.SendMessageTimeoutW(hwnd, WM_NULL, 0, 0, SMTO_ABORTIFHUNG | SMTO_ERRORONEXIT, 2000, None):
                return hwnd
            failure = "MemoDock window did not respond to WM_NULL"
            break
        time.sleep(0.2)
    raise RuntimeError(f"{failure} for PID {app.pid}")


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
                hwnd = wait_for_main_window(app, 30)
                print(f"Desktop ready, PID {app.pid}, visible MemoDock window {hwnd:#x} responded to WM_NULL")
                second = subprocess.run([executable], cwd=home, env=env, timeout=10, check=True)
                time.sleep(3)
                if app.poll() is not None or json.loads(state.read_text(encoding="utf-8"))["pid"] != app.pid:
                    raise RuntimeError("Second launch did not preserve the original desktop service")
                hwnd = wait_for_main_window(app, 5)
                print(f"Single instance OK, second launch exited {second.returncode}, original PID {app.pid} "
                      f"and window {hwnd:#x} still responsive after three seconds")
            finally:
                if app.poll() is None:
                    app.terminate()
                app.wait(timeout=10)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("executable", type=Path)
    parser.add_argument("--launch", action="store_true", help="Check Windows service, main window and single instance")
    args = parser.parse_args()
    verify(args.executable.resolve(strict=True), args.launch)
