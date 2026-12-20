<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="32" height="32" alt="">
  MemoDock
</h1>

<p align="center">
  <strong>记忆坞 · 你电脑上的AI对话资料库</strong>
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.zip">Mac arm64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.exe">Windows x64</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-browser-extension.zip">浏览器扩展</a><br>
  <a href="README.md">English</a> ·
  <a href="#一份清单能找回什么">试用示例</a> ·
  <a href="docs/guide.zh-CN.md">使用指南</a> ·
  <a href="#下载安装">安装帮助</a>
</p>

开场白改了六遍，终于满意了。下个月还想用那一句，却想不起当时是在ChatGPT、DeepSeek还是豆包里改的。

**记忆坞让你在一个地方搜到不同AI里的对话、附件和笔记。** 你照常用熟悉的AI，配对浏览器扩展就能保存打开的对话。过去的记录也能导入。记得几个字或一个文件名，就能回到原文，挑几条带给另一个AI接着聊。

存过的内容，换了账号也能在电脑上离线查看。归档和搜索免费，无需注册记忆坞账号或安装模型。

![记忆坞桌面端。左边是对话来源，中间是写通知、复习和出行等记录，右边是一段带着活动清单的问答。](docs/images/library-zh.png)

[导入](#记录从哪里来) · [换AI续聊](#换个ai接着做不用从头讲一遍) · [项目记忆](#过一阵子还记得为什么这么定吗) · [工具](#把整段对话交给哪个工具) · [技术](#本机检索和跨工具接力是怎么做的)

## 一份清单能找回什么

**试着找一个答案。** 周六的蓝染课，教室明明能坐80人，报名通知上为什么只写了60人？

1. 打开[日常示例](docs/examples/everyday-zh.json)，点GitHub的 **Download raw file**，把下载的JSON拖进「导入到记忆坞」。
2. 在「附件」里搜 `活动清单.txt`，点「查看原文」。当时写给ChatGPT的条件就在那里。**有80个座位，却只备了60套材料。**
3. 再搜「蓝染」。除了报名通知，还能找到另一段和Claude讨论候补的对话。能不能再借到20套，周五才知道。

文件里有5段虚构对话和2个附件。只装记忆坞就能试，不必登录这些平台。首次启动会同步支持的本机历史，来源可在「本地同步」里调整。

<details>
<summary>看搜索结果和两份附件</summary>

![搜索蓝染，同时找到ChatGPT的通知和Claude的候补回复。](docs/images/found-zh.png)

![附件列表。活动清单和看展路线分属两段对话，可以各自跳回原文。](docs/images/files-zh.png)

</details>

换个词，还能在这份示例里找到这些内容。

| 想找什么 | 在记忆坞里怎么找 |
| --- | --- |
| **复习** · 那道先涨再跌的题，为什么回不到原价？ | 搜「原价」，看DeepSeek怎么用100元算出96元。点星标，下次从「我的收藏」打开。 |
| **写作** · 搬家那篇随笔，最后用了哪句开头？ | 搜「纸箱」，能看到豆包写的开头，也能看到你让它改短的那句话。 |
| **出门** · 周日推着婴儿车，从展馆哪个门进？ | 搜「坡道」，看Gemini对话里的集合提醒。也能从 `看展路线.txt` 找回当时的说明。 |

## 记录从哪里来

| 你平时怎么用AI | 收进记忆坞的方法 |
| --- | --- |
| 在浏览器里聊 | 给Chrome或Edge装上扩展，和桌面端配对。以后在支持的页面打开对话，回复结束后就能收录页面可读的消息。[查看15个网站和配对步骤](docs/guide.zh-CN.md#浏览器扩展) |
| 有几年积攒下来的记录 | 把ChatGPT、Claude、DeepSeek的导出包，或Google Takeout里的Gemini活动记录拖进来。扩展不会自动遍历账号里没打开的旧对话。[查看文件格式](docs/guide.zh-CN.md#导入文件) |
| 也有自己的资料 | 会议纪要、课程笔记、需求说明都能一起查。导入UTF-8的 `.md` 或 `.txt` 文件，每份最多2 MiB，可先预览。 |
| 用电脑上的AI工具做项目 | 在「本地同步」选Codex、Claude Code、Hermes等来源，单独同步一次或按间隔更新。[查看12个本地来源](docs/guide.zh-CN.md#本地来源) |

<details>
<summary>看导入页、搜索技巧和附件限制</summary>

![本地同步和文件导入共用一个入口，也可以只导入一份笔记。](docs/images/archive-zh.png)

按 `⌘ K`（Windows用 `Ctrl+K`）搜标题、原话或文件名。搜 `++` 和 `C++` 也可以。已知对话时，在阅读区用 `⌘ F` 或 `Ctrl+F` 查找。长对话可以一直上下滚动，重启后回到上次读的位置。可以加标签、收藏、专注阅读和导出Markdown，两个平台都能离线显示公式。

「附件」可按文件名、类型或对话标题查找。预览长截图时点「100%」看细节。只有文件名的记录无法恢复原件，搜索也不会读取图中文字或PDF正文。[查找和补全附件](docs/guide.zh-CN.md#搜索对话和附件)

</details>

## 换个AI接着做，不用从头讲一遍

假如通知已经写好，只想让另一个AI帮你改成一条群公告。它需要知道名额和候补规则，前面的几轮措辞可以省掉。

打开「导入与续聊 → 续聊稿」，选「自选消息」，只勾最后一问一答。写下「改成一条群公告，保留候补说明」，再编辑预览。**复制出去的就是眼前这份稿子。**

![蓝染课续聊稿。只勾选最后两条，预览里可以直接修改要交给下一个AI的文字。](docs/images/selected-zh.png)

- **只带走选中的几条。** 点「复制续聊稿」，到新对话里粘贴。「复制并打开」会尝试打开目标应用或网站，仍要自己粘贴。
- **想把整段问答放进网页。** 桌面端「导入会话 → 填入网页」通过配对扩展填入整段正文，不沿用续聊稿的勾选和编辑。发送由你决定。网站在填入时就可能读到内容。
- **想在电脑上的工具里打开历史会话。** [11种工具](#把整段对话交给哪个工具)支持按各自格式写入问答。Grok Bot和网页AI只能填入草稿，云端不会因此新增逐条历史。

<details>
<summary>怎么删去隐私信息，又保留改好的稿子？</summary>

也可以从最近6、12或24条开始。隐藏目录和链接只影响页眉，请检查正文里的路径、日志和私人信息。自动遮盖可能遗漏。全选或改目标后，编辑过的预览会保留。选择「重新生成」并确认后，新稿生成成功才会替换它。离开对话或退出前，请另存手写稿。

[看自选消息](docs/images/draft-zh.png) · [看编辑后的预览](docs/images/preserved-zh.png) · [续聊稿操作说明](docs/guide.zh-CN.md#续聊稿) · [网页填入示例](docs/images/web-import-zh.png) · [Grok Bot短稿](docs/images/bot-draft-zh.png)

</details>

## 过一阵子，还记得为什么这么定吗

下次再办活动，有人翻到旧通知，照着写了「限60人」。**60是上次备好的材料数。** 这次如果有80套，就该重新算名额。留着决定的出处，下一次才能判断它还适不适用。

办活动、写论文、做软件，往往要分几次聊完。在「项目接力」里选一个文件夹，就能把同一件事的对话和笔记放到一起。

1. **给接手的人留一份说明。** 选「关联对话」，把两段蓝染课讨论关联到同一个文件夹。标明已决定的名额、待核实的材料数量，勾上「出处」就能复制一份带原话位置的交接稿。
2. **把以后还会用的内容记下来。** 点「记住」，对照原话核对摘要。图里把报名依据和候补顺序存成两条记忆，借材料的事仍标着「待验证」。这些标记由你确认。
3. **下次只看变化。** 点「记录进度」，下次选「上次之后」。能看到新增消息和标记变化。进度保存目标和最多40条原文引用，手写稿请另存。

![把Claude的候补安排和ChatGPT的报名条件放在一起。每条摘录都有出处，尚未确认的事单独标记。](docs/images/decisions-zh.png)

<details>
<summary>看已确认的两条记忆，了解怎样让助手查证原话</summary>

![蓝染课记忆概览。已确认的是报名依据和候补顺序，材料到货情况没有当成结论。](docs/images/kept-zh.png)

你可以在「记忆概览」里回到原文、修订摘要，也能把常用步骤导出为本机技能文件。选择「忘记摘要」后，原对话还在。

[接入可信的MCP客户端](docs/mcp.md#接入步骤)后，可以让助手按完整项目路径查询。比如这样问。

> 查一下上次蓝染课为什么只开放60个名额。给我当时的原话和出处。后来那20套材料，有人确认借到了吗？

`read_project_memory` 只返回已确认且出处有效的摘要。原文改变或决定被替代后，旧摘要会退出检索结果。`recall` 可以带回相关原话。助手用 `propose_project_memory` 提交的候选需要你确认后才生效。没有冲突的条目可批量处理。项目筛选只限定这次查询，接入的助手仍可用其他MCP工具搜索整个归档。[项目接力指南](docs/guide.zh-CN.md#项目接力)

</details>

## 换账号或换电脑，怎么带走记录

换账号后，保存在本机的原文和文件仍能查阅。换电脑前记得留两份备份。数据库快照保留项目关联、进度和已确认的记忆，完整对话ZIP带上已保存的附件原件。[备份和恢复步骤](docs/guide.zh-CN.md#备份与恢复)

<details>
<summary>存放位置、联网和谁能读到原文</summary>

- **本机。** 对话、索引和附件默认保存在 `~/.memodock/`，Windows下是 `%USERPROFILE%\.memodock`。
- **联网。** 补下载图片会访问图片来源站点。检查更新和下载会访问GitHub，不上传对话或附件。把问答交给其他工具后，你继续提问时，客户端可能把历史一起发给模型。即使还没发送，网页也可能读到已填的草稿。
- **接入权限。** 浏览器访问归档必须配对。开启「严格配对」后，其他本机HTTP客户端也要提供令牌。请只接入可信的MCP客户端。[查看权限和配置](docs/mcp.md#接入步骤)

</details>

## 下载安装

[MemoDock 0.0.13](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.13) 可直接下载，无需登录GitHub。按系统选一个文件即可。请跳过GitHub自动生成的 **Source code**，里面只有源码。

- **搭载Apple芯片的Mac，macOS 14及以上** · 解压[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.zip)，打开 `MemoDock.app`。也可以打开[DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.dmg)，把MemoDock拖到「应用程序」。
- **Windows x64** · 下载[单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.exe)，双击运行。想从开始菜单启动，可选[安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64-setup.exe)。也可下载[便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.zip)。

打开前请按[校验步骤](docs/guide.zh-CN.md#安装桌面应用)对照[SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/SHA256SUMS.txt)核对文件。Mac版采用临时签名，未经Apple公证。Windows程序均未签名。系统可能会拦截首次启动，请保持安全防护开启。

**升级。** 0.0.2起可在「数据与设置 → 常规」点「检查更新」。记忆坞会校验安装包并备份归档。新版启动检查失败时会尝试重开旧程序。0.0.1需手动安装。先另存未完成的稿子，Mac用户请把数据和备份放到应用包外。[升级和回退](docs/guide.zh-CN.md#在应用内升级)

## 把整段对话交给哪个工具

在「导入与续聊 → 导入会话」里可以选择12个本机工具。除Grok Bot外，另外11种可以把问答写进目标工具的本地会话。Antigravity的写入仍在实验阶段。能否在客户端打开，还要看版本、登录账号和工作区。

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

**「已写入本机」表示记忆坞核对过保存的问答。** 先用下方的Atlas示例试一次。会话库或项目未就绪时，先在目标工具里建一条对话，再回记忆坞重新检查。要带到另一台电脑，Harness可另存ZIP，Claude Code可另存JSONL。

</details>

<details>
<summary>实机示例 · 从记忆坞的导入结果，到Hermes里的最后一问</summary>

在「本地同步」里同步Hermes历史，也可以把它带给其他工具。

![在记忆坞里把Atlas问答导入Hermes，可复制标题、复制恢复命令、打开会话。](docs/images/hermes-import-zh.png)

这是Mac上的Hermes桌面端。上方是4条Atlas示例消息，输入框里的「请保留当前视角。」是验收时输入的草稿，没有发送。[配置和恢复方法](docs/guide.zh-CN.md#hermes)

![Hermes已经打开来自Antigravity的Atlas对话，最后一轮保留重连测试计划，下一问还在输入框里。](docs/images/hermes-chat-zh.png)

</details>

<details>
<summary>Claude的Code列表没刷新，或导入后只看到标题？</summary>

从菜单完全退出Claude再打开，检查同一账号和工作区的Code页。如果显示「仅命令行」，请用恢复命令。

![Claude运行时会提示如何刷新Code列表，仍可复制命令。](docs/images/claude-import-zh.png)

WorkBuddy没有跳转时，复制标题，在原账号的项目历史里查找。OpenCode或千问办公Flash能看到标题却打不开时，先在该项目里选好模型，再把原对话导入同一目录。正文核对通过后，记忆坞会补齐缺失的模型信息。[按工具排查](docs/guide.zh-CN.md#导入会话)

![WorkBuddy导入结果提供打开会话、复制标题和定位文件三个入口。](docs/images/workbuddy-import-zh.png)

</details>

<details>
<summary>Grok Bot和网页AI怎么接收草稿？</summary>

Grok Bot需要登录并设置默认机器人，最多填入1,000个字符。可以先编辑短稿。要换到网站，请选「Grok网页」并再次确认。

给默认浏览器[配对扩展](docs/guide.zh-CN.md#浏览器扩展)，选目标网站，点「填入网页」。让新标签页保持在前台，按网站要求登录或验证。扩展会等待空输入框并检查全文。没收到确认时，请先检查网页中是否已有草稿。

</details>

## 在Antigravity停下，换Codex接着做

用[Atlas离线地图](docs/examples/atlas-zh.json)试一次。Antigravity说已经单独保存地图视角。断网再连，地图会不会跳回起点？这一步还没测。换Codex接手，可以把前面的4条问答一起交过去。

<details>
<summary>从地图测试文件回到原文，在Codex打开会话</summary>

导入样例后，搜 `route-test.txt`，点「查看原文」。从「导入与续聊 → 导入会话」选Codex，核对本机项目目录和正文，点「导入Codex → 打开Codex会话」。样例没有附带代码，图里的 `/Projects/Atlas` 只是示意目录。

![在Antigravity对话里选Codex，检查工作目录、原话和不会导入的附件。](docs/images/handoff-zh.png)

**带过去的是非空的用户提问和助手回复。** 附件、单独保存的思考过程、工具记录和权限不会随正文带过去。代码和未提交的改动留在原目录。「放大两次」只在附件里提过。拿到实际项目后，可以把步骤写进下一问。

> 打开保存过的路线，断网，放大两次，再恢复联网。路线刷新后，地图中心和缩放级别有没有变化？请把实测结果和没法验证的地方分开写。

记忆坞会读回Codex历史核对。来源、遮盖后的正文和目录都匹配时，可以复用原会话。Mac通过本机Codex的实验性协议导入。Windows需要先在Codex里建过本地会话。[查看详细条件](docs/guide.zh-CN.md#导入会话)

[快速命令](docs/images/commands-zh.png) · [定位附件](docs/images/attachment-zh.png) · [回到第3条消息](docs/images/source-zh.png) · [核对正文](docs/images/review-zh.png) · [三段项目讨论](docs/images/project-zh.png) · [已确认记忆](docs/images/memory-zh.png)

</details>

## 本机检索和跨工具接力是怎么做的

| 你能直接用到的功能 | 实现 |
| --- | --- |
| 下载后直接运行 | [Go和Viva](packages/desktop/viva/go.mod)负责桌面界面和本地服务。桌面版不依赖Node.js或Electron。Mac应用ZIP约6.5 MiB，Windows单文件EXE约17 MiB。 |
| 一边收录，一边查原文 | [SQLite的WAL和FTS5](docs/guide.zh-CN.md#对话怎么存到本机)支持并发读写和全文检索。相同内容的附件按SHA-256去重。对话和附件列表按[可见范围](packages/desktop/viva/list_viewport.go)取数据。 |
| 在另一个客户端继续 | [按目标格式转换](packages/desktop/viva/backend/session_import.go)问答，需要时登记会话索引。[Hermes](packages/desktop/viva/backend/hermes.go)还会核对当前配置，恢复命令带上会话编号。 |
| 长对话只取相关原文 | [MCP的10个工具](docs/mcp.md#tools)支持Stdio和本机Streamable HTTP。`recall` 按估算的Token预算返回带出处的片段，下一次带上同一个 `processId` 就能跳过已读片段。 |
| 离线查项目记忆 | 默认按关键词查。已有本地模型时，可[按项目启用语义检索](docs/local-memory-search.md)。模型不可用或超时会退回关键词检索。 |

## 从源码运行

在Apple芯片的Mac上安装Go 1.26或更高版本、Python 3.9或更高版本及Xcode命令行工具，到仓库根目录运行以下命令。桌面端无需Node.js。

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[使用指南](docs/guide.zh-CN.md) · [MCP配置和工具](docs/mcp.md) · [构建与测试](CONTRIBUTING.md) · [Windows交叉编译](docs/windows-build.md) · [报告安全问题](SECURITY.md)
