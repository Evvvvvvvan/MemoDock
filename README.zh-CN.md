<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="34" height="34" alt=""> MemoDock 记忆坞
</h1>

<p align="center">
  <strong>跨AI搜索和迁移对话，让Agent共用本地记忆。</strong>
</p>

<p align="center">
  <sub><strong>15</strong>个AI网站 · <strong>12</strong>个本机来源 · 可导入<strong>11</strong>种客户端 · <strong>10</strong>个MCP工具</sub>
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.zip"><img src="docs/readme/macos.svg" width="156" height="46" alt="下载macOS版ZIP，6.47 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64-setup.exe"><img src="docs/readme/windows.svg" width="156" height="46" alt="下载Windows安装包，7.64 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-browser-extension.zip"><img src="docs/readme/extension.svg" width="156" height="46" alt="下载Chrome和Edge扩展，0.33 MiB"></a>
</p>

<p align="center">
  <a href="#快速开始">快速开始</a> ·
  <a href="#支持的平台">支持平台</a> ·
  <a href="#技术实现">技术实现</a> ·
  <a href="docs/guide.zh-CN.md">指南</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <a href="docs/readme/overview-zh.gif"><img src="docs/readme/overview-zh.gif" width="940" alt="记忆坞实机轮播，依次展示向Codex迁移会话、从附件回到原文、填入网页草稿、项目接力和已确认的记忆"></a>
</p>

<p align="center">
  <sub>高清原图 &nbsp; <a href="docs/images/handoff-zh.png">会话迁移</a> · <a href="docs/images/source-zh.png">原文定位</a> · <a href="docs/images/web-import-zh.png">网页续聊</a> · <a href="docs/images/project-zh.png">项目接力</a> · <a href="docs/images/memory-zh.png">长期记忆</a></sub>
</p>

## 为什么选择记忆坞

**一个搜索框，查遍已归档的对话。** 凭一句原话，就能同时查找ChatGPT、Claude和本机Agent的记录。只记得附件名也能回到当时那条消息。换了账号，已经归档的内容仍可离线查阅。

**把整段问答写进另一个客户端的历史列表。** 我们在Mac上把一段Antigravity会话导入Codex。重新打开，4轮共32条消息逐条吻合。又聊了一轮，记忆坞只同步了新增的两条。

**项目记忆能追溯到原文。** 你可以把散落在几段对话里的决定和经验存到同一个项目。Agent提交的建议经你确认才生效。原文有变或决定被替代后，旧摘要不再返回，原来的讨论仍可追溯。

**Go和Viva做的轻量桌面端。** 程序内置全文索引和MCP服务，Mac版ZIP仅6.47 MiB。归档和搜索无需注册记忆坞账号、配置API密钥或安装模型。

## 快速开始

