<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="32" height="32" alt="">
  MemoDock
</h1>

<p align="center">
  <strong>Switch agents without losing the conversation.</strong>
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.zip">Mac arm64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.exe">Windows x64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-browser-extension.zip">Extension</a><br>
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="#find-a-chat-by-its-attachment">Try a sample</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="docs/mcp.md">MCP</a>
</p>

You run out of Antigravity credits halfway through a fix. The code is in your repo. The workaround you ruled out and the test you still need to run are in the chat.

**Open that conversation in Codex, Claude Code or Hermes.** Search by a phrase or filename, review the messages and import them in order.

MemoDock keeps AI chats and attachments on your computer. Archiving and search are free and work offline without a MemoDock account or a model.

![Moving an Antigravity chat into Codex. Check the folder, latest exchange, message count and excluded attachment before importing.](docs/images/handoff-en.png)

- [Find the original exchange](#find-a-chat-by-its-attachment) · Start with the filename of a test plan and jump to the question and reply.
- [Continue in another agent](#from-antigravity-to-codex) · Import the chat or [take just a few messages](#share-just-the-messages-that-matter) and leave private logs out.
- [Trace a project decision](#come-back-two-weeks-later) · Pull decisions and open questions from several chats. Give a new agent the confirmed decisions and their sources via MCP.

[Clients](#where-to-continue-a-chat) · [Import](#get-your-chats-into-memodock) · [Tech](#how-it-works) · [Install](#get-started) · [Privacy](#what-stays-local)

## Find a chat by its attachment

You’re working on Atlas, an offline map app. You remember attaching `route-test.txt`. Which chat was it in?

1. Open [atlas-en.json](docs/examples/atlas-en.json), choose **Download raw file** on GitHub and drop the JSON into **Import to MemoDock**.
2. In **Attachments**, search for `route-test.txt` and click **Source**. You’ll land on message 3, which asks “Can we keep the same zoom level when the connection returns?”
3. Read the reply. The app now saves the map view separately. The next step is to simulate a lost connection. **You have a test plan, but no result yet.**

![The reader opens at the question about zoom, with the original test file and the reply in view.](docs/images/source-en.png)

The sample is fictional and includes no code or preset folder. You can do this and [try a handoff draft](docs/guide.md#try-atlas) with just MemoDock installed. On first launch, it also syncs supported local history.

<details>
<summary>Find a chat by a few words or a screenshot with a random filename</summary>

Press `⌘ K` on Mac or `Ctrl+K` on Windows. Try `train route` or a filename, then press Enter on a result. Search also handles `++` and `C++`. **Quick actions** keeps your query when you return.

![Quick actions shows route-test.txt under the matching Atlas chat.](docs/images/commands-en.png)

**Attachments** also searches chat titles and file types. For names like `codex-clipboard-…`, the list puts the chat title first. Hover for the original filename. Choose **100%** for a closer look at a preview. Return to the list and your filter and scroll position are still there.

![Search by chat title, jump to the source or save a copy of a stored file from Details.](docs/images/attachment-en.png)

A filename alone can’t restore a missing file. Search doesn’t index text inside images or PDFs. [Find or recover an attachment](docs/guide.md#search-and-attachments)

</details>

## From Antigravity to Codex

1. **Find the chat.** Use Atlas, or sync Antigravity in **Local sync** and search for a phrase from your own conversation.
2. **Check the folder.** Open **Import &amp; continue → Import chat → Codex**. Choose the working copy you want to use. The example shows `/Projects/Atlas`.
3. **See what Codex will get.** Choose **Review messages** to read from the first question to the last reply. Go back and click **Import into Codex**. MemoDock reads the saved history back to check it. Your original chat stays in place.
4. Choose **Open in Codex**. Check the last exchange. If you have the code, try putting the test steps in your next message.

> Open a saved route. Go offline, zoom in twice, then reconnect. Do the center and zoom level stay the same when the route refreshes? Tell me what you tested and what you couldn’t verify.

**The questions and answers go with you.** Attachments, separate reasoning and tool records stay in the archive. Code and uncommitted changes stay in your working folder. The prompt above spells out “zoom in twice” because that detail was only in the attachment.

<details>
<summary>See all four messages, what gets masked and when Codex reuses a session</summary>

![Review messages shows the original request about losing signal and the final exchange about reconnecting.](docs/images/review-en.png)

**Latest exchange** only shows snippets. **Review messages** shows all nonempty user and assistant messages after masking common credentials, up to eight per page. If the assistant spoke first, review the opening quote before including it with the first question. Titles, paths, links and logs can still contain sensitive information. Use a draft to edit the text.

A suggested folder follows the source chat when it changes. A folder you pick stays selected for this handoff. Codex can reuse the session when the source, masked messages and folder match. If the readback is incomplete, check the project history before importing again.

On Mac, MemoDock uses the local Codex app’s experimental protocol. On Windows, create a local chat in Codex first. [Import requirements](docs/guide.md#import-chat) · [Windows builds](docs/windows-build.md#which-windows-build-do-you-have)

</details>

## Come back two weeks later

The design came out of an Antigravity chat. You changed the code in Codex and wrote test steps in Hermes. Open **Project handoff** and select the full project path to see those conversations together. Link web chats and notes without a working directory by hand.

The screenshot adds two fictional chats to the Atlas sample. **Four excerpts made it into the handoff. Only three went into project memory.** We confirmed which route to display offline, what to keep when it refreshes and how to run the test. The result on a real device is still marked **To verify**.

![Project handoff groups a decision, an open check, a rule and a test procedure. Each excerpt links to the original message.](docs/images/project-en.png)

- **For the next person.** Select the messages, write the goal and choose **Copy handoff**. Each excerpt can include its source chat and message number. Choose **Save progress**, then use **Since save** next time to see new messages and label changes.
- **For the next agent.** Click **Remember**, check the summary against its source and confirm it. `read_project_memory` drops the summary when you replace the decision, choose **Forget summary** or change the source. The original discussion stays in your archive.

<details>
<summary>See the three confirmed memories and ask an agent to check the evidence</summary>

![Memory overview shows the confirmed decision, rule and test steps with links to the three source messages.](docs/images/memory-en.png)

[Connect a trusted MCP client](docs/mcp.md) and try asking it to check the project history.

> Use MemoDock’s `read_project_memory` to find the offline map requirements for this project. Use `recall` to quote the original messages and cite their sources. Did anyone report a reconnect test result, or did we only plan the test?

Agents can suggest a summary with a source using `propose_project_memory`. Confirm compatible suggestions together and review conflicts individually. You can also preview a test procedure and export it as a local skill file for later use.

A checkpoint keeps the goal and references to up to 40 messages. Save handwritten drafts separately. A project path filters the current lookup. Other MCP tools can still search the whole archive. [Project handoff guide](docs/guide.md#project-handoff)

</details>

## Share just the messages that matter

If all you need is a regression test, take the last question and answer. Choose **Import &amp; continue → Handoff draft → Custom → Clear**. Select messages 3 and 4 and set the goal to “Write a regression test for reconnecting offline maps.” Edit the preview, then choose **Copy draft**.

**The preview is what you copy.** Even if you select all four messages, your edits stay until you confirm **Regenerate** and the new draft is ready. Switch back to **Import chat** and the full conversation is in scope again.

<details>
<summary>Choose messages, trim private logs and keep your edits</summary>

![The draft contains the last two messages and the goal for the regression test.](docs/images/draft-en.png)

You can start with the last 6, 12 or 24 messages. Hiding the folder and original link affects only the header. Check pasted logs in the body yourself. If MemoDock can’t safely hide fields in a header you edited, copying pauses.

![All four messages are selected. The edited two-message preview stays in place.](docs/images/preserved-en.png)

A sync or a trip to an attachment’s source in this chat keeps your edits. Reselect messages if the source changes. Save your draft before switching conversations or quitting. **Copy and open** tries to launch the destination. You still paste and send the text yourself. [Masking and regeneration](docs/guide.md#handoff-draft)

</details>

## Where to continue a chat

**Import chat** lists 12 local tools. Eleven can save the messages in their own session formats, including experimental support for Antigravity. **Grok Bot and the 15 web apps take drafts only.** You review and send the draft. Filling the message box doesn’t create a cloud history, and the site can read the draft as soon as it appears.

**Take Hermes, for example.** Create a chat in your current Hermes profile first. Choose the project in MemoDock and import the conversation. **Open chat** takes you to the session by ID. You can also copy a terminal command to resume it. Going the other way, sync Hermes in **Local sync**, find a phrase you remember and bring the conversation into Codex.

<details>
<summary>See the same chat in MemoDock and in Hermes Desktop on Mac</summary>

![MemoDock’s Hermes import result offers the session title, a resume command and a direct link.](docs/images/hermes-import-en.png)

Hermes Desktop shows the four Atlas messages. We typed “Keep the route in view.” in the message box and left it unsent. The client menus on this Mac are in Chinese. [Profiles and recovery](docs/guide.md#hermes)

![Hermes Desktop displays the imported Antigravity exchange with the next question still in the composer.](docs/images/hermes-chat-en.png)

</details>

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

**Saved locally** means MemoDock checked the saved messages. What the app shows depends on its version, account and workspace. Try Atlas first. If the store or project isn’t ready, create a chat in that app and check again. You can also save a ZIP for Harness or a JSONL file for Claude Code to use on another computer.

</details>

<details>
<summary>Refresh Claude’s Code list or troubleshoot a chat that won’t open</summary>

Quit Claude from its menu and reopen it. Check the **Code** tab in the same account and workspace. If MemoDock says **CLI only**, copy the resume command.

![If Claude is already running, MemoDock explains how to refresh its Code list and offers a terminal command.](docs/images/claude-import-en.png)

If WorkBuddy doesn’t jump to the chat, copy the title and search the original account’s project history. If an OpenCode or Qwen Work Flash chat won’t open, select a model for the project and import the same conversation to the same folder. MemoDock can repair missing model information once the messages match. [Troubleshooting by app](docs/guide.md#import-chat)

![WorkBuddy import result with buttons to open the chat, copy the title or reveal the file.](docs/images/workbuddy-import-en.png)

</details>

<details>
<summary>Fill a draft in Grok Bot, ChatGPT, Claude, Gemini and other web apps</summary>

Grok Bot needs a signed-in account and a primary Bot. Use up to 1,000 characters or edit a shorter draft. To switch to the website, choose **Grok web** and confirm there.

![Shorten the draft for Grok Bot or choose the web version.](docs/images/bot-draft-en.png)

[Pair the extension](docs/guide.md#browser-extension) in your default browser. Choose a site, click **Fill web chat** and keep the new tab active. Complete any sign-in or verification the site requires. The extension waits for an empty message box and checks the full text. If you don’t see a confirmation, check for a draft before pasting again.

![ChatGPT selected among 15 web destinations, with a preview before filling the draft.](docs/images/web-import-en.png)

</details>

## Get your chats into MemoDock

- **Local history.** On first launch MemoDock automatically syncs [supported sources](docs/guide.md#local-sources). Choose apps and a schedule in **Local sync**, or select **Import to MemoDock → Sync now**. Grok Bot reads only exports you put in its designated folder.
- **Web chats and older accounts.** The [paired Chrome or Edge extension](docs/guide.md#browser-extension) saves messages it can read from the open page. Bring in older chats using ChatGPT, Claude or DeepSeek exports, or Gemini activity from Google Takeout.
- **Documents.** Save a spec, meeting notes or a debugging log as a UTF-8 `.md` or `.txt` file up to 2 MiB. Preview it, import it and link it to a project.

<details>
<summary>See the import screen, read long chats and export your work</summary>

![Sync local tools, drop a chat export or preview a document in Import to MemoDock.](docs/images/archive-en.png)

Supported ZIP and JSON files import immediately. This includes MemoDock’s own conversation exports. [File formats by source](docs/guide.md#import-files)

A chat opens at the latest message. Search takes you to the match. Scroll through conversations, messages and attachments without paging. Restart the app to pick up where you left off. Star chats, add tags, turn on focus mode or export the current chat as Markdown. Both platforms support English and Simplified Chinese and render math offline.

</details>

## How it works

| What you can do | Under the hood |
| --- | --- |
| Run the desktop app directly | [Go and Viva](packages/desktop/viva/go.mod) power the desktop UI and local service. The app runs without Node.js or Electron. The Mac app ZIP is about 6.5 MiB. The Windows standalone EXE is about 17 MiB. |
| Search while new chats arrive | [SQLite with WAL and FTS5](docs/guide.md#how-the-archive-works) lets you search message text during a sync. SHA-256 identifies duplicate attachments. Lists load [rows near the viewport](packages/desktop/viva/list_viewport.go). |
| Resume in a different app | MemoDock [converts messages](packages/desktop/viva/backend/session_import.go) and updates the destination’s session index where needed. For [Hermes](packages/desktop/viva/backend/hermes.go), it checks the active profile and includes the session ID in the resume command. |
| Retrieve excerpts from long chats | [Ten MCP tools](docs/mcp.md#tools) run over Stdio or local Streamable HTTP. `recall` returns excerpts with sources within an estimated token budget. Reuse `processId` to skip excerpts you’ve already received. |
| Look up project memory offline | Keyword search works out of the box. Optionally enable [local semantic search](docs/local-memory-search.md) per project. Keyword search takes over if the model is unavailable or times out. Setup notes are in Chinese. |

## Get started

Download [MemoDock 0.0.12](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.12) without signing in. Pick one file below. GitHub’s **Source code** archives are for developers.

- **macOS 14+ on Apple silicon** · Extract the [Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.zip) and open `MemoDock.app`. Or open the [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.dmg) and drag MemoDock to Applications.
- **Windows x64** · Double-click the [standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.exe). It runs on its own. Use the [installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64-setup.exe) for a Start menu shortcut or extract the [portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.zip).

[Check your download](docs/guide.md#install-the-desktop-app) against [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/SHA256SUMS.txt) before opening it. The Mac app has an ad hoc signature and no Apple notarization. The Windows executables are unsigned. Your system may block the first launch. Keep system protections enabled.

**Updating?** From version 0.0.2 onward, choose **Settings &amp; data → General → Check for updates**. MemoDock verifies the download and backs up your archive. If the startup check fails, it tries to reopen the previous app. Version 0.0.1 requires a manual install. Save unfinished drafts first. On Mac, keep your data and backups outside the app bundle. [Updates and rollback](docs/guide.md#update-memodock)

## What stays local

- **Storage.** Chats, indexes and attachments live in `~/.memodock/` by default, or `%USERPROFILE%\.memodock` on Windows. A database snapshot keeps project links, progress and memory. A full conversation ZIP includes saved attachment files. [Keep both backups](docs/guide.md#backup-and-restore).
- **Network.** Fetching a missing image contacts its host. Update checks and downloads contact GitHub without uploading chats or attachments. When you continue in another client, it may send the history to its model. A website can read an unsent draft.
- **Access.** Browsers must pair to access the archive. **Strict pairing** also requires a token from other local HTTP clients. Only connect MCP clients you trust. [Access and configuration](docs/mcp.md#connect-a-client)

## Build from source

On an Apple silicon Mac, install Go 1.26+, Python 3.9+ and Xcode Command Line Tools. Run these commands from the repository root. The desktop app needs no Node.js runtime.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[User guide](docs/guide.md) · [MCP setup and tools](docs/mcp.md) · [Build and test](CONTRIBUTING.md) · [Windows cross-build](docs/windows-build.md) · [Report a security issue](SECURITY.md)
