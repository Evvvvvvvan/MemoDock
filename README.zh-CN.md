<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="32" height="32" alt="">
  MemoDock
</h1>

<p align="center">
  <strong>换个AI接着做，不用从头讲一遍。</strong>
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.zip">Mac arm64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.exe">Windows x64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-browser-extension.zip">浏览器扩展</a><br>
  <a href="README.md">English</a> ·
  <a href="#从附件找回当时的对话">试用示例</a> ·
  <a href="docs/guide.zh-CN.md">使用指南</a> ·
  <a href="docs/mcp.md">MCP接入</a>
</p>

在Antigravity里修Bug，刚改到一半，额度用完了。换Codex打开项目，代码还在。可哪些办法试过了、哪一步还没测，都留在上一段对话里。

**记忆坞能把这段问答按顺序导入Codex、Claude Code或Hermes。** 搜一句原话或一个附件名，核对要带走的内容，在新会话里接着问。

对话和附件保存在本机。归档和搜索免费，离线可用，无需注册记忆坞账号或安装模型。

![从Antigravity带到Codex。导入前能看到目标目录、最后一轮问答、正文条数和不会一同导入的附件。](docs/images/handoff-zh.png)

- [找回原话](#从附件找回当时的对话) · 只记得一份测试说明的文件名？从附件跳回发送时的提问，看当时的回复。
- [换个AI续聊](#在antigravity停下换codex接着做) · 导入整段问答，或[只挑几条写成续聊稿](#只给下一个ai看几条消息)，删掉私有日志。
- [查项目决定](#过两周再回来分清哪些已决定哪些还没测) · 把几段对话里的决定和待办放在一起。接入MCP后，助手能查到你确认过的决定和出处。

[工具列表](#把整段对话交给哪个工具) · [导入](#把散落的对话收进记忆坞) · [技术细节](#本机检索和跨工具接力是怎么做的) · [安装](#下载安装) · [隐私](#数据存在哪儿谁能读到)

## 从附件找回当时的对话

做离线地图时，你给AI发过一份 `route-test.txt`，却想不起是哪次对话了。用Atlas示例试着找一次。

1. 打开[示例文件](docs/examples/atlas-zh.json)，点GitHub的 **Download raw file**，把下载的JSON拖进「导入到记忆坞」。
2. 在「附件」搜 `route-test.txt`，点「查看原文」。阅读区会停在第3条消息「恢复联网时能保留用户放大的位置吗？」
3. 往下读一条。助手说地图视角已经单独保存，下一步要模拟断网再重连。**有测试步骤，还没有测试结果。**

![从附件回到第3条消息。提问、测试文件和下一条回复在同一屏。](docs/images/source-zh.png)

样例是虚构的，不含代码或工作目录。只装记忆坞就能走完这三步，也能[试写续聊稿](docs/guide.zh-CN.md#试用离线地图示例)。首次启动会自动同步支持的本机历史。

<details>
<summary>只记得几个词，或者截图名是一长串随机字符？</summary>

按 `⌘ K`（Windows用 `Ctrl+K`），输「列车 路线」或文件名，选中结果后按回车。搜索也能识别 `++` 和 `C++`。再打开「快速命令」，刚才的搜索词还在。

![快速命令里搜route-test.txt，匹配文件名显示在Atlas标题下。](docs/images/commands-zh.png)

在「附件」里也能按对话标题和文件类型查找。截图名像 `codex-clipboard-…` 时，列表先显示对话标题，悬停可看原名。点「100%」查看预览图细节。返回列表时，筛选和滚动位置都还在。

![按对话标题找到文件后，可以看原文，也可以从详情另存已归档的文件。](docs/images/attachment-zh.png)

只有文件名的记录无法还原原件。搜索不会读取截图里的字或PDF正文。[查找和补全附件](docs/guide.zh-CN.md#搜索对话和附件)

</details>

## 在Antigravity停下，换Codex接着做

1. **找原对话。** 用上面的Atlas示例，或在「本地同步」里同步Antigravity，搜一句你还记得的话。
2. **选对项目。** 打开「导入与续聊 → 导入会话 → Codex」，核对「目标项目」。选你实际工作的目录。图里的 `/Projects/Atlas` 只是示例。
3. **看Codex会收到什么。** 点「核对正文」，从第一问看到最后一条回复。确认后点「返回导入 → 导入Codex」。记忆坞会读回历史核对，原对话还在。
4. **打开Codex会话。** 确认最后一问还在。如果手头有项目代码，可以把附件里的步骤写进下一条问题。

> 打开保存过的路线，断网，放大两次，再恢复联网。路线刷新后，地图中心和缩放级别有没有变化？把实测结果和没法验证的地方分开写。

**带过去的是问答正文。** 附件、单独保存的思考过程和工具记录留在归档里。代码和未提交的改动留在工作目录。「放大两次」只在附件里提过，所以这句要单独写给Codex。

<details>
<summary>展开看4条正文、遮盖范围和重复导入规则</summary>

![核对正文能看到最初的断网需求和最后一轮关于重连的问答。](docs/images/review-zh.png)

「最近对话摘录」只显示最后一轮的片段。「核对正文」每页最多8条，展示遮盖常见凭据后的全部非空问答。开场白来自助手时，需确认是否把它作为引用附在首问前。标题、路径、链接和日志里仍可能有敏感内容。要删改其中几句，请用续聊稿。

自动识别的目录会随原对话更新。手选目录后，本次导入沿用你的选择。来源、遮盖后的正文和项目目录都匹配时，Codex可复用已有会话。若提示回读不完整，先到目标项目里查找，以免重复导入。

Mac通过本机Codex的实验性协议导入。Windows需先在Codex里创建一条本地会话。[查看导入条件](docs/guide.zh-CN.md#导入会话) · [Windows版本说明](docs/windows-build.md#which-windows-build-do-you-have)

</details>

## 过两周再回来，分清哪些已决定，哪些还没测

在Antigravity里定方案，在Codex里改代码，在Hermes里写测试步骤。打开「项目接力」，选中工作目录，就能把同一目录下的三段对话放到一起。网页对话和没有目录的笔记也能手动关联。

下图给Atlas补了两段虚构对话。**交接稿有4条，已确认的记忆只有3条。** 我们记下了断网时显示哪条路线、刷新时要保留什么，以及测试步骤。第四条「真机重连会不会跳回起点」仍标着「待验证」。

![Atlas项目接力。左侧跨三个工具挑选原文，右侧按已决定、待验证、经验规则和操作步骤整理，每条都有出处。](docs/images/project-zh.png)

- **现在交给别人。** 勾选原话，写清目标，点「复制交接稿」。勾上「出处」，接手的人就知道每段摘录来自哪次对话、第几条消息。点「记录进度」，下次选「上次之后」就能看新增消息和标记变化。
- **以后还要用。** 点「记住」，核对原文再确认。原文变了、决定被替代，或你选择「忘记摘要」后，`read_project_memory` 不再返回旧摘要。原对话仍保留。

<details>
<summary>看这3条记忆，以及怎样让下一个助手查证原话</summary>

![记忆概览里只有已确认的决定、经验规则和操作步骤。每条都可以回到来源消息。](docs/images/memory-zh.png)

[接入可信的MCP客户端](docs/mcp.md)后，可以这样问。

> 用记忆坞的 `read_project_memory` 查当前项目确认过的离线地图要求，再用 `recall` 找到原话，标出来源和消息序号。有人实际测过重连吗？如果只找到测试计划，请注明。

助手可以用 `propose_project_memory` 引用原话、提交候选。你可以批量确认没有冲突的条目。有冲突时逐条核对。常用的测试步骤还可以先预览，再导出为本机技能文件，留给下次复用。

「记录进度」保存目标和最多40条原文的引用，手写稿请另存。项目筛选限定本次查询，接入的客户端仍可用其他MCP工具搜索整个归档。[项目接力操作说明](docs/guide.zh-CN.md#项目接力)

</details>

## 只给下一个AI看几条消息

如果只想请另一个AI补测试，就留给它最后一问一答。打开「导入与续聊 → 续聊稿」，选「自选消息 → 清空」，勾选第3、4条。把目标写成「补一条断网重连的回归测试」。编辑预览，检查要带走的内容，再点「复制续聊稿」。

**复制的是当前预览。** 即使重新全选，刚才改过的稿子也会保留。点「重新生成」并确认，新稿生成成功后才会替换它。回到「导入会话」，范围仍是全部4条问答。

<details>
<summary>看如何选消息、删日志和保留手写稿</summary>

![在续聊稿中勾选最后两条消息，写明测试目标，核对预览。](docs/images/draft-zh.png)

也能选最近6、12或24条。「隐藏页眉中的工作目录和原始链接」只处理页眉，正文里贴过的日志请自行删改。手动改过页眉，记忆坞无法安全隐藏时会暂停复制。

![所有消息都已勾选，已编辑的预览中仍然只有两条消息。](docs/images/preserved-zh.png)

同步或跳回同一对话看附件时，手写稿会保留。原文更新后需要重新勾选。切换对话或退出前请另存稿子。「复制并打开」会尝试打开目标应用或网页，仍需手动粘贴、发送。[遮盖和重新生成规则](docs/guide.zh-CN.md#续聊稿)

</details>

## 把整段对话交给哪个工具

「导入会话」列出12个本机工具。其中11个能按各自的格式写入问答，Antigravity的写入还在实验阶段。**Grok Bot和15个网页AI只能填入草稿**，由你检查、发送。网页从填入时起就可能读到内容，填入不会创建逐轮的云端历史。

**以Hermes为例。** 先在Hermes里用当前配置建一段会话。回到记忆坞选项目并导入，点「打开会话」就能按编号跳过去。也可以复制恢复命令。反过来，在「本地同步」里收录Hermes历史，就能搜到原话，交给Codex等其他工具。

<details>
<summary>实机示例 · 从记忆坞的导入结果，到Hermes里的最后一问</summary>

![在记忆坞里把Atlas问答导入Hermes，可复制标题、复制恢复命令、打开会话。](docs/images/hermes-import-zh.png)

这是Mac上的Hermes桌面端。上方是4条Atlas示例消息，输入框里的「请保留当前视角。」是验收时输入的草稿，没有发送。[配置和恢复方法](docs/guide.zh-CN.md#hermes)

![Hermes已经打开来自Antigravity的Atlas对话，最后一轮保留重连测试计划，下一问还在输入框里。](docs/images/hermes-chat-zh.png)

</details>

<details>
<summary>展开完整工具表，查导入条件和会话入口</summary>

| 目标 | 导入条件和会话入口 |
| --- | --- |
| Codex | 选项目，点「导入Codex」再点「打开Codex会话」。 |
| DeepSeek Harness | 先退出Harness，选项目，点「一键导入」。重新打开工作区，找标题以MemoDock开头的会话。可以跳过ZIP。 |
| Claude Code | 退出Claude再导入。到Claude的 **Code** 页找会话。显示「仅命令行」时用「复制恢复命令」。[查看条件](docs/guide.zh-CN.md#导入会话) |
| Hermes | 先在当前配置里用过一次。导入后点「打开会话」或复制恢复命令。 |
| Gemini CLI、OpenCode | 选原项目导入，复制恢复命令，在终端执行。命令带有目录和会话编号。 |
| Cursor | 先在Cursor打开过项目，退出后导入。点「打开项目」，在历史里查找复制的标题。 |
| WorkBuddy | 需要能唯一识别的本机账号和会话库。点「打开会话」，或用同一账号登录后按标题查找。 |
| ZCode | 先在项目里建一条对话。导入后点「打开项目」，登录客户端按标题查找。 |
| 千问办公 | 在同一项目和账号下查看。Flash引擎与命令行历史可能分开保存。 |
| Antigravity | 退出应用，选用过的单目录项目。仅兼容部分v1轨迹库。导入后打开应用，登录并查找。 |
| Grok Bot | 先登录并设置默认机器人。点「填入Grok Bot」，检查输入框内的草稿。 |
| 15个网页AI | [配对扩展](docs/guide.zh-CN.md#浏览器扩展)，点「填入网页」，在目标网站检查草稿。 |

![DeepSeek Harness导入界面。核对项目和问答后可直接导入。](docs/images/local-import-zh.png)

**「已写入本机」表示记忆坞核对过保存的问答。** 能否在客户端看到它，还取决于账号、工作区和版本。先用Atlas试一次。会话库或项目未就绪时，先在目标工具里建一条对话，再回记忆坞重新检查。要带到另一台电脑，Harness可另存ZIP，Claude Code可另存JSONL。

</details>

<details>
<summary>Claude的Code列表没刷新，或导入后只看到标题？</summary>

从菜单完全退出Claude再打开，检查同一账号和工作区的Code页。如果显示「仅命令行」，请用恢复命令。

![Claude运行时会提示如何刷新Code列表，仍可复制命令。](docs/images/claude-import-zh.png)

WorkBuddy没有跳转时，复制标题，在原账号的项目历史里查找。OpenCode或千问办公Flash能看到标题却打不开时，先在该项目里选好模型，再把原对话导入同一目录。正文核对通过后，记忆坞会补齐缺失的模型信息。[按工具排查](docs/guide.zh-CN.md#导入会话)

![WorkBuddy导入结果提供打开会话、复制标题和定位文件三个入口。](docs/images/workbuddy-import-zh.png)

</details>

<details>
<summary>把草稿填到Grok Bot、ChatGPT、Claude、Gemini等输入框</summary>

Grok Bot需要登录并设置默认机器人，最多填入1,000个字符。可以编辑短稿。要换到网站，请点「Grok网页」并再次确认。

![Grok Bot可以编辑短稿，也可以切换到网页。](docs/images/bot-draft-zh.png)

给默认浏览器[配对扩展](docs/guide.zh-CN.md#浏览器扩展)，选目标网站，点「填入网页」。让新标签页保持在前台，按网站要求登录或验证。扩展会等待空输入框并检查全文。如果没有收到确认，请先看网页里有没有草稿，避免重复粘贴。

![在15个网页目标中选中ChatGPT，确认填入前可检查正文。](docs/images/web-import-zh.png)

</details>

## 把散落的对话收进记忆坞

- **本机历史。** 第一次打开会自动同步[支持的来源](docs/guide.zh-CN.md#本地来源)。在「本地同步」选工具和间隔，或点「导入到记忆坞 → 立即同步」。Grok Bot只读放进指定目录的导出文件。
- **网页和旧账号。** 已配对的[Chrome或Edge扩展](docs/guide.zh-CN.md#浏览器扩展)能收录当前页面可读的消息。没打开过的旧对话，可以用ChatGPT、Claude、DeepSeek的导出包或Gemini的Google Takeout文件。
- **文档。** 把需求、会议记录或排查笔记保存为UTF-8的 `.md` 或 `.txt` 文件，每份最多2 MiB。预览后导入，再关联到项目。

<details>
<summary>看导入页、长对话阅读和导出方式</summary>

![导入到记忆坞。可以同步本地来源，也可以拖入对话包或笔记。](docs/images/archive-zh.png)

支持的ZIP和JSON会直接导入，也能导入记忆坞自己的对话包。[按来源查看文件格式](docs/guide.zh-CN.md#导入文件)

打开一段对话先看到最新消息，搜到原话就停在命中处。对话、消息和附件都能连续滚动，重启后回到上次阅读的位置。可以收藏、加标签、切到专注阅读，或把正在读的对话导出为Markdown。中英文界面可切换，两个平台都支持离线公式排版。

</details>

## 本机检索和跨工具接力是怎么做的

| 你能直接用到的功能 | 实现 |
| --- | --- |
| 下载后直接运行 | [Go和Viva](packages/desktop/viva/go.mod)负责桌面界面和本地服务。桌面版不依赖Node.js或Electron。Mac应用ZIP约6.5 MiB，Windows单文件EXE约17 MiB。 |
| 一边收录，一边查原文 | [SQLite的WAL和FTS5](docs/guide.zh-CN.md#对话怎么存到本机)支持并发读写和全文检索。相同内容的附件按SHA-256去重。对话和附件列表按[可见范围](packages/desktop/viva/list_viewport.go)取数据。 |
| 在另一个客户端继续 | [按目标格式转换](packages/desktop/viva/backend/session_import.go)问答，需要时登记会话索引。[Hermes](packages/desktop/viva/backend/hermes.go)还会核对当前配置，恢复命令带上会话编号。 |
| 长对话只取相关原文 | [MCP的10个工具](docs/mcp.md#tools)支持Stdio和本机Streamable HTTP。`recall` 按估算的Token预算返回带出处的片段，下一次带上同一个 `processId` 就能跳过已读片段。 |
| 离线查项目记忆 | 默认按关键词查。已有本地模型时，可[按项目启用语义检索](docs/local-memory-search.md)。模型不可用或超时会退回关键词检索。 |

## 下载安装

[MemoDock 0.0.12](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.12) 可直接下载，无需登录GitHub。按系统选一个文件即可。请跳过GitHub自动生成的 **Source code**，里面只有源码。

- **搭载Apple芯片的Mac，macOS 14及以上** · 解压[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.zip)，打开 `MemoDock.app`。也可以打开[DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.dmg)，把MemoDock拖到「应用程序」。
- **Windows x64** · 下载[单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.exe)，双击运行。想从开始菜单启动，可选[安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64-setup.exe)。也可下载[便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.zip)。

打开前请按[校验步骤](docs/guide.zh-CN.md#安装桌面应用)对照[SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/SHA256SUMS.txt)核对文件。Mac版采用临时签名，未经Apple公证。Windows程序均未签名。系统可能会拦截首次启动，请保持安全防护开启。

**升级。** 0.0.2起可在「数据与设置 → 常规」点「检查更新」。记忆坞会校验安装包并备份归档。新版启动检查失败时会尝试重开旧程序。0.0.1需手动安装。先另存未完成的稿子，Mac用户请把数据和备份放到应用包外。[升级和回退](docs/guide.zh-CN.md#在应用内升级)

## 数据存在哪儿，谁能读到

- **本机。** 对话、索引和附件默认保存在 `~/.memodock/`，Windows下是 `%USERPROFILE%\.memodock`。数据库快照保留项目关联、进度和记忆。完整对话ZIP带上已归档的附件原件。[备份时两份都留](docs/guide.zh-CN.md#备份与恢复)。
- **联网。** 补下载图片会访问图片来源站点。检查更新和下载会访问GitHub，不上传对话或附件。把问答交给其他工具后，你继续提问时，客户端可能把历史一起发给模型。即使还没发送，网页也可能读到已填的草稿。
- **接入权限。** 浏览器访问归档必须配对。开启「严格配对」后，其他本机HTTP客户端也要提供令牌。请只接入可信的MCP客户端。[查看权限和配置](docs/mcp.md#接入步骤)

## 从源码运行

在Apple芯片的Mac上安装Go 1.26或更高版本、Python 3.9或更高版本及Xcode命令行工具，到仓库根目录运行以下命令。桌面端无需Node.js。

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[使用指南](docs/guide.zh-CN.md) · [MCP配置和工具](docs/mcp.md) · [构建与测试](CONTRIBUTING.md) · [Windows交叉编译](docs/windows-build.md) · [报告安全问题](SECURITY.md)
