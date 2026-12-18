# 记忆坞使用指南

[返回首页](../README.zh-CN.md) · [English](guide.md) · [MCP配置和工具](mcp.md)

## 安装桌面预览版

用有仓库访问权限的账号登录GitHub，下载[macOS版（Apple芯片，macOS 14及以上）](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-viva-arm64.zip)或[Windows x64版](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-windows-x64.zip)。Mac版采用本机临时签名，未经Apple公证。Windows版未签名。

在下载目录里运行对应系统的命令，把结果和[SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/SHA256SUMS.txt)里同名文件的校验值对照。字母大小写可以忽略。校验值不一致时，请勿运行应用。

- macOS终端用`shasum -a 256 MemoDock-1.0.0-viva-arm64.zip`
- Windows PowerShell用`(Get-FileHash -Algorithm SHA256 -Path MemoDock-1.0.0-windows-x64.zip).Hash`

先退出正在运行的旧版，再解压ZIP，打开`MemoDock.app`或`MemoDock.exe`。Windows版要保留解压后的完整目录。目前只有Mac版支持直接导入Codex。

桌面端默认跟随系统首选语言。在「数据与设置」里可以固定使用简体中文或英文，重启后生效。

要把对话存进记忆坞，用「本地同步」「导入到记忆坞」或浏览器扩展。想换个AI继续聊，打开原对话，点「导入与续聊」。如果工作分散在几段对话里，用[项目接力](#项目接力)挑出要交接的内容。

## 本地来源

首次启动时，记忆坞默认开启本地来源的自动同步，每60秒检查一次。Mac上关掉窗口后，应用仍在菜单栏运行。退出应用后，桌面端的同步和HTTP服务才会停止。

打开「本地同步」，点工具名可以查看采集目录和最近一次检查结果。来源开关控制后台同步和「同步已启用来源」。即使关了开关，点该行的「同步」仍会单独读取一次。同步只读源文件，按修改时间和扫描缓存跳过没变的记录。

| 来源 | macOS默认位置 | 读取内容 |
| --- | --- | --- |
| Antigravity | `~/.gemini/antigravity/brain/` | 会话下的`.system_generated/logs/`。用`transcript_full.jsonl`补全`transcript.jsonl`，也能单独读完整日志。 |
| Codex | `~/.codex/sessions/` | JSONL中的对话和工作目录。过滤系统注入的指令，再次采集时跳过从记忆坞导入的那段历史。 |
| Claude Code | `~/.claude/projects/` | 对话、标题、思考过程和工作目录。跳过`agent-*`子代理日志。 |
| Gemini CLI | `~/.gemini/tmp/` | `session-*.json`里的对话、时间和模型名。 |
| Cursor | `~/Library/Application Support/Cursor/User/` | `workspaceStorage/`下各工作区和`globalStorage/`中的`state.vscdb`，包括`composerData`和`aichat.chatdata`。 |
| OpenCode | `~/.local/share/opencode/storage/` | `session/`中的JSON，支持单文件和拆分存储的会话。 |
| DeepSeek Harness | `~/.dsh/sessions/` | JSONL会话日志，包括带版本号的文件和多帧Zstd压缩日志。 |
| WorkBuddy | `~/.workbuddy/projects/` | Claude风格或按角色记录的JSONL。 |
| ZCode | `~/.zcode/cli/db/db.sqlite` | 本地数据库里的会话和消息。 |
| 千问办公 | `~/.qwenworkcn/`、`~/.qwen/` | JSON和JSONL格式的对话记录。 |
| Grok Bot | `~/.grokbot/exports/` | 只读你放在这里的导出文件，每个JSON一段对话，不从账号拉取历史。 |

Grok Bot支持两种结构。一种用`id`、`title`、`messages[{role,content}]`，另一种用`conversationId`、`responses[{sender,message}]`。如果有对话没同步进来，先看对应来源的检查结果。原工具还在写日志时，可以等写完再试。

## 导入文件

把文件拖到「导入到记忆坞」页面，或在页面里选择文件。ZIP和JSON会直接导入，Markdown和纯文本可以先预览再确认。

| 来源 | 可以导入的文件 |
| --- | --- |
| ChatGPT | 导出的ZIP或`conversations.json`。读取当前分支，ZIP中的图片可通过`image_asset_pointer`关联。 |
| Claude | 导出的ZIP或JSON。读取对话、可用的附件和单独记录的`thinking`块。 |
| DeepSeek | 导出的ZIP或JSON。读取当前分支，区分`THINK`和`RESPONSE`片段。 |
| Gemini | Google Takeout里的Gemini应用活动JSON，或含这份JSON的ZIP。能识别中英文活动前缀，处理表格和代码块。 |
| 记忆坞 | 对话ZIP或JSON。数据库快照在「数据与设置」里恢复。 |
| 本地文档 | 每次选一个UTF-8格式的`.md`或`.txt`文件，最大2 MiB。正文相同会跳过。导入后可以手动关联项目。 |

## 浏览器扩展

支持Chrome和Edge 116及以上版本。扩展跟随浏览器界面语言，提供简体中文和英文。切换语言不会翻译对话原文或导出文件。用Node.js 24在仓库根目录构建Manifest V3扩展。

```sh
npm ci
npm run build:extension
```

1. 打开`chrome://extensions`或`edge://extensions`，开启「开发者模式」，点「加载已解压的扩展程序」，选择`packages/extension/dist/`。
2. 在桌面端「数据与设置 → 配对与安全」点「生成配对码」，把6位数字填到扩展侧栏。配对码只能用一次，120秒后或连续输错5次后失效。
3. 在支持的网站打开对话。回复结束后，扩展会把页面能读到的内容同步到本机，也可点悬浮按钮立即同步。想把没打开过的历史对话一起导入，可以用网站提供的导出文件。
4. 在侧栏里搜索、阅读原文或查看图片。换个网页续聊时，点「复制续聊」或「填入当前AI输入框」。填入失败时，扩展会尝试复制到剪贴板。发送前请核对网页和正文。

| 网页AI | 扩展适配的页面 |
| --- | --- |
| ChatGPT | `chatgpt.com`、`chat.openai.com` |
| Claude | `claude.ai` |
| Gemini | `gemini.google.com` |
| DeepSeek | `chat.deepseek.com` |
| Kimi | `kimi.com`、`kimi.moonshot.cn`、`kimi.ai` |
| 豆包 | `doubao.com` |
| 通义千问 | `chat.qwen.ai`、`tongyi.aliyun.com`、`qianwen.aliyun.com` |
| 腾讯元宝 | `yuanbao.tencent.com` |
| Grok | `grok.com`、`x.com`上的Grok页面 |
| Perplexity | `perplexity.ai` |
| Google AI Studio | `aistudio.google.com` |
| Poe | `poe.com` |
| Coze（扣子） | `coze.cn`、`coze.com` |
| 智谱清言 | `chatglm.cn` |
| Google AI Mode | Google搜索中的AI模式和`google.com/aimode` |

正文、思考过程和图片能否收录取决于网页实际提供的内容和页面结构。桌面端断开时，扩展可以把待同步的内容暂存在浏览器里。各站点、图片域名和本地服务的权限范围见[扩展清单生成脚本](../packages/extension/build.mjs)。

## 搜索对话和附件

阅读时点「专注」可以隐藏列表，点「更多」可以改标题、管理标签和导出对话。查找和切换对话也可以用快捷键。

| 操作 | macOS | Windows |
| --- | --- | --- |
| 查对话和命令 | `⌘ K` | `Ctrl+K` |
| 查当前对话 | `⌘ F` | `Ctrl+F` |
| 返回对话列表 | `⌘ 1` | `Ctrl+1` |
| 同步已启用的来源 | `⌘ Shift S` | `Ctrl+Shift+S` |

在「附件」里输入**文件名或文件类型**，找到后点「查看原文」，就能看到当时说了什么。附件搜索不查PDF正文，也不识别截图里的字。日志中只提到路径时，记忆坞可能只存了文件名。

本地工具自动采集附件时，单个文件最大10 MiB，每条消息最多32个文件、合计32 MiB。详情页出现「选择同名文件…」时，可以手动补上同名、非空且不超过32 MiB的原件。已存的文件不会被覆盖。HTML附件只能另存，默认加`.bin`后缀。

## 继续一段对话

- **要保留整段问答**，打开[导入与续聊](../README.zh-CN.md#在antigravity停下换codex接着做)，选「导入会话」。用Codex和Claude Code时要核对目标项目目录。如果最先说话的是助手，请先确认是否将开场回复作为引用放在首问前。导入会话只带用户和助手的正文。在「续聊稿」里勾选的范围不影响整段导入。
- **只想给对方看几条消息**，切到「续聊稿」，选最近6条、12条、24条或自选消息。写下接下来的目标，决定是否隐藏页眉里的工作目录和原始链接。检查预览中有多少条被省略或截断。选定范围、目标和隐藏选项后再编辑，改动这些设置会重新生成预览并覆盖手写内容。点「复制并打开」后，在目标工具里粘贴。
- **Codex无法直接导入时**，可以用续聊稿。macOS版会在`/Applications`下的ChatGPT或Codex应用中查找兼容的可执行文件，启动禁止联网的本地服务，创建会话后再读回核对。如果提示回读不完整，请先在目标项目里确认有没有这条会话。
- **导出给DeepSeek Harness时**，记忆坞会把同一角色的相邻正文按原顺序合在一起。最后一个问题还没收到答复时，会保留未回复状态。保存ZIP后，在Harness的「设置 → 通用设置 → 数据管理 → 导入 DeepSeek 会话」选择文件和工作区。
- **Claude Code**的JSONL含目标项目路径。保存后点「复制命令」，核对生成的`claude --resume`命令，再到装有兼容版本的终端执行。

## 项目接力

1. 按完整目录选项目。带工作目录的会话自动归入对应项目。没有目录的网页对话和文档可点「关联对话」手动添加，解绑后原文仍在。
2. 点「最近问答」，或在阅读器里点「加入接力」。把消息标成「已决定」「已验证」「待验证」或「下一步」。新决定取代旧决定时，选「替代旧决定」。在「含历史」里仍能找到原来的出处。
3. 写清交接目标，核对「交接前检查」和最终预览。项目交接稿默认隐藏目录、链接、附件名和单独保存的思考过程。正文里仍可能有私人信息，复制前请检查。
4. 「记录进度」保存目标和最多40条原文的引用。恢复进度时沿用当前标记，跳过失效内容，不恢复旧版正文和手写稿。「上次之后」显示新收录的消息和标记变化。「复盘」只汇总当前筛选且已加载的内容。
5. 点「记住」或建议标签，对照原文确认摘要。「待审核」一次最多核对40条去重后的用户要求。MCP提交的候选单独列出，没有冲突的可以批量确认或忽略，冲突项要逐条核对。忘记摘要后，原对话仍会保留。

「记忆概览」里能看到项目来源、近七日活动和确认的经验规则、项目事实、操作步骤。操作步骤可以先预览，再存成本机技能文件，不会自动安装或执行。默认按关键词检索。想给某个项目启用语义检索，可查看[本机模型设置和检索对测](local-memory-search.md)。

## 备份与恢复

打开「数据与设置 → 数据与备份」，按要保留的内容选择备份方式。

| 文件 | 能保留什么 | 怎么恢复或查看 |
| --- | --- | --- |
| 数据库快照 | 数据库里的对话记录、项目关联、进度和确认过的记忆。附件原件单独存放。 | 点「新建快照」备份，从快照列表恢复。恢复前会自动生成一份`pre-restore-*`快照。 |
| 完整对话ZIP | 对话和已归档的附件文件，不含项目关联、进度和确认过的记忆。 | 点「导出完整 ZIP」保存。恢复时在「导入到记忆坞」选择ZIP。 |
| Markdown | 方便直接阅读的对话副本。 | 从阅读器导出，用文本编辑器打开。 |

默认数据目录是`~/.memodock/`，可以通过`MEMODOCK_DATA_DIR`指定其他位置。`memodock.db`存数据库，`attachments/`存附件，`backups/`存快照。配置、运行端口和本机令牌分别放在`config.json`、`runtime.json`和`auth-token`里。请勿公开这些文件。浏览器扩展也有独立的本地存储。

桌面端用Go后台和SQLite，开启WAL和FTS5。附件按SHA-256去重，快照用`VACUUM INTO`生成。搜索结果不全时，可以在设置中检查数据库、重建索引。数据库被占用时，请保留WAL文件。检测到损坏时，记忆坞会隔离损坏文件并尝试恢复可读记录。仍建议另存一份独立备份。

## 对话怎么存到本机

```mermaid
flowchart LR
    Logs["本地会话文件"] -->|只读| Service
    Files["导出包和文档"] -->|导入| Service
    Extension["浏览器扩展"] <-->|HTTP 和 SSE| Service
    Agent["MCP客户端"] <-->|Streamable HTTP| Service
    Agent <-->|Stdio| Process["MemoDock --stdio"]
    subgraph Desktop["桌面进程"]
        UI["Viva窗口"] <--> Service["Go后台"]
    end
    Service <--> Archive[("SQLite和附件")]
    Process <--> Archive
```

[桌面窗口](../packages/desktop/viva)和[本机服务](../packages/desktop/viva/backend)在同一进程里运行。Stdio会单独启动同一个可执行文件。[浏览器扩展](../packages/extension)通过`127.0.0.1`连接桌面端，默认从端口`43127`开始尝试。[TypeScript核心](../packages/core)和[Node.js MCP服务](../packages/mcp)用于开发和兼容性测试。具体命令见[构建与测试](../CONTRIBUTING.md)。
