"""在 Windows 本机或 macOS/Linux 上构建 Windows x64，使用 Viva 生成 NSIS 安装器。"""
from pathlib import Path
import argparse
import hashlib
import io
import json
import os
import shutil
import struct
import subprocess
import tempfile
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parent
VIVA = ROOT / "viva"
VERSION = json.loads((ROOT / "package.json").read_text(encoding="utf-8"))["version"]
OUTPUT = ROOT / "release/viva" / f"MemoDock-{VERSION}-windows-x64.zip"
SQLITE = "sqlite-amalgamation-3550000"
SQLITE_URL = f"https://www.sqlite.org/2026/{SQLITE}.zip"
SQLITE_SHA3 = "d1ae05ff834bde94ce8d795034d3727ea12fae09711b96703539ba580b824214"
TARGET = "x86_64-windows-gnu"


def build_sqlite(work):
    source = os.environ.get("MEMODOCK_SQLITE_ZIP")
    if source:
        archive = Path(source)
    else:
        archive = work / "sqlite.zip"
        with urllib.request.urlopen(SQLITE_URL, timeout=90) as response, archive.open("wb") as out:
            shutil.copyfileobj(response, out)
    data = archive.read_bytes()
    if hashlib.sha3_256(data).hexdigest() != SQLITE_SHA3:
        raise SystemExit("SQLite源码包的SHA3-256校验失败")
    with zipfile.ZipFile(io.BytesIO(data)) as files:
        for name in ("sqlite3.c", "sqlite3.h"):
            (work / name).write_bytes(files.read(f"{SQLITE}/{name}"))
    subprocess.run(["zig", "cc", "-target", TARGET, "-Os", "-DSQLITE_ENABLE_FTS5",
                    "-DSQLITE_OMIT_LOAD_EXTENSION", "-c", "sqlite3.c", "-o", "sqlite3.o"],
                   cwd=work, check=True)
    subprocess.run(["zig", "ar", "rcs", "libsqlite3.a", "sqlite3.o"], cwd=work, check=True)


def build_resources(work):
    # 直接复用桌面图标中的多尺寸 PNG，供资源管理器、快捷方式和安装器使用。
    source = (ROOT / "assets/icon.icns").read_bytes()
    images = {}
    pos = 8
    while pos < len(source):
        size = struct.unpack_from(">I", source, pos + 4)[0]
        if size < 8 or pos + size > len(source):
            raise SystemExit("桌面图标文件损坏")
        image = source[pos + 8:pos + size]
        pos += size
        if image.startswith(b"\x89PNG\r\n\x1a\n"):
            width, height = struct.unpack_from(">II", image, 16)
            if width == height and width <= 256:
                images[width] = image
    if not {32, 256}.issubset(images):
        raise SystemExit("桌面图标缺少 Windows 需要的尺寸")
    offset = 6 + 16 * len(images)
    with (work / "MemoDock/Resources/icon.ico").open("wb") as icon:
        icon.write(struct.pack("<HHH", 0, 1, len(images)))
        for width, image in sorted(images.items()):
            n = width % 256
            icon.write(struct.pack("<BBBBHHII", n, n, 0, 0, 1, 32, len(image), offset))
            offset += len(image)
        for _, image in sorted(images.items()):
            icon.write(image)


def build_exe(work, binary):
    # 发布包与验收程序嵌入同一批资源，临时源码副本避免污染开发目录。
    source = work / "viva"
    shutil.copytree(VIVA, source)
    shutil.copytree(binary.parent / "Resources", source / "internal/bundle/Resources")
    # 原位升级只替换主程序。入口丢失时由启用操作从同一构建补齐。
    shutil.copy2(binary.parent / "bin/memodock.exe", source / "internal/bundle/Resources/assets/cli-launcher.exe")
    env = os.environ.copy()
    env.update(GOOS="windows", GOARCH="amd64", CGO_ENABLED="1", CC=f"zig cc -target {TARGET}",
               CXX=f"zig c++ -target {TARGET}", CGO_CFLAGS=f'-Os "-I{work}"', CGO_LDFLAGS=f'"-L{work}"')
    # Zig 0.15.2忽略Go传给外部链接器的-mwindows，需要显式指定GUI子系统。
    flags = f"-H=windowsgui -s -w -X memodock/desktop/backend.version={VERSION} " \
            "-extldflags=-Wl,--subsystem,windows"
    subprocess.run(["go", "build", "-tags=memodock_bundle", "-mod=readonly", "-trimpath", "-buildvcs=false",
                    "-ldflags=" + flags, "-o", binary, "."],
                   cwd=source, env=env, check=True)
    # 验收程序使用同一套编译器和SQLite库，单独交给Windows运行器，不能放进发行包。
    if tests := os.environ.get("MEMODOCK_WINDOWS_TEST_DIR"):
        directory = Path(tests).resolve()
        directory.mkdir(parents=True, exist_ok=True)
        subprocess.run(["go", "test", "-c", "-tags=memodock_bundle", "-mod=readonly", "-trimpath", "-buildvcs=false",
                        "-o", str(directory) + os.sep, ".", "./backend", "./internal/filelock", "./internal/update", "./internal/devicelink", "./cmd/launcher"],
                       cwd=source, env=env, check=True)


