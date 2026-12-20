<p align="center">
  <img src="packages/desktop/assets/icon.png" width="80" height="80" alt="">
</p>

<h1 align="center">MemoDock</h1>

<p align="center">
  <strong>Pick up a coding task in another agent without explaining it all over again.</strong>
</p>

<p align="center">
  English · <a href="README.zh-CN.md">简体中文</a> &nbsp; / &nbsp;
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.zip">Mac app ZIP</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.exe">Windows standalone EXE</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-browser-extension.zip">Browser extension ZIP</a> ·
  <a href="docs/guide.md">User guide</a> ·
  <a href="docs/mcp.md">MCP</a>
</p>

You hit a usage limit in Antigravity halfway through a fix. You open the same folder in Codex. The code is there. What you tried, why you changed it and the one test you still need to run are all in the other chat.

**MemoDock keeps a searchable local archive of your AI conversations.** Review what Codex will see before you import the conversation, or pick a few messages and edit a draft for another assistant. Later, follow a saved decision or a screenshot back to the original discussion. Archiving and search are free and work offline without a MemoDock account or a model.

**New in 0.0.11 · Continue a chat in either direction with Hermes.** Search for a phrase you remember from a Hermes session, then take that conversation to Codex. Or import a chat into Hermes and jump straight to the last question. [Find your chat](#where-to-continue-a-chat) · [Update from 0.0.2–0.0.10](docs/guide.md#update-memodock) or [install manually from 0.0.1](#get-started).

## From Antigravity to Codex

In this example, Atlas should show the last saved route when a train loses signal. Antigravity says it now stores the map view separately. **Will the map jump back to the start when the route refreshes?** That's the test you still need to run.

> **Try it with [atlas-en.json](docs/examples/atlas-en.json).** Save the raw file, then drop it into **Import to MemoDock**. In **Attachments**, search for `route-test.txt` and choose **Source**. You'll land on the third of four messages. Start at step 2 below, or [try a draft](docs/guide.md#try-atlas) without installing another agent. The example contains a fictional chat and test notes, with no code or preset working folder.

![The Atlas conversation in MemoDock, with Codex selected, the /Projects/Atlas folder and the latest exchange visible](docs/images/handoff-en.png)

1. **Find your own conversation.** If you haven't synced it yet, open **Local sync** and click **Sync** next to Antigravity. Press `⌘ K` on Mac or `Ctrl+K` on Windows. Type a phrase from the chat, pick a result with the arrow keys and press Enter. Returning to **Quick actions** keeps your search.
2. **Choose the working copy.** Open the chat and select **Import &amp; continue → Import chat → Codex**. Check the project path. If the source chat changes folders, the suggested path follows it on sync. Use **Choose folder…** or **Change…** to keep a specific local folder for this handoff. The screenshot uses `/Projects/Atlas` as an example.
3. **Check all four messages.** The **Latest exchange** shows the question about zoom. Click **Review messages** to see the earlier request about losing signal, too. You can read up to eight messages per page after automatic masking. If a log still contains private details, switch to a [handoff draft](#share-just-the-messages-that-matter).

![Read-only review of the four numbered Atlas messages, from losing signal in the tunnel to testing what happens on reconnect](docs/images/review-en.png)

Choose **Back to import → Import into Codex**. MemoDock checks the saved history. Importing the same chat with unchanged text into the same project reuses a matching thread. Click **Open in Codex** when you're ready. You send the next message yourself.

**What does Codex still need?** The third message mentions `route-test.txt`. The file stays in MemoDock, so include its steps in your question. With the map code in your working copy, you could ask the following.

> Check where the current code stores the map view. Open a saved route, go offline, zoom in twice and reconnect. Does the map keep its center and zoom level when the route refreshes? Tell me what you could reproduce and what you couldn't test.

| What you have | What carries over |
| --- | --- |
| Questions and replies | All nonempty user and assistant text in the archive. MemoDock masks common credentials. Paths, links and logs pasted into a message may still appear. |
| Attachments, separate reasoning fields and tool records | Excluded from the import. You can [find the original file](#find-a-chat-by-its-attachment) and share it separately. |
| Code and uncommitted changes | Stay in your working directory. Importing doesn't copy project files, restore a terminal session or replay commands. |

On macOS, direct import uses an experimental protocol in a compatible local Codex installation. On Windows, MemoDock writes the session locally. Open Codex once and create a chat first. [Check your Windows build](docs/windows-build.md#which-windows-build-do-you-have).

## Share just the messages that matter

Suppose you want help writing a regression test, but the rest of the chat contains private logs and unrelated changes. In **Import &amp; continue**, switch to **Handoff draft**.

![MemoDock's handoff draft with message selection, a field for the next goal and an editable preview](docs/images/draft-en.png)

1. Choose **Custom**, then **Clear**. For the Atlas example, select just the last two messages about zoom and reconnection. You can also start with the last 6, 12 or 24 messages.
2. Set the next goal to “Write a regression test for reconnecting offline maps”. Hide the project path and original link in the header if needed. Choose **Edit draft** to remove private details from the text.
3. Choose **Copy draft** and paste it into the next chat. **Copy and open** also tries to launch the selected app or website. You still paste and send the text yourself.

**What ends up on the clipboard?** Edit the draft above, click **Done editing**, then **Select all**. All four messages are checked, but **Copy draft** still copies the two-message preview with your edits. To include the first two messages as well, choose **Regenerate** and confirm. Your edits stay in place until the new draft is ready.

![All four Atlas messages are selected. The two-message draft remains in the preview next to Regenerate.](docs/images/preserved-en.png)

If a sync moves this chat out of view, you can keep working. Your edits, destination and privacy settings stay in place. Select any custom messages again if the source changed. Visiting an attachment’s source in this chat also keeps your draft. **Edited the header yourself?** If MemoDock can’t safely hide the path and link, copying pauses. Save your edits, then regenerate or turn off hiding and check the text yourself. [How masking and regeneration work](docs/guide.md#handoff-draft)

**Your selection applies only to the draft.** Switch back to **Import chat** and all four Atlas messages are included.

## Where to continue a chat

Open **Import &amp; continue → Import chat**. Choose from 12 local tools or switch to 15 web apps. Your archived conversation stays in MemoDock.

![The local app grid with DeepSeek Harness selected, the Atlas project folder, Review messages and Import now.](docs/images/local-import-en.png)

| Destination | In MemoDock | Where to find the chat |
| --- | --- | --- |
| Codex | Select the project and click **Import into Codex**. | Choose **Open in Codex**. |
| DeepSeek Harness | Quit Harness, select the project and click **Import now**. | Click **Open app** and look for the MemoDock title in that workspace. The ZIP is optional. |
| Claude Code | Quit Claude, choose the project and click **Import now**. | Check the **Code** tab. If you see **CLI only**, use **Copy resume command**. [Where it went](docs/guide.md#import-chat) |
| Hermes | Initialize the active profile in Hermes, choose the project and click **Import now**. | Click **Open chat** or use **Copy resume command** in a terminal. |
| Gemini CLI, OpenCode | Import to the original project folder. | Click **Copy resume command** and run it in a terminal with that CLI installed. The command includes the folder and session ID. |
| Cursor | Open the folder in Cursor once and quit the app before importing. | Click **Open project** and look for the title in chat history. |
| WorkBuddy | Use a local store with one identifiable account. | Click **Open chat**. If it doesn’t open, sign in to the same account and search by title. |
| ZCode | Create a chat in the project first. | Click **Open project**, sign in and find the copied title. |
| Qwen Work | Choose the project and import to its local store. | Check the same account and project. Flash and the CLI can keep separate histories. |
| Antigravity | Experimental. Quit the app and select an existing single-folder project. | Click **Open app** and sign in. Only some v1 stores are compatible. |
| Grok Bot | Click **Fill Grok Bot** or shorten the draft first. | Check your primary Bot’s empty message box. Requires sign-in. Up to 1,000 characters, never sent automatically. |
| 15 web apps | [Pair your extension](docs/guide.md#browser-extension) and choose **Fill web chat**. | Review the draft in the browser. The site may ask you to sign in or verify your identity. |

**From Antigravity to Hermes.** Click **Open chat** even if the Hermes sidebar hasn’t refreshed. Check the title and the last question before you send your next message. [Profiles and recovery](docs/guide.md#hermes)

![After saving to Hermes, copy the title, copy the resume command or open the chat](docs/images/hermes-import-en.png)

**What does “Saved locally” mean?** MemoDock checked the saved messages. What the destination shows still depends on your account, workspace and app version. Here’s the Atlas chat after a WorkBuddy import. If the app doesn’t take you to the conversation, use **Copy title** to search its history.

![The WorkBuddy import shows the chat title and actions to open it, copy the title or locate the file](docs/images/workbuddy-import-en.png)

![Claude was already running. The status above Open Claude explains how to refresh the Code list.](docs/images/claude-import-en.png)

**See a title but can’t open the chat?** For OpenCode or Qwen Work Flash, select a model in the project and import the same conversation to the same folder. If the messages match, MemoDock can repair missing model information.

Grok Bot opens your primary Bot’s composer. Choose **Grok web** to switch to the browser and confirm there instead. You decide when to send.

![Grok Bot with separate actions to shorten the draft, switch to Grok web or fill the desktop composer](docs/images/bot-draft-en.png)

![Web apps with ChatGPT selected and the Fill web chat button.](docs/images/web-import-en.png)

**Try Atlas first.** Local import writes a new session or updates a project index. The format can change when a client updates. If the store or project is unavailable, create a chat there and check again. You can still save a ZIP for Harness or a JSONL file for Claude Code.

## Get your chats into MemoDock

Choose **Import to MemoDock → Sync now** to collect chats from enabled local apps. Select **Manage sources** to choose individual apps. You can also drop an export or a note on this page.

![Import to MemoDock showing supported chat exports and document formats](docs/images/archive-en.png)

| Where your work lives | How to bring it in |
| --- | --- |
| A local coding agent | Sync session files from [12 local sources](docs/guide.md#local-sources). Turn scheduled sync on or off per source, or run it once. |
| A ChatGPT, Claude, DeepSeek or Gemini export | Drop a supported ZIP or JSON file into **Import to MemoDock**. You can also import a MemoDock conversation archive. [Check the formats](docs/guide.md#import-files). |
| A chat open in your browser | Pair the Chrome or Edge extension. It captures messages available on the page across [15 web services](docs/guide.md#browser-extension). |
| A requirements document or meeting notes | Preview a UTF-8 Markdown or plain text file, import it and link it to a project. |

### Find a chat by its attachment

You remember the filename but forget which agent you sent it to. Press `⌘ K` on Mac or `Ctrl+K` on Windows and search for `route-test.txt`. **Quick actions** shows the matching filename under the Atlas title. Press Enter to read the message.

![Quick actions finds the Atlas conversation by its attachment, route-test.txt](docs/images/commands-en.png)

If you remember the question instead, try `tunnel route`. The reader takes you to the first Atlas message, which contains both words. You can also [search for symbols](docs/guide.md#search-and-attachments) such as `++` or a name like `C++`.

**Forgot the filename?** In the desktop app, open **Attachments** and type `Offline maps`, part of the Atlas chat title. Choose **Details** next to `route-test.txt` to save a copy, or **Source** to read the original question.

![The attachment list shows one record for route-test.txt, the Atlas chat it came from and the Source and Details buttons](docs/images/attachment-en.png)

**Source** takes you straight to message 3. The reply underneath explains what still needs testing. You can start a handoff from here.

![The reader opens on message 3, with the file and the next reply in context](docs/images/source-en.png)

**Back to files** restores the search, file type and scroll position. If you're reading a long conversation, **Jump to latest** takes you to the end. Click the same search result in the chat list again to find the earlier passage.

For screenshots with names like `codex-clipboard-…`, look for the chat title first. Hover over the file to see its original name. Click **100%** to read small text at the preview's full resolution. You can still search by filename or type, such as `png`. Text inside screenshots and PDFs isn't indexed. [See attachment limits and how to recover a missing file](docs/guide.md#search-and-attachments).

### Come back two weeks later

Open **Project handoff** and select the full project path. Chats with that working directory are grouped together. Link chats without one, such as the Atlas sample, manually. Mark “Show the last saved route offline” as a **Decision** and “Keep the map position after reconnecting” as **To verify**. Choose **Save progress**. Next time, **Since save** shows newly archived messages and changes to those labels.

For a decision you'll need again, click **Remember** and compare the suggested summary with its source. After you confirm it, a trusted [MCP client](docs/mcp.md) can use `read_project_memory` to retrieve the summary and its source location for this project. If the source changes or the decision is superseded, the old summary drops out of [project memory results](docs/guide.md#retrieve-a-decision-later).

> Use MemoDock to find the offline map requirement for this project. Use `recall` to quote the original request and cite the message. Did anyone report a reconnect test result, or was that only a proposed next step?

## Get started

Download [MemoDock 0.0.11](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.11) without signing in. Pick one file below. GitHub’s **Source code** archives are for developers.

| Platform | Run without an installer | Other downloads |
| --- | --- | --- |
| macOS 14+ on Apple silicon | Extract the [Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.zip) and open `MemoDock.app`. | Open the [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.dmg) and drag MemoDock to Applications. |
| Windows x64 | Double-click the [standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.exe). It runs on its own. | Use the [installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64-setup.exe) for a Start menu shortcut or extract the [portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.zip). |

[Check your download](docs/guide.md#install-the-desktop-app) against [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/SHA256SUMS.txt) before opening it. The Mac app has an ad hoc signature and no Apple notarization. The Windows executables are unsigned. Your system may block the first launch. Keep system protections enabled.

**Using 0.0.1?** It has no update button. [Back up your archive](docs/guide.md#backup-and-restore), save unfinished drafts and quit MemoDock. Install the current release once using the links above.

**Using 0.0.2–0.0.10?** Open **Settings &amp; data → General → Check for updates**. On Mac, [back up your data](docs/guide.md#backup-and-restore) outside `MemoDock.app` first. If your data folder is inside the app, move it out before updating. In 0.0.3 and later, you’ll find the update controls under **Software update**. [First launch on Mac](docs/guide.md#install-the-desktop-app) · [Updates and rollback](docs/guide.md#update-memodock)

The desktop app follows your system language. To switch between English and Simplified Chinese, choose a language in settings and restart MemoDock. Both platforms format supported math offline. You can read `$x^2$` as x² alongside shell variables like `$HOME` and prices like `$19`. Unrecognized formulas stay readable as source text.

## What stays local

- **Archive.** On first launch, MemoDock automatically syncs supported local histories. Change the sources or schedule in **Local sync**. Chats, indexes and attachments live in `~/.memodock/` by default. Fetching a missing image contacts its host.
- **Sharing.** Review messages first. Redaction can miss private text. Local imports create a session and may update the target app’s project index. The model may receive the history when you ask your next question. Websites can read a draft as soon as it is filled in.
- **Handoffs.** Check the masked text in **Review messages** before a full import. Automatic masking can miss private details. When you ask a question in Codex, its model may receive the history. A website can read a draft as soon as you put it in a chat box.
- **Client access.** Browsers must pair. Enable **Strict pairing** to require a token from other local HTTP clients too. Only connect trusted MCP clients. A project filter still lets a client use other tools to search the entire archive.
- **Backups.** A database snapshot preserves project links, progress and memory. A full conversation ZIP includes saved attachment files. [Keep both](docs/guide.md#backup-and-restore) to restore a project with its files.

## Build from source

On an Apple silicon Mac, install Go 1.26+, Python 3.9+ and Xcode Command Line Tools. Run these commands from the repository root. The desktop app needs no Node.js runtime.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[User guide](docs/guide.md) · [MCP setup and tools](docs/mcp.md) · [Build and test](CONTRIBUTING.md) · [Windows cross-build](docs/windows-build.md) · [Report a security issue](SECURITY.md)
