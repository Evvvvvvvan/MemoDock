<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="34" height="34" alt=""> MemoDock
</h1>

<p align="center">
  <strong>One local archive for AI chats, native session transfers and long-term agent memory.</strong>
</p>

<p align="center">
  <sub><strong>15</strong> AI sites · <strong>12</strong> local sources · <strong>11</strong> import targets · <strong>10</strong> MCP tools</sub>
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.zip"><img src="docs/readme/macos.svg" width="156" height="46" alt="Download macOS ZIP, 6.46 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64-setup.exe"><img src="docs/readme/windows.svg" width="156" height="46" alt="Download Windows installer, 7.64 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-browser-extension.zip"><img src="docs/readme/extension.svg" width="156" height="46" alt="Download Chrome and Edge extension, 0.33 MiB"></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#supported-platforms">Platforms</a> ·
  <a href="#under-the-hood">Tech</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="docs/readme/overview-en.gif"><img src="docs/readme/overview-en.gif" width="940" alt="MemoDock walkthrough showing session transfer to Codex, attachment lookup, web drafts, project handoff and confirmed memory"></a>
</p>

<p align="center">
  <sub>Full size &nbsp; <a href="docs/images/handoff-en.png">Transfer</a> · <a href="docs/images/source-en.png">Source</a> · <a href="docs/images/web-import-en.png">Web drafts</a> · <a href="docs/images/project-en.png">Handoff</a> · <a href="docs/images/memory-en.png">Memory</a></sub>
</p>

## Why MemoDock

**Search across accounts and providers.** Find a phrase from ChatGPT, Claude or DeepSeek alongside local agent sessions. Even a filename can take you back to the message it came with. Your saved archive stays available offline when you switch accounts.

**Move the conversation into another client’s history.** In a Mac test, we moved an Antigravity conversation into Codex. All 32 messages across four turns matched after reopening. When the conversation continued, MemoDock synced only the two new messages.

**Give agents a shared record of decisions.** Save what you and your team have learned with links to the original messages. You review proposed memories. When a source changes or a decision is superseded, the old summary drops out of project memory results.

**A small desktop app built with Go and Viva.** The full-text indexer and MCP server come built in. The Mac ZIP is 6.46 MiB. Archiving and full-text search work without a MemoDock account, API key or model.

## Quick start

