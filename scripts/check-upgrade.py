"""Exercise the packaged update helper against a previous release with an isolated Atlas archive."""
import argparse
import contextlib
import ctypes
import json
import os
from pathlib import Path
import platform
import re
import runpy
import shutil
import signal
import sqlite3
import subprocess
import tempfile
import time

from release import CHECKSUMS, MAC_ARM64, MAC_X64, ROOT, VERSION, WINDOWS, require, sha


WINDOWS_HOST = os.name == "nt"
DEFAULT_ARCH = "x64" if platform.machine() == "x86_64" else "arm64"
TARGET = "MemoDock.exe" if WINDOWS_HOST else "MemoDock.app"
FIRST_DIGEST = ("5a6795dec7629ffe994ac9fb745b3dc4ddcb596c825e99cc833912a5ba382b16" if WINDOWS_HOST else
                "c3804f40852d526e3dbbf577962a30b17e3a5c536d1f8d5cc934d86e19e86c1d")
CONFIG = {"autoSyncAgents": False, "theme": "dark"}
verify_handoff = runpy.run_path(str(ROOT / "scripts/check-desktop.py"))["verify_handoff"]


def download_name(arch):
    if WINDOWS_HOST:
        return WINDOWS[2]
    return MAC_X64[1] if arch == "x64" else MAC_ARM64[1]


def baseline(arch):
    # 只取正式版本，避免误选历史高编号预览版。
    versions = re.findall(r"^## MemoDock (\d+\.\d+\.\d+)$", (ROOT / "CHANGELOG.md").read_text(encoding="utf-8"), re.M)
    require(len(versions) >= 2 and versions[0] == VERSION, "Expected current and previous release notes")
    return versions[1], download_name(arch).replace(f"-{VERSION}-", f"-{versions[1]}-")


def download_previous(directory, arch):
    previous, name = baseline(arch)
    repo = "Evvvvvvvan/MemoDock"
    tag = f"v{previous}"
    release = json.loads(subprocess.check_output(["gh", "api", f"repos/{repo}/releases/tags/{tag}"]))
    require(release["tag_name"] == tag and not release["draft"] and not release["prerelease"], "Invalid baseline")
    matched = [item for item in release["assets"] if item["name"] == name]
    if not matched and not WINDOWS_HOST and arch == "x64":
        print(f"No {name} asset in {tag}; skipping Intel Mac baseline download")
        return
    require(len(matched) == 1, f"Missing baseline asset {name} in {tag}")
    asset = matched[0]
    subprocess.run(["gh", "release", "download", tag, "--repo", repo, "--pattern", name,
                    "--pattern", CHECKSUMS, "--dir", directory], check=True)
    require("sha256:" + sha(directory / name) == asset["digest"], "GitHub baseline digest mismatch")


def checked(directory, name):
    path = directory / name
    digest = sha(path)
    require(f"{digest}  {name}" in (directory / CHECKSUMS).read_text(encoding="ascii").splitlines(),
            f"Invalid SHA-256 for {name}")
    if name.startswith("MemoDock-0.0.1-"):
        require(digest == FIRST_DIGEST, "Unexpected 0.0.1 package")
    return path


def unpack(package, directory):
    if WINDOWS_HOST:
        return Path(shutil.copyfile(package, directory / TARGET))
    subprocess.run(["ditto", "-x", "-k", package, directory], check=True)
    return directory / TARGET / "Contents/MacOS/MemoDock"


def matches(pid, exe):
    # 进程必须属于本次临时安装路径，不对日常程序或已回收的进程号发送信号。
    if WINDOWS_HOST:
        from ctypes import wintypes as win
        kernel = ctypes.WinDLL("kernel32")
        kernel.OpenProcess.restype = win.HANDLE
        handle = kernel.OpenProcess(0x1000, False, pid)
        if not handle:
            return False
        try:
            buf = ctypes.create_unicode_buffer(32768)
            size = win.DWORD(len(buf))
            if not kernel.QueryFullProcessImageNameW(win.HANDLE(handle), 0, buf, ctypes.byref(size)):
                return False
            return Path(buf.value) == exe
        finally:
            kernel.CloseHandle(win.HANDLE(handle))
    ps = subprocess.run(["ps", "-p", str(pid), "-o", "comm="], capture_output=True, text=True)
    return ps.returncode == 0 and ps.stdout.strip() == str(exe)


def stop(pid, exe, crash=False):
    require(matches(pid, exe), "Test desktop no longer running at the expected path")
    os.kill(pid, signal.SIGTERM if WINDOWS_HOST or not crash else signal.SIGKILL)
    for _ in range(100):
        if not matches(pid, exe):
            return
        time.sleep(0.1)
    raise RuntimeError("Temporary desktop did not exit")


