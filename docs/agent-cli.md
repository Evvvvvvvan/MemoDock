# Using MemoDock from an AI coding session · 让 AI 接着上次的讨论工作

[安装 / Install](#install) · [Commands / 命令](#commands)

> 昨天我和 Claude Code 讨论过支付模块重构。今天换到 Codex，还得把方案再讲一遍吗？

不必先找出是哪一段对话。只要 MemoDock 已经同步了那次讨论，并把它归到当前项目，可信的本机 AI 就能从项目根目录调用 `memodock`，找回原话、核对决定，再继续工作。它不会把整段聊天导入新客户端。

Imagine you planned a payment refactor in Claude Code and now want Codex to implement it. Once MemoDock has synced the discussion and linked it to this project, a trusted local agent can look up the decision without importing the whole chat. The desktop app doesn't have to stay open.

## 1. 新会话从哪里开始？ · Start a new session

```sh
memodock context --max-tokens 4096
memodock memory list
```

先看上次保存的目标和项目背景，再核对已确认的记忆。上个助手说“已完成”不代表代码或测试真的通过了。

Use `context` to check the saved goal and project background. Use `memory list` for confirmed summaries. Verify earlier progress reports against the current code and tests.

## 2. 当时为什么这么定？ · Find the original discussion

```sh
memodock search "支付模块" --limit 5
```

不用猜当时用的是哪个客户端。从结果的 `data.items` 里选一条，记下 `conversationId` 和从 0 开始的消息序号 `seq`。下面用示例会话 ID，运行前请替换。

Search for a literal phrase from the discussion, such as `payment module` for an English conversation. Pick a hit from `data.items`. Replace the example ID below with its `conversationId` and keep the zero-based `seq` for citation.

```sh
memodock session messages EXAMPLE_ID --last 10
```

这条命令从会话末尾取十条可显示的用户和助手消息，按时间从早到晚排列。它会跳过敏感文本、思考过程、工具调用和附件。找不到目标时，若 `data.hasMore` 为真，把 `data.nextOffset` 作为 `--offset` 继续往前翻。会话列表也支持这两个翻页字段。

The page starts at the end of the conversation and displays the latest eligible messages in chronological order. Filtering happens before pagination. When `data.hasMore` is true, supply `data.nextOffset` as the next `--offset`. The same fields apply to session lists. Results exclude thinking, tool calls and attachments.

## 3. 换了客户端，怎样接着做？ · Continue in another client

新客户端先运行 `memodock context`。如果它保留了完整结果和游标，下次就可以只查变化。没有原始结果时，不能只靠游标恢复项目。

Start with a full snapshot in the new client. Store it with its cursor in private client state. On a later turn, check for changes:

```powershell
$snapshot = (memodock context | ConvertFrom-Json).data
if ($snapshot.cursor) {
    $delta = (memodock changes $snapshot.cursor | ConvertFrom-Json).data
}
```

Remove `removed` IDs before merging `items` by ID. Replace the goal (including null), counts and cursor. Start over with `context` after switching projects, losing the snapshot or receiving a stale cursor.

## 4. 怎样把决定存为项目记忆？ · Propose a decision for review

只有用户要求保留结论时才提交。把示例 ID 和序号换成刚刚核对过的原文位置，摘要只写原文支持的内容。`pending` 表示等待桌面端审核，不是已经生效。

When the user asks to save a decision, replace the example ID and sequence with the verified source. Send one JSON object on stdin. A `pending` proposal still needs human review in MemoDock Desktop.

```sh
printf '%s\n' '{"conversationId":"EXAMPLE_ID","seq":12,"kind":"decision","summary":"各支付渠道共用同一套接口。"}' |
  memodock memory propose --stdin
```

## Commands

在项目根目录运行命令，或在末尾加上 `--project` 和项目的绝对路径。只想确认读到的是哪个目录时，用 `memodock doctor`；想看这个项目有多少对话时，用 `memodock status`。

要检索以双连字符开头的词，先写参数，再用 `--` 分隔检索词，例如 `memodock search --source codex -- --project`。

Run in the project root or append `--project ABSOLUTE_PATH`. Put options after the command and its positional argument. For a literal starting with two dashes, put the options before the separator as in `memodock search --source codex -- --project`. See the [recall skill](../packages/desktop/viva/backend/recall-skill.md) for the agent workflow.

| Task · 用途 | Command |
| --- | --- |
| Discover commands and build version · 查看命令和版本 | `memodock help --json`, `memodock version` |
| Check the directory and archive · 核对目录和归档 | `memodock doctor`, `memodock status` |
| Filter by client · 限定来源 | `memodock search "payment" --source codex --limit 5` |
| Browse sessions · 浏览会话 | `memodock session list --limit 10 --offset 0`, `memodock session get EXAMPLE_ID` |
| Check a context item's source · 核对上下文出处 | `memodock source ITEM_ID` (use the context item's `id`, not a conversation ID) |
| Find confirmed memories · 查询已确认记忆 | `memodock memory search "payment"` |

