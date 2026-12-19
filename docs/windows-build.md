# MemoDock for Windows x64

[English guide](guide.md) · [中文指南](guide.zh-CN.md) · [Build from source](#build-on-macos)

## Which Windows build do you have?

| Windows build | Continue in Codex | Read formulas |
| --- | --- | --- |
| [Preview 1](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.1) | Choose **Handoff draft → Copy draft** and paste it into Codex. | Shows the original formula text. |
| [Preview 2](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.2) | Import a chat directly into a local Codex sessions folder, or use a draft. | Formats supported formulas offline. Falls back to the original text. |
| [Preview 3](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.3) | Review masked messages before import. Keep draft edits when a chat syncs or you change options. | Recognizes formulas next to prices and shell variables. Skips code spans and fenced blocks. |
| [Preview 4](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.4) | Keeps the selected project folder across syncs. Fixes a crash when picking individual messages after editing and syncing. | Same offline formula support as Preview 3. |

All four previews use the same ZIP filename. Check the release tag or the commit you built. For a release ZIP, [verify the checksum](guide.md#install-the-desktop-preview) against that release before extracting it. Keep `MemoDock.exe` and `Resources` together. The executable is unsigned.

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

The first command prepares the platform icons in `packages/desktop/dist/native-assets/platforms/`. Repeat it when those icons change. The second command cross-compiles the Windows GUI and creates `packages/desktop/release/viva/MemoDock-1.0.0-windows-x64.zip`. The version comes from `packages/desktop/package.json`. The archive includes the platform icons, `Resources/assets/katex.min.js` and dependency notices.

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

Check the following in the actual Windows app as well.

- Import the [English Atlas example](guide.md#try-atlas). Press `Ctrl+K`, search for `route-test.txt` and check the filename below the Atlas title. Search for `tunnel route` and verify that the reader finds message 1.
- In **Attachments**, set the type to **Docs**, search for the same filename and choose **Source**. Check that message 3 opens and that **Go back** restores the filename and filter. Try **Jump to latest** from an earlier message in a long conversation.
- Compare the four-message review with a two-message draft. Edit the draft, click **Done editing**, then **Select all**. The preview should still show your edits. In a synced test chat, try switching from **Last 12** to **Custom** after a source update. Selecting a message should keep the edited text until you confirm regeneration. Check that a full conversation ZIP opens.
- Try a Codex import with a disposable project and local Codex profile. Reopen the conversation in Codex and verify the last exchange. Repeat the import and check that it reuses the same thread.
- Open a sample chat with a price and a formula, such as `Budget $19-$29, area $x^2$`. Check that the price stays intact, the exponent displays and copying the original message preserves the source.
- Check the platform icons, Chinese search, file dialogs and tray. Verify that launching a second instance restores the first window.
