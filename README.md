<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="34" height="34" alt=""> MemoDock
</h1>

<p align="center">
  <strong>Can my chats and memories come with me when I switch AIs?</strong>
</p>

I’ve asked one AI 30 questions. I’d like to ask a different one my 31st.

> Let’s go with the second one.

**Both options are in the other chat.** So is the reason I gave up on the first one.

I built **MemoDock** to keep my chats on my computer. When I switch tools, I can [take a few messages](#pick-up-where-you-left-off) or [move a whole conversation](#move-a-whole-conversation-into-another-client). I save the instructions I keep repeating in [project memory](#project-memory). Agents I connect to MemoDock can look them up once I grant them access to that project.

<p align="center">
  <strong>Free and open source</strong> · Archive and search locally without an account or API key
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.zip"><img src="docs/readme/macos.svg" width="156" height="46" alt="Download Mac ZIP for Apple silicon, 7.7 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.zip"><img src="docs/readme/macos-x64.svg" width="156" height="46" alt="Download Mac ZIP for Intel, 8.6 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe"><img src="docs/readme/windows.svg" width="156" height="46" alt="Download Windows installer, about 10 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-browser-extension.zip"><img src="docs/readme/extension.svg" width="156" height="46" alt="Download Chrome and Edge extension, 0.34 MiB"></a>
  <a href="https://docs.qq.com/doc/DUFpJcFBHdWNkVm9G" title="Join the MemoDock WeChat group. View the QR code in Tencent Docs."><img src="docs/readme/wechat-en.svg" width="156" height="46" alt="Join the MemoDock WeChat group. View the QR code in Tencent Docs."></a>
</p>

<p align="center">
  <a href="https://memodockai.com/en/">Website</a> ·
  <a href="https://memodockai.com/en/downloads/">All downloads</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="#supported-platforms">Platforms</a> ·
  <a href="#under-the-hood">Tech</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

**On the web** · [Try sample chats](https://memodockai.com/en/guides/) · [Browser extension](https://memodockai.com/en/browser/) · [Project memory](https://memodockai.com/en/project-memory/) · [Sync devices](https://memodockai.com/en/devices/) · [Pricing](https://memodockai.com/en/pricing/) · [Privacy](https://memodockai.com/en/privacy/)

**Feature guides** · [Project workspace](docs/workspace.md) · [Cross-network sync and cloud fallback](docs/devices.md#on-different-networks) · [Move your local data folder](docs/workspace.md#change-the-local-data-folder)

<p align="center">
  <a href="docs/readme/overview-en.gif"><img src="docs/readme/overview-en.gif" width="940" alt="MemoDock walkthrough showing session transfer to Codex, attachment lookup, web drafts, project handoff and confirmed memory"></a>
</p>

<p align="center">
  Desktop app built with <a href="https://github.com/vivaui/viva"><strong>Viva</strong></a><br>
  <sub>Full size &nbsp; <a href="docs/images/handoff-en.png">Transfer</a> · <a href="docs/images/source-en.png">Source</a> · <a href="docs/images/web-import-en.png">Web drafts</a> · <a href="docs/images/project-en.png">Handoff</a> · <a href="docs/images/memory-en.png">Memory</a></sub>
</p>

<a name="core-features"></a>

## Pick up where you left off

In [this sample chat](docs/readme/cases/chats-en.json), I’ve got a dozen half-finished conversations and want to finish one thing today. ChatGPT suggests two ways to start. Sort the chats by topic, or pick one task and find just the messages I need for it.

> I tried the first one. I spent the whole evening sorting and got nothing done.

To pick this up in Claude, I select ChatGPT’s suggestions and my reply in MemoDock. I paste the draft into Claude and ask how to get started with the second option.

[![The two options in ChatGPT and the reply explaining what happened the first time](docs/readme/cases/original-en.png)](docs/readme/cases/original-en.png)

<details>
<summary>Choose exactly which messages to include</summary>

Open the conversation and choose **Import &amp; continue → Handoff draft → Custom**. Clear the selection, pick your messages, edit the preview and choose **Copy draft**.

[![Select messages and edit the draft before copying it](docs/images/draft-en.png)](docs/images/draft-en.png)

</details>

To put the **whole exchange** into a web chat, switch to **Import chat** and select a web destination. The paired extension fills the composer with the full text, regardless of your draft selection. You choose whether to send it. The site may read the text as soon as it appears. [See a web handoff](docs/images/web-import-en.png)

<a name="from-antigravity-to-codex"></a>
<a name="native-session-transfer"></a>

## Move a whole conversation into another client

Halfway through building MemoDock, I ran out of quota in Antigravity and switched to Codex. The code was in the same folder. The reasons we’d ruled out a few approaches, and what we meant to try next, were still in the other chat.

I used MemoDock to import that conversation into Codex. **When I reopened Codex, the thread was right there in its history.** On my Mac, all 32 messages across four turns matched. I kept going for one more turn, and MemoDock synced just the two new messages.

To try a full import, use the sample chat “Which approach should I try?” [All six messages made it into Codex](docs/readme/cases/import-en.png). Open the thread and scroll up to see why the first option didn’t work.

MemoDock writes conversations in the native formats of 13 local clients. Depending on the client, you can open the session directly, find it by title or resume by ID.

<details>
<summary>See both sides of a transfer to Hermes</summary>

Choose **Import &amp; continue → Import chat**, select a client and check the folder and text. MemoDock reads back the saved Codex history to verify the import. Reimporting the same conversation can reuse the thread if the folder and masked text still match.

**Confirm the import in MemoDock.**

[![Open the imported session or copy a resume command with its ID](docs/images/hermes-import-en.png)](docs/images/hermes-import-en.png)

**Open the imported conversation in Hermes.**

[![Imported history and composer in the Hermes client](docs/images/hermes-chat-en.png)](docs/images/hermes-chat-en.png)

</details>

**Back up the destination’s history before importing.** Only user and assistant messages move. Attachments, tool calls, code changes and permissions stay behind. The client version, account and workspace can affect how you resume. [Client requirements](docs/guide.md#import-chat) · [Try it with the Atlas sample](docs/guide.md#try-atlas)

<a name="project-memory"></a>

<a name="why-we-made-that-choice"></a>

## How many times do I have to ask for a shorter answer?

> When I ask a question, give me the answer first. I’ll ask if I want the reasoning.

That’s what I told [Claude in the sample chat](docs/readme/cases/preference-en.png). In another chat, I asked Gemini to keep my voice when editing. I’d like to take both requests with me the next time I switch tools.

In **Project handoff**, link the chats to the same project. Find a message you want to keep, click **Remember**, check the summary against the original and click **Confirm memory**.

Once you connect an agent and give it access to the project, it can look up those preferences. For a regular chat, select the instructions you need, check the draft, click **Copy handoff** and paste it into the chat.

[![A handoff brings together instructions from Claude, Gemini and DeepSeek, each linked to its source](docs/readme/cases/memory-en.png)](docs/readme/cases/memory-en.png)

<details>
<summary>What if I used to want every step explained?</summary>

Mark both requests as **Decision**. On the newer one, choose **Replace decision** and select the old request. Project memory now returns the request for a short answer. You can still find the earlier conversation under **History**.

[![History shows the old request as replaced. The handoff asks for the answer first.](docs/readme/cases/history-en.png)](docs/readme/cases/history-en.png)

</details>

MemoDock groups local sessions by working directory. Link web chats and documents by hand. Each memory points back to its source.

| What to keep | How to reuse it |
| --- | --- |
| Project facts and working rules | Pick up short user statements and preferences automatically. Review important decisions, conflicts and agent proposals. |
| Personal preferences | Choose a rule to share and enable it in the projects that need it. Revoke access at any time. |
| Procedures | Preview a workflow you’ve tested and save it as a local skill file for manual installation. |
| Project status | Hand off decisions, verified results, open questions and next steps, each linked to its source. |

If the source changes or a new decision replaces an old one, the old summary drops out of project memory results. You can still find the original discussion.

<details>
<summary>See a software project handoff built from three agents’ conversations</summary>

[![An Atlas handoff with sources from Antigravity, Codex and Hermes](docs/images/project-en.png)](docs/images/project-en.png)

</details>

[See the confirmed memories](docs/images/kept-en.png) · [Project handoff guide](docs/guide.md#project-handoff) · [Local semantic search and evaluation in Chinese](docs/local-memory-search.md)

<a name="search-across-providers"></a>

<a name="bring-your-old-conversations-with-you"></a>

## All I remember is “first step”

I liked the opening line we worked on a few days ago. Was it in Claude or ChatGPT? A search for `first step` turns up four sample chats. In the Claude thread, the message right after the draft tells me which version I picked.

> Let’s use this version. Keep “already started” and cut the explanation after it.

[![Four chats match “first step”. The Claude thread shows the draft, the edit and the final opening line.](docs/readme/cases/search-dark-en.png)](docs/readme/cases/search-dark-en.png)

You can also search for `opening-draft.txt`. Choose **Source** in **Attachments** to jump to the message with the file. Saved chats stay readable offline even if you switch accounts.

Drop a ChatGPT, Claude, DeepSeek or Alma export or Google Takeout’s Gemini activity into **Import &amp; sync → Files**. Bring Markdown and plain text notes along, too. [Supported files](docs/guide.md#import-files)

If a ChatGPT export exceeds 200 MiB or contains numbered JSON files, choose the original ZIP. The desktop reads the parts in order and saves the attachments they reference. [Limits and troubleshooting](docs/guide.md#import-files)

Use **Filter → Source archive** to find chats you archived in the original app. If the list looks incomplete, expand the app in **Import &amp; sync → Local sync** to see which records MemoDock could read and why others were skipped. You can [rescan that app](docs/guide.md#local-sources) on its own.

The desktop app syncs changes from supported local tools. Pair the Chrome or Edge extension and open a web conversation to save the messages it can read on that page.

<details>
<summary>View the attachment and its source message</summary>

[![Search for route-test.txt in Attachments](docs/images/attachment-en.png)](docs/images/attachment-en.png)

[![The reader highlights message three in the original conversation](docs/images/source-en.png)](docs/images/source-en.png)

</details>

Filter by provider or star, organize chats with tags, and press `⌘ F` or `Ctrl+F` to find text in a long thread. The reader remembers your place and supports focus mode, offline math rendering and Markdown export. Attachment search uses file metadata and excludes text inside images and PDFs.

## Why MemoDock

I like taking an answer from one AI and asking another, “What did we miss?” With three chats open, I was the one digging up old quotes and explaining the project all over again.

I like seeing AI companies compete. I can use whichever tool works best today and change my mind tomorrow. My drafts, my decisions and the lessons I learned along the way should stay with me.

**I’m happy to switch tools. I don’t want to spend those hours twice.**

## Quick start

[Latest release](https://github.com/Evvvvvvvan/MemoDock/releases/latest) · [Changes and instructions by version](CHANGELOG.md). On development branches, the table may list a version that has not shipped yet.

| Platform | Download v0.0.31 | Other options |
| --- | --- | --- |
| macOS 14+ · Apple silicon | [App ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.dmg) |
| macOS 14+ · Intel (x86_64) | [App ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.dmg) |
| Windows x64 | [Installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe) | [Standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.exe) · [Portable ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.zip) |
| Chrome or Edge 116+ | [Browser extension](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-browser-extension.zip) | [Install and pair](docs/guide.md#browser-extension) |

See the [release page](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.31) for download sizes. The Mac app has an ad hoc signature and no Apple notarization. Windows executables are unsigned. [Check your download](docs/guide.md#install-the-desktop-app) against [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/SHA256SUMS.txt) before opening it.

1. **Launch the desktop app.** On a Mac, drag MemoDock into Applications first and launch it there. [Trouble updating?](docs/guide.md#update-memodock) MemoDock syncs supported local histories on first launch. Adjust individual sources under **Import &amp; sync → Local sync**. To try only the samples, use a separate computer account with no personal history.
2. **Pair the extension if you use web chats.** Unzip the extension, enable developer mode in your browser’s extension manager and choose **Load unpacked**. Open the extension and choose **Auto-save** or **Manual only**. In MemoDock, choose **Import &amp; sync → Web extension → Generate code**. Enter the six digits in the extension side panel. Auto-save runs when a reply finishes. In manual mode, select **Sync now**.
3. **Find a message.** Open **Quick actions** at the top of the sidebar (`⌘ K` or `Ctrl+K`) and type a phrase or filename. Open a result and select **Import &amp; continue** to choose a destination.
4. **Use more than one computer.** Run 0.0.31 on both computers on the same local network. On the one you keep online, choose **Devices → Device group → Start syncing**, then **Copy sync invite**. On the other, open **Devices → I have an invite**, paste it and choose **Join &amp; sync**. Both computers sync their entire archives, so share the invite privately with your own device. [Other networks, cloud storage and recovery](docs/devices.md).

**Try these examples.** Open [nine fictional chats with two text attachments](docs/readme/cases/chats-en.json), choose **Download raw file** and drop the JSON into **Import &amp; sync → Files**. Search for `first step` and open “The opening line I want to keep”. To try project memory, link “Shorter answers, please” and “Keep it in my voice” to the same project and choose which messages to keep.

[Use the indigo workshop example to separate decisions from open questions](docs/guide.md#try-five-everyday-chats) · [View the handoff](docs/images/decisions-en.png)

<details>
<summary>View local sync and file import</summary>

[![Choose local sources or import archive files in the desktop app](docs/images/archive-en.png)](docs/images/archive-en.png)

</details>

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

### 15 local agent sources

<p>
  <img src="packages/shared/platforms/codex.png" alt="Codex" title="Codex" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/claude_code.png" alt="Claude Code" title="Claude Code" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/gemini_cli.png" alt="Gemini CLI" title="Gemini CLI" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/cursor.svg" alt="Cursor" title="Cursor" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/opencode.svg" alt="OpenCode" title="OpenCode" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/deepseek_harness.png" alt="DeepSeek Harness" title="DeepSeek Harness" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/hermes.png" alt="Hermes" title="Hermes" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/pi.svg" alt="Pi CLI" title="Pi CLI" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/omp.svg" alt="oh-my-pi" title="oh-my-pi" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/trae_cn.png" alt="Trae CN" title="Trae CN" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/workbuddy.svg" alt="WorkBuddy" title="WorkBuddy" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/zcode.png" alt="ZCode" title="ZCode" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/qwen_work.png" alt="Qwen Work" title="Qwen Work" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/antigravity.png" alt="Antigravity" title="Antigravity" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/grok_bot.png" alt="Grok Bot" title="Grok Bot" width="26" height="26">
</p>

Codex, Claude Code, Gemini CLI, Cursor, OpenCode, DeepSeek Harness, Hermes, Pi CLI, oh-my-pi, Trae CN, WorkBuddy, ZCode, Qwen Work, Antigravity, Grok Bot.

**13 clients can open imported sessions.** Move a Codex chat to [Pi CLI](docs/guide.md#pi-cli) or [oh-my-pi](docs/guide.md#oh-my-pi), run the copied command in your terminal and ask your next question. Sync picks up the new turns on the same branch. Writing to Antigravity is experimental.

**Two clients use drafts.** [Trae CN](docs/guide.md#trae-cn) supports Markdown imports and optional local hooks for new chats. To continue, paste the draft in Trae CN.  Grok Bot reads exported files from a designated folder and accepts drafts only. [Source folders](docs/guide.md#local-sources) · [Import and resume](docs/guide.md#import-chat)

**Using several accounts?** Expand Claude Code or Antigravity in [Local sync](docs/guide.md#local-sources) to add other source folders. Choose the destination before importing a chat.

**Pick up a project in the terminal.** Enable the [CLI](docs/agent-cli.md) in Settings &amp; data → Pairing &amp; security. From your project root, run `memodock context` to see the project context or `memodock search "keyword"` to find the original messages.

## MCP integration

**Switch agents without repeating the setup.** Open **Project handoff → Context** and check what will be loaded. Project Stdio and HTTP project keys expose six tools for context, changes, evidence and proposals. See [startup commands, SDK and memory exchange](docs/project-context.md).

The original archive connection offers [10 tools](docs/mcp.md#tools). Select a client under **Settings &amp; data → MCP clients → Clients**, review the configuration, confirm the write and reload MCP in your client. Stdio starts the server on demand. Local Streamable HTTP requires the desktop app to stay open.

| Task | Tool | Behavior |
| --- | --- | --- |
| Read project memory | `read_project_memory` | Use the full project path to retrieve confirmed summaries with valid sources. |
| Check the wording | `recall` | Retrieve excerpts with sources within an estimated token budget. Reuse the same `processId` to skip excerpts already returned. |
| Suggest a memory | `propose_project_memory` | Attach the conversation ID and message index for your review in the desktop app. |

**Only connect clients you trust.** On an archive connection, project filters scope one query. Other MCP tools can search the full archive and the client may send retrieved content to its model.

[Connection steps](docs/mcp.md#connect-a-client) · [Client settings](docs/mcp.md#clients) · [Tool definitions](packages/desktop/viva/backend/mcp.json)

## Under the hood

I wanted to leave MemoDock running while I worked and look things up as I went. I built the desktop app in Go with [Viva](https://github.com/vivaui/viva). The Mac ZIP is 7.7 MiB for Apple silicon and 8.6 MiB for Intel. The Windows installer is about 10 MiB. Full-text search runs locally without a model download.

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

On a Mac running macOS 14 or later, install Go 1.26+, Python 3.9+ and Xcode Command Line Tools. The build defaults to your Mac’s architecture, Apple silicon or Intel. Run these commands from the repository root.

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

**WeChat group** · [Open the QR code in Tencent Docs](https://docs.qq.com/doc/DUFpJcFBHdWNkVm9G) and scan it with WeChat to join.

Which two tools are you trying to connect? [Tell me where you got stuck](https://github.com/Evvvvvvvan/MemoDock/issues). Please use a made-up example and keep your private conversations out of the report.

[Code of conduct](CODE_OF_CONDUCT.md) · [Contributing](CONTRIBUTING.md) · [Private vulnerability reports](SECURITY.md)

**Developer community** · [LINUX DO](https://linux.do/)

MemoDock’s original code is available under the [Apache License 2.0](LICENSE). [KaTeX](packages/desktop/assets/math/LICENSE) and the [Go Zstandard decoder](packages/desktop/viva/backend/internal/zstd/LICENSE) retain their respective licenses. [Platform logos and trademarks](packages/shared/README.md) belong to their respective owners. See [NOTICE](NOTICE).

## Star History

<a href="https://www.star-history.com/?repos=evvvvvvvan%2Fmemodock&type=date&legend=top-left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=evvvvvvvan/memodock&type=date&theme=dark&legend=top-left" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=evvvvvvvan/memodock&type=date&legend=top-left" />
    <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=evvvvvvvan/memodock&type=date&legend=top-left" />
  </picture>
</a>
