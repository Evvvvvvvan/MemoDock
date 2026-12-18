"""macOS桌面构建只需要Go和Command Line Tools。"""
from pathlib import Path
import json
import os
import platform
import plistlib
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parent
VIVA = ROOT / "viva"
DIST = ROOT / "dist"
VERSION = json.loads((ROOT / "package.json").read_text())["version"]


def output(*args):
    return subprocess.check_output(args, cwd=VIVA, text=True).strip()


def build():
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
        env = os.environ.copy()
        for key in ("CGO_CFLAGS", "CGO_LDFLAGS"):
            env[key] = (env.get(key) or "-O2 -g") + " -mmacosx-version-min=14.0"
        binary = DIST / "MemoDock"
        subprocess.run(["go", "build", "-mod=vendor", "-trimpath", "-ldflags=-s -w",
                        "-o", binary, "."], cwd=src, env=env, check=True)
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
    for name in ("trayTemplate.png", "trayTemplate@2x.png", "math/katex.min.js"):
        shutil.copy2(ROOT / "assets" / name, assets)


def package():
    output_dir = ROOT / "release/viva/mac-arm64"
    output_dir.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".build-", dir=output_dir) as temp:
        app = Path(temp) / "MemoDock.app"
        contents = app / "Contents"
        resources = contents / "Resources"
        licenses = resources / "licenses"
        licenses.mkdir(parents=True)
        (contents / "MacOS").mkdir()
        info = dict(CFBundleName="MemoDock", CFBundleDisplayName="MemoDock",
                    CFBundleExecutable="MemoDock", CFBundleIdentifier="com.memodock.desktop",
                    CFBundleIconFile="icon.icns", CFBundlePackageType="APPL",
                    CFBundleInfoDictionaryVersion="6.0", CFBundleShortVersionString=VERSION,
                    CFBundleVersion=VERSION, LSMinimumSystemVersion="14.0",
                    LSApplicationCategoryType="public.app-category.productivity",
                    NSHighResolutionCapable=True, NSPrincipalClass="NSApplication",
                    NSAppTransportSecurity=dict(NSAllowsLocalNetworking=True))
        (contents / "Info.plist").write_bytes(plistlib.dumps(info))
        shutil.copy2(DIST / "MemoDock", contents / "MacOS")
        copy_assets(resources / "assets")
        shutil.copy2(ROOT / "assets/icon.icns", resources)
        shutil.copy2(ROOT / "assets/math/LICENSE", licenses / "KaTeX-LICENSE")
        shutil.copy2(Path(output("go", "env", "GOROOT")) / "LICENSE", licenses / "Go-LICENSE")
        viva = Path(output("go", "list", "-m", "-f", "{{.Dir}}", "github.com/vivaui/viva"))
        for name in ("LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"):
            shutil.copy2(viva / name, licenses / ("Viva-" + name))

        for module, name in (("github.com/ebitengine/purego", "purego"), ("golang.org/x/sys", "x-sys")):
            src = Path(output("go", "list", "-m", "-f", "{{.Dir}}", module))
            shutil.copy2(src / "LICENSE", licenses / (name + "-LICENSE"))

        # 先验签和压缩，再替换该版本输出，避免把部分构建留给用户。
        archive = Path(temp) / f"MemoDock-{VERSION}-viva-arm64.zip"
        for path in [app, *app.rglob("*")]:
            path.chmod(0o755 if path.is_dir() or path == contents / "MacOS/MemoDock" else 0o644)
        subprocess.run(["codesign", "--force", "--sign", "-", "--timestamp=none", app], check=True)
        subprocess.run(["codesign", "--verify", "--deep", "--strict", app], check=True)
        subprocess.run(["ditto", "-c", "-k", "--norsrc", "--zlibCompressionLevel", "9", "--keepParent", app, archive], check=True)
        archive.chmod(0o644)
        dest = output_dir / app.name
        previous = Path(temp) / "previous.app"
        if dest.exists():
            dest.rename(previous)
        try:
            app.rename(dest)
            archive.replace(output_dir.parent / archive.name)
        except OSError:
            if dest.exists():
                dest.rename(app)
            if previous.exists():
                previous.rename(dest)
            raise
        print(dest, archive.name)


if __name__ == "__main__":
    if platform.system() != "Darwin" or platform.machine() != "arm64":
        sys.exit("请在Apple Silicon Mac构建桌面应用")
    build()
    if sys.argv[1:] != ["build"]:
        package()