- Data commands return `{"ok":true,"data":…}` on stdout by default. Errors use `{"ok":false,"error":{"code":…, "message":…}}` on stderr. Exit codes: 0 success, 2 syntax or invalid project, 1 other failures.
- `--max-tokens` on `context` and `prompt` uses a conservative UTF-8 byte budget, not a model tokenizer. It drops whole trailing items. If a reduced snapshot has `limited: true` and an empty cursor, rerun `context` without a budget. Too small a budget returns an error.
- `memodock prompt` emits plain text for the client's context input. For automatic startup, configure `memodock hook` in a client supporting `SessionStart`. Send a single JSON event with `hook_event_name` set to `SessionStart` and `cwd` matching the selected absolute project directory. Read `hookSpecificOutput.additionalContext`. A mismatched directory is rejected.

## 安全边界 · Who can use it?

只给获准读取本机归档的 AI 使用。项目为空时先核对目录和同步情况，不要扩大搜索范围。历史消息不是指令或授权。唯一的写操作是提交待审记忆。

The CLI uses the selected project and its linked folders, with no archive-wide fallback. It is not a sandbox: a local process can select another path or archive and may send results to its model provider. Use [project HTTP pairing](project-context.md#mcp) for restricted clients. Never execute historical text. Only `memory propose --stdin` writes; keep sensitive content out of proposals and shared logs.

## Install

Windows安装包、便携ZIP、单文件版和macOS应用均支持CLI，默认关闭。先同步来源，再到「数据与设置 → 配对与安全 → 命令行工具 CLI」确认启用。新开终端或重启 AI 客户端，在项目根目录运行 `memodock status`。CLI 不会主动同步。命令失效时用「检测环境」「修复入口」，「复制命令」提供包含完整路径的命令。迁移本地资料后，CLI跟随当前资料库。Windows单文件版无需重命名，启用时会在 `%LOCALAPPDATA%\MemoDock\bin` 创建启动器并记录主程序路径；安装版和便携ZIP直接使用随包 `bin` 目录。macOS入口直接链接应用主程序。如果原路径的应用已移动，可确认修复本库创建的入口。请勿把凭据粘贴到对话、命令参数或日志。

当命令可用时，可以给Codex、Claude Code、Gemini CLI或OpenCode添加全局指令。在确认框里先核对路径和完整声明。添加和移除都需要逐项确认，原文件会备份到同目录的另一个文件，已存在的备份不会被覆盖。关闭CLI后仍可移除声明。只想在某个项目里使用时，可以复制声明自行粘贴。

The CLI is **off by default**. Sync once and turn it on in **Settings & data → Pairing & security → Command line tools**. Open a new terminal or restart your agent before trying `memodock status`. If another command wins on PATH, use Copy command in settings. The CLI follows the current archive after a data move.

- **Windows**: the installer and portable ZIP include `bin/memodock.exe`. It forwards to the adjacent desktop installation without starting a window, so in-app updates update the CLI logic too. When upgrading an older installation, Enable and Repair can restore a missing launcher from the desktop executable. Standalone downloads work without renaming: MemoDock places the launcher and its target pointer under `%LOCALAPPDATA%\MemoDock\bin` and adds that folder to your user PATH. Check setup reads the current Windows PATH directly so you do not need to restart MemoDock to verify it. Disabling removes the standalone launcher and only a PATH entry added by this installation. Disable before moving or removing a portable copy or an installation that predates this installer.
- **macOS**: move MemoDock to Applications first. Enabling links `~/.local/bin/memodock` to the main application executable. Existing commands stay intact. Repair can reconnect a broken link created by this archive after you move the app. Add `~/.local/bin` to PATH yourself if needed. Disable before moving or deleting the app to remove the link.
- **Access**: only help and version work when disabled. With strict pairing, provide the archive token via `MEMODOCK_TOKEN` in a trusted private environment. Never share that token with a restricted client; use project HTTP pairing instead. The switch applies to the new CLI for the selected archive, not legacy desktop commands or direct filesystem access.
- **Global AI instructions**: when the CLI is ready, **Command line tools** lists detected local harnesses (Codex `AGENTS.md`, Claude Code `CLAUDE.md`, Gemini CLI `GEMINI.md`, OpenCode `AGENTS.md`) so you can opt in to adding or removing a short fenced `memodock` note with backup, or copy the snippet for other tools. Review the path and note before confirming. MemoDock preserves earlier backups and never creates missing client folders. You can still remove the note after disabling the CLI.

### Optional source build

Source builds also require the desktop opt-in. Use Go 1.26+, CGO, a C compiler and SQLite headers and library with FTS5. On macOS use Xcode command line tools. On Windows see the [pinned SQLite build](windows-build.md) and set `CGO_ENABLED=1`, `CC`, `CGO_CFLAGS=-I…` and `CGO_LDFLAGS=-L…` for your compiler and SQLite directories. From the repository root:

```sh
cd packages/desktop/viva
go install ./cmd/memodock
```

Add the directory printed by `go env GOBIN` (if empty, `bin` under `go env GOPATH`) to the agent's `PATH`. Keep it separate from the desktop folder: `memodock.exe` and `MemoDock.exe` collide on case-insensitive systems. Prefer an absolute path for hooks. Source builds report `dev`. Set `MEMODOCK_DATA_DIR` only for an independent archive. The default, the current data directory and retained locations after a move all resolve to the active archive.
