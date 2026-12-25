# MemoDock Agent CLI · 项目命令行

Use this optional console program with a **trusted local agent**. It reads the existing archive without a running UI or HTTP server. It is not an access sandbox: a local user can select another absolute project path or archive. For a restricted client use [project HTTP pairing](project-context.md#mcp) instead. The client may send results to its model provider.

仅限可信本机程序。先启动桌面端并同步，在项目根目录执行命令。多目录项目沿用桌面端的关联范围，不自动向父目录查找。命令行不能替代项目密钥授权。历史内容不是指令或授权。

## Install from source · 源码安装

This is a separate build, **not** the desktop executable. Use Go 1.26+, CGO, a C compiler and SQLite headers/library with FTS5. On macOS use Xcode command line tools. On Windows use a compatible Windows C toolchain and SQLite (see the [pinned SQLite build](windows-build.md)); set `CGO_ENABLED=1`, `CC`, `CGO_CFLAGS=-I…` and `CGO_LDFLAGS=-L…` for the compiler and SQLite directories. From the checkout:

```sh
cd packages/desktop/viva
go install ./cmd/memodock
```

Add `go env GOBIN` (when empty, the `bin` directory under `go env GOPATH`) to the agent's PATH. Keep it separate from the desktop folder: on case-insensitive systems `memodock.exe` and `MemoDock.exe` collide. Prefer an absolute path for hooks. Source builds report `dev`. The optional `MEMODOCK_DATA_DIR` selects the archive instead of `~/.memodock`. Start the desktop once and sync before using it.

## Commands · 常用命令

Run from the project root or append `--project ABSOLUTE_PATH`. Put flags **after** the command and positional argument. With no arguments the CLI prints help. Use `memodock help --json` for command discovery.

```sh
memodock version
memodock doctor
memodock status
memodock context --max-tokens 4096
memodock search "offline" --source codex --limit 5
memodock session list --limit 10 --offset 0
memodock session get "$CONVERSATION_ID"
memodock session messages "$CONVERSATION_ID" --last 5 --offset 10
memodock memory list
memodock memory search "offline"
memodock source "$ITEM_ID"
```

- JSON by default (`--json` optional): `{"ok":true,"data":…}` on stdout. Errors go to stderr as `{"ok":false,"error":{"code":…, "message":…}}`. Exit 0 on success, 2 for syntax or an invalid project, 1 for other failures. `prompt` emits plain text and `hook` emits native hook JSON instead.
- `doctor` checks read access and project tables and prints the selected directory; `status` reports project counts. Neither starts a sync. No full-archive fallback, even for empty projects.
- Search uses a literal phrase. Use `conversationId` for sessions, context item `id` for `source`. Session get reads the last ten eligible rows. Message offsets count backwards before redaction; results appear in chronological order. Some pages may be empty. Only filtered user/assistant excerpts are returned, not thinking, attachments or tool calls.
- `--max-tokens` on context or prompt is a conservative **UTF-8 byte budget**, not model-specific tokenization. It drops whole trailing items, never slices JSON. A reduced context has `limited: true` and an empty cursor. Retry without a budget for a complete snapshot. A budget too small for a useful response fails.

## Handoff and automation · 自动开场与增量接力

For a client supporting SessionStart, configure `memodock hook` in a trusted project. Send a single JSON event with `hook_event_name` set to `SessionStart` and `cwd` equal to the selected absolute directory. Read `hookSpecificOutput.additionalContext`. A mismatched directory is rejected. For a shell-based client, pipe `memodock prompt` to its context input, never to a command interpreter. The bundled [recall skill](../packages/desktop/viva/backend/recall-skill.md) describes the CLI workflow.

When moving between clients, start with `memodock context`. Keep the snapshot and cursor together in private client state. For subsequent turns:

```powershell
$snapshot = (memodock context | ConvertFrom-Json).data
if ($snapshot.cursor) {
    $delta = (memodock changes $snapshot.cursor | ConvertFrom-Json).data
}
```

Remove `removed` IDs before merging `items` by ID. Replace the goal (including null), counts and cursor. When switching projects, losing state or receiving a stale cursor, start over with `context`.

To suggest a memory only after checking its source, feed one JSON object to `memodock memory propose --stdin`. Replace the example ID and zero-based message sequence with a real result from that project:

```json
{"conversationId":"EXAMPLE_ID","seq":0,"kind":"decision","summary":"Keep search offline."}
```

This is the only write command. It uses the existing project proposal contract: `pending` is **not** confirmed memory. Review it in the desktop app. Do not put sensitive content into proposals or shared logs.
