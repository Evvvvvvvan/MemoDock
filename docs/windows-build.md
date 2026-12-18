# Build the Windows x64 preview on macOS

Use an Apple silicon Mac with Xcode Command Line Tools, Python 3.9+, Go 1.26+ and the official Zig 0.15.2 distribution. Put `go` and `zig` on your `PATH`. Keep Zig’s `lib` directory and `LICENSE` alongside the compiler.

From the repository root, run both commands on a clean checkout.

```sh
python3 -B packages/desktop/build-mac.py build
python3 -B packages/desktop/build-windows.py
```

The first command prepares the platform icons in `packages/desktop/dist/native-assets/platforms/`. Repeat it when those icons change. The second command cross-compiles the Windows GUI and creates `packages/desktop/release/viva/MemoDock-1.0.0-windows-x64.zip`. The version comes from `packages/desktop/package.json`.

## Reuse a downloaded SQLite archive

The Windows build downloads [SQLite 3.55.0](https://www.sqlite.org/2026/sqlite-amalgamation-3550000.zip) into a temporary directory by default. To use a cached copy, point `MEMODOCK_SQLITE_ZIP` at the original ZIP.

```sh
MEMODOCK_SQLITE_ZIP="$HOME/Downloads/sqlite-amalgamation-3550000.zip" \
  python3 -B packages/desktop/build-windows.py
```

Both paths verify SHA3-256 `d1ae05ff834bde94ce8d795034d3727ea12fae09711b96703539ba580b824214` before compiling. Zig builds a static SQLite library with FTS5 enabled and loadable extensions disabled. An offline build also needs the Go modules in the local cache.

## Check the result

The script checks the executable’s architecture and GUI subsystem, checks for an unwanted `sqlite3.dll` import and verifies the ZIP before replacing the previous package. It does not sign the executable or run it on Windows.

For a Windows smoke test, extract the entire ZIP under a test account and keep `MemoDock.exe` beside `Resources`. The app reads local histories on first launch. Use sample histories and check that the platform icons appear, search finds a Chinese message, and a ZIP export opens. Verify that launching a second instance restores the first window from the system tray.

The Windows preview displays formulas as source text. For Codex, copy the continuation prompt. Direct import relies on the macOS network sandbox.
