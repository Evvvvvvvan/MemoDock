import hashlib
import io
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import urllib.request
import zipfile

P = pathlib.Path
mode = sys.argv[1]
assert sys.platform == "win32" and mode in {"cli", "wal", "baseline"}
assets = P(__file__).parent.resolve()
viva = (P.cwd() / "source/packages/desktop/viva").resolve()
work = P(tempfile.mkdtemp(prefix="mdwin-"))
os.chdir(viva)


def run(*cmd):
    subprocess.run(cmd, check=True)


def inject(name, target):
    shutil.copyfile(assets / (name + ".txt"), target)


compiler = shutil.which("gcc")
assert compiler, "MinGW gcc is required"
print("Toolchain", compiler, flush=True)
run("go", "version")
run("gcc", "-dumpmachine")
run("go", "mod", "download")
run("go", "mod", "verify")
url = "https://www.sqlite.org/2026/sqlite-amalgamation-3550000.zip"
with urllib.request.urlopen(url, timeout=90) as reply:
    buf = reply.read()
assert hashlib.sha3_256(buf).hexdigest() == "d1ae05ff834bde94ce8d795034d3727ea12fae09711b96703539ba580b824214"
with zipfile.ZipFile(io.BytesIO(buf)) as src:
    for name in ["sqlite3.c", "sqlite3.h"]:
        (work / name).write_bytes(src.read("sqlite-amalgamation-3550000/" + name))
run("gcc", "-Os", "-DSQLITE_ENABLE_FTS5", "-DSQLITE_OMIT_LOAD_EXTENSION", "-c", work / "sqlite3.c", "-o", work / "sqlite3.o")
run("ar", "rcs", work / "libsqlite3.a", work / "sqlite3.o")
os.environ.update(CC="gcc", CGO_ENABLED="1", GOPROXY="off", CGO_CFLAGS="-I" + work.as_posix(),
                  CGO_LDFLAGS="-L" + work.as_posix(), MD_QA=mode, MEMODOCK_DATA_DIR=str(work / "data"))
if mode == "cli":
    os.environ["MD_CLI_FIXTURE"] = str(work)
    inject("cli", "backend/review_cli_test.go")
    inject("path", "review_path_test.go")
    run("go", "test", "-count=1", "-v", "-timeout=2m", "-run", "^Test(ReviewCLI|AgentCLI|AgentCLIAccess)$", "./backend")
    desktop = work / "MemoDock.exe"
    helper = work / "bin/memodock.exe"
    helper.parent.mkdir()
    run("go", "build", "-buildvcs=false", "-ldflags=-H=windowsgui -X memodock/desktop/backend.version=0.0.23", "-o", desktop, ".")
    run("go", "build", "-buildvcs=false", "-o", helper, "./cmd/launcher")
    run("go", "test", "-c", "-o", work / "probe.exe", ".")
    run(work / "probe.exe", "-test.run", "^Test(CLIPathChange|ReviewPath)$", "-test.v", "-test.timeout=2m")
else:
    inject("wal", "backend/review_wal_test.go")
    if mode == "wal":
        run("go", "test", "-count=1", "-v", "-timeout=2m", "-run", "^Test(StoreColdWALStartupAndExternalRead|AttachmentRecoverySurvivesRecollection|AttachmentRecoveryChecksBeforeWriting|CollectAntigravityUploads|CollectAntigravityUntrustedMedia|SourceArchive|SourceArchiveDatabase|SourceRescan)$", "./backend")
    run("go", "test", "-count=1", "-v", "-timeout=2m", "-run", "^TestReview(WAL|Index)$", "./backend")
