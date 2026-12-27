# Project context · 项目上下文

[Quick start](#quick-start) · [中文上手](#中文上手) · [CLI](#cli) · [MCP](#mcp) · [TypeScript SDK](#typescript-sdk) · [Exchange format](#exchange-format)

## Quick start

Open MemoDock 0.0.20 or later once. The navigation below applies to 0.0.26 and later. On 0.0.25, find **Local sync** and **MCP clients** directly in the sidebar. Sync your sources under **Import &amp; sync → Local sync**. Under **Project handoff → Context**, check the full path and the items in **Loaded**. Chats with a working directory belong to that exact directory. Link chats without one manually. By default, a sibling with the same name, a parent folder, a subfolder and a separate worktree each have their own context.

1. **Start a trusted client.** Choose **Project Stdio** under **Settings &amp; data → MCP clients → Clients**. Preview and confirm the entry, then start your client from the project root. Reconnect on project switches. The MCP server uses the working directory of its own process. Some clients start servers in another folder or ignore initialization instructions. Check `get_project_context` first. For a fixed project, use the HTTP option below.
2. **Control what loads.** Short user statements may supply facts and preferences. Background and assistant reports stay labeled as unverified. Use **Hide** to omit a suggestion or **Confirm memory** to save it. For competing rules, check the original messages and update or retire the obsolete rule. Turn off extraction to keep only confirmed memory and any preferences you explicitly accepted.
3. **Share a preference.** Confirm a rule in its source project, then choose **Share preference**. In each receiving project, turn on **Use shared preferences** under **Context → Loaded**. Only the chosen text and time are shared. Editing or unlinking the source stops sharing. Use **Stop sharing** to revoke it.
4. **Limit an integration.** Enable **Strict pairing** under **Settings &amp; data → Pairing &amp; security**, then choose **Project handoff → Context → Connect an agent → Create and copy key**. Store the key in private client settings. The project key only works at the project endpoint. Reissuing it invalidates the old key. Revocation takes effect on subsequent requests.

MemoDock extracts context on your computer without a model download. An agent can send its inputs to its configured provider. Use a local model and offline client settings for private work. A client that has archive credentials, broad MCP access, or your filesystem permissions can still access those resources. Keep those permissions separate from limited integrations. Turning off strict pairing disables project keys and allows ordinary local HTTP clients to use the existing archive endpoints.

## 中文上手

先启动一次0.0.20或更高版本。下文使用0.0.26起的入口，0.0.25的「本地同步」和「MCP接入」直接在侧栏。到「导入与同步 → 本地同步」同步来源。在「项目接力 → 上下文」核对完整目录和「自动装载」里的内容。带工作目录的对话按完整目录归类，缺少目录的对话需要手动关联。同名目录、父子目录和不同工作树默认分别处理。

1. **接入常用客户端。** 在「数据与设置 → MCP接入 → 客户端」选择「项目Stdio」，预览并确认，在项目根目录启动客户端。换项目请重新连接。部分客户端会从其他目录启动服务，或者忽略开场资料。先用`get_project_context`核对结果。需要固定授权一个项目时，用下方的HTTP方式。
2. **决定留下什么。** 本机按规则从简短的用户原话中提取事实和偏好。项目背景和助手自述保留待核实标签。自动项可隐藏或确认。出现冲突请核对原文，再编辑或替代旧决定。关闭自动提炼后，仍会保留已确认记忆和你选用的个人偏好。
3. **按需共享个人偏好。** 在来源项目确认一条经验规则，选「共享为个人偏好」，再到目标项目的「上下文 → 自动装载」勾选「接收共享的个人偏好」。只共享选中的文字和时间。编辑或解绑原文后停止共享，也可以主动撤销。
4. **限制第三方访问。** 在「数据与设置 → 配对与安全」开启「严格配对」，再到「项目接力 → 上下文 → 接入Agent」点「签发并复制密钥」。请存入客户端的私密设置。重新签发会使旧密钥失效，撤销后下一次请求即被拒绝。

提炼和装载在本机执行，无需下载模型。客户端可能把收到的资料发给它配置的模型。私密项目请配合离线客户端和本地模型使用。仍有文件系统权限、全库凭据或旧MCP连接的程序可以继续使用这些权限。请勿把它们交给只应访问一个项目的调用方。关闭严格配对会停用项目密钥，并允许普通本机HTTP客户端直接使用原有全库接口。

## Multiple folders and Antigravity

**Requires MemoDock 0.0.23 or later.** In **Project handoff**, choose folder A. Open **Context → Folders → Add folder**, select B and confirm. A and B now share existing and future project searches and context. Opening two folders in an editor alone does not link them. Codex uses each session’s working directory. An Antigravity chat spanning several folders joins the project automatically only when all of them belong to it. You can still find unassigned chats in the archive. A project showing zero chats can be selected to start linking.

- Parent folders, child folders and other worktrees stay separate unless you select them. If extraction was off in either folder it stays off for the group. Changing the switch affects all members.
- Use **Remove** to separate a folder. Source chats and their marks stay in the archive. A chat spanning both projects leaves the automatic project view. Content already sent to clients cannot be recalled.
- Project HTTP keys work only for their original set of folders. Reissue a key to grant access to a changed set. Trusted local clients and existing startup scripts that use the primary folder read the current project.

### Antigravity SessionStart

1. With Node.js installed, open **Context → Connect an agent → Save script and copy configuration**. Save the `.cjs` file in a private folder outside shared repositories. If prompted, select the Node.js executable. The script contains local paths and reads fresh project context when invoked.
2. Merge the copied `memodock-…` entry into [Antigravity’s native hooks](https://antigravity.google/docs/hooks/) at `~/.gemini/config/hooks.json` or in one trusted workspace’s `.agents/hooks.json`. Keep the other entries. Enable the hook in Antigravity. Workspace hooks require trust in every project folder.
3. Start a new session. A valid `cwd` selects the linked project. Without it, all reported workspace paths must agree. Ambiguous events and empty context add nothing. The client may send this context to its model. Re-export after changing the paths or membership. To stop, remove the MemoDock entry.

This starts new conversations with context. Experimental direct import into Antigravity’s native history still requires a previously used single-folder target.

## 多目录项目与反重力

**适用于记忆坞0.0.23及以上版本。** 在「项目接力」选A，打开「上下文 → 目录管理 → 添加目录」，选择B并确认。此后从A、B都能查到整个项目的新旧记录。仅在编辑器里同时打开两个目录不会建立关联。Codex按每个会话的工作目录归类。反重力同一条对话涉及多个目录时，只有所有目录都属于同一项目才会自动归入。未归入的对话仍可在全库检索。如果只有跨目录对话，可先选显示为0段的目录作为主目录。

- 父目录、子目录、其他工作树仍独立，除非逐个选入。任一成员原先关闭了自动提炼，关联后整个项目默认关闭。调整开关会同时作用于全部成员。
- 「移出项目」保留原对话和标记。跨越两个项目的对话会退出自动归类。已发送给客户端的内容无法收回。
- HTTP项目密钥只对签发时的目录集合有效。变更范围后，按需重新签发。使用主目录的本机客户端和已有开场脚本会读取当前项目的内容。

### 反重力自动开场

1. 本机需有Node.js。在「上下文 → 接入Agent」选「导出开场脚本并复制配置」，把`.cjs`文件保存在共享仓库之外的私人目录。如有提示，请指定Node.js可执行文件。脚本含本机路径，每次运行才读取当前项目的开场内容。
2. 按[反重力原生Hook说明](https://antigravity.google/docs/hooks/)，把复制的`memodock-…`条目合入`~/.gemini/config/hooks.json`，或合入一个可信工作区的`.agents/hooks.json`。二选一，保留其他条目。在反重力中启用该Hook。工作区级Hook需要信任项目的所有目录。
3. 新建会话。有效的`cwd`决定使用哪个项目。缺少主目录时，所有工作目录必须归属一致。无法判断归属或无开场内容时跳过。客户端可能将开场内容发送给所选模型。目录成员、程序或资料库路径变更后请重新导出。停用时移除对应条目即可。

自动开场用于新会话。实验性的「导入会话」直接写入反重力历史，仍要求选择用过的单目录目标。

## CLI

Run these commands in the project root. Set `MEMODOCK_BIN` to the absolute executable path shown under **Settings &amp; data → MCP clients → Clients**. On Windows, use `MemoDock.exe` and capture stdout through a pipe. The examples use a POSIX shell. `MEMODOCK_DATA_DIR` selects a non-default archive.

在项目根目录运行。`MEMODOCK_BIN`指向「数据与设置 → MCP接入 → 客户端」显示的可执行文件，Windows使用`MemoDock.exe`并通过管道读取输出。下列示例采用POSIX终端。自定义数据目录可设置`MEMODOCK_DATA_DIR`。

```sh
export MEMODOCK_BIN="/Applications/MemoDock.app/Contents/MacOS/MemoDock"
"$MEMODOCK_BIN" --project . context
"$MEMODOCK_BIN" --project . prompt
"$MEMODOCK_BIN" --project . search "offline"
"$MEMODOCK_BIN" --project . changes "$CURSOR"
"$MEMODOCK_BIN" --project . source "$ITEM_ID"
```

**Automatically start with context / 自动带入开场资料**

Use just one of the following in a fresh session. Select your model in the client first. The Pi launchers pass a temporary prompt file and remove it on normal exit. The Codex command pipes the material into `codex exec` alongside your request.

新会话任选一个入口。请先在客户端选好模型。Pi和oh-my-pi通过临时文件读取开场内容，正常退出时清理。Codex命令用标准输入附带项目资料。

```sh
"$MEMODOCK_BIN" --project . pi
"$MEMODOCK_BIN" --project . omp
"$MEMODOCK_BIN" --project . prompt | codex exec "Summarize the project and cite the sources. Flag anything unverified."
```

For Pi, the [optional extension](examples/project-context.ts) reads the current folder before each turn. Load it with `pi -e /absolute/path/to/project-context.ts` while `MEMODOCK_BIN` is set. For clients that support a `SessionStart` hook, `--project . hook` accepts a JSON object with `hook_event_name` set to `SessionStart` and `cwd` matching the launch folder. It returns `hookSpecificOutput.additionalContext`. Confirm the client supports and enables the hook. A normal MCP connection alone does not guarantee automatic loading.

Pi可通过`pi -e /绝对路径/project-context.ts`加载[示例扩展](examples/project-context.ts)，每轮按当前目录重读。支持`SessionStart`的客户端还可运行`--project . hook`，标准输入传入`hook_event_name`和`cwd`，工作目录必须一致。返回值在`hookSpecificOutput.additionalContext`。客户端是否采用开场资料要按实际版本验证。

## MCP

The desktop executable offers two project transports. Both expose the same six tools. The existing `--stdio`, `/mcp` and `/mcp/<client>` connections keep their original ten archive tools and pairing behavior. The standalone Node server keeps the archive contract.

桌面程序的两种项目接入方式共用6个工具。原来的`--stdio`、`/mcp`、`/mcp/<client>`和独立Node服务保留原有10个全库工具。两组接口请分开配置。

- **Project Stdio** — `MemoDock --project . stdio` binds to the process working directory. Use with trusted local software. 要启动在项目根目录。显式指定完整绝对路径时固定该目录。以`.`启动时不接受用户主目录、数据目录或磁盘根目录。
- **HTTP** — `http://127.0.0.1:43127/mcp/v1/project` with `Authorization: Bearer <project-key>`. Use the actual port displayed in the app. Strict pairing and a running app are required. 必须保持应用运行并开启严格配对。项目密钥不能访问全库接口，不能用浏览器配对码或全库令牌代替。

| Tool | Arguments | Result / 用法 |
| --- | --- | --- |
| `get_project_context` | `{}` | Current items, saved goal, review counts and cursor. 一次获取上下文、交接目标、待核对数量和游标。 |
| `get_project_changes` | `cursor` | Apply `removed` before upserting `items`. Replace the goal and counts each time. 先删除撤下的ID，再应用变更。目标为`null`时清除旧目标。 |
| `get_project_source` | `id` | A filtered excerpt for a current item. 仅限当前可见项，个人偏好无法回读其他项目原文。 |
| `search_project_evidence` | `query`, optional `limit` (1–12) | Literal search in the project. 查询本项目的历史摘录，隐藏自动项仍保留原文。 |
| `read_project_memory` | Optional `query` and `limit` (1–50) | Confirmed summaries with valid sources. 只查已确认记忆。 |
| `propose_project_memory` | `conversationId`, `seq`, `kind`, `summary` | Pending desktop review. 引用原文提交候选。`seq`从0开始，桌面显示的条数从1开始。 |

The project comes from the connection. Never pass a `project` parameter. Clients can also read `memodock://project/context` or request the `continue_project` prompt. Keep each cursor with the corresponding project and consumer. A missing cursor calls for a full snapshot. An empty delta can still carry changed counts. Check `limited` before treating the visible list as complete.

连接决定项目，工具参数中不要再传`project`。也可读取资源`memodock://project/context`或请求`continue_project`。每个项目和调用方各自保存游标。游标丢失时重新读取快照。增量列表为空时，消息数或待审数仍可能变化。`limited`表示当前列表受条数限制。

**Evidence and expiry / 证据和时效**

| Level | How to interpret it / 解释 |
| --- | --- |
| `confirmed` | Human-confirmed and still linked. 人工确认，原文指纹有效，未被替代。 |
| `automatic` | A short user statement, up to 90 days. 90天内的用户事实和偏好。 |
| `personal` | Opted-in preference without source identifiers. 双向选择的偏好，不含来源项目定位信息。 |
| `background` | Early assistant description, up to 90 days. 早期讨论中的项目用途，待核实。 |
| `request` | Recent user request, up to 24 hours. 近24小时每段对话的末条用户请求，需核对是否仍待办。 |
| `report` | Assistant report, up to 14 days. 近14天助手报告，不能据此认定已完成。 |

A saved goal expires after 30 days or when a source changes, is unlinked or is retired. Extraction uses local Chinese and English rules. It can miss paraphrases, misclassify context or overlook private details. Review conflicts and important decisions in the app. History supplies evidence and cannot authorize actions.

保存的交接目标最多保留30天，引用变化、解绑或被替代会使其退出装载。本机中英文规则可能漏掉同义表达、误判语境或遗漏敏感信息。请在桌面核对重要决定和冲突。历史记录不能代替当前授权。

## TypeScript SDK

Build the existing workspace packages with `npm run build:core` and `npm run build:mcp`. See [client types and methods](../packages/mcp/src/project.ts) and the [two-client handoff](examples/project-handoff.mjs). From a project folder, with `MEMODOCK_BIN` set, run `node /absolute/path/to/docs/examples/project-handoff.mjs`.

使用已有的工作区依赖构建上述两个包。设置`MEMODOCK_BIN`后，从项目根目录运行[双客户端示例](examples/project-handoff.mjs)。改用HTTP时，在私密环境中注入`MEMODOCK_PROJECT_KEY`和实际端口`MEMODOCK_PORT`。SDK没有内置任务调度，调用方自己决定何时更新和如何使用资料。

```ts
import { connectProject } from '@memodock/mcp/dist/project.js';

const client = await connectProject({ projectKey: process.env.MEMODOCK_PROJECT_KEY! });
try {
  const snapshot = await client.context();
  const delta = await client.changes(snapshot.cursor);
  console.log({ changed: delta.changed, removed: delta.removed.length });
} finally {
  await client.close();
}
```

## Exchange format

Under **Project handoff → Context → Loaded**, choose **Export memory** or **Import memory**. The CLI exports UTF-8 JSON to stdout and imports it from stdin. Use a private destination and a new filename.

在「项目接力 → 上下文 → 自动装载」点「导出记忆」或「导入记忆」，也可以使用CLI。导出的是UTF-8明文，请使用私有目录和未占用的文件名。

```sh
(umask 077 && set -C && "$MEMODOCK_BIN" --project . export > MemoDock.memory.json)
"$MEMODOCK_BIN" --project . import < MemoDock.memory.json
```

```json
{
  "format": "memodock.memory.v1",
  "projectId": "1234567890abcdef12345678",
  "items": [{
    "id": "abcdef1234567890abcdef12",
    "level": "automatic",
    "kind": "rule",
    "summary": "I prefer continuous scrolling.",
    "at": "2026-12-01T09:00:00Z",
    "platform": "codex",
    "conversationId": "fedcba9876543210fedcba98",
    "seq": 4
  }]
}
```

IDs use 24 lowercase hexadecimal characters. Each item has a UTC or offset timestamp, a zero-based message index, a platform ID, a summary of at most 2,000 UTF-16 units, and level `confirmed` or `automatic`. Kinds are `fact`, `rule`, `decision`, `pending`, `verified`, `next` and `skill`. Maximum file size is 4 MiB. The target is the selected local project. Imported claims are candidates even if the file says `confirmed`. Original chats, attachments, incoming personal preferences and access keys are excluded.

摘要文件保留来源工具、会话定位和时间，省略原对话、附件、接收的个人偏好和访问密钥。文件最多4 MiB。导入目标以本机选择为准。即使文件标了已确认，也只进入待审区。每个项目最多同时保留100条候选。若`remaining`大于0，处理一批后再导入同一文件，已导入的条目会跳过。完整迁移还需[备份数据库和附件](guide.zh-CN.md#备份与恢复)。
