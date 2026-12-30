# Using MemoDock

[Home](../README.md) · [简体中文](guide.zh-CN.md) · [MCP reference](mcp.md)

| I want to… | Start here |
| --- | --- |
| Find work from another tool | [Sync local history](#local-sources), [import a file](#import-files) or [pair the browser extension](#browser-extension). |
| Try sample data | [Search five everyday chats](#try-five-everyday-chats) or [move an Antigravity conversation into Codex](#try-atlas). |
| Continue an existing conversation | Choose [a full import or a draft](#continue-one-conversation) in the reader. |
| Pick up a project spread across several chats | [Group messages by folder and save decisions with sources](#project-handoff). |
| Use multiple computers | [Invite devices, connect across networks and set up cloud fallback](devices.md). |
| Move my archive to another computer | Check [what the two backup formats include](#backup-and-restore). |

Use **Quick actions** at the top of the sidebar to find a chat or command. Below it are **All chats**, **Starred**, **Attachments** and **Project handoff**. **Import &amp; sync**, **Devices** and **Settings &amp; data** stay at the bottom as you scroll through sources.

## Install the desktop app

Open the [latest release](https://github.com/Evvvvvvvan/MemoDock/releases/latest) and choose one file for your system. You don’t need a GitHub account. The table on a development branch can list an upcoming version before the files are available.

**Coming from 0.0.1?** It has no update button. [Back up your archive](#backup-and-restore), save your drafts elsewhere and quit the old app. Use the downloads below to install 0.0.31 once. For future releases, [update from settings](#update-memodock).

| System | Run without an installer | Other downloads |
| --- | --- | --- |
| macOS 14+ on Apple silicon | [Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.dmg) |
| macOS 14+ on Intel (x86_64) | [Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.dmg) |
| Windows x64 | [Standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.exe) | [Per-user installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe) · [Portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.zip) |

**Which Mac download?** Open the Apple menu → **About This Mac**. If **Chip** shows an Apple M-series chip, choose `arm64`. If **Processor** shows Intel, choose `x64`. In-app updates use the same architecture as your installed app.

Skip GitHub’s **Source code** archives. They contain source files for developers.

**Check the download before opening it.** Run the command in the download folder. Substitute the exact filename you downloaded. Compare the result with the matching line in [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/SHA256SUMS.txt), ignoring capitalization. If the values differ, stop and download it again.

- Mac Terminal (Apple silicon) — `shasum -a 256 MemoDock-0.0.31-macos-arm64.zip`
- Mac Terminal (Intel) — `shasum -a 256 MemoDock-0.0.31-macos-x64.zip`
- Windows PowerShell — `(Get-FileHash -Algorithm SHA256 -Path MemoDock-0.0.31-windows-x64.exe).Hash`

The Mac app has an ad hoc signature and no Apple notarization. The Windows executables are unsigned. Your system may block the first launch, even if the checksum matches. Leave its protections enabled.

If macOS only warns that it cannot verify the developer, check the source and SHA-256 first. If you trust the app, try opening it once, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

- **Mac ZIP.** Extract the archive and open `MemoDock.app`. For an upgrade, keep a copy of the old app for rollback. Replace the app at its usual location and launch it from there.
- **Mac DMG.** Open the image, drag `MemoDock.app` into Applications and eject the image. If you previously kept the app elsewhere, replace it there instead.
- **Windows standalone EXE.** Double-click the downloaded file. No installer or companion folder is required. If you move or rename the file, update your shortcuts.
- **Windows installer.** Run setup as your usual user, then open MemoDock from Start. To upgrade an installed copy manually, use the same Windows account so setup reuses your folder. [Windows installation details](windows-build.md#which-windows-build-do-you-have).
- **Windows ZIP.** Extract the whole archive to a new folder and run `MemoDock.exe`. Like the standalone EXE, it stores your archive in your user profile by default.

On first launch MemoDock reads supported local histories automatically. To try the sample without collecting personal chats, use a separate OS account with no personal histories. Changing the archive location alone still leaves the source folders in scope.

Check **Settings &amp; data → General** for `0.0.31` and open a familiar chat. If you still see the old version, quit it and check where your shortcut points.

Under **Settings &amp; data → General**, you can change the appearance and language or turn on **Launch at login**. The app follows your system language by default. Select English or Simplified Chinese and restart MemoDock to override it. If the executable moved, check the path in any [Stdio client configuration](mcp.md).

### Update MemoDock

**See what changes before you install.** From 0.0.21 onward, open **Settings &amp; data → General → Software update → Changelog** and select any version. Instructions and limits are available offline in your desktop language. **Check for updates** shows a newer release’s changes and download size on the same page. If a preview is unavailable, use **Release page**. Checking alone installs nothing.

**After a successful upgrade**, the app shows what changed once. Choose **Got it** or press Escape to return to your work. A clean install leaves the window closed. On 0.0.20 and earlier, read the [GitHub releases](https://github.com/Evvvvvvvan/MemoDock/releases) before updating.

**“Update failed” on an older Mac version?** First check which copy you opened. In the Dock, right-click MemoDock and choose **Options → Show in Finder**. If it’s on a disk image, quit MemoDock, drag the app to Applications, eject the image and reopen MemoDock from Applications. A read-only copy can check for updates but can’t replace itself.

If MemoDock can’t reach GitHub, check whether your browser can download the release. Starting with 0.0.19, the updater checks the HTTPS proxy in the launch environment first, then the system’s manual proxy settings. It honors bypass rules, leaves your settings alone and does not run automatic proxy scripts.

If the update still fails, [back up your archive](#backup-and-restore) and quit. Download the app ZIP above, verify its checksum, extract it and replace the app. Keep `~/.memodock`. Move any custom data directory out of the app bundle first. On Windows, run the new installer under the same account you used to install MemoDock.

1. Open **Settings &amp; data → General** and choose **Check for updates**. In 0.0.3 and later, look under **Software update**. MemoDock checks the **Latest** public release on GitHub without signing in or sending your chats, attachments or project paths.
2. Save unfinished drafts elsewhere and wait for imports and syncs to finish. Close programs that are using the executable, including Stdio sessions. The app’s folder must be writable. On Mac, copy the app out of the mounted DMG first.
3. Choose **Update and restart** and stay on the page. Starting in 0.0.3, MemoDock checks the release again before downloading. If the version or package changed, review the new offer and click again. If it was withdrawn, the current app stays in place.
4. MemoDock verifies the download size and SHA-256, then backs up your database, saved files, settings and layout in `backups` under the [data directory](#backup-and-restore). After the app reopens, check the version in **General**. If startup verification fails, the helper tries to reopen the previous build without overwriting the current database.

**Custom Mac data folder?** If `MEMODOCK_DATA_DIR` points inside `MemoDock.app`, including through a symbolic link, [make a backup](#backup-and-restore) outside the app before updating. Quit MemoDock, move the archive out of the app bundle and check your chats and original files in the new location. The default `~/.memodock` is already outside. Starting in 0.0.3, MemoDock blocks updates while your archive is inside the app.

If you return to 0.0.2, you may see only a general rollback notice. For updates started from 0.0.3 or later, the notice can identify a failed package check, sync still in progress, an incomplete backup, a file in use or a startup failure. Check the indicated step before trying again.

Keep each upgrade’s `.db` file and matching `.files` folder together. The folder contains saved attachments and settings. Unsaved edits and files missing from the archive are outside the backup.

If GitHub limits access, try again later or use **Release page** to download the package manually. MemoDock updates its own desktop app. Your external clients and command-line tools have separate updates.

### Uninstall or go back to an earlier build

Quit MemoDock. On Mac, move the app to the Trash. On Windows, delete the standalone EXE, remove the installed copy from **Installed apps** or remove the extracted portable folder. These steps leave the default archive in `~/.memodock/`. If you set `MEMODOCK_DATA_DIR` inside the app folder, move your data somewhere safe first.

To go back, keep a backup of any newer work and reinstall the earlier package using its own checksum. Replacing the app doesn't roll back the database. Older builds may be unable to read newer archives. Use a separate data directory for [recovery](#backup-and-restore) before opening the old build.

## Try five everyday chats

Open [everyday-en.json](examples/everyday-en.json) on GitHub and choose **Download raw file**. Keep the `.json` extension. You can try these five fictional chats and two text attachments without signing in to any AI service. MemoDock automatically syncs supported local history on first launch. Use a separate system account without personal history if you want just the samples.

1. Open **Import &amp; sync → Files**. Leave automatic detection on and drop in the JSON. Choose **Back to all chats** when it finishes. Reimporting the file updates the same five chats.
2. [Search for indigo](images/found-en.png) to find the ChatGPT invitation and the Claude waiting list discussion. Try searching for `box`, `rise` and `ramp` as well.
3. In [Attachments](images/files-en.png), search for `workshop.txt` and click **Source**. Check the seat and kit counts in message 3. Return to the list and try `entrances.txt`.
4. Open **Import &amp; continue → Handoff draft → Custom**. Clear the selection, pick the last two messages and ask for a shorter group announcement that keeps the waiting list details. [Edit the preview](images/selected-en.png). Use **Copy draft** to share just those lines. The **Import chat** tab uses the full exchange for both web drafts and local imports.
5. Under **Project handoff → Link chats**, choose a folder for the workshop. Link the two indigo workshop chats. Mark the 60 places as a decision and the extra 20 kits as **To verify**. The [handoff](images/decisions-en.png) can include both. Save and confirm the reason for the limit and the waiting list order with **Remember** to see those two summaries in [Memory overview](images/kept-en.png).

## Try Atlas

The [Atlas example](examples/atlas-en.json) is a fictional Antigravity conversation about an offline map. You can try the archive and draft without installing Antigravity or Codex.

1. Open the JSON file on GitHub and choose **Download raw file**. Keep the `.json` extension.
2. Click **Import &amp; sync** in the sidebar, then choose **Files**. Drop in the file or click **Choose file…**. Leave the format on automatic detection. The import runs immediately. Importing the same example again updates the existing example.
3. Choose **Back to all chats** and search for `Atlas`. The conversation has four messages. In **Attachments**, [search for `route-test.txt`](images/attachment-en.png) and click **Source** to return to the third message about the zoom level.
4. Open **Import &amp; continue → Handoff draft**. Choose **Custom**, click **Clear** and select the last two messages. Add a test request. Check that only those two messages appear in the excerpts.
5. Switch to **Import chat → Review messages**. The [read-only preview](images/review-en.png) shows all four messages. The attachment stays in MemoDock. You can stop here without sharing anything.
6. To try a direct import, choose **Back to import → Codex** and select an existing local project folder. The example has no working directory. The `/Projects/Atlas` path in the [walkthrough](../README.md#from-antigravity-to-codex) illustrates a target folder. Follow the [Codex steps](#import-chat) to create the local thread.

The sample contains no application code. It demonstrates what the next assistant can read. To run a real test, point the destination at your own working copy.

## Local sources

The desktop app starts with automatic sync enabled for local sources. The default interval is 60 seconds. On macOS, closing the window leaves the app running in the menu bar. Quit the app to stop desktop sync and its HTTP service.

Under **Import &amp; sync → Local sync**, select a tool name to inspect its paths and last check. A source switch controls scheduled sync and the batch sync button. The individual sync button still runs that source once. Sync reads existing files and uses modification times and a scan cache to skip unchanged work.

**If chats seem to be missing, expand the app name first.** One database can hold many chats. One chat can span several files. For example, an app might have eight identifiable chats and seven of those saved locally. If MemoDock also kept two older chats whose files moved away, **Saved** shows nine. The expanded row still shows one chat to recover.

- **Local files** counts candidate files present now. **Unchanged** counts files that did not need another read at the last scan.
- **Identified** counts distinct readable chats by source and conversation ID at the last scan. **Saved** includes all history kept locally for that source. Expand the row to see how many identified chats are saved.
- Missing files, stale index entries, empty logs, subtasks, joined parts, duplicates and read errors appear separately. Adding these numbers will not give you a missing chat count. An index entry alone cannot recover the messages. Check the original app for the file.
- Once the file is available or the app has finished writing it, choose **Rescan source**. This bypasses the timestamp cache for that app and keeps your local history and the originals intact. Chats you deleted in MemoDock may return if the original files remain.

| Source | Default location on macOS | What to look for |
| --- | --- | --- |
| Antigravity | `~/.gemini/antigravity/brain/`, `antigravity-cli/brain/`, `antigravity-ide/brain/` | Session logs in `.system_generated/logs/`. MemoDock uses `transcript_full.jsonl` to supplement `transcript.jsonl` or on its own. |
| Codex | `~/.codex/sessions/`, `~/.codex/archived_sessions/` | JSONL and Zstandard-compressed `.jsonl.zst`. MemoDock checks linked segments and their cutoffs, skips injected instructions and collects only new turns after a handoff. |
| Claude Code | `~/.claude/projects/` | Project JSONL, excluding `agent-*` files. |
| Gemini CLI | `~/.gemini/tmp/` | `session-*.json` files with timestamps and model information. |
| Cursor | `~/Library/Application Support/Cursor/User/` | `state.vscdb` in each workspace under `workspaceStorage/` and in `globalStorage/`. |
| OpenCode | `~/.local/share/opencode/storage/` | JSON in session directories, including split records. |
| DeepSeek Harness | `~/.dsh/sessions/` | Session JSONL, also versioned files and concatenated Zstd frames. |
| WorkBuddy | `~/.workbuddy/projects/` | Claude-style and role-based JSONL. Sync clears system reminders and `<user_query>` or `<query>` wrappers from generated titles and previews. Your original messages stay intact. |
| ZCode | `~/.zcode/cli/db/db.sqlite` | Flat message tables and databases with separate session, message and part tables. Sync once to recheck databases previously marked empty. |
| Qwen Work | `~/.qwenworkcn/`, `~/.qwen/` | JSON and JSONL chat records. |
| Hermes | `~/.hermes/state.db` | Visible messages, timestamps, project folders and embedded images in the active profile. Skips hidden and withdrawn messages, tool calls and internal summaries. |
| Pi CLI | `~/.pi/agent/sessions/` | Messages and embedded images on the active branch. [Import and continue](#pi-cli) |
| oh-my-pi | `~/.omp/agent/sessions/` | Active branch and embedded images, including `.jsonl.gz` archives. Change logs are skipped. [Import and continue](#oh-my-pi) |
| Trae CN | `~/.trae-cn/memodock/` | [Import older chats or enable capture](#trae-cn). Detection alone does not give access to the protected history. |
| Grok Bot | `~/.grokbot/exports/` | One JSON conversation per file you place here. There is no account sync. |

Grok Bot accepts `id`, `title`, `messages[{role,content}]` or `conversationId`, `responses[{sender,message}]`. A missing conversation may still be in a file the source is writing. Check the source details and retry after the file closes.

**Multiple accounts**　Expand Claude Code or Antigravity and add a folder for the other account. Select only trusted folders. Keep the source and the MemoDock data folder outside one another. Removing a source stops collection from that path and keeps chats already saved. When importing a chat into either client, check the destination account and path first. For a custom Antigravity folder, switch to that account and look up the chat by title.

**Codex and Antigravity in Orca**

1. Under **Local sync**, expand Codex or Antigravity and add Orca’s data folder as an additional source. Grant access separately for each provider you use.
2. Select the folder containing `agent-session-domain.db`, `agy-sessions`, `antigravity-chat`, `antigravity-agy-chat` or `codex-accounts` and click **Sync**. For narrower access, select an Antigravity `brain` or `agy-sessions` folder, or a Codex `sessions` or `archived_sessions` folder. The full data folder can cover several accounts. Choose only chats you have permission to archive.
3. Choose **Projects** in the sidebar and select the original working directory. Use **Link chats** in the project view to assign chats that lack a folder, then review the original messages before saving a memory.

MemoDock reads compatible local transcripts and Orca's chat database without switching accounts or writing back to Orca. The database reader takes visible user and assistant text from the current context. It excludes hidden or cleared messages, tool output and attachments. Native logs can contain different history. Clearing the original app does not delete copies already archived in MemoDock. Remote-only or incompatible histories cannot be recovered from this folder.

### Trae CN

- **Older chats.** Export Markdown from Trae CN, then select **Import &amp; sync → Files → Trae CN Markdown…**. Check the speakers before confirming. If no speaker labels are recognized, the text stays together as one message. Dropping Markdown on the generic import area saves a document.
- **New chats.** Capture is off by default. Expand Trae CN in **Import &amp; sync → Local sync** and enable capture. MemoDock backs up an existing `~/.trae-cn/hooks.json` before adding [two local hooks](https://docs.trae.cn/ide_hook-configuration-reference). On Windows, `~` means `%USERPROFILE%`. In Trae CN, turn on **Configured Hooks** under **Settings → Hooks → Global**. They save prompts and final replies as plain text in the folder above for all your projects, even when MemoDock is closed. Pausing sync only pauses indexing. Turn off capture in the same row to stop writes. Saved files remain.
- **Still waiting after an Agent reply?** MemoDock has registered the commands but found no capture files. Look for `UserPromptSubmit` (prompt) and `Stop` (final reply) in the [Hooks run log](https://docs.trae.cn/ide_automate-actions-with-hooks?lang=zh). If both are missing, check the global switch and the command path. Check for `File permission denied` even if the exit code is 0. Keep the full log private because it can contain chat text.
- **If the sandbox denies writes**, leave it on. Choose **Import &amp; sync → Local sync → Trae CN → Grant folder access** in MemoDock. Once you confirm, MemoDock backs up Trae CN’s [global permission settings (in Chinese)](https://docs.trae.cn/ide_custom-global-permission-configuration-reference?lang=zh) and adds read/write access only to `~/.trae-cn/memodock`. Sandboxed commands in all projects can then read and change the plain-text chats in this folder. If the settings file is missing, open the resource permissions under Trae CN’s global permission settings and refresh MemoDock. Existing read-only restrictions are preserved.
- **Check and revoke access.** Try a new sample chat, wait for the reply and click **Sync**. If the rule hasn’t taken effect, restart Trae CN and try again. Import missed chats manually. **Stop capturing** and **Revoke folder access** are separate actions. MemoDock only revokes a rule it can verify it added. If the write list has changed, review and manage it in Trae CN.
- **Continue in Trae CN.** Choose **Import chat → Local agents → Trae CN**, review the text and click **Copy & open Trae CN**. Paste it in the target window and decide when to send it. MemoDock leaves the protected history database alone.

![Trae CN desktop draft](images/trae-draft-en.png)

## Import files

Open **Import &amp; sync → Files** and drop a file there or click **Choose file…**. ZIP and JSON archives import immediately. Markdown and plain text open in a preview first.

**Keep the original ZIP for large ChatGPT exports.** Select it in the desktop app even when it exceeds 200 MiB. MemoDock reads `conversations-000.json`, `conversations-001.json` and other numbered parts in order and looks up attachments across the ZIP. It checks the JSON and ZIP checksums of all conversation parts before saving chats. If a part is damaged, download or export again. Reimporting the same chat ID updates its existing copy.

The conversation JSON in one ZIP can total up to 4 GiB uncompressed. Each chat, each attachment and a standalone JSON file can be up to 200 MiB. For a larger total, split the ZIP by part and keep the matching attachments and folders with each part. Split oversized individual items before importing. HTTP uploads retain the 200 MiB request limit and cannot supply a local path.

| Source | Input |
| --- | --- |
| ChatGPT | Original ZIP or `conversations.json`. MemoDock follows the active branch and uses image pointers and attachment metadata to find the original files in the ZIP. |
| Claude | Export ZIP or JSON with messages, available attachments and separate `thinking` blocks. |
| DeepSeek | ZIP or JSON. The importer follows the active branch and separates `THINK` from `RESPONSE`. |
| Gemini | Google Takeout activity in JSON or a ZIP containing it. The importer recognizes English and Chinese activity prefixes. |
| Alma | A thread JSON, an array of threads or a backup ZIP containing one `threads.json`. Choose **Auto-detect** or **Alma**. Only user and assistant text is imported. Tool calls, reasoning and attachments are excluded. |
| MemoDock | Conversation ZIP or JSON. Restore a database snapshot under **Settings &amp; data → Data &amp; backup**. |
| Doubao desktop | Use **Choose TXT or MD…** in the Doubao row for a UTF-8 file, or **Preview clipboard** for copied text. The limit is 2 MiB. Start messages with “You:” and “Doubao:” on separate lines. Unlabeled text becomes one assistant message. Review and confirm to search under Doubao, link the chat to a project or prepare a handoff draft. This does not scan the desktop client automatically. |
| Local notes | One UTF-8 `.md` or `.txt` file up to 2 MiB. Identical text is skipped. Link it to a project after import. |

**Continue importing an Alma chat**　If you already imported the chat in a generic format or restored a MemoDock conversation ZIP, select **Alma: link**, provide a trusted original Alma export and confirm. Only plain-text histories matching the start of the export can be linked. Attachments, reasoning or conflicting IDs prevent linking. To move a chat between archives, use a MemoDock conversation ZIP. Plain MemoDock JSON does not verify its origin. Use **Auto-detect** for later imports. For mixed arrays, auto-detection imports Alma first and reports skipped entries. Import other formats separately.

## Browser extension

**Several Gemini chats have the same title?** Update the desktop to 0.0.21 or later first, then update the extension to 1.2.7 or later. Refresh any open Gemini tabs. Open each affected chat, wait for its title and messages to load, then sync. The extension matches the current chat link. MemoDock corrects an old name only when it matches the last title the extension successfully synced. Desktop renames stay in place. If you changed browsers or cleared the extension cache, you can rename the chat manually on the desktop.

Download the [browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-browser-extension.zip) and extract it to a permanent folder. Use Chrome or Edge 116 or later. The extension follows the browser language and provides English and Simplified Chinese labels. Your messages and exports keep their original language.

To build the extension from source instead, run the following commands from the repository root with Node.js 24.

```sh
npm ci
npm run build:extension
```

1. Open `chrome://extensions` or `edge://extensions`, enable developer mode and choose **Load unpacked**. Select the folder containing `manifest.json`, or `packages/extension/dist/` for a source build. To update, replace the extension files in the same folder and click **Reload**.
2. On first use, open the extension popup or side panel and choose **Auto-save** or **Manual only**. No chats are saved before you choose. Existing preferences are preserved. You can change the mode in extension settings. In MemoDock, choose **Import &amp; sync → Web extension → Generate code**. Enter the six digits in the extension side panel and click **Pair**. Each code works once and expires after 120 seconds or five failed attempts.
3. Open a supported conversation. Auto-save captures visible messages after a reply finishes. In manual mode, select **Sync now** to save the current conversation. Use an export for older chats you have never opened.
4. Search and read in the side panel. To continue a chat, copy the draft or insert it into the active composer. Check the destination and the text before sending. If insertion fails, the extension tries the clipboard.

**Settings &amp; data → Pairing &amp; security** has a **Pair extension** shortcut and controls for strict pairing and the startup port. To pair another computer, use **Device group** there or open [Devices](devices.md) in the sidebar.

| Web service | Pages covered by the extension |
| --- | --- |
| ChatGPT | `chatgpt.com`, `chat.openai.com` |
| Claude | `claude.ai` |
| Gemini | `gemini.google.com` |
| DeepSeek | `chat.deepseek.com` |
| Kimi | `kimi.com`, `kimi.moonshot.cn`, `kimi.ai` |
| Doubao | `doubao.com` |
| Qwen | `chat.qwen.ai`, `tongyi.aliyun.com`, `qianwen.aliyun.com` |
| Tencent Yuanbao | `yuanbao.tencent.com` |
| Grok | `grok.com`, Grok pages on `x.com` |
| Perplexity | `perplexity.ai` |
| Google AI Studio | `aistudio.google.com` |
| Poe | `poe.com` |
| Coze | `coze.cn`, `coze.com` |
| ChatGLM | `chatglm.cn` |
| Google AI Mode | AI Mode on Google Search and `google.com/aimode` |

Available text, reasoning sections and images depend on the page and its layout. The extension can queue captures locally while disconnected. Its [manifest builder](../packages/extension/build.mjs) lists the exact site, image host and loopback permissions.

## Search and attachments

In the expanded sidebar choose **Projects**. Search by path, expand a parent folder and select the original project to see its chats. Projects with the same name stay separate. Chats without a working folder use their manual project link, or appear under **No project**. Combine a project with keywords, source, date or tags. **All projects** clears just the project filter. Browsing does not change folder links or permissions.

Choose **Filter → Source archive** in the chat list and select **All**, **Archived**, **Not archived** or **Unknown**. This describes the original app. Combine it with the app, keywords, stars, dates or tags. Sync after archiving or unarchiving a chat there. Moving a file keeps one copy when the source and chat ID stay the same.

For Codex, MemoDock checks the active and archived folders and matching local thread index entries. For Hermes, ZCode, Cursor and OpenCode, it uses explicit archive flags or timestamps when present. Chats without a reliable signal stay under **Unknown**, including transcript-only Antigravity records, ordinary Claude Code and Pi sessions and compressed oh-my-pi logs without a flag. Age, compression and stars do not establish archive status.

The local `GET /api/conversations` and `GET /api/search` endpoints accept an optional `sourceArchive=all|archived|active|unknown` filter and return `sourceArchive` on each chat. `GET /api/agents/status` and scanned sync results include `recognizedSessions`, `matchedSessions`, `scanCheckedAt` and `uncollectedReasons`. To rescan one source, send `{"agent":"codex","rescan":true}` to `POST /api/sync/agents`. Omitting `rescan` keeps incremental sync.

Scroll the middle column to browse every matching chat, or open **Attachments** and scroll through all the files. You can drag either scrollbar to jump further. Scrolling past the selected chat leaves it open in the reader. In **Select** mode, **Select all** includes matches outside the visible area. Check the count before deleting anything.

Each list remembers its first visible item and how far you scrolled into it. Switch views or restart MemoDock and you can pick up there, even if a sync added newer items above it. Close the app on **Attachments** to reopen that list without opening a file preview. Clear the filters to return to your place in the full list.

MemoDock saves active search terms, filters and positions in `desktop-layout.json` in your local data folder. It keeps no list of past searches here. Clear both search fields before quitting if you don’t want those terms restored.

Open a chat from the list to see the newest message. Scroll up for earlier messages and down to read the replies. You can scroll through the whole conversation, even when you start at a search result or an attachment’s source. Choose **Back to start** to go straight to the first message. When you restart MemoDock, it reopens the last chat where you left off.

Next to the title, star the chat or choose **Import &amp; continue**. Below the title, use **Outline**, **Find** or **Copy chat**. Choose **Focus** to hide the list and **Show list** to bring it back. Open **More** to rename, tag or export the chat.

| Action | macOS | Windows |
| --- | --- | --- |
| Search chats and commands | `⌘ K` | `Ctrl+K` |
| Find in this chat | `⌘ F` | `Ctrl+F` |
| Return to chats | `⌘ 1` | `Ctrl+1` |
| Sync enabled sources | `⌘ Shift S` | `Ctrl+Shift+S` |

**Quick actions** searches separately from the chat list. Leave the list filtered to Codex and search for [`route-test.txt`](images/commands-en.png) in Quick actions. The Atlas chat from Antigravity appears with the filename below its title. Use ↑ or ↓ and Enter to open it. Returning to Quick actions restores the query. Leave the query blank to open a recent chat at the latest message.

| Try this in chat search | What to expect |
| --- | --- |
| `tunnel route` | In the English Atlas example, both words appear in message 1. The reader goes there and skips messages that only mention the route. When the words occur in separate messages, you may see partial matches instead. |
| `C++` or `C#` | Search for the name on its own. The symbols count, so a mention of Codex alone won't match. |
| `++`, `%`, `_` or an emoji | MemoDock looks for the actual characters. A symbol by itself can take longer to find in a large archive. |

In a long chat, choose **Jump to latest** to leave the in-chat search and go to the newest message. The chat list keeps its filters. Click the same result there to find the passage again. If the current chat syncs during a search, the reader keeps the query and stays on the same hit if it still matches.

In the desktop app, search **Attachments** by filename, file type or chat title. Try `Offline maps` to find `route-test.txt` in the English Atlas example. Choose **Source** to see the original message. Searching attachments by chat title is specific to this screen. HTTP and MCP searches are unchanged. The app counts each file reference, including those without a saved copy. It doesn’t read text inside PDFs or screenshots.

For images with generated names like `codex-clipboard-…`, the chat title comes first when available. In a narrow window, the list shortens the file label to leave room for the title. Hover for the full name. In **Preview**, choose **100%** for the preview’s actual pixel size, then **Fit** to see the entire image. The preview can be smaller than the original. Use **Open with default app** to see the saved file at full resolution. For other files, choose **Details**.

**Back to files** restores the query, file type and scroll position. The × in the search field clears just the text. If the results are empty, **Clear filters** resets both filters.

Local media collection accepts up to 10 MiB per file and 32 MiB or 32 files per message, whichever limit comes first. If you see **Recover**, click it and choose **Locate file…**. Supply a nonempty original with the same name, up to 32 MiB. Existing files are left intact. HTML attachments can only be saved, with a `.bin` suffix by default.

**Reading formulas.** Both platforms format supported math offline. The reader can show `$x^2$` as x² even when a price like `$19` or a shell variable like `$HOME` appears before it. It skips code spans and fenced code blocks. Unsupported expressions stay in source form. Copying the original message preserves the formula text.

## Continue one conversation

Open **Import &amp; continue** in the conversation. Choose **Import chat** to transfer the full exchange or **Handoff draft** to select and edit excerpts.

### Import chat

**Latest exchange** shows only an excerpt. Choose **Review messages** to read the masked text in order, up to eight messages per page. Check the first question and the last reply, then choose **Back to import**. If the source has changed, refresh and select the chat again.

The import includes all nonempty user and assistant text in the archive. Attachments, separate reasoning fields and tool records stay behind. If the assistant spoke first, the preview quotes its opening replies with the first question. Confirm that choice before importing. Use a draft when there's no user question or you need to omit part of the history.

Automatic masking can miss credentials or hide too much, especially if a private key has no closing marker. Paths, links and pasted logs may still appear. If you need to edit the text, [use a draft](#handoff-draft).

**Codex**

1. Choose Codex and select an existing local project folder. Check the path and the message count. On Windows, create a local Codex chat first and click **Check again** if needed.
2. Click **Import into Codex**. MemoDock checks the saved history. It can reuse an existing session when the source chat, masked text and project folder match. A different project or changed text may create a new thread. If verification fails, check the target project before trying again.
3. Choose **Open in Codex**. Check that the conversation opens in the intended working copy. Importing sends no new message. Once you continue, Codex may send the history to its model.

On macOS, MemoDock looks for a compatible Codex executable inside the ChatGPT or Codex app in `/Applications`. It launches a local app server with networking denied and uses the experimental Codex protocol. On Windows, use the same Codex home directory and model provider for import and resume. MemoDock reads the top-level `model_provider` in `config.toml` and defaults to `openai`. A profile or command-line override can hide the chat from your list. [Check your version and session directory](windows-build.md#which-windows-build-do-you-have). If Codex is unavailable, use **Copy draft** and paste it into the destination yourself.

**DeepSeek Harness**

Quit Harness. Choose the project and click **Import now**. MemoDock writes the v4 session log, registers it in the v2 workspace index and saves the title used when the list first loads. Click **Open app** and look for a chat starting with “MemoDock · ” in that workspace. Consecutive messages from the same role are grouped in order. The last question can stay unanswered. Importing the same text again preserves titles saved by Harness.

![Import the Atlas example directly into DeepSeek Harness](images/local-import-en.png)

For a portable copy, the v3 ZIP option is still available. Choose **Save ZIP…**. In Harness, go to data management under general settings, choose the DeepSeek conversation import option, then select the v3 ZIP and a workspace. Importing the ZIP twice creates a duplicate. This file is for Harness. To migrate your MemoDock archive, use a [full conversation ZIP](#backup-and-restore).

**Claude Code**

Quit Claude from its app menu, check the project folder and click **Import now**. MemoDock saves and verifies the local history. When it recognizes the active Claude Desktop workspace, it also registers the session and asks Claude to open it. Look for “MemoDock · …” in **Code**. This does not send a prompt or create a cloud conversation in Chat.

- **Already imported in 0.0.8?** Import the same transcript to the same folder. MemoDock checks the existing messages before adding a missing sidebar entry. Your renamed title and any follow-up messages stay in place.
- **Claude was running during import?** Save your work and quit Claude from its app menu, then click **Open Claude** in MemoDock. Closing the window alone may leave the old list in memory. MemoDock never force-quits Claude.
- **CLI only?** The desktop workspace may be ambiguous, the Code list may be empty, or you may be using a custom CLI folder. Click **Copy resume command** and paste it into a terminal with Claude Code installed. It changes to the project directory and runs `claude --resume <ID>` to continue the same session.
- **Desktop requirements.** The current account needs an existing local Code session and a compatible index. For multiple workspaces MemoDock checks which Code directory Claude last loaded, using the local app log. It never writes to every workspace or copies permission grants from another chat. Claude updates can change the format.

For a separate file, choose **Save JSONL…** before importing. The file includes the project path. Click **Copy command**, review the folder and filename, then run the command in Terminal or Windows PowerShell. File recovery uses `--fork-session` to create a new session.

#### Pi CLI

1. Sync Pi CLI under **Import &amp; sync → Local sync** or select **Import &amp; sync → Files → Pi JSONL…** to preview a [Pi session file](https://docs.pi.dev/latest/session-format). Manual Pi, oh-my-pi and Trae CN imports accept up to 32 MiB per file. Sync checks `PI_CODING_AGENT_SESSION_DIR`, then Pi’s `sessionDir` setting. The default follows `PI_CODING_AGENT_DIR`. The desktop process must see these variables.
2. Open a chat, choose **Import chat → Local agents → Pi CLI**, confirm the project and click **Import now**. Copy the resume command and run the full command with `pi --session` in a terminal where Pi is installed. MemoDock does not send a prompt.
3. Sync again after continuing. New turns on the same branch extend the chat. Sync reads the active branch each time. Previously archived branches remain separate. An older file cannot replace later messages.

![Pi import receipt with the resume command](images/pi-import-en.png)

#### oh-my-pi

Select **oh-my-pi** in **Import &amp; sync → Local sync**. Pi CLI and oh-my-pi sessions stay separate even when they share an ID. For JSONL outside the default directory, choose **Import &amp; sync → Files → oh-my-pi JSONL…**. Dragging an older file without a title line may identify it as Pi.

To continue a chat, choose **Import chat → Local agents → oh-my-pi**. Confirm the project and click **Import now**. Run the copied command in a terminal with omp installed. MemoDock writes the conversation text and leaves the next message to you. The client uses its own model settings. If the client has compressed this session into an archive, restore it in the client first.

![Copy the command to resume a chat in oh-my-pi](images/omp-import-en.png)

#### Hermes

1. **From Hermes.** Choose Hermes in **Import &amp; sync → Local sync** and sync once. Select Hermes in the sidebar and search for a phrase you remember. Open the result to read it or use **Import &amp; continue** to take it to Codex or another tool.
2. **Into Hermes.** Create a local chat in Hermes first. Open the source conversation in MemoDock and choose **Import &amp; continue → Import chat → Hermes**. Check the project folder and the messages, then click **Import now**. The new session contains the reviewed messages. Account details, tool permissions, files and model settings stay behind.
3. **Continue.** Click **Open chat** to pass the session ID to Hermes Desktop. The sidebar may take a moment to refresh. If nothing opens, use **Copy title** to find the chat or run the copied resume command in a terminal or Windows PowerShell. It switches to the project folder and runs `hermes --resume` for that session. Check the last question before you send a new message.

![Hermes import receipt with the title and ways to resume the chat](images/hermes-import-en.png)

**No local store?** The default is `~/.hermes/state.db` on macOS or `%LOCALAPPDATA%\hermes\state.db` on Windows. MemoDock follows the active profile selected by `hermes profile use`. Named profiles keep history under `profiles/<name>/state.db`. If you set `HERMES_HOME`, launch both apps from the same environment. Sync after switching profiles. Previously archived chats stay in MemoDock.

**Importing again.** Choose the same project. MemoDock checks the original messages and keeps the existing session, including later replies and a new title. It stops if those original messages have changed in Hermes. Different source text or a different project can create another session.

**Other local tools**

**Only Save ZIP or Check again?** Read the status on the destination card. For an unavailable store, create a local chat in the target app. If the project is missing, create that chat inside the selected project. Click **Check again**. The import button appears when MemoDock finds a compatible store. DeepSeek Harness’s **Save ZIP** exports a file. You can also choose **Use a draft** and copy the text.

**Switching accounts in the same app?** Choose a supported destination, project and chat store. For Trae CN, switch to the target account first. Review the text, click **Copy & open Trae CN** and paste into a new chat. This is a draft. Your original account keeps its history. [Archive Trae CN chats](#trae-cn)

Back up the target app’s data before using a new format. MemoDock backups cover its own archive. A local import adds history in the other app. Check the project, account and store version if a destination is unavailable.

| Destination | Compatible local store |
| --- | --- |
| Pi CLI | Run the copied resume command in the target project. [Instructions](#pi-cli) |
| oh-my-pi | Run the copied `omp --session` command in the target project. [Instructions](#oh-my-pi) |
| Hermes | Use the same profile. Click **Open chat** or copy the resume command. [Step by step](#hermes) |
| Gemini CLI | Uses the project chats under `.gemini/tmp`. Click **Copy resume command** and run it in a terminal. It changes to the project folder and runs `gemini --resume` with the session ID. MemoDock can still find the session after Gemini converts it to JSONL. |
| OpenCode | Create a session in the project and select a model. Use **Copy resume command** to get the exact `opencode --session` command. |
| Cursor | Quit Cursor and choose a folder that matches one workspace. After import, click **Open project** and search for the title. MemoDock supports older workspace lists, the global chat index and chunked message headers. Your existing tabs stay selected. |
| WorkBuddy | Requires a session folder and `workbuddy.db`. Under **Target account**, check the ID and the creation time of each account’s most recent chat. To identify yours, create a chat in that account, click **Check again** and match the time. Import only adds a chat to the selected account. It leaves logins and other histories alone. Click **Open chat** under that account. If the shortcut doesn’t open it, quit the app completely, reopen it and search for the copied title. |
| ZCode | Create a chat in the project first. After import, click **Open project** and look for the chat title. The desktop app may ask you to sign in. |
| Qwen Work | Uses an existing Flash store first. Also supports legacy CLI transcripts under `.qwenworkcn/projects`. Check the same account, directory and engine. The desktop app and different engines may have separate lists. |
| Antigravity | Experimental. Quit the app and choose a known single-folder project. Requires a v1 SQLite trajectory store, uncompressed steps and the summary index. Sign in when prompted and check the project. |

**The title is visible but the chat won’t open.** For an older OpenCode or Qwen Work Flash import, choose a model in the target project and import the same text to the same directory. MemoDock checks the saved messages before filling missing model IDs. If the messages or workspace differ, or it can’t identify the model, it leaves the old chat alone.

If 0.0.9 saved several chats from the same project in the wrong WorkBuddy folder, reimport each one to the original project. MemoDock checks the session ID, folder and message history. It restores messages, follow-up text and custom titles to the directory WorkBuddy reads, leaving the old files in place.

![Open an imported chat in WorkBuddy](images/workbuddy-import-en.png)

**Desktop and web drafts**

- **Grok Bot** requires sign-in and a primary Bot. Choose **Fill Grok Bot** to pass up to 1,000 characters to the app through its [official deep link](https://docs.grok.com/grok-bot/deep-links). Check for an existing draft first. Use **Shorten draft** for longer chats. To use the website instead, select **Grok web** and confirm the fill there.
- **Web apps** require the [paired extension](#browser-extension) in your default browser. Update the extension separately. The download above includes version 1.2.10. Click **Fill web chat** and keep the new tab active. The extension waits for an empty composer and checks that the complete draft stays in place. Complete any sign-in or verification on the site. If confirmation fails, check for a draft before trying again.

Both routes prepare a single unsent draft. The app or site can read the text as soon as it arrives. Review it before sending. This does not recreate individual turns in your online history.

![Grok Bot desktop draft and the separate web option](images/bot-draft-en.png)

![Choose ChatGPT to fill a new chat in the browser](images/web-import-en.png)

### Handoff draft

1. Select the last 6, 12 or 24 messages, or choose **Custom** to pick individual ones. **Key messages** selects the user messages and the last assistant reply.
2. Fill in **Next goal**. To leave out the folder and source link from the header, select **Hide project path and original link in the header**. The title and message text can still contain private information.
3. Check for skipped and shortened messages. MemoDock masks common credentials before shortening long passages, which can lose their middle section. Use **Edit draft** to check for missed or over-masked text and make corrections.
4. Click **Done editing**. Changing the selection or goal [keeps the previous draft](images/preserved-en.png) until you confirm **Regenerate** and the replacement is ready. The privacy checkbox updates only the generated header and keeps your edits to the body. If you edited the header itself and MemoDock can’t hide it safely, copying pauses. Save your edits, then regenerate or turn off hiding and review the text yourself.
5. **Copy draft** copies the current preview. Save a copy before switching conversations or quitting. **Copy and open** also tries to launch Antigravity or one of the listed websites. Paste and send the text yourself. A website can read anything in its input field before you send it.

**If the chat syncs while you write**, your edits, destination, goal and privacy settings stay in place, even if a new result moves the chat out of view. If reloading the source fails temporarily, the previous text and draft stay visible so you can retry. This does not apply to a chat confirmed missing. Select any custom messages again before regenerating. Visiting an attachment’s source in the same chat also keeps your draft.

These options affect only the draft. If you switch back to **Import chat**, the whole conversation is in scope again. MemoDock rechecks the updated text after a sync. An automatically detected folder follows changes to the source chat's working directory. A folder you chose manually stays selected for this handoff. Check the path again before importing.

## Project handoff

Select a project and open **Workspace** for [questions, documents, extraction, sharing and parallel tasks](workspace.md).

1. Choose the full project path at the top of **Project handoff**. Local chats with a working directory are grouped automatically. Link chats and documents without one manually. Unlinking keeps the originals.
2. Under **Prepare handoff**, click **Recent Q&amp;A** or choose **Add to handoff** in the reader. For grouped messages, hover over a message or focus it with the keyboard to reveal **Add to handoff** and **Copy**. Mark decisions, verified results, open checks and next steps. Explicitly replace an old decision to retire it. The history view keeps its source.
3. Set the goal and review the handoff. By default the project draft hides paths, links, filenames and separately stored reasoning. Check the final text for private details. If a reference becomes invalid while you’re working in the same project, your edits stay visible for review. Select a valid source, check the draft and choose **Resume editing**.
4. Save progress to keep the goal and references to up to 40 messages. Restoring from **Checkpoints** uses current marks and skips invalid sources. It does not restore a handwritten draft. The changes view shows new messages and updated marks. A retrospective covers only loaded, filtered results.
5. Check a memory suggestion against its source. Open **Review** to check up to 40 distinct user requirements at once. Agent proposals have their own queue. Confirm or ignore nonconflicting items together and review conflicts separately. Forgetting a summary leaves the conversation intact.

**Memory overview** shows sources, seven days of activity, confirmed rules, facts and procedures. Preview and save a procedure as a local skill file. MemoDock does not install or execute it. Project retrieval uses keywords by default. An optional [local embedding model](local-memory-search.md) can rank matches for a specific project. The setup and evaluation notes are in Chinese.

In MemoDock 0.0.23 and later, use **Context → Folders** to link multiple folders. Both frontend and backend folders can then search the same project. For setup and automatic context in new Antigravity sessions, see [Multiple folders and Antigravity](project-context.md#multiple-folders-and-antigravity).

### Start with the project in view

Open **Context → Loaded** to check what the next agent can load. MemoDock extracts short facts and preferences locally and labels historical background and assistant reports for verification. Follow a source or choose **Hide**. Turning off extraction keeps confirmed memory. Personal preferences require a choice at both ends.

Choose **Project Stdio** under **Settings &amp; data → MCP clients → Clients** and start the client in the project root. Reconnect on project switches. To grant access to a fixed project, enable **Strict pairing** under **Settings &amp; data → Pairing &amp; security** and create a key under **Project handoff → Context → Connect an agent**. See [Project context](project-context.md) for Pi, oh-my-pi and Codex CLI examples, the exchange file format and the SDK.

**Start in a terminal**　Enable the [CLI](agent-cli.md) in Settings &amp; data → Pairing &amp; security. Run `memodock status` from the project folder to check access and `memodock session list` to list chats. Memory proposals still need desktop review. Existing `--project` commands remain available.

### Retrieve a decision later

For the Atlas example, link the conversation to a project first. Save the requirement to show the last saved route as a decision. Keep the reconnect test under **To verify** until someone runs it. Only confirm a memory summary if the original supports it.

After [connecting a trusted MCP client](mcp.md), ask it to use `read_project_memory` for the full project path and show the sources for the offline requirement. This tool returns confirmed summaries with valid source locations. It skips a summary if its source changes or the decision is superseded. To check the original wording, ask for excerpts with `recall` and set `includeThinking` to `false` to exclude separate reasoning fields.

**On an archive connection**, the project path filters this lookup. Other MCP tools can still search the entire archive. Browsers must pair with the desktop service. Turn on **Strict pairing** under **Settings &amp; data → Pairing &amp; security** to require a token from other local HTTP clients too. Downloading a missing remote image contacts its host.

## Backup and restore

To move data to another local drive, see [Change the local data folder](workspace.md#change-the-local-data-folder). The original copy stays on disk.

Before an upgrade, open **Settings &amp; data → Data &amp; backup**. Choose **New snapshot** and **Export full ZIP**. Hover over **Restore…** next to the new snapshot to see the path to its `.db` file. Keep separate copies of both files outside the app folder. The ZIP includes only the attachment files MemoDock actually saved. A filename in a chat can't recover a missing original.

| Format | Keeps | Restore or open |
| --- | --- | --- |
| Database snapshot | SQLite records, project links, progress and confirmed memory. Attachment files are stored separately. | Restoring a snapshot replaces the active database. MemoDock first saves a `pre-restore-*` snapshot. Attachments stay as they are. |
| Full conversation ZIP | Conversations and archived attachment files. Project links, progress and confirmed memory are excluded. | Open **Import &amp; sync → Files** and select the ZIP. |
| Markdown | A readable copy of a conversation. | Open in a text editor. |

**Sync across computers.** Use a build with remote invites on both computers. On the computer you keep online, choose **Devices → Device group → Start syncing**, then **Copy sync invite**. Send the invite privately to your other computer and keep the management page open. On the other computer, open **Devices → I have an invite**, paste it and choose **Join &amp; sync**. The invite works once within five minutes. Both computers will sync their entire archives in both directions. Existing private networks are tried automatically. You can also allow internet access on the host or use the same private cloud folder on both devices if direct access fails.

For [automatic sync and backup](devices.md), choose **Open Devices** under **Settings &amp; data → Data &amp; backup**. This opens **Devices → Sync &amp; backup**. With group sync enabled, choose **Copy code**, confirm and save the recovery code in a password manager. You can also check progress here or set up a synced folder or WebDAV separately.

The default directory is `~/.memodock/` on Mac and `%USERPROFILE%\.memodock` on Windows. Set `MEMODOCK_DATA_DIR` to use another location. Keep `memodock.db`, `attachments/`, `backups/`, `config.json`, `runtime.json` and `auth-token` private. The browser extension also has its own local storage.

For a rollback, keep the current archive intact. With MemoDock closed, copy the earlier snapshot to `backups/` in a separate data directory. Start the earlier build with `MEMODOCK_DATA_DIR` pointing there. Restore the snapshot from the list, then import the matching full conversation ZIP if you need the saved files. Check a few conversations, their attachments and your project decisions before relying on the restored copy.

The desktop app uses a Go backend with SQLite WAL and FTS5. It stores attachments by SHA-256 digest and takes live snapshots with `VACUUM INTO`. Under **Settings &amp; data → Data &amp; backup**, choose **Open folder** at the top to open your local data folder. Scroll to **Storage &amp; health** to check database health or rebuild the index. A busy database is not evidence of corruption. If corruption is detected, MemoDock can isolate the damaged file and attempt recovery. Keep independent backups.

## How the archive works

```mermaid
flowchart LR
    Logs["Local session files"] -->|Sync| Service
    Service -->|User starts import| Target["Target session and index"]
    Files["Exports and notes"] -->|Import| Service
    Extension["Browser extension"] <-->|HTTP and SSE| Service
    Agent["MCP client"] <-->|Streamable HTTP| Service
    Agent <-->|Stdio| Process["MemoDock --stdio"]
    subgraph Desktop["Desktop process"]
        UI["Viva window"] <--> Service["Go backend"]
    end
    Service <--> Archive[("SQLite and attachments")]
    Process <--> Archive
```

The [desktop window](../packages/desktop/viva) and [local service](../packages/desktop/viva/backend) run in one process. Stdio starts the same executable in a separate process. The [browser extension](../packages/extension) uses the loopback service at `127.0.0.1`, starting at port `43127`. The [TypeScript core](../packages/core) and [Node.js MCP server](../packages/mcp) support development and compatibility tests. See [build and test instructions](../CONTRIBUTING.md).