def current_app(data, exe):
    try:
        info = json.loads((data / "runtime.json").read_text(encoding="utf-8"))
    except FileNotFoundError:
        return None
    if Path(info["dataDir"]).samefile(data) and matches(info["pid"], exe):
        return info


def wait_for_app(data, exe, version, process=None):
    for _ in range(600):
        if process and process.poll() is not None:
            raise RuntimeError(f"Process exited with {process.returncode} before {version} started")
        info = current_app(data, exe)
        if info and info["version"] == version:
            return info
        time.sleep(0.1)
    raise RuntimeError(f"Desktop {version} did not start")


def verify_data(data, port):
    require(json.loads((data / "config.json").read_text(encoding="utf-8")) == CONFIG, "Settings changed")
    with contextlib.closing(sqlite3.connect((data / "memodock.db").as_uri() + "?mode=ro", uri=True)) as db:
        require(db.execute("PRAGMA quick_check").fetchone() == ("ok",), "Archive integrity check failed")
    # 复测时不能再次导入，否则丢失的对话和附件会被样例重新创建。
    verify_handoff(port, seed=False)


def verify_snapshot(data, existing):
    snapshot, = set((data / "backups").glob("*.db")) - existing
    files = snapshot.with_suffix(".files")
    require(json.loads((files / "config.json").read_text(encoding="utf-8")) == CONFIG, "Missing settings backup")
    with contextlib.closing(sqlite3.connect(snapshot.as_uri() + "?mode=ro&immutable=1", uri=True)) as db:
        require(db.execute("PRAGMA quick_check").fetchone() == ("ok",), "Invalid backup database")
        require(db.execute("SELECT count(*) FROM messages").fetchone() == (4,), "Archive backup missing messages")
        path, digest = db.execute("SELECT local_path, sha256 FROM attachments").fetchone()
        require(sha(files / "attachments" / Path(path).name) == digest, "Missing or damaged attachment backup")


def exercise(home, old, package, previous, *, legacy_bundle=False, new_helper=False):
    exe = unpack(old, home)
    if legacy_bundle:
        # 旧助手会交换整个应用包。保留初始文件摘要，避免仅检查版本号而漏掉被移走的资源。
        bundle = home / TARGET
        originals = {path: sha(path) for path in bundle.rglob("*") if path.is_file()}
        data = bundle / "Contents" / "测试归档"
    else:
        data = home / "测试"
    data.mkdir()
    (data / "config.json").write_text(json.dumps(CONFIG), encoding="utf-8")
    env = dict(os.environ, HOME=str(home), USERPROFILE=str(home), MEMODOCK_DATA_DIR=str(data),
               APPDATA=str(home / "Roaming"), LOCALAPPDATA=str(home / "Local"), CODEX_HOME=str(home / ".codex"))
    for name in ("GH_TOKEN", "GITHUB_TOKEN", "MEMODOCK_GITHUB_TOKEN", "MEMODOCK_UPDATE_STATUS", "MEMODOCK_UPDATE_FOLDER"):
        env.pop(name, None)
    old_digest = sha(exe)
    source = home / "source"
    source.mkdir()
    candidate = unpack(package, source)
    new_digest = sha(candidate)
    require(new_digest != old_digest, "Expected two different release binaries")
    with subprocess.Popen([exe], cwd=home, env=env) as app:
        try:
            initial = wait_for_app(data, exe, previous, app)
            require(initial["pid"] == app.pid, "Unexpected baseline desktop PID")
            verify_handoff(initial["port"])
        finally:
            app.terminate()
            app.wait(timeout=10)

    if legacy_bundle:
        original_db = (data / "memodock.db").stat()
    cases = ("bundle",) if legacy_bundle else ("corrupt", "crash", "upgrade")
    for case in cases:
        existing = set((data / "backups").glob("*.db"))
        stage = Path(tempfile.mkdtemp(prefix=".memodock-update-", dir=home))
        helper = stage / ("apply.exe" if WINDOWS_HOST else "apply")
        shutil.copy2(candidate if previous == "0.0.1" or new_helper else exe, helper)
        payload = stage / package.name
        shutil.copyfile(package, payload)
        if case == "corrupt":
            # 只改本次暂存副本的一个字节，保留包大小和原始发布摘要。
            with payload.open("r+b") as stream:
                stream.seek(-1, os.SEEK_END)
                last = stream.read(1)[0]
                stream.seek(-1, os.SEEK_END)
                stream.write(bytes([last ^ 1]))
        job = {"Target": TARGET, "Previous": previous, "Release": {
            "Version": VERSION, "Name": package.name, "Size": package.stat().st_size, "SHA256": sha(package)}}
        try:
            with subprocess.Popen([helper, "--memodock-update"], stdin=subprocess.PIPE, cwd=home, env=env) as updater:
                try:
                    updater.stdin.write(json.dumps(job).encode() + b"\n")
                    updater.stdin.close()
                    if case == "crash":
                        pid = wait_for_app(data, exe, VERSION, updater)["pid"]
                        require(sha(exe) == new_digest, "Crash injection did not target the new binary")
                        stop(pid, exe, crash=True)
                    code = updater.wait(timeout=100)
                finally:
                    if updater.poll() is None:
                        updater.kill()
            success = case == "upgrade"
            require((code == 0) == success, f"Unexpected updater exit code {code} during {case}")
            info = wait_for_app(data, exe, VERSION if success else previous)
            require(sha(exe) == (new_digest if success else old_digest), "Application binary mismatch")
            verify_data(data, info["port"])
            if case != "corrupt":
                verify_snapshot(data, existing)
            if case == "bundle":
                require(os.path.samestat(original_db, (data / "memodock.db").stat()), "Original archive was replaced")
                require(all(sha(path) == digest for path, digest in originals.items()), "Original Mac app files changed")
                require(any((data / "backups").glob("*.db")), "Legacy helper did not reach backup")
                print(f"Mac in-bundle archive protected, {previous} restored with Atlas intact")
            elif case == "corrupt":
                require(not list((data / "backups").glob("*.db")), "Corrupt package reached the backup phase")
                print(f"Corrupt package rejected, {previous} restarted with Atlas intact")
            elif case == "crash":
                layout = data / "desktop-layout.json"
                require(not layout.exists() or json.loads(layout.read_text(encoding="utf-8")).get("lastVersion") != VERSION,
                        "A failed launch must not mark the new version as seen")
                print(f"Automatic rollback OK, {VERSION} crash to {previous}")
            else:
                layout = data / "desktop-layout.json"
                deadline = time.monotonic() + 10
                while not layout.exists() or json.loads(layout.read_text(encoding="utf-8")).get("lastVersion") != VERSION:
                    require(time.monotonic() < deadline, "Desktop did not record the successful upgrade")
                    time.sleep(0.1)
                print(f"Changelog startup marker OK, {VERSION}")
                print(f"Upgrade OK, {previous} to {VERSION}, settings and Atlas retained")
        finally:
            info = current_app(data, exe)
            if info:
                stop(info["pid"], exe)


