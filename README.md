<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="32" height="32" alt="">
  MemoDock
</h1>

<p align="center">
  <strong>Search AI chats and attachments across apps, on your own computer.</strong>
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.zip">Mac arm64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.exe">Windows x64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-browser-extension.zip">Extension</a><br>
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="#what-can-you-find-with-one-filename">Try a sample</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="#get-started">Install</a>
</p>

Six rewrites later, you had the perfect opening line. A month later, you want it back. Was it in ChatGPT, Claude or Gemini?

**MemoDock lets you search conversations, attachments and notes from different apps in one place.** Pair the browser extension to save chats as you go, or import older conversations. Find a phrase or a filename and take just the messages you need to another AI.

Your archive stays on your computer, even if you switch accounts. Save and search offline for free, without a MemoDock account or a model.

![MemoDock shows five sources on the left, chats about work, studying, writing and a day out in the middle, and the original conversation with its attachment on the right.](docs/images/library-en.png)

[Import](#where-your-chats-come-from) · [Switch](#continue-in-another-ai-app) · [Memory](#remember-why-you-decided) · [Apps](#where-to-continue-a-chat) · [Tech](#how-it-works)

## What can you find with one filename?

The room for Saturday’s workshop seats 80. Why did the invitation offer only 60 places?

1. Open [everyday-en.json](docs/examples/everyday-en.json), choose **Download raw file** on GitHub and drop the file into **Import to MemoDock**.
2. Search for `workshop.txt` in **Attachments** and click **Source**. You’ll see the instructions you gave ChatGPT. **There were 80 seats, but only 60 dye kits.**
3. Search your chats for `indigo`. Alongside the invitation you’ll find a Claude conversation about the waiting list. You won’t know until Friday whether you can borrow another 20 kits.

**You can try this even if you only use one AI.** The file contains five fictional conversations and two attachments. No sign-in to any of the services is required. MemoDock also syncs supported local history on first launch. Choose sources in **Local sync**.

<details>
<summary>See the two search results and the attached files</summary>

![Searching for indigo finds both the ChatGPT invitation and Claude’s waiting list reply.](docs/images/found-en.png)

![The workshop list and the exhibition directions each link back to the message they came from.](docs/images/files-en.png)

</details>

Try a few other searches in the same sample.

| What you’re looking for | What to search for |
| --- | --- |
| **Study** · Why doesn’t a 20% drop cancel out a 20% rise? | Search for `rise` to see DeepSeek work through the numbers starting at $100. Star the explanation for your next study session. |
| **Writing** · How did that essay about moving house start? | Search for `box`. You’ll find the line in Doubao and the request that made it shorter. |
| **A day out** · Which entrance works with a stroller? | Search for `ramp` to find the meeting point in Gemini. Or follow `entrances.txt` back to the directions. |

## Where your chats come from

| Where you work | How to bring it into MemoDock |
| --- | --- |
| AI websites | Pair the Chrome or Edge extension with the desktop app. Once a reply finishes, the extension can save the messages it can read on the open page. [15 supported sites and setup](docs/guide.md#browser-extension) |
| Older accounts | Drop in a ChatGPT, Claude or DeepSeek export, or Gemini activity from Google Takeout. The extension doesn’t crawl chats you haven’t opened. [File formats](docs/guide.md#import-files) |
| Your own notes | Preview and import meeting notes, course material or a project brief as a UTF-8 `.md` or `.txt` file up to 2 MiB. Search the text alongside your chats. |
| Desktop apps and terminals | Select Codex, Claude Code, Hermes and other tools in **Local sync**. Sync once or set an interval. [12 local sources](docs/guide.md#local-sources) |

<details>
<summary>See the import screen, search tips and attachment limits</summary>

![Sync local history, drop in a chat export or open a note for review.](docs/images/archive-en.png)

Press `⌘ K` on Mac or `Ctrl+K` on Windows to search titles, messages and filenames. You can even search for `++` or `C++`. Use `⌘ F` or `Ctrl+F` within a conversation. Scroll through long chats without paging and return to your reading position after a restart. Add tags, star chats, use focus mode or export a conversation as Markdown. Both platforms render math offline.

Search **Attachments** by filename, file type or chat title. Select **100%** for a closer look at a screenshot. A filename alone can’t recover a missing file. Search doesn’t index text inside images or PDFs. [Find or recover files](docs/guide.md#search-and-attachments)

</details>

## Continue in another AI app

Suppose the invitation is ready and you want another assistant to shorten it for a group chat. You need the number of places and the waiting list policy. You can leave the earlier wording experiments behind.

Open **Import &amp; continue → Handoff draft → Custom**. Select the last question and answer. Set the goal to “Shorten this for the group chat. Keep the waiting list details.” Edit the preview. **What you see there is what you copy.**

![Only the last two messages are selected. The preview contains a short invitation and instructions for the next assistant.](docs/images/selected-en.png)

- **To share only the selected messages**, choose **Copy draft** and paste it into the new chat. **Copy and open** tries to launch the app or website. You still paste the text yourself.
- **To fill a web chat with the full exchange**, use **Import chat → Fill web chat** and the paired extension. This uses the whole conversation, ignoring draft edits and selections. A site can read the text before you send it.
- **To open a session in another client**, select one of [11 local tools](#where-to-continue-a-chat). Review the text, import it in the app’s own format and open the saved session. Grok Bot and web apps accept drafts only. Filling a draft doesn’t create a cloud history.

<details>
<summary>Remove private details and keep edits to a draft</summary>

You can also start with the last 6, 12 or 24 messages. Hiding the folder and link only changes the header. Review paths, logs and other details in the message body. Automatic masking can miss things. Changing the selection or goal keeps your edits. The edited draft stays until you confirm **Regenerate** and the new one is ready. Save it before switching chats or quitting.

[Pick messages](docs/images/draft-en.png) · [Keep your edits](docs/images/preserved-en.png) · [Draft guide](docs/guide.md#handoff-draft) · [Web example](docs/images/web-import-en.png) · [Grok Bot](docs/images/bot-draft-en.png)

</details>

## Remember why you decided

Next time you run a workshop, someone copies “60 places” from the old invitation. **Sixty was how many kits you had that day.** If you have 80 kits this time, you can revisit the limit. Keeping the reason with the decision makes that possible.

Open **Project handoff** and use a folder to group related conversations and notes. The folder could belong to a community event, a thesis or a software project.

1. **Leave a record.** Choose **Link chats** to connect both workshop conversations to the same folder. Mark the 60 places as a decision and the extra kits as something to verify. Include **Sources** when you copy the handoff so the next person can find the original messages.
2. **Keep what you’ll reuse.** Click **Remember**, compare the summary to the original and confirm it. In the example we saved the reason for the limit and the waiting list order. The extra supplies are still marked **To verify**.
3. **Catch up later.** Click **Save progress**. Next time, **Since save** shows new messages and changes to labels. A checkpoint keeps the goal and references to up to 40 messages. Save handwritten drafts separately.

![The workshop handoff combines two chats, with a source for each decision, rule and open question.](docs/images/decisions-en.png)

<details>
<summary>See the two confirmed memories and ask an assistant for the evidence</summary>

![Memory overview contains the sign-up limit and the waiting list rule. It makes no claim that the extra kits arrived.](docs/images/kept-en.png)

Use **Memory overview** to check sources, edit a summary or save a procedure as a local skill file. **Forget summary** leaves the original chat in place.

A [trusted MCP client](docs/mcp.md#connect-a-client) can look up confirmed memories by the full folder path. Try asking it a question.

> Why did we cap the last indigo workshop at 60? Quote the original message and tell me where it came from. Did anyone confirm we got the extra 20 kits?

`read_project_memory` returns confirmed summaries with valid sources. A changed source or superseded decision retires the old summary. `recall` retrieves the original excerpts. Suggestions from `propose_project_memory` need your confirmation before they take effect. You can review nonconflicting suggestions in batches. A project path filters the lookup. Other MCP tools can still search the whole archive. [Project handoff guide](docs/guide.md#project-handoff)

</details>

## What stays on your computer

Switching accounts leaves the chats you saved on your computer. Before moving to another computer, keep two backups. A database snapshot preserves project links, progress and confirmed memory. A full conversation ZIP includes the attachment files you saved. [Backup and restore](docs/guide.md#backup-and-restore)

<details>
<summary>Storage, network access and who can read your chats</summary>

- **Storage.** Chats, indexes and attachments live in `~/.memodock/` by default, or `%USERPROFILE%\.memodock` on Windows.
- **Network.** Fetching a missing image contacts its host. Update checks and downloads contact GitHub without uploading chats or attachments. When you continue in another client, it may send the history to its model. A website can read an unsent draft.
- **Access.** Browsers must pair to access the archive. **Strict pairing** also requires a token from other local HTTP clients. Only connect MCP clients you trust. [Access and configuration](docs/mcp.md#connect-a-client)

</details>

## Get started

Download [MemoDock 0.0.13](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.13) without signing in. Pick one file below. GitHub’s **Source code** archives are for developers.

- **macOS 14+ on Apple silicon** · Extract the [Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.zip) and open `MemoDock.app`. Or open the [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.dmg) and drag MemoDock to Applications.
- **Windows x64** · Double-click the [standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.exe). It runs on its own. Use the [installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64-setup.exe) for a Start menu shortcut or extract the [portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.zip).

[Check your download](docs/guide.md#install-the-desktop-app) against [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/SHA256SUMS.txt) before opening it. The Mac app has an ad hoc signature and no Apple notarization. The Windows executables are unsigned. Your system may block the first launch. Keep system protections enabled.

**Updating?** From version 0.0.2 onward, choose **Settings &amp; data → General → Check for updates**. MemoDock verifies the download and backs up your archive. If the startup check fails, it tries to reopen the previous app. Version 0.0.1 requires a manual install. Save unfinished drafts first. On Mac, keep your data and backups outside the app bundle. [Updates and rollback](docs/guide.md#update-memodock)

## Where to continue a chat

Open **Import &amp; continue → Import chat**. Eleven of the 12 local tools can store the messages as a session. Grok Bot takes a draft. Support for writing to Antigravity is experimental. Whether an imported chat appears in the app also depends on the version, account and workspace.

<details>
<summary>All destinations, requirements and where to find your chat</summary>

| Destination | How to import and resume |
| --- | --- |
| Codex | Pick the folder, click **Import into Codex**, then **Open in Codex**. |
| DeepSeek Harness | Quit Harness, select the project and click **Import now**. Reopen the workspace and look for the MemoDock title. The ZIP is optional. |
| Claude Code | Quit Claude before importing. Check the **Code** tab. If you see **CLI only**, use **Copy resume command**. [Requirements](docs/guide.md#import-chat) |
| Hermes | Use the active profile once. Import, then click **Open chat** or copy the resume command. |
| Gemini CLI, OpenCode | Import to the original project. Run the copied command in a terminal. It includes the folder and session ID. |
| Cursor | Open the project in Cursor once, then quit before importing. Choose **Open project** and search for the copied title. |
| WorkBuddy | Use a local store with one identifiable account. Click **Open chat** or search for the title in the same account. |
| ZCode | Create a chat in the project first. After import, click **Open project**, sign in and look for the title. |
| Qwen Work | Check the same project and account. Flash and the CLI can keep separate histories. |
| Antigravity | Quit the app and pick an existing single-folder project. Only some v1 stores work. Reopen the app and sign in. |
| Grok Bot | Sign in and set a primary Bot. Click **Fill Grok Bot** and review the draft. |
| 15 web apps | [Pair the extension](docs/guide.md#browser-extension), choose **Fill web chat** and check the draft on the site. |

![DeepSeek Harness can import directly after you review the project and messages.](docs/images/local-import-en.png)

**Saved locally** means MemoDock checked the saved messages. Try the Atlas sample below first. If the store or project isn’t ready, create a chat in that app and check again. You can also save a ZIP for Harness or a JSONL file for Claude Code to use on another computer.

</details>

<details>
<summary>See the same chat in MemoDock and in Hermes Desktop on Mac</summary>

You can also sync Hermes in **Local sync** and take those chats into another app.

![MemoDock’s Hermes import result offers the session title, a resume command and a direct link.](docs/images/hermes-import-en.png)

Hermes Desktop shows the four Atlas messages. We typed “Keep the route in view.” in the message box and left it unsent. The client menus on this Mac are in Chinese. [Profiles and recovery](docs/guide.md#hermes)

![Hermes Desktop displays the imported Antigravity exchange with the next question still in the composer.](docs/images/hermes-chat-en.png)

</details>

<details>
<summary>Refresh Claude’s Code list or troubleshoot a chat that won’t open</summary>

Quit Claude from its menu and reopen it. Check the **Code** tab in the same account and workspace. If MemoDock says **CLI only**, copy the resume command.

![If Claude is already running, MemoDock explains how to refresh its Code list and offers a terminal command.](docs/images/claude-import-en.png)

If WorkBuddy doesn’t jump to the chat, copy the title and search the original account’s project history. If an OpenCode or Qwen Work Flash chat won’t open, select a model for the project and import the same conversation to the same folder. MemoDock can repair missing model information once the messages match. [Troubleshooting by app](docs/guide.md#import-chat)

![WorkBuddy import result with buttons to open the chat, copy the title or reveal the file.](docs/images/workbuddy-import-en.png)

</details>

<details>
<summary>Fill a draft in Grok Bot or a web app</summary>

Sign in to Grok Bot and set a primary Bot. Use up to 1,000 characters or edit a shorter draft. To switch to the website, choose **Grok web** and confirm there.

[Pair the extension](docs/guide.md#browser-extension) in your default browser. Choose a site, click **Fill web chat** and keep the new tab active. Complete any sign-in or verification. The extension waits for an empty message box and checks the full text. If there’s no confirmation, look for a draft before pasting again.

</details>

## From Antigravity to Codex

Try the [Atlas offline maps sample](docs/examples/atlas-en.json). Antigravity reports that it now saves the map view separately. Will the map jump back to the start when the connection returns? That still needs a test. Bring the four messages into Codex and pick up there.

<details>
<summary>Follow the test file to its source and open the chat in Codex</summary>

Import the sample, find `route-test.txt` and click **Source**. Choose **Import &amp; continue → Import chat → Codex**. Check the project folder and messages. Click **Import into Codex**, then **Open in Codex**. The sample has no code. The screenshot uses `/Projects/Atlas` as an example.

![Select Codex, check the working folder and review messages and exclusions before importing.](docs/images/handoff-en.png)

**The import includes the nonempty questions and answers.** It leaves out attachments, separate reasoning, tool records and permissions. Code and local changes stay in the working folder. Only the attachment says “zoom in twice.” With a working copy of the app, you could put those steps in your next message.

> Open a saved route. Go offline, zoom in twice, then reconnect. Do the center and zoom level stay the same when the route refreshes? Tell me what you tested and what you couldn’t verify.

MemoDock reads the saved history back to check it. Codex can reuse a session if the source, masked text and folder match. On Mac, import uses the local Codex app’s experimental protocol. On Windows, create a local chat in Codex first. [Import requirements](docs/guide.md#import-chat)

[Quick actions](docs/images/commands-en.png) · [Find the file](docs/images/attachment-en.png) · [Open message 3](docs/images/source-en.png) · [Review messages](docs/images/review-en.png) · [Three project chats](docs/images/project-en.png) · [Confirmed memories](docs/images/memory-en.png)

</details>

## How it works

| What you can do | Under the hood |
| --- | --- |
| Run the desktop app directly | [Go and Viva](packages/desktop/viva/go.mod) power the desktop UI and local service. The app runs without Node.js or Electron. The Mac app ZIP is about 6.5 MiB. The Windows standalone EXE is about 17 MiB. |
| Search while new chats arrive | [SQLite with WAL and FTS5](docs/guide.md#how-the-archive-works) lets you search message text during a sync. SHA-256 identifies duplicate attachments. Lists load [rows near the viewport](packages/desktop/viva/list_viewport.go). |
| Resume in a different app | MemoDock [converts messages](packages/desktop/viva/backend/session_import.go) and updates the destination’s session index where needed. For [Hermes](packages/desktop/viva/backend/hermes.go), it checks the active profile and includes the session ID in the resume command. |
| Retrieve excerpts from long chats | [Ten MCP tools](docs/mcp.md#tools) run over Stdio or local Streamable HTTP. `recall` returns excerpts with sources within an estimated token budget. Reuse `processId` to skip excerpts you’ve already received. |
| Look up project memory offline | Keyword search works out of the box. Optionally enable [local semantic search](docs/local-memory-search.md) per project. Keyword search takes over if the model is unavailable or times out. Setup notes are in Chinese. |

## Build from source

On an Apple silicon Mac, install Go 1.26+, Python 3.9+ and Xcode Command Line Tools. Run these commands from the repository root. The desktop app needs no Node.js runtime.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[User guide](docs/guide.md) · [MCP setup and tools](docs/mcp.md) · [Build and test](CONTRIBUTING.md) · [Windows cross-build](docs/windows-build.md) · [Report a security issue](SECURITY.md)
