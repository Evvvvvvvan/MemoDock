# MemoDock for Windows x64

[English guide](guide.md) · [中文指南](guide.zh-CN.md) · [Build from source](#build-on-macos)

## Which Windows build do you have?

For Windows x64, download the [standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.exe) to run MemoDock without installing it. The single file contains the same executable as the Windows ZIP. GitHub’s **Source code** archives are for developers.

| Windows build | Continue in Codex | Read formulas |
| --- | --- | --- |
| [0.0.1](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.1) | Review a chat, import it into Codex or edit a handoff draft. The standalone EXE works without a separate resources folder. | Renders supported formulas offline. Keeps source text for unsupported expressions. |
| [Preview 1](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.1) | Choose **Handoff draft → Copy draft** and paste it into Codex. | Shows the original formula text. |
| [Preview 2](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.2) | Import a chat directly into a local Codex sessions folder, or use a draft. | Formats supported formulas offline. Falls back to the original text. |
| [Preview 3](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.3) | Review masked messages before import. Keep draft edits when a chat syncs or you change options. | Recognizes formulas next to prices and shell variables. Skips code spans and fenced blocks. |
| [Preview 4](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.4) | Keeps the selected project folder across syncs. Fixes a crash when picking individual messages after editing and syncing. | Same offline formula support as Preview 3. |
| [Preview 5](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.5) | Updates the suggested project folder on sync unless you picked one yourself. Keeps your edited draft when a sync moves the chat off the current page. | Same offline formula support as Preview 3. |

The 0.x series follows Preview 5. The release marked **Latest** on GitHub is the current build, even though the preview numbers look higher. Check **Settings &amp; data → General** for `0.0.1`. Previews 1–4 shared a ZIP filename, so use the checksum from the matching release to identify an older download.

### Install or update

MemoDock doesn't install updates automatically. If you used the Preview 5 installer, run the new installer under the same account to replace the old executable in place. If you used a ZIP, check the path in your shortcut after updating.

1. [Back up the archive](guide.md#backup-and-restore) and quit MemoDock before an upgrade. Open [MemoDock 0.0.1](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.1) with a GitHub account that can read this private repository.
2. Choose a file below and [compare the SHA-256](guide.md#install-the-desktop-app) with `SHA256SUMS.txt` from that release. The installer and app are unsigned. Leave Windows protections enabled if the download is blocked.
3. Choose how to run MemoDock.

| Download | First install | Next update |
| --- | --- | --- |
| [Standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.exe) | Double-click the file. No companion folder is required. | Quit MemoDock, open the new EXE and update your shortcuts and Stdio client paths. |
| [Per-user installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64-setup.exe) | Run setup as your usual user. It defaults to `%LOCALAPPDATA%\Programs\MemoDock` and adds a Start menu shortcut. | Quit the app and run the new installer under the same account. Setup reuses the previous installation folder. |
| [Portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.zip) | Extract the whole ZIP and run `MemoDock.exe`. | Extract the new version into a separate folder. Update any shortcuts and Stdio client paths. |

All three editions use `%USERPROFILE%\.memodock` by default. Setup leaves older portable copies in place. If you switch from the ZIP or standalone EXE to setup, launch from Start and check the version before retiring the old copy. Keep one copy running at a time.

To uninstall, quit MemoDock. Delete the standalone EXE, remove the installed copy from **Settings → Apps → Installed apps** or remove the extracted folder. The default archive stays in your profile. Move any custom data directory out of the app folder first. [How to return to an earlier build](guide.md#uninstall-or-go-back-to-an-earlier-build).

### Direct Codex import

1. Create a local session in Codex first. MemoDock looks for `%CODEX_HOME%\sessions` if `CODEX_HOME` is set, otherwise `%USERPROFILE%\.codex\sessions`. Use a fixed local drive. The session store needs hard-link support, such as NTFS. Avoid network paths, junctions and symbolic links in the session and project paths.
2. In MemoDock, open the archived chat and select **Import &amp; continue → Import chat → Codex**. Choose the same working folder you plan to open in Codex. In Preview 3 or later, click **Review messages** to check the masked text, up to eight messages per page. In Preview 2, check the original conversation. The small panel shows only the latest exchange. [Check what transfers](guide.md#import-chat).
3. Confirm the import. MemoDock writes a local JSONL session and reads it back to check the history. If the source chat, masked text and project folder match, it can reuse a previous import, including a session you've since continued in Codex. It leaves the Codex database and settings alone. This step runs offline without launching Codex or asking the model a question.
4. Choose **Open in Codex**. If the `codex://` link doesn't open the thread, click **Copy command**. In PowerShell, open the target project directory and run the copied `codex resume` command with a compatible Codex CLI. When you continue, the model may receive the imported history.

If the session folder is missing, create a local Codex chat and click **Check again** in Preview 3 or later. If you see a history mismatch or a warning about an archived session, check your existing Codex chats before retrying. A [handoff draft](guide.md#handoff-draft) also works without writing any session files.

Use the same `CODEX_HOME` and model provider in both applications. MemoDock reads a simple top-level `model_provider` identifier from `config.toml`, defaulting to `openai`. Profiles and command-line overrides can filter the imported chat out of the list. If you change the configured provider, switch back to the original one to reopen a previous import.

### Offline formulas

The reader uses the bundled KaTeX script and the Windows Chakra engine to display supported formulas as inline text. It verifies the script before loading it. If the engine or asset is unavailable, or a formula fails to parse, the reader keeps the source text. The original archived message stays unchanged.

## Build on macOS

Use an Apple silicon Mac with Xcode Command Line Tools, Python 3.9+, Go 1.26+ and the official Zig 0.15.2 distribution. Put `go` and `zig` on your `PATH`. Keep Zig’s `lib` directory and `LICENSE` alongside the compiler.

From the repository root, run both commands on a clean checkout.

```sh
python3 -B packages/desktop/build-mac.py build
python3 -B packages/desktop/build-windows.py
```

The first command prepares the platform icons in `packages/desktop/dist/native-assets/platforms/`. Repeat it when those icons change. The second command cross-compiles the Windows GUI and writes `MemoDock-0.0.1-windows-x64.exe` and `MemoDock-0.0.1-windows-x64.zip` to `packages/desktop/release/viva/`. The version comes from `packages/desktop/package.json`. The archive includes the platform icons, `Resources/assets/katex.min.js` and dependency notices.

### Package the installer on Windows

The release workflow uses Inno Setup 6 on a disposable Windows runner. To build just the installer yourself, extract the ZIP into `C:\work` and make sure `C:\work\MemoDock` contains both `MemoDock.exe` and `Resources`. With `ISCC.exe` on your PATH, run these commands in PowerShell from the same checkout.

```powershell
$version = (Get-Content -Raw packages\desktop\package.json | ConvertFrom-Json).version
ISCC.exe "/DAppVersion=$version" "/DAppSource=C:\work\MemoDock" "/OC:\work" packages\desktop\windows.iss
```

The installer appears in `C:\work`. The release check in [check-windows.ps1](../scripts/check-windows.ps1) runs only on GitHub-hosted Windows runners. It checks the standalone EXE and portable build, then exercises installation, reinstallation and removal in a clean profile. The release build also checks an upgrade from the Preview 5 installer. The installed files must match those in the new portable ZIP, and uninstalling must leave the test data in the user profile intact.

## Reuse a downloaded SQLite archive

The Windows build downloads [SQLite 3.55.0](https://www.sqlite.org/2026/sqlite-amalgamation-3550000.zip) into a temporary directory by default. To use a cached copy, point `MEMODOCK_SQLITE_ZIP` at the original ZIP.

```sh
MEMODOCK_SQLITE_ZIP="$HOME/Downloads/sqlite-amalgamation-3550000.zip" \
  python3 -B packages/desktop/build-windows.py
```

Both paths verify SHA3-256 `d1ae05ff834bde94ce8d795034d3727ea12fae09711b96703539ba580b824214` before compiling. Zig builds a static SQLite library with FTS5 enabled and loadable extensions disabled. An offline build also needs the Go modules in the local cache.

## Check the result

The script checks the executable’s architecture and GUI subsystem, checks for an unwanted `sqlite3.dll` import and verifies the ZIP before replacing the previous package. It does not sign the executable or run it on Windows.

On Windows, use a test account because the app reads local histories on first launch. Extract the ZIP at the root of a checkout so the executable is at `.\MemoDock\MemoDock.exe`. In PowerShell, check the packaged icons, Stdio handshake, MCP tool list and service startup.

```powershell
python -B scripts/check-desktop.py .\MemoDock\MemoDock.exe --launch
```

To check the standalone EXE, copy only that file to an empty folder. Run this command from the same checkout, substituting its full path.

```powershell
python -B scripts/check-desktop.py "C:\test\MemoDock-0.0.1-windows-x64.exe" --standalone --launch
```

Check the following in the actual Windows app as well.

- Import the [English Atlas example](guide.md#try-atlas). Press `Ctrl+K`, search for `route-test.txt` and check the filename below the Atlas title. Search for `tunnel route` and verify that the reader finds message 1.
- In **Attachments**, set the type to **Other files**, search for the same filename and choose **Source**. Check that message 3 opens and that **Back to files** restores the filename and filter. On a page with more files, check that the scroll position also returns. Preview a screenshot at **100%**, then choose **Fit**.
- From a search hit in a long chat, choose **Jump to latest**. Click the same result again and check that the reader returns to the hit.
- Compare the four-message review with a two-message draft. Edit the draft, click **Done editing**, then **Select all**. The preview should still show your edits. In a synced test chat, try switching from **Last 12** to **Custom** after a source update. Selecting a message should keep the edited text until you confirm regeneration. Check that a full conversation ZIP opens.
- Try a Codex import with a disposable project and local Codex profile. Reopen the conversation in Codex and verify the last exchange. Repeat the import and check that it reuses the same thread.
- Open a sample chat with a price and a formula, such as `Budget $19-$29, area $x^2$`. Check that the price stays intact, the exponent displays and copying the original message preserves the source.
- Check the platform icons, Chinese search, file dialogs and tray. Verify that launching a second instance restores the first window.