# 反馈过更新失败的版本需用旧助手实测。PR 环境只下载公开文件，运行前核对固定摘要。
def verify_legacy(packages, arch):
    previous = "0.0.15"
    current_name = download_name(arch)
    name = current_name.replace(f"-{VERSION}-", f"-{previous}-")
    digest = ("8004bb3f0b9c0ce07c1a12657c35fbb4d901d21a2bf31533cf02b31d7d9fdf6f" if WINDOWS_HOST else
              "6d7d3e020d8ee171a63afdc44bf8e91c31a77612827cbc276cd196391609892a")
    package = checked(packages, current_name)
    with tempfile.TemporaryDirectory(prefix="MemoDock 0.0.15 ") as temp:
        home = Path(temp).resolve()
        old = home / name
        subprocess.run(["curl", "-fsSL", "--proto", "=https", "--proto-redir", "=https", "--retry", "3",
                        f"https://github.com/Evvvvvvvan/MemoDock/releases/download/v{previous}/{name}",
                        "-o", old], check=True)
        require(sha(old) == digest, "Unexpected 0.0.15 package")
        exercise(home, old, package, previous)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arch", choices=["arm64", "x64"], default=DEFAULT_ARCH)
    parser.add_argument("--download", type=Path)
    parser.add_argument("--legacy", type=Path)
    parser.add_argument("packages", type=Path, nargs="?")
    parser.add_argument("old", type=Path, nargs="?")
    args = parser.parse_intermixed_args()
    if args.legacy:
        verify_legacy(args.legacy, args.arch)
    elif args.download:
        download_previous(args.download, args.arch)
    else:
        if not args.packages or not args.old:
            parser.error("Provide the current and previous package directories")
        previous, name = baseline(args.arch)
        if not WINDOWS_HOST and args.arch == "x64" and not (args.old / name).is_file():
            print(f"No {name} baseline in {args.old}; skipping Intel Mac upgrade check")
            raise SystemExit(0)
        old = checked(args.old, name)
        package = checked(args.packages, download_name(args.arch))
        if not WINDOWS_HOST and previous == "0.0.2":
            with tempfile.TemporaryDirectory(prefix="MemoDock legacy bundle ") as temp:
                exercise(Path(temp).resolve(), old, package, previous, legacy_bundle=True)
        with tempfile.TemporaryDirectory(prefix="MemoDock upgrade ") as temp:
            exercise(Path(temp).resolve(), old, package, previous)
        # 旧程序实际使用的是旧助手。本版将随包交付的助手也须独立验证。
        if previous != "0.0.1":
            with tempfile.TemporaryDirectory(prefix="MemoDock helper ") as temp:
                exercise(Path(temp).resolve(), old, package, previous, new_helper=True)
            print("Bundled helper and automatic backups OK")
