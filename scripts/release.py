"""维护桌面版本、核对安装文件与校验清单，发布已通过测试的原包。"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import platform
import plistlib
import re
import subprocess
import tempfile
import time
import zipfile

ROOT = Path(__file__).resolve().parents[1]
DESKTOP = json.loads((ROOT / "packages/desktop/package.json").read_text(encoding="utf-8"))
VERSION = DESKTOP["version"]
TAG = "v" + VERSION
PREFIX = "MemoDock-" + VERSION + "-"
MAC_ARM = (PREFIX + "macos-arm64.dmg", PREFIX + "macos-arm64.zip")
MAC_INTEL = (PREFIX + "macos-x64.dmg", PREFIX + "macos-x64.zip")
MAC = MAC_INTEL if platform.machine() == "x86_64" else MAC_ARM
WINDOWS = (PREFIX + "windows-x64-setup.exe", PREFIX + "windows-x64.zip", PREFIX + "windows-x64.exe")
EXTENSION = PREFIX + "browser-extension.zip"
FILES = MAC_ARM + MAC_INTEL + WINDOWS + (EXTENSION,)
CHECKSUMS = "SHA256SUMS.txt"
GUIDES = ("README.md", "README.zh-CN.md", "docs/guide.md", "docs/guide.zh-CN.md")


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def metadata():
    require(re.fullmatch(r"(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2}", VERSION)
            and VERSION != "0.0.0" and max(map(int, VERSION.split("."))) <= 65535, "请指定有效的三段式版本")
    require(isinstance(DESKTOP["buildNumber"], int) and DESKTOP["buildNumber"] >= 6, "Mac构建号无效")
    lock = json.loads((ROOT / "package-lock.json").read_text(encoding="utf-8"))
    root = json.loads((ROOT / "package.json").read_text(encoding="utf-8"))
    require(root["version"] == lock["version"] == lock["packages"][""]["version"]
            == lock["packages"]["packages/desktop"]["version"] == VERSION, "项目、桌面版本与锁文件不一致")
    title = f"MemoDock {VERSION}"
    notes = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8").split("\n## MemoDock ", 1)[0].strip()
    require(notes.startswith("## " + title + "\n") and len(notes) < 10000
            and re.search(r"[\u4e00-\u9fff]", notes) and re.search(r"[A-Za-z]+ [a-z]+ ", notes),
            "请补齐当前版本的中英文发布说明")
    # 桌面预览和离线历史共用分节与要点格式，避免发布后任一语言没有可读正文。
    for language in ("English", "中文"):
        marker = f"\n### {language} · "
        section = notes.partition(marker)[2].split("\n### ", 1)[0]
        require(notes.count(marker) == 1 and section.split("\n", 1)[0].strip()
                and re.search(r"^- \*\*[^\n*]+\*\* \S", section, re.M),
                f"请为{language}填写标题和可显示的更新要点")
    for name in GUIDES:
        text = (ROOT / name).read_text(encoding="utf-8")
        links = re.findall(r"/releases/download/([^)\s\"#]+)", text)
        require(links and all(link in {f"{TAG}/{f}" for f in (*FILES, CHECKSUMS)} for link in links),
                f"{name} 有缺失或过期的下载地址")
        require(all(f"{TAG}/{f}" in links for f in FILES), f"{name} 未列出全部安装文件")
    return title, notes


def bump():
    metadata()
    major, minor, patch = map(int, VERSION.split("."))
    require(patch < 65535, "补丁版本已到上限")
    new = f"{major}.{minor}.{patch + 1}"
    updates = {}
    for name in ("package.json", "packages/desktop/package.json", "package-lock.json"):
        path = ROOT / name
        manifest = json.loads(path.read_text(encoding="utf-8"))
        manifest["version"] = new
        if name == "package-lock.json":
            for workspace in ("", "packages/desktop"):
                manifest["packages"][workspace]["version"] = new
        if name == "packages/desktop/package.json":
            manifest["buildNumber"] += 1
        updates[path] = json.dumps(manifest, ensure_ascii=False, indent=2) + "\n"
    for name in (*GUIDES, "docs/windows-build.md"):
        path = ROOT / name
        # 版本号可紧跟标签前缀v，但不能匹配127.0.0.1等地址的一部分。
        updates[path] = re.sub(r"(?<![\d.])" + re.escape(VERSION) + r"(?!\d|\.\d)", new,
                               path.read_text(encoding="utf-8"))
    log = ROOT / "CHANGELOG.md"
    updates[log] = f"## MemoDock {new}\n\n\n" + log.read_text(encoding="utf-8")
    for path, content in updates.items():
        path.write_text(content, encoding="utf-8")
    print(f"v{new} · 请在CHANGELOG.md首节填写中英文说明后运行check")


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def pack_extension(directory):
    source = ROOT / "packages/extension/dist"
    require((source / "manifest.json").is_file(), "请先构建浏览器扩展")
    directory.mkdir(parents=True, exist_ok=True)
    with zipfile.ZipFile(directory / EXTENSION, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        for path in sorted(source.rglob("*")):
            require(not path.is_symlink(), "扩展目录不能包含符号链接")
            if path.is_file():
                archive.write(path, path.relative_to(source).as_posix())


def verify(directory, names=FILES, seal=False):
    # 只接受这一版的产物，禁止混入旧版本或测试程序。
    paths = [directory / name for name in sorted(names)]
    for path in paths:
        require(path.is_file() and not path.is_symlink() and path.stat().st_size > 0, f"缺少 {path.name}")
        if path.suffix == ".exe":
            with path.open("rb") as exe:
                require(exe.read(2) == b"MZ", f"{path.name} 不是Windows程序")
        if path.suffix == ".zip":
            with zipfile.ZipFile(path) as archive:
                mac = path.name in MAC_ARM + MAC_INTEL
                root = "MemoDock.app/" if mac else "MemoDock/"
                entries = archive.namelist()
                require(len(entries) == len(set(entries)) and archive.testzip() is None, f"{path.name} 无法完整解压")
                prefix = ""
                if path.name != EXTENSION:
                    resources = "Contents/Resources" if mac else "Resources"
                    prefix = f"{root}{resources}/licenses/MemoDock-"
                # Windows检出可能使用CRLF，跨平台核对时仅统一换行。
                for notice in ("LICENSE", "NOTICE"):
                    member = prefix + notice
                    expected = (ROOT / notice).read_bytes().replace(b"\r\n", b"\n")
                    require(member in entries and archive.read(member).replace(b"\r\n", b"\n") == expected,
                            f"{path.name} 缺少 {notice} 或内容与仓库不符")
                if path.name == EXTENSION:
                    required = {"LICENSE", "NOTICE", "manifest.json", "panel.html", "popup.html", "panel.css", "panel.js",
                                "background.js", "content.js", "_locales/en/messages.json", "_locales/zh_CN/messages.json"}
                    require(required.issubset(entries) and all(
                        n in required or re.fullmatch(r"(icons|platforms)/[\w-]+\.(png|svg|ico)", n) for n in entries
                    ), "浏览器扩展文件有缺失或多余内容")
                    extension = json.loads(archive.read("manifest.json"))
                    require(extension["manifest_version"] == 3 and extension["short_name"] == "MemoDock" and
                            b"/api/handoff" in archive.read("background.js"), "浏览器扩展版本不正确")
                    continue
                require(all(n.startswith(root) and ".." not in Path(n).parts and
                            not n.endswith((".test.exe", ".db", ".log", ".env", ".sqlite")) for n in entries),
                        f"{path.name} 内含非发行文件")
                require(any(n.endswith("/licenses/KaTeX-LICENSE") for n in entries), "缺少第三方声明")
                if mac:
                    # 在汇总包的Windows机器上也要核对Mach-O文件头，防止两份ZIP同架构或错名。
                    cpu = 0x01000007 if path.name in MAC_INTEL else 0x0100000C
                    with archive.open(root + "Contents/MacOS/MemoDock") as binary:
                        require(binary.read(8) == bytes.fromhex("cffaedfe") + cpu.to_bytes(4, "little"),
                                f"{path.name} 与Mac程序架构不符")
                if path.name == WINDOWS[1]:
                    binary = archive.read("MemoDock/MemoDock.exe")
                    require(binary == (directory / WINDOWS[2]).read_bytes(), "独立EXE与ZIP内程序不一致")
                    for name in entries:
                        if name.startswith("MemoDock/Resources/") and not name.endswith(("/", ".ico")):
                            require(archive.read(name) in binary, f"独立EXE未内嵌 {name}")
    manifest = directory / CHECKSUMS
    hashes = {p.name: sha(p) for p in paths}
    lines = [digest + "  " + name for name, digest in hashes.items()]
    if seal:
        require({p.name for p in directory.iterdir()} == {*names, CHECKSUMS}, "发布目录不是同一批构建")
        # Windows构建安装程序前，跨平台传来的原包已有校验清单。
        original = manifest.read_text(encoding="ascii").splitlines()
        require(original == [line for line in lines if not line.endswith(WINDOWS[0])], "安装前后原包不一致")
        manifest.write_bytes(("\n".join(lines) + "\n").encode("ascii"))
    checks = manifest.read_text(encoding="ascii").splitlines()
    require(all(line in checks for line in lines) and len(checks) == len(FILES), "校验清单不一致")
    if names == FILES:
        require({p.name for p in directory.iterdir()} == {*names, CHECKSUMS}, "多余的发布文件")
    print("SHA-256 OK", *sorted(names))
    return {**hashes, CHECKSUMS: sha(manifest)}


def check_mac(directory, activate=False):
    verify(directory, MAC)
    with tempfile.TemporaryDirectory(prefix="MemoDock release ") as temp:
        root = Path(temp)
        mount = root / "volume"
        mount.mkdir()
        subprocess.run(["ditto", "-x", "-k", directory / MAC[1], root], check=True)
        subprocess.run(["hdiutil", "verify", "-quiet", directory / MAC[0]], check=True)
        subprocess.run(["hdiutil", "attach", "-readonly", "-quiet", "-nobrowse", "-noautoopen",
                        "-mountpoint", mount, directory / MAC[0]], check=True)
        try:
            require(os.readlink(mount / "Applications") == "/Applications", "无法拖到应用程序目录")
            app = "MemoDock.app"
            info = plistlib.loads((root / app / "Contents/Info.plist").read_bytes())
            require(info["CFBundleIdentifier"] == "com.memodock.desktop"
                    and info["CFBundleShortVersionString"] == VERSION
                    and info["CFBundleVersion"] == str(DESKTOP["buildNumber"]), "Mac应用标识或版本不匹配")
            for path in (root / app, mount / app):
                subprocess.run(["codesign", "--verify", "--strict", "--deep", path], check=True)
            # 比对安装镜像内的完整应用，运行与之相同的解压副本。
            subprocess.run(["diff", "-qr", root / app, mount / app], check=True)
        finally:
            subprocess.run(["hdiutil", "detach", "-quiet", mount], check=True)
        print("Mac DMG and ZIP match")
        distribution = subprocess.run(["syspolicy_check", "distribution", root / app])
        if distribution.returncode:
            print("::warning::Apple distribution check failed. First launch may be blocked by Gatekeeper.")
        subprocess.run(["python3", "-B", ROOT / "scripts/check-desktop.py",
                        root / app / "Contents/MacOS/MemoDock", "--launch"], check=True)
        if activate:
            activate_mac(root / app)


def activate_mac(source):
    # 只切换本维护工作区的日常程序。数据目录和已配置的Stdio路径保持不变。
    import fcntl
    data = Path.home() / ".memodock"
    folder = "mac-x64" if MAC == MAC_INTEL else "mac-arm64"
    app = ROOT / "packages/desktop/release/viva" / folder / "MemoDock.app"
    binary = app / "Contents/MacOS/MemoDock"
    require(binary.is_file() and not app.is_symlink(), "未找到日常应用，请核对安装路径")
    old = plistlib.loads((app / "Contents/Info.plist").read_bytes())
    require(old["CFBundleIdentifier"] == "com.memodock.desktop", "目标应用不匹配")
    backup = app.parents[2] / "rollback" / time.strftime("%Y%m%d-%H%M%S")
    with (data / "desktop.lock").open("rb") as lock, tempfile.TemporaryDirectory(dir=app.parent) as temp:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit("请保存手写内容并退出正在运行的记忆坞")
        staged = Path(temp) / app.name
        subprocess.run(["ditto", source, staged], check=True)
        subprocess.run(["diff", "-qr", source, staged], check=True)
        subprocess.run(["codesign", "--verify", "--deep", "--strict", staged], check=True)
        backup.mkdir(mode=0o700, parents=True)
        previous = backup / app.name
        app.rename(previous)
        print("Rollback copy:", previous, flush=True)
        try:
            staged.rename(app)
            fcntl.flock(lock, fcntl.LOCK_UN)
            subprocess.run(["open", "-n", app], check=True)
            state = data / "runtime.json"
            for _ in range(150):
                time.sleep(0.2)
                if not state.is_file():
                    continue
                info = json.loads(state.read_text())
                if info["version"] != VERSION or not Path(info["dataDir"]).samefile(data):
                    continue
                pid = str(int(info["pid"]))
                loaded = subprocess.run(["lsof", "-a", "-p", pid, "-d", "txt", "-Fi", binary],
                                        capture_output=True, text=True)
                if loaded.returncode == 0 and f"i{binary.stat().st_ino}" in loaded.stdout.splitlines():
                    print("Running", VERSION, "PID", pid, binary, sha(binary))
                    return
            raise RuntimeError("未确认运行中的版本和程序文件")
        except Exception:
            # 程序尚未启动时可直接恢复；正在运行时保留现场和回退包。
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError as error:
                raise RuntimeError(f"已有实例运行，保留旧版于 {previous}") from error
            if app.exists():
                app.rename(staged)
            previous.rename(app)
            raise


def publish(directory):
    title, notes = metadata()
    hashes = verify(directory)
    repo = os.environ["GITHUB_REPOSITORY"]
    commit = os.environ["GITHUB_SHA"]
    require(repo == "Evvvvvvvan/MemoDock" and os.environ["GITHUB_REF"] == "refs/heads/main", "仅从本项目主分支发布")

    def api(endpoint, *args):
        data = subprocess.check_output(["gh", "api", f"repos/{repo}/{endpoint}", *args])
        return json.loads(data)

    require(api("commits/main")["sha"] == commit, "主分支已更新，请使用最新提交")
    releases = api("releases?per_page=100")
    current = next((r for r in releases if r["tag_name"] == TAG), None)
    if current and not current["draft"]:
        require(api("commits/" + TAG)["sha"] == commit and not current["prerelease"]
                and api("releases/latest")["id"] == current["id"], "已发布版本不可覆盖，请递增版本")
        print("Already published", current["html_url"])
        return
    # 旧Preview编号更高，只在正式发布序列中判断是否前进。
    for release in releases:
        tag = release["tag_name"]
        if not release["draft"] and not release["prerelease"] and re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
            require(tuple(map(int, VERSION.split("."))) > tuple(map(int, tag[1:].split("."))), "版本必须高于已发布版本")
    refs = api("git/matching-refs/tags/" + TAG)
    require(not any(r["ref"] == "refs/tags/" + TAG for r in refs), "存在同名标签，停止发布")
    if not current:
        # 草稿列表可能延迟刷新，以创建回执中的发布ID为准。
        current = api("releases", "-X", "POST", "-f", "tag_name=" + TAG, "-f", "target_commitish=" + commit,
                      "-f", "name=" + title, "-f", "body=" + notes, "-F", "draft=true", "-F", "prerelease=false")
    require(current["draft"] and current["tag_name"] == TAG and current["target_commitish"] == commit
            and current["name"] == title and current["body"].replace("\r\n", "\n").strip() == notes,
            "同名草稿不属于本次发布")
    # 重试只在同一提交的草稿内补齐文件，不替换任何已发布包。
    assets = {item["name"]: item for item in current["assets"]}
    require(assets.keys() <= hashes.keys(), "草稿包含其他文件")
    missing = [directory / f for f in hashes if f not in assets or assets[f].get("digest") != "sha256:" + hashes[f]]
    endpoint = f"releases/{current['id']}"
    if missing:
        # 上传前先核对CLI按标签解析到的草稿，避免指向其他发布。
        for delay in (0, 1, 2, 4, 8):
            time.sleep(delay)
            view = subprocess.run(["gh", "release", "view", TAG, "--repo", repo, "--json", "isDraft,databaseId"],
                                  stdout=subprocess.PIPE)
            if view.returncode == 0:
                info = json.loads(view.stdout)
                require(info["isDraft"] and str(info["databaseId"]) == str(current["id"]), "发布ID不一致")
                break
        else:
            raise SystemExit("GitHub尚未返回目标草稿，请重试发布作业")
        subprocess.run(["gh", "release", "upload", TAG, *missing, "--repo", repo, "--clobber"], check=True)
    for delay in (0, 1, 2, 4, 8):
        time.sleep(delay)
        draft = api(endpoint)
        require(draft["draft"] and draft["target_commitish"] == commit, "草稿状态已变更")
        uploaded = {a["name"]: a.get("digest") for a in draft["assets"] if a["state"] == "uploaded"}
        if len(draft["assets"]) == len(hashes) and uploaded == {k: "sha256:" + v for k, v in hashes.items()}:
            break
    else:
        raise SystemExit("草稿文件摘要不匹配")
    require(api("commits/main")["sha"] == commit, "主分支已更新，保留草稿")
    published = api(endpoint, "-X", "PATCH", "-F", "draft=false", "-F", "prerelease=false", "-f", "make_latest=true")
    require(not published["draft"] and not published["prerelease"], "请核对发布状态")
    for delay in (0, 1, 2, 4, 8):
        time.sleep(delay)
        latest = subprocess.run(["gh", "api", f"repos/{repo}/releases/latest"], stdout=subprocess.PIPE)
        if latest.returncode == 0 and json.loads(latest.stdout)["id"] == published["id"]:
            break
    else:
        raise SystemExit("发布页尚未指向新版本，请核对Latest")
    require(api("commits/" + TAG)["sha"] == commit, "请核对发布标签")
    print("Published", published["html_url"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["bump", "check", "extension", "seal", "verify", "check-mac", "activate-mac", "publish"])
    parser.add_argument("directory", type=Path, nargs="?", default=Path("bundle"))
    args = parser.parse_args()
    if args.mode == "bump":
        bump()
    elif args.mode == "check":
        metadata()
        print(TAG)
    elif args.mode == "extension":
        pack_extension(args.directory)
    elif args.mode == "publish":
        publish(args.directory)
    elif args.mode in ("check-mac", "activate-mac"):
        check_mac(args.directory, activate=args.mode == "activate-mac")
    else:
        verify(args.directory, seal=args.mode == "seal")
