"""Check a packaged MemoDock desktop app with a disposable profile."""
import argparse
import base64
import http.client
import io
import json
import os
from pathlib import Path
import subprocess
import tempfile
import time
import zipfile
from urllib.parse import urlencode


def verify_source_history(request, home):
    # 使用正在运行的安装包，检查编号分片、同名文件移回原路径和强制复查后的真实查询结果。
    bundle = io.BytesIO()
    with zipfile.ZipFile(bundle, "w", zipfile.ZIP_DEFLATED) as export:
        export.writestr("profile.json", "{}")
        for i in reversed(range(11)):
            message = {"author": {"role": "user"}, "content": {"parts": [f"Field notes {i}"]},
                       "metadata": {"attachments": [{"id": f"file_{i}", "name": f"map-{i}.txt"}]}}
            chat = {"id": f"export-{i}", "current_node": "n", "mapping": {"n": {"message": message}}}
            export.writestr(f"chat/conversations-{i:03d}.json", json.dumps([chat]))
            export.writestr(f"files/file-{i}-map.txt", f"bytes for map {i}")
    for key in ("imported", "updated"):
        summary = request("import", body=bundle.getvalue())["summary"]
        if summary[key] != 11 or summary["errors"]:
            raise RuntimeError(f"Numbered ChatGPT export {key} check failed")
    imported = request("search", {"platform": "chatgpt", "sourceArchive": "unknown", "q": "Field notes"})
    if imported["total"] != 11:
        raise RuntimeError("Incomplete ChatGPT import or unexpected archive status")
    for row in imported["items"]:
        chat = request("conversations/" + row["id"])["conversation"]
        attachment, = chat["messages"][0]["attachments"]
        num = row["externalId"].split("-")[-1]
        if request("attachments/" + attachment["id"], binary=True) != f"bytes for map {num}".encode():
            raise RuntimeError("ChatGPT export attachment mismatch")

    active, archived = [home / ".codex" / name for name in ("sessions", "archived_sessions")]
    for directory in (active, archived):
        directory.mkdir(parents=True, exist_ok=True)
    for name in "abc":
        header = {"type": "session_meta", "payload": {"id": name}}
        message = {"type": "response_item", "payload": {"type": "message", "role": "user",
                   "content": [{"type": "input_text", "text": "Expedition " + name}]}}
        file = (archived if name == "b" else active) / (name + ".jsonl")
        file.write_text(json.dumps(header) + "\n" + json.dumps(message) + "\n", encoding="utf-8")

    def check(expected, rescan=False):
        body = {"agent": "codex"}
        if rescan:
            body["rescan"] = True
        request("sync/agents", body=json.dumps(body).encode())
        row = next(r for r in request("agents/status")["agents"] if r["agent"] == "codex")
        if (row["detectedFiles"], row["recognizedSessions"], row["matchedSessions"], row["syncedConversations"]) != (3, 3, 3, 3):
            raise RuntimeError("Source scan and saved chat counts disagree")
        selected, = request("conversations", {"platform": "codex", "sourceArchive": "archived", "q": "Expedition"})["items"]
        if selected["externalId"] != expected or request("search", {"platform": "codex", "sourceArchive": "active"})["total"] != 2:
            raise RuntimeError("Archive filter disagrees with source")
        return selected["id"]

    original = check("b")
    (active / "a.jsonl").rename(archived / "a.jsonl")
    (archived / "b.jsonl").rename(active / "b.jsonl")
    if check("a") != check("a", True):
        raise RuntimeError("Rescan changed the stable conversation ID")
    (archived / "a.jsonl").rename(active / "a.jsonl")
    (active / "b.jsonl").rename(archived / "b.jsonl")
    if check("b") != original:
        raise RuntimeError("Chat lost its identity after returning to its original folder")
    print("11 ChatGPT shards, 11 attachments, reimport and Codex archive, unarchive, rescan OK")


