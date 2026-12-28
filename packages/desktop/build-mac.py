"""macOS桌面构建只需要Go和Command Line Tools。"""
from pathlib import Path
import argparse
import json
import os
import platform
import plistlib
import shutil
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parent
VIVA = ROOT / "viva"
DIST = ROOT / "dist"
PACKAGE = json.loads((ROOT / "package.json").read_text())
VERSION = PACKAGE["version"]


def output(*args):
    return subprocess.check_output(args, cwd=VIVA, text=True).strip()


def build(arch):
    DIST.mkdir(exist_ok=True)
    # Viva的macOS后端默认编译网页宿主。仅在本次构建中排除这个可选组件，不改模块缓存。
    with tempfile.TemporaryDirectory(prefix="memodock-native-") as temp:
        src = Path(temp) / "viva"
        shutil.copytree(VIVA, src)
        subprocess.run(["go", "mod", "vendor"], cwd=src, check=True)
        darwin = src / "vendor/github.com/vivaui/viva/internal/platform/darwin"
        (darwin / "web_darwin.m").unlink()
        shutil.copyfile(ROOT / "scripts/native-host.go.txt", darwin / "web_darwin.go")
        # 链接下限与应用包LSMinimumSystemVersion一致，避免默认继承构建机的SDK版本。
        env = dict(os.environ, GOARCH="amd64" if arch == "x64" else "arm64", CGO_ENABLED="1")
        for key in ("CGO_CFLAGS", "CGO_LDFLAGS"):
            env[key] = (env.get(key) or "-O2 -g") + " -mmacosx-version-min=14.0"
        binary = DIST / "MemoDock"
        subprocess.run(["go", "build", "-mod=vendor", "-trimpath",
                        f"-ldflags=-s -w -X memodock/desktop/backend.version={VERSION}",
                        "-o", binary, "."], cwd=src, env=env, check=True)
        if output("lipo", "-archs", binary) != ("x86_64" if arch == "x64" else "arm64"):
            raise RuntimeError("桌面程序与目标架构不符")
        linked = output("otool", "-L", binary)
        if "WebKit.framework" in linked or "libnode" in linked:
            raise RuntimeError("请检查桌面平台依赖")

        tool = Path(temp) / "prepare-icons"
        subprocess.run(["clang", "-Os", "-fno-modules", "-DMD_PREPARE_ICONS", "-framework", "Cocoa",
                        VIVA / "icons_darwin.m", "-o", tool], check=True)
        files = sorted(p for p in (ROOT.parent / "shared/platforms").iterdir()
                       if p.suffix in {".png", ".svg", ".ico"})
        if not files or len({p.stem for p in files}) != len(files):
            raise RuntimeError("平台图标缺失或重名")
        pixels = subprocess.check_output([tool, *files])
        stride = 40 * 40 * 4
        if len(pixels) != stride * len(files):
            raise RuntimeError("平台图标像素数量不符")
        assets = DIST / "native-assets"
        icons = assets / "platforms"
        icons.mkdir(parents=True, exist_ok=True)
        for i, source in enumerate(files):
            (icons / (source.stem + ".bgra")).write_bytes(pixels[i * stride:(i + 1) * stride])
        copy_assets(assets)


def copy_assets(assets):
    # 与网页共用图标清单。文件加载器原样复制资源，原生窗口无需执行网页脚本。
    if assets != DIST / "native-assets":
        (assets / "platforms").mkdir(parents=True, exist_ok=True)
        for source in (ROOT.parent / "shared/platforms").iterdir():
            if source.suffix in {".png", ".svg", ".ico"}:
                shutil.copy2(DIST / "native-assets/platforms" / (source.stem + ".bgra"), assets / "platforms")
    shutil.copyfile(ROOT.parents[1] / "CHANGELOG.md", assets / "CHANGELOG.md")
    for name in ("trayTemplate.png", "trayTemplate@2x.png", "math/katex.min.js"):
        shutil.copy2(ROOT / "assets" / name, assets)


def create_dmg(app, image):
    # 镜像与 ZIP 复用同一个已签名的应用。镜像根目录只放应用和拖拽安装入口。
    app.parent.chmod(0o755)
    (app.parent / "Applications").symlink_to("/Applications")
    # 临时构建目录中的镜像可以重试，保留磁盘工具的诊断输出。
    for delay in (0, 2, 5):
        time.sleep(delay)
        result = subprocess.run(["hdiutil", "create", "-ov", "-fs", "HFS+", "-format", "UDZO",
                                 "-volname", f"MemoDock {VERSION}", "-srcfolder", app.parent, image])
        if result.returncode != 0:
            continue
        result = subprocess.run(["hdiutil", "verify", image])
        if result.returncode == 0:
            break
    result.check_returncode()
    mount = image.parent / "mounted"
    mount.mkdir()
    subprocess.run(["hdiutil", "attach", "-quiet", "-readonly", "-nobrowse", "-noautoopen",
                    "-mountpoint", mount, image], check=True)
    try:
        if os.readlink(mount / "Applications") != "/Applications":
            raise RuntimeError("安装镜像中的应用程序目录链接无效")
        installed = mount / app.name
        binary = "Contents/MacOS/MemoDock"
        subprocess.run(["cmp", app / binary, installed / binary], check=True)
        subprocess.run(["codesign", "--verify", "--deep", "--strict", installed], check=True)
    finally:
        subprocess.run(["hdiutil", "detach", "-quiet", mount], check=True)
    image.chmod(0o644)


