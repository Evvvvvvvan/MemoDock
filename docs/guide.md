# Using MemoDock

[Home](../README.md) · [简体中文](guide.zh-CN.md) · [MCP reference](mcp.md)

| I want to… | Start here |
| --- | --- |
| Find work from another tool | [Sync local history](#local-sources), [import a file](#import-files) or [pair the browser extension](#browser-extension). |
| Try MemoDock with sample data | [Import the Atlas example](#try-atlas) and find the message that contains the test notes. |
| Continue an existing conversation | Choose [a full import or a draft](#continue-one-conversation) in the reader. |
| Pick up a project spread across several chats | [Group messages by folder and save decisions with sources](#project-handoff). |
| Move my archive to another computer | Check [what the two backup formats include](#backup-and-restore). |

## Install the desktop preview

Sign in to GitHub with an account that can access this repository. Download [macOS 14+ on Apple silicon](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.4/MemoDock-1.0.0-viva-arm64.zip) or [Windows x64](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.4/MemoDock-1.0.0-windows-x64.zip). The Mac app has an ad hoc signature and no Apple notarization. The Windows executable is unsigned.

Run the command for your system in the download folder. Compare the hash with the entry for that filename in [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.4/SHA256SUMS.txt), ignoring capitalization. If the values differ, don't run the app.

- macOS Terminal — `shasum -a 256 MemoDock-1.0.0-viva-arm64.zip`
- Windows PowerShell — `(Get-FileHash -Algorithm SHA256 -Path MemoDock-1.0.0-windows-x64.zip).Hash`

Quit any running copy, extract the ZIP and launch `MemoDock.app` or `MemoDock.exe`. Keep the Windows executable with its resources. On first launch MemoDock reads supported local histories automatically. To try the sample without collecting personal chats, use a separate OS account with no personal histories. Changing the archive location alone still leaves the source folders in scope.

The desktop app follows your system language. Select English or Simplified Chinese in **Settings &amp; data** and restart the app to override it.

The ZIP filenames are the same across previews. Use the checksums from **Preview 4**. [Check your Windows build](windows-build.md#which-windows-build-do-you-have) if you don't see a matching filename in Quick actions.

## Try Atlas

The [Atlas example](examples/atlas-en.json) is a fictional Antigravity conversation about an offline map. You can try the archive and draft without installing Antigravity or Codex.

1. Open the JSON file on GitHub and choose **Download raw file**. Keep the `.json` extension.
2. Open **Import to MemoDock** in the sidebar. Drop in the file or click **Choose file…**. Leave the format on automatic detection. The import runs immediately. Importing the same example again updates the existing example.
3. Choose **Back to all chats** and search for `Atlas`. The conversation has four messages. In **Attachments**, [search for `route-test.txt`](images/attachment-en.png) and click **Source** to return to the third message about the zoom level.
4. Open **Import &amp; continue → Handoff draft**. Choose **Custom**, click **Clear** and select the last two messages. Add a test request. Check that only those two messages appear in the excerpts.
5. Switch to **Import chat → Review messages**. The [read-only preview](images/review-en.png) shows all four messages. The attachment stays in MemoDock. You can stop here without sharing anything.
6. To try a direct import, choose **Back to import → Codex** and select an existing local project folder. The example has no working directory. The `/Projects/Atlas` path in the [walkthrough](../README.md#from-antigravity-to-codex) illustrates a target folder. Follow the [Codex steps](#import-chat) to create the local thread.

The sample contains no application code. It demonstrates what the next assistant can read. To run a real test, point the destination at your own working copy.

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

**Quick actions** searches separately from the chat list. Leave the list filtered to Codex and search for [`route-test.txt`](images/commands-en.png) in Quick actions. The Atlas chat from Antigravity appears with the filename below its title. Use ↑ or ↓ and Enter to open it. Returning to Quick actions restores the query. Leave the query blank to open a recent chat at the latest message.

| Try this in chat search | What to expect |
| --- | --- |
| `tunnel route` | In the English Atlas example, both words appear in message 1. The reader goes there and skips messages that only mention the route. When the words occur in separate messages, you may see partial matches instead. |
| `C++` or `C#` | Search for the name on its own. The symbols count, so a mention of Codex alone won't match. |
| `++`, `%`, `_` or an emoji | MemoDock looks for the actual characters. A symbol by itself can take longer to find in a large archive. |

In a long chat, choose **Jump to latest** to leave the in-chat search and go to the newest message. The chat list keeps its filters.

Search **Attachments** by filename or MIME type, then choose **Source** on the matching row. You can jump to the message without opening the file. For a saved file, click **Preview** on an image or **Details** on a document. Attachment search doesn't read text inside PDFs or screenshots. A path in a log can leave a filename without a copy of the file.

**Go back** restores the attachment search and type filter. Use the × in the search field to clear the text and keep the type. If the results are empty, **Clear filters** resets both.

Local media collection accepts up to 10 MiB per file and 32 MiB or 32 files per message, whichever limit comes first. For an eligible missing file, open its details and choose a nonempty original with the same name, up to 32 MiB. Existing files are left intact. HTML attachments can only be saved, with a `.bin` suffix by default.

**Reading formulas.** Both platforms format supported math offline. The reader can show `$x^2$` as x² even when a price like `$19` or a shell variable like `$HOME` appears before it. It skips code spans and fenced code blocks. Unsupported expressions stay in source form. Copying the original message preserves the formula text.

## Continue one conversation

Open **Import &amp; continue** in the conversation. Choose **Import chat** to transfer the full exchange or **Handoff draft** to select and edit excerpts.

### Import chat

For all three destinations, **Latest exchange** shows only an excerpt. Choose **Review messages** to read the masked text in order, up to eight messages per page. Check the first question and the last reply, then choose **Back to import**. If the source has changed, refresh and select the chat again.

The import includes all nonempty user and assistant text in the archive. Attachments, separate reasoning fields and tool records stay behind. If the assistant spoke first, the preview quotes its opening replies with the first question. Confirm that choice before importing. Use a draft when there's no user question or you need to omit part of the history.

Automatic masking can miss credentials or hide too much, especially if a private key has no closing marker. Paths, links and pasted logs may still appear. If you need to edit the text, [use a draft](#handoff-draft).

**Codex**

1. Choose Codex and select an existing local project folder. Check the path and the message count. On Windows, create a local Codex chat first and click **Check again** if needed.
2. Click **Import into Codex…** and confirm. MemoDock checks the saved history. It can reuse an existing session when the source chat, masked text and project folder match. A different project or changed text may create a new thread. If verification fails, check the target project before trying again.
3. Choose **Open in Codex**. Check that the conversation opens in the intended working copy. Importing sends no new message. Once you continue, Codex may send the history to its model.

On macOS, MemoDock looks for a compatible Codex executable inside the ChatGPT or Codex app in `/Applications`. It launches a local app server with networking denied and uses the experimental Codex protocol. On Windows, use the same Codex home directory and model provider for import and resume. MemoDock reads the top-level `model_provider` in `config.toml` and defaults to `openai`. A profile or command-line override can hide the chat from your list. [Check your version and session directory](windows-build.md#which-windows-build-do-you-have). If Codex is unavailable, use **Copy draft** and paste it into the destination yourself.

**DeepSeek Harness**

Choose **Save ZIP…**. In Harness, go to data management under general settings, choose the DeepSeek conversation import option, then select the v3 ZIP and a workspace. Adjacent messages from the same role are grouped in order. A last question with no reply stays unanswered. Importing the ZIP twice creates a duplicate. This file is for Harness. To migrate your MemoDock archive, use a [full conversation ZIP](#backup-and-restore).

**Claude Code**

Check the project folder and choose **Save JSONL…**. The file includes the project path. Click **Copy command**, review the folder and file in the generated `claude --resume` command, then run it with a compatible Claude Code CLI in Terminal or Windows PowerShell. The command uses `--fork-session` to resume in a new session.

### Handoff draft

1. Select the last 6, 12 or 24 messages, or choose **Custom** to pick individual ones. **Key messages** selects the user messages and the last assistant reply.
2. Fill in **Next goal**. To leave out the folder and source link from the header, select **Hide project path and original link in the header**. The title and message text can still contain private information.
3. Check for skipped and shortened messages. MemoDock masks common credentials before shortening long passages, which can lose their middle section. Use **Edit draft** to check for missed or over-masked text and make corrections.
4. Click **Done editing**. Changing the selection, goal or privacy options [keeps the previous draft](images/preserved-en.png) until you choose **Regenerate**, confirm and the new draft is ready. Check the text again after changing privacy options. A path may still be visible in the previous draft.
5. **Copy draft** copies the current preview. Save a copy before switching conversations or quitting. **Copy and open** also tries to launch Antigravity or one of the listed websites. Paste and send the text yourself. A website can read anything in its input field before you send it.

**When a sync updates this chat**, your edits, destination, goal and privacy settings stay in place. A sync can change message positions, so select any custom messages again before regenerating. Visiting an attachment's source in this same conversation keeps your draft too.

These options affect only the draft. If you switch back to **Import chat**, the whole conversation is in scope again. After a sync, MemoDock checks the updated chat again and keeps your chosen project folder.

## Project handoff

1. Select the full project path. Local chats with a working directory are grouped automatically. Link chats and documents without one manually. Unlinking keeps the originals.
2. Select recent exchanges or add a message from the reader. Mark decisions, verified results, open checks and next steps. Explicitly replace an old decision to retire it. The history view keeps its source.
3. Set the goal and review the handoff. By default the project draft hides paths, links, filenames and separately stored reasoning. Text can still contain private details. Check the final copy yourself.
4. Save progress to keep the goal and references to up to 40 messages. Restoring a checkpoint uses current marks and skips invalid sources. It does not restore a handwritten draft. The changes view shows new messages and updated marks. A retrospective covers only loaded, filtered results.
5. Review a memory suggestion against its source. You can review up to 40 distinct user requirements at once. Agent proposals have their own queue. Confirm or ignore nonconflicting items together and review conflicts separately. Forgetting a summary leaves the conversation intact.

The memory overview shows sources, seven days of activity, confirmed rules, facts and procedures. Preview and save a procedure as a local skill file. MemoDock does not install or execute it. Project retrieval uses keywords by default. An optional [local embedding model](local-memory-search.md) can rank matches for a specific project. The setup and evaluation notes are in Chinese.

### Retrieve a decision later

For the Atlas example, link the conversation to a project first. Save the requirement to show the last saved route as a decision. Keep the reconnect test under **To verify** until someone runs it. Only confirm a memory summary if the original supports it.

After [connecting a trusted MCP client](mcp.md), ask it to use `read_project_memory` for the full project path and show the sources for the offline requirement. This tool returns confirmed summaries with valid source locations. It skips a summary if its source changes or the decision is superseded. To check the original wording, ask for excerpts with `recall` and set `includeThinking` to `false` to exclude separate reasoning fields.

**Access scope matters.** The project path filters this lookup. Other MCP tools can still search the entire archive. Browsers must pair with the desktop service. Turn on **Strict pairing** to require a token from other local HTTP clients too. Downloading a missing remote image contacts its host.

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
