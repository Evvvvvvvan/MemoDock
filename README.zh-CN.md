<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="34" height="34" alt=""> MemoDock 记忆坞
</h1>

<p align="center">
  <strong>换个AI，聊天记录和记忆能跟着我走吗？</strong>
</p>

聊了30轮，换一家，我只想从第31轮接着聊。

> 按刚才定的第二个方案，算算要花多少钱。

就这么一句。麻烦在于，**「刚才」在另一家。**

所以我做了**记忆坞**，把散在各处的对话收在自己的电脑上。你可以[挑几句原话接着聊](#换个ai接着聊)，也可以[把整段问答搬进另一个客户端](#把整段对话搬进另一个客户端)。下次还用得上的经验，经你确认后存进[项目记忆](#我更想留下的是花时间教给ai的那些事)，接入的Agent都能查。

<p align="center">
  <strong>免费开源</strong> · 本地归档和搜索不用注册或配API Key
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-macos-arm64.zip"><img src="docs/readme/macos.svg" width="156" height="46" alt="下载macOS版ZIP，6.70 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64-setup.exe"><img src="docs/readme/windows.svg" width="156" height="46" alt="下载Windows安装包，7.87 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-browser-extension.zip"><img src="docs/readme/extension.svg" width="156" height="46" alt="下载Chrome和Edge扩展，0.33 MiB"></a>
  <a href="https://docs.qq.com/doc/DUFpJcFBHdWNkVm9G" title="记忆坞微信交流群，在腾讯文档查看进群二维码"><img src="docs/readme/wechat-zh.svg" width="156" height="46" alt="记忆坞微信交流群，在腾讯文档查看进群二维码"></a>
</p>

<p align="center">
  <a href="https://www.memodockai.com/">官网</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="#支持的平台">支持平台</a> ·
  <a href="#技术实现">技术实现</a> ·
  <a href="docs/guide.zh-CN.md">指南</a> ·
  <a href="README.md">English</a>
</p>

<p align="center">
  <a href="docs/readme/overview-zh.gif"><img src="docs/readme/overview-zh.gif" width="940" alt="记忆坞实机轮播，依次展示向Codex迁移会话、从附件回到原文、填入网页草稿、项目接力和已确认的记忆"></a>
</p>

<p align="center">
  桌面端基于<a href="https://github.com/vivaui/viva"><strong>Viva</strong></a>构建<br>
  <sub>高清原图 &nbsp; <a href="docs/images/handoff-zh.png">会话迁移</a> · <a href="docs/images/source-zh.png">原文定位</a> · <a href="docs/images/web-import-zh.png">网页续聊</a> · <a href="docs/images/project-zh.png">项目接力</a> · <a href="docs/images/memory-zh.png">长期记忆</a></sub>
</p>

<a name="核心功能"></a>

## 换个AI，接着聊

假设我和ChatGPT改了一下午活动方案，想找Claude算算预算。报价在第一轮，定稿在最后一轮。中间否掉的十几版，我一版也不想带过去。

我在记忆坞里只勾上报价和定稿，加上开头那句提问，复制给Claude。这回，Claude也知道「第二个方案」指的是哪一个了。

<details>
<summary>怎么只带走选中的几句？</summary>

打开原对话，选「导入与续聊 → 续聊稿 → 自选消息」。清空默认选项，勾选需要的问答，编辑预览，再点「复制续聊稿」。

[![选取部分问答，预览并编辑续聊稿](docs/images/draft-zh.png)](docs/images/draft-zh.png)

</details>

如果想把**整段问答**填到网页里，切到「导入会话 → 网页AI」。扩展会填入全文，不沿用选区，也不会自动发送。网站在填入时就可能读到正文。[查看网页续聊](docs/images/web-import-zh.png)

<a name="在antigravity停下换codex接着做"></a>
<a name="原生会话迁移"></a>

## 把整段对话搬进另一个客户端

开发记忆坞时，我的Antigravity额度用完了，项目才做到一半。换到Codex，代码还在同一个目录里。可哪条路试过、为什么放弃、下一步打算做什么，都留在了上一段对话里。

后来我用记忆坞把这段问答导进了Codex。**重开Codex，那段对话就在历史列表里。** 我在Mac上核对了4轮、32条消息，逐条都对得上。点进去又聊了一轮，记忆坞只同步了新增的一问一答。

记忆坞能按13种本机客户端各自的格式写入问答。导入后，可以直接打开、按标题查找，或用会话编号恢复，具体取决于目标客户端。

<details>
<summary>查看迁移过程 · 从记忆坞写入，在Hermes打开</summary>

在「导入与续聊 → 导入会话」选择目标客户端，核对项目目录和正文。导入Codex后，记忆坞会读回历史，逐条核对。再次导入同一段对话时，如果项目目录和遮盖后的正文都一致，可以复用原会话。

**在记忆坞确认导入。**

[![在记忆坞将问答导入Hermes，导入完成后打开会话或复制恢复命令](docs/images/hermes-import-zh.png)](docs/images/hermes-import-zh.png)

**在Hermes打开这段会话。**

[![Hermes客户端中的对话历史和输入框](docs/images/hermes-chat-zh.png)](docs/images/hermes-chat-zh.png)

</details>

**导入前请备份目标客户端的历史。** 迁移只带用户提问和助手回复。附件、工具执行记录、代码改动和权限留在原处。版本、账号和工作区会影响恢复方式。[查看各端要求](docs/guide.zh-CN.md#导入会话) · [用离线地图示例试一次](docs/guide.zh-CN.md#试用离线地图示例)

<a name="项目记忆"></a>

## 我更想留下的，是花时间教给AI的那些事

一份方案改了十几版，最后一版我肯定会存。可第三版为什么删掉那一段，第五版为什么换了思路，光看定稿，还能想起来吗？

拿[蓝染体验课的示例](docs/guide.zh-CN.md#试用日常对话)来说。ChatGPT里聊的是报名通知，Claude里聊的是候补安排。教室明明能坐80人，为什么只开放60个名额？

**因为手头只有60套材料。** 另外20套还没借到。下次换个AI改通知，我希望它也知道这个区别。

在「项目接力」里关联这两段对话。60个名额标成「已决定」，再借20套材料标成「待验证」。交接稿里都能看到，点一下出处就能回到当时那句话。

[![蓝染课的交接稿，把已决定的60个名额与待核实的20套材料分开](docs/images/decisions-zh.png)](docs/images/decisions-zh.png)

自己写东西时，我想把反复改过的写作要求留给下一次。项目交给同事时，我希望对方能看到我们试过哪些办法，又为什么放弃。

有工作目录的对话会自动按项目归类，网页对话和文档也能手动关联。每条记忆都能追溯到原文。

| 留下什么 | 下次怎么用 |
| --- | --- |
| 项目事实与经验规则 | 自动提炼简短的用户要求和偏好。重要决定、冲突和Agent提交的候选由你核对。 |
| 个人偏好 | 在来源项目选择共享，再到需要的项目开启接收。可以随时撤销。 |
| 操作步骤 | 把验证过的做法保存为本机Skill文件，预览后自行安装。 |
| 项目进度 | 在交接稿里分清已决定、已验证、待验证和下一步，每一条都能查到原文。 |

原话变了，或你用新决定替代了旧决定，旧摘要就退出项目记忆的查询结果。原来的讨论仍然可以查。

<details>
<summary>看一个开发项目怎样从三个Agent的对话里整理出交接稿</summary>

[![从Antigravity、Codex和Hermes的原文生成带出处的Atlas交接稿](docs/images/project-zh.png)](docs/images/project-zh.png)

</details>

[查看已确认的记忆](docs/images/kept-zh.png) · [项目接力指南](docs/guide.zh-CN.md#项目接力) · [本机语义检索与测试结果](docs/local-memory-search.md)

<a name="跨平台搜索"></a>

## 以前聊过的几百条记录，也能搬进来

忘了是在哪个AI问的？记得半句原话就能搜。要是只记得文件名，在「附件」里点「查看原文」，就能读到当时发文件前后的讨论。换了账号，存到本机的内容依然可以离线查看。

把ChatGPT、Claude、DeepSeek的导出包，或Google Takeout里的Gemini活动记录拖进「导入到记忆坞」。Markdown和纯文本笔记也可以一起收进来。[支持的格式](docs/guide.zh-CN.md#导入文件)

ChatGPT导出包超过200 MiB，或者里面有多份编号JSON？直接选原始ZIP，桌面端会按编号读取分片，并提取对话引用的附件。[大小限制和异常处理](docs/guide.zh-CN.md#导入文件)

想找在原工具里归档的对话，打开「筛选 → 来源归档状态」。怀疑同步少了几条，可以在「本地同步」展开对应工具，查看识别结果、未收录原因，再决定是否[单独重扫](docs/guide.zh-CN.md#本地来源)。

记忆坞会自动同步支持的本机工具里新增或有变动的对话。要收录网页对话，配对Chrome或Edge扩展，打开对应页面。扩展只能收录页面上能读取的消息。

<details>
<summary>查看附件列表和原文定位</summary>

[![在附件列表中搜索route-test.txt](docs/images/attachment-zh.png)](docs/images/attachment-zh.png)

[![阅读器定位到原对话中的第3条消息](docs/images/source-zh.png)](docs/images/source-zh.png)

</details>

可以按平台或收藏筛选，用标签整理，按 `⌘ F` 或 `Ctrl+F` 在长对话里查找。阅读器支持专注阅读、记住阅读位置、离线公式排版和导出Markdown。附件搜索只查文件信息，不读取图片文字或PDF正文。

<a name="为什么选择记忆坞"></a>

## 为什么做记忆坞

我喜欢把一家AI的答案拿给另一家看，问一句「你觉得哪里有问题？」结果开了好几个AI，来回传话、找原文、补背景的活，全落在了我自己身上。

AI厂商之间的竞争越激烈，对我们越有利。今天这家好用就用这家，明天另一家出了更好的模型，随时可以换。我希望写过的东西、做过的决定、好不容易摸索出来的办法，都留在自己手里。

**唯一不想跟着反复重来的，是自己过去花掉的时间。**

## 快速开始

[最新正式版](https://github.com/Evvvvvvvan/MemoDock/releases/latest) · [查看每版变化和操作步骤](CHANGELOG.md)。如果你正在阅读开发分支，表中的目标版本可能尚未发布。

| 平台 | 下载v0.0.23 | 其他格式 |
| --- | --- | --- |
| macOS 14+ · Apple芯片 | [应用ZIP · 6.70 MiB](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-macos-arm64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-macos-arm64.dmg) |
| Windows x64 | [安装包 · 7.87 MiB](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64-setup.exe) | [单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64.exe) · [便携ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64.zip) |
| Chrome / Edge 116+ | [浏览器扩展](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-browser-extension.zip) | [安装与配对](docs/guide.zh-CN.md#浏览器扩展) |

上表列的是下载大小。Mac版采用临时签名，未经Apple公证，Windows版未签名。打开前请按[安装指南](docs/guide.zh-CN.md#安装桌面应用)核对[SHA-256](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/SHA256SUMS.txt)。

1. **打开桌面端。** Mac用户请先把MemoDock拖到「应用程序」，从那里打开。[旧版提示更新失败？](docs/guide.zh-CN.md#在应用内升级) 首次启动会自动同步支持的本机历史。在「本地同步」里可以逐个开关来源。如果只想看示例，请使用没有个人历史的独立系统账号。
2. **按需配对浏览器扩展。** 解压扩展，在浏览器的扩展管理页开启开发者模式，加载解压后的目录。在桌面端「数据与设置 → 配对与安全」生成6位配对码，填到扩展侧栏。打开网页对话，回复结束后扩展就会收录页面上可读的消息。
3. **找回原文。** 按 `⌘ K` 或 `Ctrl+K` 搜一句话或一个文件名。打开结果，点「导入与续聊」就能选择下一个AI。

**用示例试一次。** 打开[5段示例对话](docs/examples/everyday-zh.json)，点GitHub文件页的 **Download raw file**。把JSON拖进「导入到记忆坞」，[搜「蓝染」](docs/images/found-zh.png)，就能同时找到ChatGPT里的报名通知和Claude里的候补安排。[跟着示例操作](docs/guide.zh-CN.md#试用日常对话)

<details>
<summary>查看本机同步和文件导入界面</summary>

[![从桌面端选择本机来源或导入平台导出包](docs/images/archive-zh.png)](docs/images/archive-zh.png)

</details>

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

### 15个本地Agent来源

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
  <img src="packages/shared/platforms/qwen_work.png" alt="千问办公" title="千问办公" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/antigravity.png" alt="Antigravity" title="Antigravity" width="26" height="26"> &nbsp;
  <img src="packages/shared/platforms/grok_bot.png" alt="Grok Bot" title="Grok Bot" width="26" height="26">
</p>

Codex、Claude Code、Gemini CLI、Cursor、OpenCode、DeepSeek Harness、Hermes、Pi CLI、oh-my-pi、Trae CN、WorkBuddy、ZCode、千问办公、Antigravity、Grok Bot。

**其中13种可以直接写入会话。** 比如把一段Codex对话带到[Pi CLI](docs/guide.zh-CN.md#pi-cli)或[oh-my-pi](docs/guide.zh-CN.md#oh-my-pi)，在终端运行复制出来的命令，就能从上次停下的地方接着聊。下次同步，新问答会追加到原来的分支。Antigravity写入为实验功能。

**另两种用草稿续聊。** [Trae CN](docs/guide.zh-CN.md#trae-cn)支持导入Markdown，也可自行开启本机钩子收录后续问答。续聊时复制草稿，在Trae CN中粘贴。Grok Bot只读取指定目录的导出文件，续聊时只填草稿。[同步目录](docs/guide.zh-CN.md#本地来源) · [导入与恢复](docs/guide.zh-CN.md#导入会话)

## Agent 命令行

**“昨天和 Claude Code 聊过支付模块重构，今天能让 Codex 接着做吗？”** 只要记忆坞已同步那段对话并将它归到当前项目，就不用再手动复制聊天记录。在「数据与设置 → 配对与安全」[启用随包 CLI](docs/agent-cli.md#install) 后，可信的本机 AI 可以在项目根目录先看上次的目标，再找当时的讨论：

```sh
memodock context --max-tokens 4096
memodock search "支付模块" --limit 5
```

找到相关对话后，AI 可以用搜索结果里的 `conversationId` 查看最近的消息，核对当时定了什么、哪些问题还没解决。[查看完整示例：从找回原话到提交记忆供审核](docs/agent-cli.md)。

## MCP接入

**换一个Agent继续。** 在「项目接力 → 上下文」看它能带走什么，再从项目根目录启动。项目Stdio和HTTP项目密钥提供6个工具，可以读取上下文、只取上次之后的变化、核对证据和提交候选。查看[开场命令、SDK与记忆交换格式](docs/project-context.md#中文上手)。

原有全库连接提供[10个工具](docs/mcp.md#tools)。在「MCP接入」选择客户端，预览配置并确认写入，然后在客户端重新加载MCP。用Stdio可以按需启动服务，使用本机Streamable HTTP时请保持桌面端运行。

| Agent要做的事 | 工具 | 返回或写入的内容 |
| --- | --- | --- |
| 查项目记忆 | `read_project_memory` | 按项目完整路径读取已确认且出处仍有效的摘要。 |
| 核对原话 | `recall` | 按估算的Token预算取回原文片段和出处。沿用同一个 `processId` 可跳过已读片段。 |
| 提交新经验 | `propose_project_memory` | 附上来源会话和消息序号，等你在桌面端确认。 |

**只接入可信客户端。** 使用全库连接时，项目筛选只限定当前查询。其他MCP工具仍可检索全库，客户端也可能把取到的内容发送给模型。

[连接步骤](docs/mcp.md#接入步骤) · [客户端配置](docs/mcp.md#clients) · [接口定义](packages/desktop/viva/backend/mcp.json)

## 技术实现

我希望记忆坞能一直开着，想查一句话时随手就能查。我用Go和[Viva](https://github.com/vivaui/viva)构建了桌面端。Mac版ZIP为6.70 MiB，Windows安装包为7.87 MiB。全文检索在本机运行，不用先下载模型。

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

**微信交流群** · [打开腾讯文档，用微信扫码进群](https://docs.qq.com/doc/DUFpJcFBHdWNkVm9G)

想把哪段对话从哪个工具搬到哪里？[告诉我你用的两个客户端和卡住的那一步](https://github.com/Evvvvvvvan/MemoDock/issues)。请用虚构示例复现，别贴私人聊天记录。

[社区行为准则](CODE_OF_CONDUCT.md#中文) · [中文贡献流程](CONTRIBUTING.md#中文贡献流程) · [私下报告漏洞](SECURITY.md#中文说明)

**社区友链** · [LINUX DO](https://linux.do/)

记忆坞的自有代码采用[Apache License 2.0](LICENSE)。[KaTeX](packages/desktop/assets/math/LICENSE)和[Go Zstandard解码器](packages/desktop/viva/backend/internal/zstd/LICENSE)沿用各自的许可证。[平台图标和商标](packages/shared/README.md)归各自权利人所有。详见[版权声明](NOTICE)。

## Star History

<a href="https://www.star-history.com/?repos=evvvvvvvan%2Fmemodock&type=date&legend=top-left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=evvvvvvvan/memodock&type=date&theme=dark&legend=top-left" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=evvvvvvvan/memodock&type=date&legend=top-left" />
    <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=evvvvvvvan/memodock&type=date&legend=top-left" />
  </picture>
</a>