def package(arch, release=False):
    output_dir = ROOT / f"release/viva/mac-{arch}"
    output_dir.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".build-", dir=output_dir) as temp:
        app = Path(temp) / "volume" / "MemoDock.app"
        contents = app / "Contents"
        resources = contents / "Resources"
        licenses = resources / "licenses"
        licenses.mkdir(parents=True)
        (contents / "MacOS").mkdir()
        # 系统版本号须为数字，完整的预览版标识保留在包说明和运行时中。
        # 对外版本从0.0.1起算，构建号接续历史版本，避免系统把新包判定成旧包。
        build_number = str(PACKAGE["buildNumber"])
        info = dict(CFBundleName="MemoDock", CFBundleDisplayName="MemoDock",
                    CFBundleExecutable="MemoDock", CFBundleIdentifier="com.memodock.desktop",
                    CFBundleIconFile="icon.icns", CFBundlePackageType="APPL",
                    CFBundleInfoDictionaryVersion="6.0", CFBundleShortVersionString=VERSION,
                    CFBundleVersion=build_number, CFBundleGetInfoString=f"MemoDock {VERSION}",
                    LSMinimumSystemVersion="14.0",
                    LSApplicationCategoryType="public.app-category.productivity",
                    NSHighResolutionCapable=True, NSPrincipalClass="NSApplication",
                    NSLocalNetworkUsageDescription="Pair with another device to transfer selected chats and project memories. 配对另一台设备以传输选中的对话和项目记忆。",
                    NSAppTransportSecurity=dict(NSAllowsLocalNetworking=True))
        (contents / "Info.plist").write_bytes(plistlib.dumps(info))
        shutil.copy2(DIST / "MemoDock", contents / "MacOS")
        copy_assets(resources / "assets")
        shutil.copy2(ROOT / "assets/icon.icns", resources)
        for name in ("LICENSE", "NOTICE"):
            shutil.copy2(ROOT.parents[1] / name, licenses / f"MemoDock-{name}")
        shutil.copy2(ROOT / "assets/math/LICENSE", licenses / "KaTeX-LICENSE")
        shutil.copy2(Path(output("go", "env", "GOROOT")) / "LICENSE", licenses / "Go-LICENSE")
        viva = Path(output("go", "list", "-m", "-f", "{{.Dir}}", "github.com/vivaui/viva"))
        for name in ("LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"):
            shutil.copy2(viva / name, licenses / ("Viva-" + name))

        for module, name in (("github.com/ebitengine/purego", "purego"), ("golang.org/x/sys", "x-sys"),
                             ("github.com/ledongthuc/pdf", "pdf"), ("golang.org/x/net", "x-net"),
                             ("golang.org/x/text", "x-text")):
            src = Path(output("go", "list", "-m", "-f", "{{.Dir}}", module))
            shutil.copy2(src / "LICENSE", licenses / (name + "-LICENSE"))

        # 先验签和压缩，再替换该版本输出，避免把部分构建留给用户。
        archive = Path(temp) / f"MemoDock-{VERSION}-macos-{arch}.zip"
        subprocess.run(["codesign", "--force", "--sign", "-", "--timestamp=none", app], check=True)
        for path in [app, *app.rglob("*")]:
            path.chmod(0o755 if path.is_dir() or path == contents / "MacOS/MemoDock" else 0o644)
        subprocess.run(["codesign", "--verify", "--deep", "--strict", app], check=True)
        subprocess.run(["ditto", "-c", "-k", "--norsrc", "--zlibCompressionLevel", "9", "--keepParent", app, archive], check=True)
        archive.chmod(0o644)
        outputs = [(app, output_dir / app.name), (archive, output_dir.parent / archive.name)]
        if release:
            image = archive.with_suffix(".dmg")
            create_dmg(app, image)
            outputs.append((image, output_dir.parent / image.name))
        # 回滚时也要保留同一批次的应用、压缩包和镜像。
        staged = []
        try:
            for source, dest in outputs:
                previous = Path(temp) / ("previous-" + dest.name)
                if dest.exists():
                    dest.rename(previous)
                staged.append((source, dest, previous))
                source.rename(dest)
        except OSError:
            for source, dest, previous in reversed(staged):
                if dest.exists():
                    dest.rename(source)
                if previous.exists():
                    previous.rename(dest)
            raise
        print(*(dest for _, dest in outputs))


if __name__ == "__main__":
    native = {"arm64": "arm64", "x86_64": "x64"}.get(platform.machine())
    if platform.system() != "Darwin" or not native:
        sys.exit("请在Apple Silicon或Intel Mac构建桌面应用")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("build", "package", "release"), nargs="?", default="package")
    parser.add_argument("--arch", choices=("arm64", "x64"), default=native)
    args = parser.parse_args()
    build(args.arch)
    if args.action != "build":
        package(args.arch, release=args.action == "release")