def verify_handoff(port, seed=True, home=None):
    # 在刚启动的临时实例里跑通归档、搜索、原文和续聊，避免只测到独立的测试程序。
    def request(path, params=None, body=None, binary=False):
        if params:
            path += "?" + urlencode(params)
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=12)
        try:
            conn.request("GET" if body is None else "POST", "/api/" + path, body,
                         {"Content-Type": "application/octet-stream"} if body is not None else {})
            response = conn.getresponse()
            if response.status != 200:
                raise RuntimeError(f"Atlas check failed with HTTP {response.status} on {path}")
            data = response.read()
            return data if binary else json.loads(data)
        finally:
            conn.close()

    fixture = (Path(__file__).resolve().parents[1] / "docs/examples/atlas-zh.json").read_bytes()
    source = json.loads(fixture)["conversations"][0]["messages"]
    file = source[2]["attachments"][0]
    if seed:
        for action in ("imported", "updated"):
            if request("import", body=fixture)["summary"][action] != 1:
                raise RuntimeError(f"Expected one Atlas conversation {action}")
    result = request("search", {"q": file["filename"]})
    if result["total"] != 1 or result["items"][0]["matchedField"] != "attachment":
        raise RuntimeError("File name did not match the Atlas attachment")
    chat = result["items"][0]["id"]
    path = "conversations/" + chat
    messages = request(path)["conversation"]["messages"]
    if [m["content"] for m in messages] != [m["content"] for m in source]:
        raise RuntimeError("Imported history differs from the Atlas fixture")
    for query, expected in [(file["filename"], [2]), ("路线 重连", [3]), ("☃☃☃", [])]:
        if request(path + "/matches", {"q": query})["seqs"] != expected:
            raise RuntimeError("Search did not locate the expected messages")
    if request("search", {"q": "☃☃☃"})["total"] != 0:
        raise RuntimeError("A symbol-only query returned unrelated chats")
    attachment, = request("attachments", {"q": file["filename"], "kind": "doc"})["items"]
    if (attachment["conversationId"] != chat or attachment["messageId"] != messages[2]["id"]
            or attachment["id"] != messages[2]["attachments"][0]["id"]):
        raise RuntimeError("Attachment points to the wrong message")
    if request("attachments/" + attachment["id"], binary=True) != base64.b64decode(file["dataUrl"].split(",")[1]):
        raise RuntimeError("Attachment bytes changed")
    goal = "验证重连后的视角"
    draft = request(path + "/continue-prompt", {"seqs": "3,2", "goal": goal})["prompt"]
    if (goal not in draft or any(m["content"] in draft for m in source[:2])
            or not 0 <= draft.find(source[2]["content"]) < draft.find(source[3]["content"])):
        raise RuntimeError("Draft selection, order or goal changed")
    action = "import and reuse" if seed else "retained without reimport"
    if home is not None:
        verify_source_history(request, home)
    print(f"Atlas OK, {action}, search, source #3, attachment bytes, selected draft #3-4")
    return chat, file["filename"], [m["content"] for m in source]


def stdio_results(executable, home, env, requests):
    output = subprocess.run([executable, "--stdio"], cwd=home, env=env, capture_output=True,
                            input="".join(json.dumps(r) + "\n" for r in requests).encode(),
                            timeout=30, check=True)
    return {r["id"]: r["result"] for r in map(json.loads, output.stdout.splitlines())}


def verify_mcp(executable, home, env, port, chat, filename, expected):
    # 两种传输读取同一份临时归档，同时检查参数错误和浏览器配对边界。
    calls = [
        ("search_conversations", {"query": filename}),
        ("get_conversation", {"conversationId": chat}),
        ("get_conversation", {"conversationId": chat, "startIndex": -1}),
    ]
    requests = [{"jsonrpc": "2.0", "id": i, "method": "tools/call",
                 "params": {"name": name, "arguments": args}} for i, (name, args) in enumerate(calls, 1)]
    stdio = stdio_results(executable, home, env, requests)
    for i, request in enumerate(requests + [requests[0]], 1):
        headers = {"Content-Type": "application/json"}
        browser = i > len(requests)
        if browser:
            headers["Sec-Fetch-Site"] = "cross-site"
        conn = http.client.HTTPConnection("127.0.0.1", port, timeout=12)
        try:
            conn.request("POST", "/mcp", json.dumps(request), headers)
            response = conn.getresponse()
            if browser:
                if response.status != 401:
                    raise RuntimeError("Unpaired browser MCP request was not rejected")
                continue
            result = json.loads(response.read())
            if response.status != 200 or result["id"] != i or result["result"] != stdio[i]:
                raise RuntimeError(f"HTTP and Stdio differ on {request['params']['name']}")
        finally:
            conn.close()
    match, = json.loads(stdio[1]["content"][0]["text"])["items"]
    messages = json.loads(stdio[2]["content"][0]["text"])["messages"]
    if match["id"] != chat or [m["content"] for m in messages] != expected or not stdio[3].get("isError"):
        raise RuntimeError("MCP search, message content or input validation failed")
    print("MCP OK, Stdio and HTTP agree on search, original messages and invalid offset. Browser pairing enforced.")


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