def copy_assets(resources):
    icons = resources / "assets/platforms"
    icons.mkdir(parents=True)
    # 仅复制当前项目声明的平台图标，避免旧构建目录中的无关文件进入发行包。
    for source in (*(ROOT.parent / "shared/platforms").iterdir(), ROOT / "assets/alma.png"):
        if source.suffix not in {".png", ".svg", ".ico"}:
            continue
        icon = ROOT / "dist/native-assets/platforms" / (source.stem + ".bgra")
        if not icon.is_file() or icon.stat().st_size != 40 * 40 * 4:
            raise SystemExit(f"缺少有效图标 {icon.name}")
        shutil.copyfile(icon, icons / icon.name)
    shutil.copyfile(ROOT / "assets/icon.png", resources / "icon.png")
    shutil.copyfile(ROOT.parents[1] / "CHANGELOG.md", resources / "assets/CHANGELOG.md")
    shutil.copyfile(ROOT / "assets/math/katex.min.js", resources / "assets/katex.min.js")


def copy_licenses(work, licenses):
    licenses.mkdir()
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], cwd=VIVA, text=True).strip())
    shutil.copyfile(goroot / "LICENSE", licenses / "Go-LICENSE")
    for name in ("LICENSE", "NOTICE"):
        shutil.copyfile(ROOT.parents[1] / name, licenses / f"MemoDock-{name}")
    shutil.copyfile(ROOT / "assets/math/LICENSE", licenses / "KaTeX-LICENSE")
    for module, name in (("github.com/vivaui/viva", "Viva"), ("github.com/ebitengine/purego", "purego"),
                         ("golang.org/x/sys", "x-sys"), ("github.com/ledongthuc/pdf", "pdf"),
                         ("golang.org/x/net", "x-net"), ("golang.org/x/text", "x-text")):
        directory = Path(subprocess.check_output(["go", "list", "-m", "-f", "{{.Dir}}", module],
                                                 cwd=VIVA, text=True).strip())
        for notice in ("LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"):
            if notice == "LICENSE" or (directory / notice).is_file():
                shutil.copyfile(directory / notice, licenses / f"{name}-{notice}")
    zig = Path(shutil.which("zig")).resolve().parent
    shutil.copyfile(zig / "LICENSE", licenses / "Zig-LICENSE")
    shutil.copyfile(zig / "lib/libc/mingw/COPYING", licenses / "MinGW-COPYING")
    notice = (work / "sqlite3.h").read_text(encoding="utf-8").split("\n***", 1)[0]
    (licenses / "SQLite-NOTICE.txt").write_text(f"{SQLITE_URL}\n\n{notice}\n*/\n", encoding="utf-8")


def build_tool(work):
    tool = work / ("winpackage.exe" if os.name == "nt" else "winpackage")
    # Always build this tool for the host, including when the caller cross-compiles.
    env = {key: value for key, value in os.environ.items() if key not in {"GOOS", "GOARCH"}}
    env["CGO_ENABLED"] = "0"
    subprocess.run(["go", "build", "-mod=readonly", "-o", tool, "./cmd/winpackage"],
                   cwd=VIVA, env=env, check=True)
    return tool


def installer(source, output):
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".nsis-", dir=output.parent) as temp:
        work = Path(temp)
        tool = build_tool(work)
        staged = work / output.name
        subprocess.run([tool, "--source", source.resolve(), "--version", VERSION, "--out", staged],
                       cwd=VIVA, check=True)
        staged.replace(output)
    print(output)


def package(setup=True):
    for tool in ("go", "zig", "node"):
        if not shutil.which(tool):
            raise SystemExit(f"缺少 {tool}，请参阅 docs/windows-build.md")
    subprocess.run(["node", ROOT / "scripts/prepare-windows-icons.mjs"], check=True)
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".windows-", dir=OUTPUT.parent) as temp:
        work = Path(temp)
        app = work / "MemoDock"
        resources = app / "Resources"
        copy_assets(resources)
        build_resources(work)
        build_sqlite(work)
        copy_licenses(work, resources / "licenses")
        binary = app / "MemoDock.exe"
        subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-ldflags=-s -w",
                        "-o", app / "bin/memodock.exe", "./cmd/launcher"], cwd=VIVA, check=True,
                       env=dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0"))
        build_exe(work, binary)
        tool = build_tool(work)
        # Viva writes icon/version resources without a platform-specific resource compiler.
        subprocess.run([tool, "--source", app, "--version", VERSION], cwd=VIVA, check=True)
        if setup:
            staged_setup = work / (OUTPUT.stem + "-setup.exe")
            subprocess.run([tool, "--source", app, "--version", VERSION, "--out", staged_setup],
                           cwd=VIVA, check=True)
        # 只有完整且能通过校验的压缩包才会替换上一次构建。
        archive = work / OUTPUT.name
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as files:
            for path in sorted(app.rglob("*")):
                if path.is_file():
                    files.write(path, path.relative_to(work))
        with zipfile.ZipFile(archive) as files:
            if files.testzip() is not None:
                raise SystemExit("Windows压缩包校验失败")
        # 单文件版直接使用刚写入 ZIP 的程序，安装器也从该 ZIP 提取。
        binary.replace(OUTPUT.with_suffix(".exe"))
        archive.replace(OUTPUT)
        if setup:
            staged_setup.replace(OUTPUT.with_name(staged_setup.name))
    # The native npm start command can run this embedded-resource executable directly.
    (ROOT / "dist").mkdir(exist_ok=True)
    shutil.copy2(OUTPUT.with_suffix(".exe"), ROOT / "dist/MemoDock.exe")
    print(OUTPUT, OUTPUT.with_suffix(".exe"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("build", "package", "installer"), nargs="?", default="package")
    parser.add_argument("--source", type=Path, help="extracted MemoDock directory (installer only)")
    parser.add_argument("--out", type=Path, help="setup output (installer only)")
    args = parser.parse_args()
    if args.action == "installer":
        if not args.source or not args.out:
            parser.error("installer requires --source and --out")
        installer(args.source, args.out)
    else:
        if args.source or args.out:
            parser.error("--source and --out are only used with installer")
        package(setup=args.action == "package")
