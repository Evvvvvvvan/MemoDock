"""在macOS上交叉编译Windows x64便携包，复用桌面构建生成的平台图标。"""
from pathlib import Path
import hashlib
import io
import json
import os
import shutil
import subprocess
import tempfile
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parent
VIVA = ROOT / "viva"
VERSION = json.loads((ROOT / "package.json").read_text())["version"]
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


def build_exe(work, binary):
    env = os.environ.copy()
    env.update(GOOS="windows", GOARCH="amd64", CGO_ENABLED="1", CC=f"zig cc -target {TARGET}",
               CXX=f"zig c++ -target {TARGET}", CGO_CFLAGS=f'-Os "-I{work}"', CGO_LDFLAGS=f'"-L{work}"')
    # Zig 0.15.2忽略Go传给外部链接器的-mwindows，需要显式指定GUI子系统。
    subprocess.run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false",
                    "-ldflags=-H=windowsgui -s -w -extldflags=-Wl,--subsystem,windows", "-o", binary, "."],
                   cwd=VIVA, env=env, check=True)
    # 验收程序使用同一套编译器和SQLite库，单独交给Windows运行器，不能放进发行包。
    if tests := os.environ.get("MEMODOCK_WINDOWS_TEST_DIR"):
        directory = Path(tests).resolve()
        directory.mkdir(parents=True, exist_ok=True)
        subprocess.run(["go", "test", "-c", "-mod=readonly", "-trimpath", "-buildvcs=false",
                        "-o", str(directory) + os.sep, ".", "./backend", "./internal/filelock"],
                       cwd=VIVA, env=env, check=True)
    kind = subprocess.check_output(["file", "-b", binary], text=True)
    imports = subprocess.check_output(["objdump", "-p", binary], text=True)
    if "PE32+" not in kind or "x86-64" not in kind or "GUI" not in kind or "sqlite3.dll" in imports.lower():
        raise SystemExit("请检查Windows可执行文件的架构、窗口模式及SQLite链接方式")


def copy_assets(resources):
    icons = resources / "assets/platforms"
    icons.mkdir(parents=True)
    # 仅复制当前项目声明的平台图标，避免旧构建目录中的无关文件进入发行包。
    for source in (ROOT.parent / "shared/platforms").iterdir():
        if source.suffix not in {".png", ".svg", ".ico"}:
            continue
        icon = ROOT / "dist/native-assets/platforms" / (source.stem + ".bgra")
        if not icon.is_file() or icon.stat().st_size != 40 * 40 * 4:
            raise SystemExit(f"缺少有效图标 {icon.name}，请先运行 python3 packages/desktop/build-mac.py build")
        shutil.copyfile(icon, icons / icon.name)
    shutil.copyfile(ROOT / "assets/icon.png", resources / "icon.png")
    shutil.copyfile(ROOT / "assets/math/katex.min.js", resources / "assets/katex.min.js")


def copy_licenses(work, licenses):
    licenses.mkdir()
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], cwd=VIVA, text=True).strip())
    shutil.copyfile(goroot / "LICENSE", licenses / "Go-LICENSE")
    shutil.copyfile(ROOT / "assets/math/LICENSE", licenses / "KaTeX-LICENSE")
    for module, name in (("github.com/vivaui/viva", "Viva"), ("github.com/ebitengine/purego", "purego"),
                         ("golang.org/x/sys", "x-sys")):
        directory = Path(subprocess.check_output(["go", "list", "-m", "-f", "{{.Dir}}", module],
                                                 cwd=VIVA, text=True).strip())
        for notice in ("LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md"):
            if notice == "LICENSE" or (directory / notice).is_file():
                shutil.copyfile(directory / notice, licenses / f"{name}-{notice}")
    zig = Path(shutil.which("zig")).resolve().parent
    shutil.copyfile(zig / "LICENSE", licenses / "Zig-LICENSE")
    shutil.copyfile(zig / "lib/libc/mingw/COPYING", licenses / "MinGW-COPYING")
    notice = (work / "sqlite3.h").read_text().split("\n***", 1)[0]
    (licenses / "SQLite-NOTICE.txt").write_text(f"{SQLITE_URL}\n\n{notice}\n*/\n")


def package():
    OUTPUT.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix=".windows-", dir=OUTPUT.parent) as temp:
        work = Path(temp)
        app = work / "MemoDock"
        resources = app / "Resources"
        copy_assets(resources)
        build_sqlite(work)
        build_exe(work, app / "MemoDock.exe")
        copy_licenses(work, resources / "licenses")
        # 只有完整且能通过校验的压缩包才会替换上一次构建。
        archive = work / OUTPUT.name
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as files:
            for path in sorted(app.rglob("*")):
                if path.is_file():
                    files.write(path, path.relative_to(work))
        with zipfile.ZipFile(archive) as files:
            if files.testzip() is not None:
                raise SystemExit("Windows压缩包校验失败")
        archive.replace(OUTPUT)
    print(OUTPUT)


if __name__ == "__main__":
    package()