def verify(executable, launch, standalone=False, open_folder=False):
    resources = executable.parent / "Resources" if os.name == "nt" else executable.parent.parent / "Resources"
    platforms = resources / "assets" / "platforms"
    if standalone:
        if os.name != "nt" or not launch or list(executable.parent.iterdir()) != [executable]:
            raise RuntimeError("Run the standalone Windows app alone in an empty directory with --launch")
    else:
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
        results = stdio_results(executable, home, env, requests)
        tools = {tool["name"] for tool in results[2]["tools"]}
        if not results[1]["protocolVersion"] or not {"read_project_memory", "propose_project_memory"} <= tools:
            raise RuntimeError("Incomplete MCP handshake or tool list")
        manifest = Path(__file__).resolve().parents[1] / "packages/desktop/package.json"
        expected = json.loads(manifest.read_text(encoding="utf-8"))["version"]
        if results[1]["serverInfo"]["version"] != expected:
            raise RuntimeError(f"Stdio version does not match {expected}")
        if not standalone:
            cli = executable.parent / "bin/memodock.exe" if os.name == "nt" else executable.parent.parent / "Helpers/memodock"
            version = subprocess.run([cli, "version"], cwd=home, env=env, capture_output=True, check=True, timeout=15)
            if json.loads(version.stdout)["data"]["version"] != expected:
                raise RuntimeError("Bundled CLI version does not match desktop")
            disabled = subprocess.run([cli, "status"], cwd=home, env=env, capture_output=True, timeout=15)
            if disabled.returncode != 1 or disabled.stdout or b"Enable CLI" not in disabled.stderr:
                raise RuntimeError("Bundled CLI must require opt-in")
        print("Stdio OK,", len(tools), "tools")
        if not launch:
            return
        with subprocess.Popen([executable], cwd=home, env=env) as app:
            try:
                for _ in range(150):
                    if app.poll() is not None:
                        raise RuntimeError("Desktop exited during startup")
                    state = data / "runtime.json"
                    if state.exists():
                        info = json.loads(state.read_text(encoding="utf-8"))
                        if info["pid"] == app.pid and Path(info["dataDir"]).samefile(data):
                            break
                    time.sleep(0.2)
                else:
                    raise RuntimeError("Desktop service did not start")
                if info.get("version") != expected:
                    raise RuntimeError(f"Expected MemoDock {expected}, got {info.get('version')}")
                print("Running MemoDock", expected)
                if os.name == "nt":
                    hwnd = wait_for_main_window(app, 30)
                    print(f"Desktop ready, PID {app.pid}, visible MemoDock window {hwnd:#x} responded to WM_NULL")
                    if open_folder:
                        # 在安装版的实际窗口中操作，随后用同一进程验证窗口响应和后台读写。
                        script = Path(__file__).with_name("check-open-folder.ps1").resolve()
                        subprocess.run(["powershell.exe", "-NoProfile", "-NonInteractive", "-File", script,
                                        "-Handle", str(hwnd), "-ProcessId", str(app.pid), "-Directory", data,
                                        "-SettingsLabel", "数据与设置", "-OpenLabel", "打开目录",
                                        "-ChangelogLabel", "更新日志", "-DoneLabel", "完成"], check=True, timeout=60)
                        if wait_for_main_window(app, 5) != hwnd:
                            raise RuntimeError("Opening the data folder replaced the desktop window")
                        print("The same window responded after opening the data folder")
                atlas = verify_handoff(info["port"], home=home)
                verify_mcp(executable, home, env, info["port"], *atlas)
                second = subprocess.run([executable], cwd=home, env=env, timeout=10, check=True)
                time.sleep(3)
                if app.poll() is not None or json.loads(state.read_text(encoding="utf-8"))["pid"] != app.pid:
                    raise RuntimeError("Second launch did not preserve the original desktop service")
                if os.name == "nt":
                    wait_for_main_window(app, 5)
                print(f"Single instance OK, second launch exited {second.returncode}, original PID {app.pid} "
                      "still running after three seconds")
            finally:
                if app.poll() is None:
                    app.terminate()
                app.wait(timeout=10)
        if standalone and list(executable.parent.iterdir()) != [executable]:
            raise RuntimeError("Standalone app wrote files next to the executable")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("executable", type=Path)
    parser.add_argument("--launch", action="store_true", help="Check desktop service, Atlas handoff and single instance")
    parser.add_argument("--standalone", action="store_true", help="Check a standalone Windows EXE without Resources")
    parser.add_argument("--open-folder", action="store_true", help="Exercise the installed Windows Settings button")
    args = parser.parse_args()
    verify(args.executable.resolve(strict=True), args.launch, args.standalone, args.open_folder)
