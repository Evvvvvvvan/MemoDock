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

这条命令读的是最近十条符合条件的消息，不是命中位置的前后十条。找不到目标消息时，用 `--offset 10` 往前翻。只返回过滤后的用户和助手摘录，不含思考过程、工具调用或附件。

The page starts at the end of the conversation, not at the search hit. Add `--offset 10` to go back one page. Filtering happens after pagination, so a page may be empty. Results appear oldest first and exclude thinking, tool calls and attachments.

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

Run in the project root or append `--project ABSOLUTE_PATH`. Put options after the command and its positional argument. See the [recall skill](../packages/desktop/viva/backend/recall-skill.md) for the agent workflow.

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

Windows 安装包、完整便携 ZIP 和 macOS 应用已包含 CLI，默认关闭。先同步来源，再到「数据与设置 → 配对与安全 → 命令行工具 CLI」确认启用。重启终端或 AI 客户端，在项目根目录运行 `memodock status`。CLI 不会主动同步。命令失效时用「检测环境」「修复入口」，或核对设置中显示的路径。请勿把凭据粘贴到对话、命令参数或日志。

The CLI is **off by default**. Sync once and turn it on in **Settings & data → Pairing & security → Command line tools**. Restart your terminal or agent before trying `memodock status`. If another command wins on PATH, use the absolute path shown in settings. Check setup uses the desktop process environment; restart the app to refresh it.

- **Windows**: the installer and portable ZIP include `bin/memodock.exe`. It forwards to the adjacent desktop installation without starting a window, so in-app updates update the CLI logic too. The single-file download alone has no console launcher. Enabling adds the bin folder to your user PATH; disabling or uninstalling removes only an entry added by this installation. Disable before moving a portable copy.
- **macOS**: move MemoDock to Applications first. Enabling links the bundled helper to `~/.local/bin/memodock`. Existing commands are not replaced. Add `~/.local/bin` to PATH yourself if needed. Disable before moving or deleting the app to remove the link.
- **Access**: only help and version work when disabled. With strict pairing, provide the archive token via `MEMODOCK_TOKEN` in a trusted private environment. Never share that token with a restricted client; use project HTTP pairing instead. The switch applies to the new CLI for the selected archive, not legacy desktop commands or direct filesystem access.

### Optional source build

Source builds also require the desktop opt-in. Use Go 1.26+, CGO, a C compiler and SQLite headers and library with FTS5. On macOS use Xcode command line tools. On Windows see the [pinned SQLite build](windows-build.md) and set `CGO_ENABLED=1`, `CC`, `CGO_CFLAGS=-I…` and `CGO_LDFLAGS=-L…` for your compiler and SQLite directories. From the repository root:

```sh
cd packages/desktop/viva
go install ./cmd/memodock
```

Add the directory printed by `go env GOBIN` (if empty, `bin` under `go env GOPATH`) to the agent's `PATH`. Keep it separate from the desktop folder: `memodock.exe` and `MemoDock.exe` collide on case-insensitive systems. Prefer an absolute path for hooks. Source builds report `dev`. Set `MEMODOCK_DATA_DIR` only for an archive outside `~/.memodock`.
