"""核对桌面预览版的版本、四个安装文件与校验清单，发布已通过测试的原包。"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time
import zipfile

ROOT = Path(__file__).resolve().parents[1]
VERSION = json.loads((ROOT / "packages/desktop/package.json").read_text(encoding="utf-8"))["version"]
TAG = "v" + VERSION
PREFIX = "MemoDock-" + VERSION + "-"
MAC = (PREFIX + "macos-arm64.dmg", PREFIX + "macos-arm64.zip")
WINDOWS = (PREFIX + "windows-x64-setup.exe", PREFIX + "windows-x64.zip")
FILES = MAC + WINDOWS
CHECKSUMS = "SHA256SUMS.txt"


def require(ok, message):
    if not ok:
        raise SystemExit(message)


def metadata():
    match = re.fullmatch(r"(\d+\.\d+\.\d+)-preview\.([1-9]\d*)", VERSION)
    require(match and int(match[2]) <= 65535, "请指定有效的桌面预览版本")
    lock = json.loads((ROOT / "package-lock.json").read_text(encoding="utf-8"))
    require(lock["packages"]["packages/desktop"]["version"] == VERSION, "桌面版本与锁文件不一致")
    title = f"MemoDock {match[1]} Preview {match[2]}"
    notes = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8").split("\n## MemoDock ", 1)[0].strip()
    require(notes.startswith("## " + title + "\n") and len(notes) < 10000, "请补齐当前版本的发布说明")
    for name in ("README.md", "README.zh-CN.md", "docs/guide.md", "docs/guide.zh-CN.md"):
        text = (ROOT / name).read_text(encoding="utf-8")
        links = re.findall(r"/releases/download/([^)\s\"#]+)", text)
        require(links and all(link in {f"{TAG}/{f}" for f in (*FILES, CHECKSUMS)} for link in links),
                f"{name} 有缺失或过期的下载地址")
        if name.startswith("README"):
            require(all(f"{TAG}/{f}" in links for f in FILES), f"{name} 未列出全部安装文件")
    return title, notes


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def verify(directory, names=FILES, seal=False):
    # 只接受这一版的产物，禁止混入旧版本或测试程序。
    paths = [directory / name for name in sorted(names)]
    for path in paths:
        require(path.is_file() and not path.is_symlink() and path.stat().st_size > 0, f"缺少 {path.name}")
        if path.suffix == ".zip":
            with zipfile.ZipFile(path) as archive:
                root = "MemoDock.app/" if path.name in MAC else "MemoDock/"
                entries = archive.namelist()
                require(len(entries) == len(set(entries)) and archive.testzip() is None, f"{path.name} 无法完整解压")
                require(all(n.startswith(root) and ".." not in Path(n).parts and
                            not n.endswith((".test.exe", ".db", ".log", ".env", ".sqlite")) for n in entries),
                        f"{path.name} 内含非发行文件")
                require(any(n.endswith("/licenses/KaTeX-LICENSE") for n in entries), "缺少第三方声明")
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


def check_mac(directory):
    verify(directory, MAC)
    with tempfile.TemporaryDirectory(prefix="MemoDock preview ") as temp:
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
            for path in (root / app, mount / app):
                subprocess.run(["codesign", "--verify", "--strict", "--deep", path], check=True)
            # 比对安装镜像内的完整应用，运行与之相同的解压副本。
            subprocess.run(["diff", "-qr", root / app, mount / app], check=True)
        finally:
            subprocess.run(["hdiutil", "detach", "-quiet", mount], check=True)
        print("Mac DMG and ZIP match")
        subprocess.run(["python3", "-B", ROOT / "scripts/check-desktop.py",
                        root / app / "Contents/MacOS/MemoDock", "--launch"], check=True)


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
    current = next((r for r in api("releases?per_page=100") if r["tag_name"] == TAG), None)
    if current and not current["draft"]:
        require(api("commits/" + TAG)["sha"] == commit, "已发布版本不可覆盖，请递增预览版本")
        print("Already published", current["html_url"])
        return
    refs = api("git/matching-refs/tags/" + TAG)
    require(not any(r["ref"] == "refs/tags/" + TAG for r in refs), "存在同名标签，停止发布")
    if not current:
        # 草稿列表可能延迟刷新，以创建回执中的发布ID为准。
        current = api("releases", "-X", "POST", "-f", "tag_name=" + TAG, "-f", "target_commitish=" + commit,
                      "-f", "name=" + title, "-f", "body=" + notes, "-F", "draft=true", "-F", "prerelease=true")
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
    published = api(endpoint, "-X", "PATCH", "-F", "draft=false", "-F", "prerelease=true")
    require(not published["draft"] and published["prerelease"], "请核对预发布状态")
    for delay in (0, 1, 2, 4, 8):
        time.sleep(delay)
        if any(r["ref"] == "refs/tags/" + TAG for r in api("git/matching-refs/tags/" + TAG)):
            break
    require(api("commits/" + TAG)["sha"] == commit, "请核对发布标签")
    print("Published", published["html_url"])


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=["check", "seal", "verify", "check-mac", "publish"])
    parser.add_argument("directory", type=Path, nargs="?", default=Path("bundle"))
    args = parser.parse_args()
    if args.mode == "check":
        metadata()
        print(TAG)
    elif args.mode == "publish":
        publish(args.directory)
    elif args.mode == "check-mac":
        check_mac(args.directory)
    else:
        verify(args.directory, seal=args.mode == "seal")
