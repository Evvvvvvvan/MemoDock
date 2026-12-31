# MemoDock for Windows x64

[English guide](guide.md) · [中文指南](guide.zh-CN.md) · [Build on Windows](#build-on-windows)

## Which Windows build do you have?

For Windows x64, download the [standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.exe) to run MemoDock without installing it. The single file contains the same executable as the Windows ZIP. GitHub’s **Source code** archives are for developers.

Open **Settings &amp; data → General** to check the running version. The EXE filename and the version in Windows Installed apps can still reflect an older download after an in-app update.

### Install or update

**On 0.0.1**, install [MemoDock 0.0.31](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.31) manually using the table below. Version 0.0.1 has no update button.

**On 0.0.2 or later**, open **Settings &amp; data → General** and choose **Check for updates**. In 0.0.31 the controls appear under **Software update**. Close active Stdio sessions and other programs using the EXE, then click **Update and restart**. All three editions replace the running EXE in place, so the folder must be writable. If the release changes before you download it, 0.0.31 asks you to review it again. [Backups and rollback](guide.md#update-memodock)

### Manual installation

1. [Back up the archive](guide.md#backup-and-restore), save any unfinished draft elsewhere and quit MemoDock before replacing an older copy.
2. Choose a file below and [compare the SHA-256](guide.md#install-the-desktop-app) with `SHA256SUMS.txt` from that release. The installer and app are unsigned. Leave Windows protections enabled if the download is blocked.
3. Choose how to run MemoDock.

| Download | First install | Manual upgrade |
| --- | --- | --- |
| [Standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.exe) | Double-click the file. No companion folder is required. | Quit MemoDock, open the new EXE and update your shortcuts and Stdio client paths. |
| [Per-user installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe) | Run setup as your usual user. It defaults to `%LOCALAPPDATA%\Programs\MemoDock` and adds a Start menu shortcut. | Quit the app and run the new installer under the same account. Setup reuses the previous installation folder. |
| [Portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.zip) | Extract the whole ZIP and run `MemoDock.exe`. | Extract the new version into a separate folder. Update any shortcuts and Stdio client paths. |

All three editions use `%USERPROFILE%\.memodock` by default. Setup leaves older portable copies in place. If you switch from the ZIP or standalone EXE to setup, launch from Start and check the version before retiring the old copy. Keep one copy running at a time.

To uninstall, quit MemoDock. Delete the standalone EXE, remove the installed copy from **Settings → Apps → Installed apps** or remove the extracted folder. The default archive stays in your profile. Move any custom data directory out of the app folder first. [How to return to an earlier build](guide.md#uninstall-or-go-back-to-an-earlier-build).

### Direct Codex import

1. Create a local session in Codex first. MemoDock looks for `%CODEX_HOME%\sessions` if `CODEX_HOME` is set, otherwise `%USERPROFILE%\.codex\sessions`. Use a fixed local drive. The session store needs hard-link support, such as NTFS. Avoid network paths, junctions and symbolic links in the session and project paths.
2. In MemoDock, open the archived chat and select **Import &amp; continue → Import chat → Codex**. Choose the same working folder you plan to open in Codex. Click **Review messages** to check the masked text, up to eight messages per page. The small panel shows only the latest exchange. [Check what transfers](guide.md#import-chat).
3. Click **Import into Codex**. MemoDock writes a local JSONL session and reads it back to check the history. If the source chat, masked text and project folder match, it can reuse a previous import, including a session you've since continued in Codex. It leaves the Codex database and settings alone. This step runs offline without launching Codex or asking the model a question.
4. Choose **Open in Codex**. If the `codex://` link doesn't open the thread, click **Copy command**. In PowerShell, open the target project directory and run the copied `codex resume` command with a compatible Codex CLI. When you continue, the model may receive the imported history.

If the session folder is missing, create a local Codex chat and click **Check again**. If you see a history mismatch or a warning about an archived session, check your existing Codex chats before retrying. A [handoff draft](guide.md#handoff-draft) also works without writing any session files.

Use the same `CODEX_HOME` and model provider in both applications. MemoDock reads a simple top-level `model_provider` identifier from `config.toml`, defaulting to `openai`. Profiles and command-line overrides can filter the imported chat out of the list. If you change the configured provider, switch back to the original one to reopen a previous import.

### Offline formulas

The reader uses the bundled KaTeX script and the Windows Chakra engine to display supported formulas as inline text. It verifies the script before loading it. If the engine or asset is unavailable, or a formula fails to parse, the reader keeps the source text. The original archived message stays unchanged.

## Build on Windows

Use Windows x64, Node.js 24, Python 3.9+, Go 1.26+, the official Zig 0.15.2 distribution and NSIS 3. Put `node`, `python`, `go` and `zig` on `PATH`. Keep Zig's `lib` directory and `LICENSE` beside `zig.exe`. Viva finds `makensis.exe` on `PATH`, in the usual NSIS installation directory, or under `NSIS_HOME`.

From the repository root, run in PowerShell:

```powershell
npm ci
npm run build:desktop
npm run start:desktop
```

`build:desktop` builds the embedded-resource Windows executable without an installer. `start:desktop` runs `packages/desktop/dist/MemoDock.exe`. The app reads local histories on launch; use a separate Windows test account for manual testing.

To build the standalone EXE, portable ZIP and per-user NSIS setup:

```powershell
npm run package:windows
```

All three downloads are written to `packages/desktop/release/viva/`, with the version from `packages/desktop/package.json`. No Mac, Visual Studio, `file`, `objdump`, or separately installed SQLite DLL is needed. The build prepares PNG, SVG and ICO platform icons on the host and statically links SQLite with FTS5. An offline build also needs the npm packages, Go modules, Zig toolchain and SQLite source archive cached locally.

Windows uses Viva's custom titlebar and window buttons. The top strip shows the MemoDock logo, moves the window, reserves space for the buttons and follows the app's light/dark theme. The native border follows the theme's subtle divider color. Closing still hides the app in the tray when the tray is available.

Import & sync, device connections and settings are icon buttons at the top right, beside the theme picker. Hover for their names; the active section is highlighted. These controls stay available when the sidebar is collapsed. The former sidebar footer is removed so the source list can use the released height.

The palette button immediately before the window controls opens a compact 3×2 theme grid. Choose Light, Dark, Cobalt, Pine, Crimson or Warm paper; the panel stays open to compare schemes. A graphic badge marks the selected tile, and clicking the palette again, clicking outside or pressing Escape closes the panel. A System switch below the grid enables automatic following; turning it off retains the current light/dark appearance. Settings uses the same tiles and switch, in one row on wide windows or 3×2 on narrower windows. The desktop remembers the chosen scheme across restarts; the existing config API continues to use `system`, `light` and `dark`.

### 中文：Windows 本机构建

安装 Node.js 24、Python 3.9+、Go 1.26+、Zig 0.15.2 和 NSIS 3，将前四项命令加入 `PATH`。NSIS 可使用默认安装目录，或通过 `NSIS_HOME` 指定目录。在仓库根目录执行 `npm ci`，然后执行 `npm run build:desktop` 和 `npm run start:desktop`；生成安装包使用 `npm run package:windows`。产物位于 `packages/desktop/release/viva/`，不需要先在 Mac 上准备资源。

## Build on macOS

Use an Apple silicon Mac with Xcode Command Line Tools, Python 3.9+, Go 1.26+ and the official Zig 0.15.2 distribution. Put `go` and `zig` on your `PATH`. Keep Zig’s `lib` directory and `LICENSE` alongside the compiler.

From the repository root, run both commands on a clean checkout.

```sh
npm ci
python3 -B packages/desktop/build-windows.py build
```

The build prepares platform icons itself, cross-compiles the Windows GUI and writes `MemoDock-0.0.31-windows-x64.exe` and `MemoDock-0.0.31-windows-x64.zip` to `packages/desktop/release/viva/`. The version comes from `packages/desktop/package.json`. The archive includes the platform icons, `Resources/assets/katex.min.js` and dependency notices. `build` skips NSIS; generate setup on Windows or Linux because the Homebrew NSIS compiler can crash on Apple silicon.

### Package the installer on Windows

The release workflow uses Viva's `tools/winpkg` NSIS generator on a disposable Windows runner. `packages/desktop/viva/viva.toml` declares the application identity and per-user installation scope; `cmd/winpackage` adds Inno migration and CLI uninstall cleanup to Viva's generated script. The same Viva version pinned by `go.mod` supplies `tools/winres` for EXE icons and version metadata. No resource compiler is needed.

To build only setup, extract the ZIP into `C:\work` so `C:\work\MemoDock` contains `MemoDock.exe`, `bin` and `Resources`. With Go and NSIS available, run from the matching checkout:

```powershell
$version = (Get-Content -Raw packages\desktop\package.json | ConvertFrom-Json).version
python -B packages/desktop/build-windows.py installer --source C:\work\MemoDock --out "C:\work\MemoDock-$version-windows-x64-setup.exe"
```

The installer appears in `C:\work`. NSIS uses `/S` for silent installation and uninstallation. A previous Inno installation's custom directory is reused, and its uninstaller runs before the new files are installed; the archive in the user profile is preserved. Uninstalling NSIS calls `--remove-agent-cli` before removing the application and removes only packaged files.

The release check in [check-windows.ps1](../scripts/check-windows.ps1) runs only on GitHub-hosted Windows runners. It checks the standalone EXE and portable build, then exercises installation, reinstallation and removal in a clean profile, plus Inno migration when the baseline is available. Use [check-upgrade.py](../scripts/check-upgrade.py) on a disposable test profile to test startup failure, rollback and an upgrade from the previous release. The installed files must match the new ZIP, and uninstalling must leave user data intact.

## Reuse a downloaded SQLite archive

The Windows build downloads [SQLite 3.55.0](https://www.sqlite.org/2026/sqlite-amalgamation-3550000.zip) into a temporary directory by default. To use a cached copy, point `MEMODOCK_SQLITE_ZIP` at the original ZIP.

```sh
MEMODOCK_SQLITE_ZIP="$HOME/Downloads/sqlite-amalgamation-3550000.zip" \
  python3 -B packages/desktop/build-windows.py build
```

Both paths verify SHA3-256 `d1ae05ff834bde94ce8d795034d3727ea12fae09711b96703539ba580b824214` before compiling. Zig builds a static SQLite library with FTS5 enabled and loadable extensions disabled. An offline build also needs the Go modules in the local cache.

## Check the result

The script uses Go's PE reader to check the executable's architecture, GUI subsystem and absence of a `sqlite3.dll` import, and verifies the ZIP before replacing the previous package. It does not sign the executable or launch the app. This packaging wrapper produces unsigned installers; it does not implement Viva CLI's optional signing flags.

On Windows, use a test account because the app reads local histories on first launch. Extract the ZIP at the root of a checkout so the executable is at `.\MemoDock\MemoDock.exe`. In PowerShell, check the packaged icons, Stdio handshake, MCP tool list and service startup.

```powershell
python -B scripts/check-desktop.py .\MemoDock\MemoDock.exe --launch
```

To check the standalone EXE, copy only that file to an empty folder. Run this command from the same checkout, substituting its full path.

```powershell
python -B scripts/check-desktop.py "C:\test\MemoDock-0.0.31-windows-x64.exe" --standalone --launch
```

Check the following in the actual Windows app as well.

- Import the [English Atlas example](guide.md#try-atlas). Press `Ctrl+K`, search for `route-test.txt` and check the filename below the Atlas title. Search for `tunnel route` and verify that the reader finds message 1.
- In **Attachments**, set the type to **Other files**, search for the same filename and choose **Source**. Check that message 3 opens and that **Back to files** restores the filename and filter. On a page with more files, check that the scroll position also returns. Preview a screenshot at **100%**, then choose **Fit**.
- From a search hit in a long chat, choose **Jump to latest**. Click the same result again and check that the reader returns to the hit.
- Compare the four-message review with a two-message draft. Edit the draft, click **Done editing**, then **Select all**. The preview should still show your edits. In a synced test chat, try switching from **Last 12** to **Custom** after a source update. Selecting a message should keep the edited text until you confirm regeneration. Check that a full conversation ZIP opens.
- Try a Codex import with a disposable project and local Codex profile. Reopen the conversation in Codex and verify the last exchange. Repeat the import and check that it reuses the same thread.
- Open a sample chat with a price and a formula, such as `Budget $19-$29, area $x^2$`. Check that the price stays intact, the exponent displays and copying the original message preserves the source.
- Check the platform icons, Chinese search, file dialogs and tray. Verify that launching a second instance restores the first window.