| Platform | Download v0.0.16 | Other options |
| --- | --- | --- |
| macOS 14+ · Apple silicon | [App ZIP · 6.46 MiB](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.dmg) |
| Windows x64 | [Installer · 7.64 MiB](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64-setup.exe) | [Standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.exe) · [Portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.zip) |
| Chrome or Edge 116+ | [Browser extension](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-browser-extension.zip) | [Install and pair](docs/guide.md#browser-extension) |

Sizes refer to downloads. The Mac app has an ad hoc signature and no Apple notarization. Windows executables are unsigned. [Check your download](docs/guide.md#install-the-desktop-app) against [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/SHA256SUMS.txt) before opening it.

1. **Launch the desktop app.** MemoDock syncs supported local histories on first launch. Adjust individual sources under **Local sync**. If you only use local tools, you can start searching now.
2. **Connect web chats.** Unzip the extension, enable developer mode in your browser’s extension manager and choose **Load unpacked**. Enter the six-digit code from the app’s pairing settings in the extension side panel. The extension saves the visible conversation when a reply finishes.
3. **Find a message.** Press `⌘ K` or `Ctrl+K` and type a phrase or filename. Open a result and select **Import &amp; continue** to choose a destination.

For older chats, drop a ChatGPT, Claude or DeepSeek export or Google Takeout’s Gemini activity onto the import page. [Supported files](docs/guide.md#import-files)

<details>
<summary>View local sync and file import</summary>

[![Choose local sources or import archive files in the desktop app](docs/images/archive-en.png)](docs/images/archive-en.png)

</details>

## Core features

### Search across providers

Search chats, notes and attachment names together. Filter by source or star, then use `⌘ F` or `Ctrl+F` inside a long thread. In the attachment list, look up a filename, file type or conversation title and jump to the original exchange.

<details>
<summary>View the attachment and its source message</summary>

[![Search for route-test.txt in Attachments](docs/images/attachment-en.png)](docs/images/attachment-en.png)

[![The reader highlights message three in the original conversation](docs/images/source-en.png)](docs/images/source-en.png)

</details>

- **Reading and organization** — Tags, stars, focus mode, saved reading positions, offline math rendering and Markdown export.
- **Personal notes** — Import Markdown and plain text alongside web chats and local sessions. Attachment search uses file metadata and excludes text inside images and PDFs.

<a name="from-antigravity-to-codex"></a>

### Native session transfer

Choose **Import &amp; continue → Import chat**, select a client and check the folder and text. MemoDock writes the user and assistant messages in the destination’s format. Depending on the client, open the session directly, resume by ID or look it up by title.

<details>
<summary>See both sides of a transfer to Hermes</summary>

**Confirm the import in MemoDock.**

[![Open the imported session or copy a resume command with its ID](docs/images/hermes-import-en.png)](docs/images/hermes-import-en.png)

**Open the imported conversation in Hermes.**

[![Imported history and composer in the Hermes client](docs/images/hermes-chat-en.png)](docs/images/hermes-chat-en.png)

</details>

**MemoDock reads back the saved Codex history to verify the import.** Reimporting the same conversation can reuse the thread if the folder and masked text still match.

Only the conversation text moves. Attachments, tool calls, file changes and permissions stay behind. Back up the target client before writing to its history. Version, account and workspace can affect how you resume. [Client requirements](docs/guide.md#import-chat)

<details>
<summary>Take selected messages or continue on a website</summary>

- **Handoff draft** lets you select messages, edit the preview and paste it into another AI.
- **Import chat** asks the paired extension to fill in the full exchange, regardless of draft selections. You decide when to send. The site may read the text as soon as it appears.

[![Choose excerpts for an editable handoff](docs/images/draft-en.png)](docs/images/draft-en.png)

</details>

### Project memory

Organize research notes, team decisions and procedures by project. Conversations with a working directory are grouped automatically. Link web chats and documents manually. Each summary points back to its source.

[![Select source messages from several agents for a handoff with references](docs/images/project-en.png)](docs/images/project-en.png)

| What to keep | How to reuse it |
| --- | --- |
| Facts and rules | Check the source and confirm the entry. Connected agents can query the same summary. |
| Procedures | Preview a workflow you have tested and save it as a local skill file for manual installation. |
| Decisions, verified results, open checks and next steps | Share a handoff that distinguishes settled questions from outstanding work. Superseded decisions remain available in history. |

[Project handoff guide](docs/guide.md#project-handoff) · [Local semantic search and evaluation in Chinese](docs/local-memory-search.md)

## Supported platforms

### 15 AI sites

<p>
  <img src="packages/shared/platforms/chatgpt.png" alt="ChatGPT" title="ChatGPT" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/claude.png" alt="Claude" title="Claude" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/gemini.png" alt="Gemini" title="Gemini" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/deepseek.svg" alt="DeepSeek" title="DeepSeek" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/kimi.png" alt="Kimi" title="Kimi" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/doubao.png" alt="Doubao" title="Doubao" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/qwen.png" alt="Qwen" title="Qwen" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/yuanbao.png" alt="Yuanbao" title="Yuanbao" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/grok.png" alt="Grok" title="Grok" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/perplexity.ico" alt="Perplexity" title="Perplexity" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/aistudio.png" alt="Google AI Studio" title="Google AI Studio" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/poe.svg" alt="Poe" title="Poe" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/coze.png" alt="Coze" title="Coze" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/chatglm.ico" alt="ChatGLM" title="ChatGLM" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/google_ai_mode.png" alt="Google AI Mode" title="Google AI Mode" width="26" height="26">
</p>

ChatGPT, Claude, Gemini, DeepSeek, Kimi, Doubao, Qwen, Yuanbao, Grok, Perplexity, Google AI Studio, Poe, Coze, ChatGLM, Google AI Mode.

The extension saves content it can read on open pages. Import provider exports for older conversations. Web transfers fill a draft and do not create a multi-turn history on the site. [Sites and domains](docs/guide.md#browser-extension)

### 12 local sources

<p>
  <img src="packages/shared/platforms/codex.png" alt="Codex" title="Codex" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/claude_code.png" alt="Claude Code" title="Claude Code" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/gemini_cli.png" alt="Gemini CLI" title="Gemini CLI" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/cursor.svg" alt="Cursor" title="Cursor" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/opencode.svg" alt="OpenCode" title="OpenCode" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/deepseek_harness.png" alt="DeepSeek Harness" title="DeepSeek Harness" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/hermes.png" alt="Hermes" title="Hermes" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/workbuddy.svg" alt="WorkBuddy" title="WorkBuddy" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/zcode.png" alt="ZCode" title="ZCode" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/qwen_work.png" alt="Qwen Work" title="Qwen Work" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/antigravity.png" alt="Antigravity" title="Antigravity" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/grok_bot.png" alt="Grok Bot" title="Grok Bot" width="26" height="26">
</p>

Codex, Claude Code, Gemini CLI, Cursor, OpenCode, DeepSeek Harness, Hermes, WorkBuddy, ZCode, Qwen Work, Antigravity, Grok Bot.

Eleven clients support session writes. Writing to Antigravity is experimental. Grok Bot reads exported files from a designated folder and accepts drafts only. [Source folders](docs/guide.md#local-sources) · [Import and resume](docs/guide.md#import-chat)

## MCP integration

The built-in MCP server offers [10 tools](docs/mcp.md#tools). Select a client in the desktop MCP panel, review the configuration, confirm the write and reload MCP in your client. Stdio starts the server on demand. Local Streamable HTTP requires the desktop app to stay open.

| Task | Tool | Behavior |
| --- | --- | --- |
| Read project memory | `read_project_memory` | Use the full project path to retrieve confirmed summaries with valid sources. |
| Check the wording | `recall` | Retrieve excerpts with sources within an estimated token budget. Reuse the same `processId` to skip excerpts already returned. |
| Suggest a memory | `propose_project_memory` | Attach the conversation ID and message index for your review in the desktop app. |

**Only connect clients you trust.** Project filters scope one query. Other MCP tools can search the full archive and the client may send retrieved content to its model.

[Connection steps](docs/mcp.md#connect-a-client) · [Client settings](docs/mcp.md#clients) · [Tool definitions](packages/desktop/viva/backend/mcp.json)

## Under the hood

**Memory use on one Mac.** The v0.0.13 archive held 252 conversations, 11,852 messages and 206 attachment records. Over 21 readings from the OS process API, the median physical memory footprint was about 111 MiB for that workload.

| Component | Implementation |
| --- | --- |
| [Go + Viva](packages/desktop/viva/go.mod) | The desktop UI and local service share one process. The desktop app runs without Electron or Node.js. |
| [SQLite + FTS5](docs/guide.md#how-the-archive-works) | WAL lets you search during sync. SHA-256 deduplication stores identical attachments once. |
| [Incremental sync](packages/desktop/viva/backend/collect_codex.go) | Modification times and a scan cache let MemoDock skip unchanged records. Large Codex logs are parsed one line at a time. |
| [Long lists](packages/desktop/viva/list_viewport.go) | Conversation and attachment lists load items near the viewport as you scroll. |
| [Offline retrieval](docs/local-memory-search.md) | Keyword search works by default. Enable local embedding reranking per project. Keyword results remain available if the model times out or stops. |

<details>
<summary>Run from source</summary>

On an Apple silicon Mac with Go 1.26+, Python 3.9+ and Xcode Command Line Tools, run the following commands from the repository root.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

Development builds also sync local histories. Use a separate OS account without personal records for tests. Building the browser extension separately requires Node.js 24.

[Development and testing](CONTRIBUTING.md) · [Windows build](docs/windows-build.md)

</details>

## Data and backups

MemoDock stores its archive in `.memodock` under your home directory by default. Before changing computers, save both a **database snapshot** and a **full conversation ZIP** under **Settings &amp; data → Data &amp; backup**. The snapshot keeps project links, progress and confirmed memory. The ZIP carries the attachment files saved in your archive.

[Back up and restore](docs/guide.md#backup-and-restore) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md) · [Report an issue](https://github.com/Evvvvvvvan/MemoDock/issues)

## Community and license

**Developer community** · [LINUX DO](https://linux.do/)

MemoDock’s original code is available under the [Apache License 2.0](LICENSE). [KaTeX](packages/desktop/assets/math/LICENSE) and the [Go Zstandard decoder](packages/desktop/viva/backend/internal/zstd/LICENSE) retain their respective licenses. [Platform logos and trademarks](packages/shared/README.md) belong to their respective owners. See [NOTICE](NOTICE).