| 平台 | 下载v0.0.16 | 其他格式 |
| --- | --- | --- |
| macOS 14+ · Apple芯片 | [应用ZIP · 6.47 MiB](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.dmg) |
| Windows x64 | [安装包 · 7.64 MiB](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64-setup.exe) | [单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.exe) · [便携ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.zip) |
| Chrome / Edge 116+ | [浏览器扩展](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-browser-extension.zip) | [安装与配对](docs/guide.zh-CN.md#浏览器扩展) |

上表列的是下载大小。Mac版采用临时签名，未经Apple公证，Windows版未签名。打开前请按[安装指南](docs/guide.zh-CN.md#安装桌面应用)核对[SHA-256](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/SHA256SUMS.txt)。

1. **打开桌面端。** 首次启动会自动同步支持的本机历史。在「本地同步」里可以逐个开关来源。只用本机工具的话，到这里就可以搜索了。
2. **接入网页AI。** 解压扩展，在浏览器的扩展管理页开启开发者模式，加载解压后的目录。在桌面端「数据与设置 → 配对与安全」生成6位配对码，填到扩展侧栏。打开网页对话，回复结束后扩展就会收录页面上可读的消息。
3. **找回原文。** 按 `⌘ K` 或 `Ctrl+K` 搜一句话或一个文件名。打开结果，点「导入与续聊」就能选择下一个AI。

要批量导入旧对话，可以把ChatGPT、Claude、DeepSeek的导出包，或Google Takeout里的Gemini活动记录拖进「导入到记忆坞」。[查看文件格式](docs/guide.zh-CN.md#导入文件)

<details>
<summary>查看本机同步和文件导入界面</summary>

[![从桌面端选择本机来源或导入平台导出包](docs/images/archive-zh.png)](docs/images/archive-zh.png)

</details>

## 核心功能

### 跨平台搜索

对话、笔记和附件共用一个搜索入口。按平台或收藏筛选，在长对话里用 `⌘ F` 或 `Ctrl+F` 查找。附件可按文件名、类型或所属对话查找，点「查看原文」就能读到文件前后的讨论。

<details>
<summary>查看附件列表和原文定位</summary>

[![在附件列表中搜索route-test.txt](docs/images/attachment-zh.png)](docs/images/attachment-zh.png)

[![阅读器定位到原对话中的第3条消息](docs/images/source-zh.png)](docs/images/source-zh.png)

</details>

- **阅读与整理**　标签、收藏、专注阅读、阅读位置恢复、离线公式排版，支持导出Markdown。
- **个人资料库**　Markdown和纯文本笔记也能导入，与网页对话和本机记录一起搜索。附件检索只查文件信息，不读图片文字或PDF正文。

<a name="在antigravity停下换codex接着做"></a>

### 原生会话迁移

在「导入与续聊 → 导入会话」选择目标客户端，核对工作目录和正文。记忆坞按目标格式写入用户提问和助手回复。随后可以按会话编号恢复、按标题查找，或直接在目标应用里打开。

<details>
<summary>查看迁移过程 · 从记忆坞写入，在Hermes打开</summary>

**在记忆坞确认导入。**

[![在记忆坞将问答导入Hermes，导入完成后打开会话或复制恢复命令](docs/images/hermes-import-zh.png)](docs/images/hermes-import-zh.png)

**在Hermes打开这段会话。**

[![Hermes客户端中的对话历史和输入框](docs/images/hermes-chat-zh.png)](docs/images/hermes-chat-zh.png)

</details>

**导入Codex后，记忆坞会读回历史，逐条核对。** 再次导入同一段对话时，如果项目目录和遮盖后的正文都一致，可以复用原会话。

迁移只带问答正文。附件、工具执行记录、代码改动和权限留在原处。导入会写入目标客户端的历史库，请先备份。客户端版本、账号和工作区会影响恢复方式。[查看各端要求](docs/guide.zh-CN.md#导入会话)

<details>
<summary>只想带几条消息，或换个网页继续聊？</summary>

- **自选消息**　在「续聊稿」里勾选需要的消息，编辑预览，再复制到任意AI。
- **填入网页**　「导入会话」通过已配对的扩展把整段问答填入网页，不沿用续聊稿的选区。你决定是否发送，网站在填入时就可能读到内容。

[![自选部分问答写成可编辑的续聊稿](docs/images/draft-zh.png)](docs/images/draft-zh.png)

</details>

### 项目记忆

个人研究笔记、团队决策和操作经验都能按项目整理。带工作目录的会话自动归到对应项目，网页讨论和文档可以手动关联。每条摘要都能追溯到原对话。

[![把来自多个Agent的原文整理为带出处的交接稿](docs/images/project-zh.png)](docs/images/project-zh.png)

| 留下什么 | 以后怎么用 |
| --- | --- |
| 项目事实、经验规则 | 核对出处后存入项目记忆。接入的Agent可查询同一份摘要。 |
| 操作步骤 | 把验证过的做法保存为本机Skill文件，预览后自行安装。 |
| 已决定、已验证、待验证、下一步 | 生成带出处的交接稿，让同事看清哪些已有结论，哪些还得查。旧决定被替代后，仍能在历史里查看。 |

[项目接力指南](docs/guide.zh-CN.md#项目接力) · [本机语义检索与测试结果](docs/local-memory-search.md)

## 支持的平台

### 15个AI网站

<p>
  <img src="packages/shared/platforms/chatgpt.png" alt="ChatGPT" title="ChatGPT" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/claude.png" alt="Claude" title="Claude" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/gemini.png" alt="Gemini" title="Gemini" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/deepseek.svg" alt="DeepSeek" title="DeepSeek" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/kimi.png" alt="Kimi" title="Kimi" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/doubao.png" alt="豆包" title="豆包" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/qwen.png" alt="通义千问" title="通义千问" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/yuanbao.png" alt="腾讯元宝" title="腾讯元宝" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/grok.png" alt="Grok" title="Grok" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/perplexity.ico" alt="Perplexity" title="Perplexity" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/aistudio.png" alt="Google AI Studio" title="Google AI Studio" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/poe.svg" alt="Poe" title="Poe" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/coze.png" alt="Coze" title="Coze" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/chatglm.ico" alt="智谱清言" title="智谱清言" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/google_ai_mode.png" alt="Google AI Mode" title="Google AI Mode" width="26" height="26">
</p>

ChatGPT、Claude、Gemini、DeepSeek、Kimi、豆包、通义千问、腾讯元宝、Grok、Perplexity、Google AI Studio、Poe、Coze、智谱清言、Google AI Mode。

扩展收录已打开页面里能读取的内容。未打开的历史可用平台导出包补充。网页续聊只填草稿，不会在云端重建逐条历史。[网站与域名](docs/guide.zh-CN.md#浏览器扩展)

### 12个本机来源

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
  <img src="packages/shared/platforms/qwen_work.png" alt="千问办公" title="千问办公" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/antigravity.png" alt="Antigravity" title="Antigravity" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/grok_bot.png" alt="Grok Bot" title="Grok Bot" width="26" height="26">
</p>

Codex、Claude Code、Gemini CLI、Cursor、OpenCode、DeepSeek Harness、Hermes、WorkBuddy、ZCode、千问办公、Antigravity、Grok Bot。

其中11种支持写入本机会话。Antigravity写入为实验功能。Grok Bot只读取指定目录的导出文件，续聊时只填草稿。[同步目录](docs/guide.zh-CN.md#本地来源) · [导入与恢复](docs/guide.zh-CN.md#导入会话)

## MCP接入

记忆坞内置MCP Server，提供[10个工具](docs/mcp.md#tools)。在「MCP接入」选择客户端，预览配置并确认写入，然后在客户端重新加载MCP。用Stdio可以按需启动服务，使用本机Streamable HTTP时请保持桌面端运行。

| Agent要做的事 | 工具 | 返回或写入的内容 |
| --- | --- | --- |
| 查项目记忆 | `read_project_memory` | 按项目完整路径读取已确认且出处仍有效的摘要。 |
| 核对原话 | `recall` | 按估算的Token预算取回原文片段和出处。沿用同一个 `processId` 可跳过已读片段。 |
| 提交新经验 | `propose_project_memory` | 附上来源会话和消息序号，等你在桌面端确认。 |

**只接入可信客户端。** 项目筛选只限定当前查询。其他MCP工具仍可检索全库，客户端也可能把取到的内容发送给模型。

[连接步骤](docs/mcp.md#接入步骤) · [客户端配置](docs/mcp.md#clients) · [接口定义](packages/desktop/viva/backend/mcp.json)

## 技术实现

**内存占用。** 在一台Mac上测试v0.0.13时，本地归档中有252段对话、11,852条消息和206条附件记录。用系统进程接口采样21次，物理内存占用的中位数约为111 MiB。这个数字只反映当时的负载。

| 组件 | 实现与取舍 |
| --- | --- |
| [Go + Viva](packages/desktop/viva/go.mod) | 桌面界面和本地服务在同一进程运行，不依赖Electron或Node.js。 |
| [SQLite + FTS5](docs/guide.zh-CN.md#对话怎么存到本机) | WAL允许同步写入时继续查原文。附件按SHA-256去重，相同文件只存一份。 |
| [增量同步](packages/desktop/viva/backend/collect_codex.go) | 根据修改时间和扫描缓存跳过未变的记录。大型Codex日志逐行解析，避免整份读入内存。 |
| [长列表](packages/desktop/viva/list_viewport.go) | 对话和附件列表只加载视口附近的内容，滚动时按需更新。 |
| [离线检索](docs/local-memory-search.md) | 默认使用关键词。可为单个项目启用本机向量模型重排结果，模型超时或不可用时回退到关键词。 |

<details>
<summary>从源码运行</summary>

在Apple芯片的Mac上安装Go 1.26+、Python 3.9+和Xcode命令行工具。在仓库根目录执行以下命令。

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

开发版也会同步本机历史。测试时建议用没有个人记录的独立系统账号。单独构建浏览器扩展需要Node.js 24。

[开发与测试](CONTRIBUTING.md) · [Windows构建](docs/windows-build.md)

</details>

## 数据与备份

归档默认保存在用户目录的 `.memodock` 文件夹。换电脑时，在「数据与设置 → 数据与备份」里同时保存**数据库快照**和**完整对话ZIP**。快照保留项目关联、进度和已确认的记忆，ZIP带上已归档的附件原件。

[备份与恢复](docs/guide.zh-CN.md#备份与恢复) · [版本记录](CHANGELOG.md) · [报告安全问题](SECURITY.md) · [反馈问题](https://github.com/Evvvvvvvan/MemoDock/issues)

## 社区与许可证

**社区友链** · [LINUX DO](https://linux.do/)

记忆坞的自有代码采用[Apache License 2.0](LICENSE)。[KaTeX](packages/desktop/assets/math/LICENSE)和[Go Zstandard解码器](packages/desktop/viva/backend/internal/zstd/LICENSE)沿用各自的许可证。[平台图标和商标](packages/shared/README.md)归各自权利人所有。详见[版权声明](NOTICE)。
