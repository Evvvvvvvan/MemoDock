# MemoDock MCP

[English guide](guide.md) · [中文指南](guide.zh-CN.md) · [接入步骤](#接入步骤) · [Tools / 工具](#tools)

## Project connections · 项目接入

[Project context](project-context.md) explains the six tools available through Project Stdio or a project key. Start with `get_project_context`. Reconnect when switching folders. Use the [SDK example](examples/project-handoff.mjs) for independent consumers.

[项目上下文](project-context.md#中文上手)介绍项目Stdio、HTTP项目密钥和6个限定范围的工具。先用`get_project_context`读取资料，换项目时重新连接。下文的10个工具和配置示例适用于原有全库连接。

## Connect a client

MCP lets a trusted AI client look up old messages or confirmed project memory without copying a draft. A client with access to the server can also search the **whole archive**. Choosing a project or using a client-specific URL does not isolate access.

1. In MemoDock, open **Settings &amp; data → MCP clients → Clients**. Choose a client and transport. Use **Stdio** to let the client launch `MemoDock --stdio` without a desktop window. Use **Streamable HTTP** while the desktop app is running.
2. Choose whether to install the [`memodock-recall` skill](../packages/desktop/viva/backend/recall-skill.md). Preview the target paths, confirm the write and reload MCP in the client. MemoDock saves an existing configuration as a sibling `.bak` file before changing it.
3. Test the connection with `sync_and_stats` and `{"runSync":false}` to read statistics without starting sync. In **Test search**, choose **Recall excerpts** and run a query. Check **Recall log** for the returned excerpts and estimated token use.
4. To disconnect, select the client in the same panel and remove the MemoDock entry. Reload MCP in the client. You can keep the skill by disabling skill management.

**Strict pairing.** Browsers always need authentication for archive access. If you enable **Strict pairing** under **Settings &amp; data → Pairing &amp; security**, non-browser HTTP clients also need an `Authorization` header with the Bearer scheme or an `X-MemoDock-Token` header. Use the value from the local data directory’s `auth-token` file in the client's private settings. The six-digit browser pairing code is short-lived and cannot replace this token. Generated snippets omit credentials. Use Stdio if the client cannot store headers securely.

## 接入步骤

接入MCP后，AI客户端能直接查原来的讨论。比如可以问「用MemoDock召回上周在DeepSeek里讨论的PostgreSQL慢查询优化方案，接着继续改代码」。只接入你信任的客户端。指定项目和客户端地址都不能阻止对方用其他工具检索全库。

1. 打开桌面端「数据与设置 → MCP接入 → 客户端」，选择客户端和连接方式。用**Stdio**时，客户端会直接启动`MemoDock --stdio`，无需打开桌面窗口。用**Streamable HTTP**时，请保持桌面端运行。
2. 选择是否同时安装[`memodock-recall`技能](../packages/desktop/viva/backend/recall-skill.md)。点「预览并写入…」，核对路径后确认，在客户端重新加载MCP。已有配置在写入前会备份到同目录的`.bak`文件。
3. 用`{"runSync":false}`调用`sync_and_stats`，只看统计，不触发同步。在「检索试跑」选择「原文召回」，输入问题并点「试跑」，再到「取用记录」核对返回的原文和估算的Token用量。
4. 断开时选中客户端，点「移除配置…」，再让客户端重新加载MCP。想保留技能时，先关掉「同时管理 memodock-recall 技能」。

在「数据与设置 → 配对与安全」开启**严格配对**后，除浏览器外，本机的命令行和HTTP MCP客户端访问归档也要提供令牌。请在可信客户端的私有设置里填写采用Bearer方式的`Authorization`请求头，或用`X-MemoDock-Token`。令牌取自本机数据目录的`auth-token`文件。6位配对码只用于浏览器换取令牌。自动生成的配置不含令牌，切勿把令牌写入网址、共享配置或日志。无法安全设置请求头时，选Stdio。

## Clients

| Client | Target ID | Default configuration on macOS |
| --- | --- | --- |
| Antigravity | `antigravity` | `~/.gemini/config/mcp_config.json` |
| Codex | `codex` | `~/.codex/config.toml` |
| Claude Code | `claude_code` | `~/.claude.json` |
| Claude Desktop | `claude` | `~/Library/Application Support/Claude/claude_desktop_config.json` |
| Cursor | `cursor` | `~/.cursor/mcp.json` |
| DeepSeek Harness | `deepseek_harness` | `~/.dsh/cordis.patch.yml` |
| WorkBuddy | `workbuddy` | `~/.workbuddy/mcp.json` |
| ZCode | `zcode` | `~/.agents/mcp.json` |

## Manual configuration / 手动配置

Merge only the MemoDock entry. Use the actual address or executable path shown under **Settings &amp; data → MCP clients → Clients**. The examples use the default HTTP port and the standard macOS Applications folder.

只合并记忆坞的配置项，保留已有的其他配置。以下示例使用默认端口和macOS的应用程序目录，实际地址和程序路径以「数据与设置 → MCP接入 → 客户端」显示的内容为准。

**Antigravity · Streamable HTTP**

```json
{
  "mcpServers": {
    "memodock": {
      "type": "http",
      "url": "http://127.0.0.1:43127/mcp/antigravity"
    }
  }
}
```

**Codex · Streamable HTTP**

```toml
[mcp_servers.memodock]
url = "http://127.0.0.1:43127/mcp/codex"
```

**Stdio · macOS**

```json
{
  "mcpServers": {
    "memodock": {
      "command": "/Applications/MemoDock.app/Contents/MacOS/MemoDock",
      "args": ["--stdio"]
    }
  }
}
```

If using a custom data directory, copy the generated Stdio entry including `env.MEMODOCK_DATA_DIR`. Regenerate it if you move the app or your old entry launches `node` or `Helpers/node`. The desktop executable can still recognize a legacy argument pointing to its own bundled `mcp/index.cjs`.

自定义数据目录时，请复制桌面端生成的完整Stdio配置，保留`env.MEMODOCK_DATA_DIR`。应用移动过，或旧配置通过`node`、`Helpers/node`启动时，请重新预览并写入。旧配置如果已通过记忆坞本身启动，且参数指向应用内的`mcp/index.cjs`，仍可转交内置Stdio服务。

## Tools

| Tool | Use | 用途 |
| --- | --- | --- |
| `read_project_memory` | Retrieve confirmed summaries and valid source locations by absolute project path. | 按项目绝对路径查已确认且出处仍有效的记忆。 |
| `propose_project_memory` | Suggest a summary with its source conversation and zero-based message number. | 引用会话ID和从零开始的消息序号提交候选，桌面确认后生效。 |
| `recall` | Return source excerpts across chats within an estimated token budget. | 在预算内取回多段对话的原文和出处。 |
| `list_conversations` | Browse chats by date and platform with a size limit. | 按时间、平台和返回大小浏览会话列表。 |
| `search_conversations` | Search full text across platforms, optionally syncing first. | 跨平台搜中英文原文，可先同步。 |
| `get_conversation` | Page through a chat with attachment paths and optional reasoning. | 分页读消息、附件路径和可选的思考过程。 |
| `list_recent_conversations` | List recent or starred chats. | 查看最近更新或已收藏的对话。 |
| `get_continuation_context` | Prepare a handoff draft for a chat. | 按会话生成续聊稿。 |
| `search_attachments` | Search filenames and MIME types. | 按文件名或类型找附件。 |
| `sync_and_stats` | Sync enabled sources and return statistics. Set `runSync` to `false` to skip sync. | 同步已启用的来源并返回统计，传`runSync: false`可跳过同步。 |

The `continue_from_memory` prompt accepts a query or conversation ID. The `memodock://stats` resource reports archive statistics. See the [MCP contract](../packages/desktop/viva/backend/mcp.json) for all parameters.

提示词`continue_from_memory`按关键词或会话ID生成续聊稿。资源`memodock://stats`提供归档统计。完整参数见[MCP接口定义](../packages/desktop/viva/backend/mcp.json)。

### Example / 检索示例

Use these arguments with `recall` to search for a slow PostgreSQL query in DeepSeek. To retrieve another page, reuse the returned `processId`. The default includes separate reasoning when available. The example excludes it.

下面的`recall`参数把范围限定在DeepSeek，按估算的Token预算返回原文。需要下一批时，带上上次返回的`processId`，跳过已取用的片段。默认会检索单独保存的思考过程，示例中关闭了这一项。

```json
{
  "query": "PostgreSQL slow query",
  "alternatives": ["PostgreSQL 慢查询", "EXPLAIN"],
  "platforms": ["deepseek"],
  "globalBudget": 2000,
  "includeThinking": false
}
```

## Developer CLI / 开发脚本

The optional [Node.js installer](../scripts/install-mcp.mjs) uses the TypeScript build for Stdio. For the packaged Go executable, open **Settings &amp; data → MCP clients → Clients**. The following commands only build, print or preview.

可选的Node.js脚本默认用TypeScript构建产物启动Stdio。使用桌面端内置的Go服务时，请在「数据与设置 → MCP接入 → 客户端」里配置。下面的命令只构建、打印或预览，不写客户端配置。

```sh
npm ci
npm run build:core
npm run build:mcp
node scripts/install-mcp.mjs --print
node scripts/install-mcp.mjs --target antigravity --transport http --dry-run
node scripts/install-mcp.mjs --uninstall --target antigravity --dry-run
```

Remove `--dry-run` to apply the selected change. Add `--no-skill` to leave the skill untouched. Keep preview output private because it can include existing client configuration.

要执行写入或移除，去掉对应命令的`--dry-run`。加`--no-skill`可保留技能目录原状。预览结果可能包含客户端已有配置，请勿公开。
