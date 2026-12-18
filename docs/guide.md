# Using MemoDock

[Home](../README.md) · [简体中文](guide.zh-CN.md) · [MCP reference](mcp.md)

## Install the desktop preview

Sign in to GitHub with an account that can access this repository. Download [macOS 14+ on Apple silicon](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-viva-arm64.zip) or [Windows x64](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-windows-x64.zip). The Mac app has an ad hoc signature and no Apple notarization. The Windows executable is unsigned.

Run the command for your system in the download folder. Compare the hash with the entry for that filename in [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/SHA256SUMS.txt), ignoring capitalization. If the values differ, don't run the app.

- macOS Terminal — `shasum -a 256 MemoDock-1.0.0-viva-arm64.zip`
- Windows PowerShell — `(Get-FileHash -Algorithm SHA256 -Path MemoDock-1.0.0-windows-x64.zip).Hash`

Quit any running copy, extract the ZIP and launch `MemoDock.app` or `MemoDock.exe`. Keep the Windows executable with its resources. Only the Mac version can import directly into Codex.

The desktop app follows your system language. Select English or Simplified Chinese in settings and restart the app to override it.

To bring history **into MemoDock**, sync local tools, import a file or pair the browser extension. To take a chat **into another tool**, open the archived conversation and choose **Import &amp; continue**. To combine work from several chats, use [project handoff](#project-handoff).

## Local sources

The desktop app starts with automatic sync enabled for local sources. The default interval is 60 seconds. On macOS, closing the window leaves the app running in the menu bar. Quit the app to stop desktop sync and its HTTP service.

In local sync, select a tool name to inspect its paths and last check. A source switch controls scheduled sync and the batch sync button. The individual sync button still runs that source once. Sync reads existing files and uses modification times and a scan cache to skip unchanged work.

| Source | Default location on macOS | What to look for |
| --- | --- | --- |
| Antigravity | `~/.gemini/antigravity/brain/` | Session logs in `.system_generated/logs/`. MemoDock uses `transcript_full.jsonl` to supplement `transcript.jsonl` or on its own. |
| Codex | `~/.codex/sessions/` | JSONL with messages and working directory. Reimported history is skipped when collecting later turns. |
| Claude Code | `~/.claude/projects/` | Project JSONL, excluding `agent-*` files. |
| Gemini CLI | `~/.gemini/tmp/` | `session-*.json` files with timestamps and model information. |
| Cursor | `~/Library/Application Support/Cursor/User/` | `state.vscdb` in each workspace under `workspaceStorage/` and in `globalStorage/`. |
| OpenCode | `~/.local/share/opencode/storage/` | JSON in session directories, including split records. |
| DeepSeek Harness | `~/.dsh/sessions/` | Session JSONL, also versioned files and concatenated Zstd frames. |
| WorkBuddy | `~/.workbuddy/projects/` | Claude-style or role-based JSONL. |
| ZCode | `~/.zcode/cli/db/db.sqlite` | Sessions and messages in the local database. |
| Qwen Work | `~/.qwenworkcn/`, `~/.qwen/` | JSON and JSONL chat records. |
| Grok Bot | `~/.grokbot/exports/` | One JSON conversation per file you place here. There is no account sync. |

Grok Bot accepts `id`, `title`, `messages[{role,content}]` or `conversationId`, `responses[{sender,message}]`. A missing conversation may still be in a file the source is writing. Check the source details and retry after the file closes.

## Import files

Drop a file on the import page or select it there. ZIP and JSON archives import immediately. Markdown and plain text open in a preview first.

| Source | Input |
| --- | --- |
| ChatGPT | Export ZIP or `conversations.json`. The importer follows the active branch and can resolve bundled images from the ZIP. |
| Claude | Export ZIP or JSON with messages, available attachments and separate `thinking` blocks. |
| DeepSeek | ZIP or JSON. The importer follows the active branch and separates `THINK` from `RESPONSE`. |
| Gemini | Google Takeout activity in JSON or a ZIP containing it. The importer recognizes English and Chinese activity prefixes. |
| MemoDock | Conversation ZIP or JSON. Use settings to restore a database snapshot. |
| Local notes | One UTF-8 `.md` or `.txt` file up to 2 MiB. Identical text is skipped. Link it to a project after import. |

## Browser extension

Use Chrome or Edge 116+. The extension follows the browser language and provides English and Simplified Chinese labels. The language setting leaves chat text and exports unchanged. To build the Manifest V3 extension with Node.js 24, run these commands from the repository root.

```sh
npm ci
npm run build:extension
```

1. Open `chrome://extensions` or `edge://extensions`, enable developer mode and choose **Load unpacked**. Select `packages/extension/dist/`.
2. Start MemoDock. In the desktop pairing settings, generate a six-digit code. Enter it in the extension side panel. Each code works once and expires after 120 seconds or five failed attempts.
3. Open a supported conversation. The extension captures messages available on the page as replies finish. The floating control lets you sync immediately. Use an export for older chats you have never opened.
4. Search and read in the side panel. To continue a chat, copy the draft or insert it into the active composer. Check the destination and the text before sending. If insertion fails, the extension tries the clipboard.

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

Use these shortcuts to switch between search and reading. Focus mode hides the list. You can rename a conversation, tag it or export it from the reader.

| Action | macOS | Windows |
| --- | --- | --- |
| Search chats and commands | `⌘ K` | `Ctrl+K` |
| Find in this chat | `⌘ F` | `Ctrl+F` |
| Return to chats | `⌘ 1` | `Ctrl+1` |
| Sync enabled sources | `⌘ Shift S` | `Ctrl+Shift+S` |

Search attachments by **filename or MIME type**, then jump to the source message. Attachment search does not index text inside a PDF or recognize text in a screenshot. If a chat only mentions a path, the archive may have a filename without a copy of the file.

Local media collection accepts up to 10 MiB per file and 32 MiB or 32 files per message, whichever limit comes first. For an eligible missing file, open its details and choose a nonempty original with the same name, up to 32 MiB. Existing files are left intact. HTML attachments can only be saved, with a `.bin` suffix by default.

## Continue one conversation

- **Full message text.** In [the handoff panel](../README.md#from-antigravity-to-codex), select a destination. Check the project folder for Codex or Claude Code. If an assistant spoke first, confirm that those opening messages can be quoted before the first user question. Only user and assistant text transfers. Draft selections do not limit a full import.
- **Selected excerpts.** Switch to the draft to choose the last 6, 12 or 24 messages, or select individual messages. Set the next goal and decide whether to hide the folder and source link in the header. Check the preview for omissions or truncation. Changing these settings regenerates the preview and replaces manual edits. Copy it, open the destination and paste.
- **If direct import is unavailable**, use the draft. On macOS, MemoDock looks for a compatible Codex executable inside the installed ChatGPT or Codex app in `/Applications`. It starts a local app server with networking denied, forks the thread and checks the history it reads back. If that check fails, inspect the target project before trying again.
- **DeepSeek Harness** groups consecutive messages of the same role and keeps an unanswered last question. Import the saved ZIP through its DeepSeek conversation import option under data management. **Claude Code** needs a compatible CLI. The JSONL contains the selected project path. Review the generated `claude --resume` command before running it.

## Project handoff

1. Select the full project path. Local chats with a working directory are grouped automatically. Link chats and documents without one manually. Unlinking keeps the originals.
2. Select recent exchanges or add a message from the reader. Mark decisions, verified results, open checks and next steps. Explicitly replace an old decision to retire it. The history view keeps its source.
3. Set the goal and review the handoff. By default the project draft hides paths, links, filenames and separately stored reasoning. Text can still contain private details. Check the final copy yourself.
4. Save progress to keep the goal and references to up to 40 messages. Restoring a checkpoint uses current marks and skips invalid sources. It does not restore a handwritten draft. The changes view shows new messages and updated marks. A retrospective covers only loaded, filtered results.
5. Review a memory suggestion against its source. You can review up to 40 distinct user requirements at once. Agent proposals have their own queue. Confirm or ignore nonconflicting items together and review conflicts separately. Forgetting a summary leaves the conversation intact.

The memory overview shows sources, seven days of activity, confirmed rules, facts and procedures. Preview and save a procedure as a local skill file. MemoDock does not install or execute it. Project retrieval uses keywords by default. An optional [local embedding model](local-memory-search.md) can rank matches for a specific project. The setup and evaluation notes are in Chinese.

## Backup and restore

In the data and backup settings, choose the format for what you want to preserve.

| Format | Keeps | Restore or open |
| --- | --- | --- |
| Database snapshot | SQLite records, project links, progress and confirmed memory. Attachment files are stored separately. | Restore from the snapshot list. MemoDock first saves a `pre-restore-*` snapshot. |
| Full conversation ZIP | Conversations and archived attachment files. Project links, progress and confirmed memory are excluded. | Import as a conversation archive. |
| Markdown | A readable copy of a conversation. | Open in a text editor. |

The default directory is `~/.memodock/`. Set `MEMODOCK_DATA_DIR` to use another location. Keep `memodock.db`, `attachments/`, `backups/`, `config.json`, `runtime.json` and `auth-token` private. The browser extension also has its own local storage.

The desktop app uses a Go backend with SQLite WAL and FTS5. It stores attachments by SHA-256 digest and takes live snapshots with `VACUUM INTO`. If search looks incomplete, check the database and rebuild the index in settings. A busy database is not evidence of corruption. If corruption is detected, MemoDock can isolate the damaged file and attempt recovery. Keep independent backups.

## How the archive works

```mermaid
flowchart LR
    Logs["Local session files"] -->|Read only| Service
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
