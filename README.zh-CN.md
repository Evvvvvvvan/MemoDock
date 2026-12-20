<p align="center">
  <img src="packages/desktop/assets/icon.png" width="80" height="80" alt="">
</p>

<h1 align="center">记忆坞（MemoDock）</h1>

<p align="center">
  <strong>换个AI接着做，不用从头讲一遍。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文 &nbsp; / &nbsp;
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.zip">Mac应用ZIP</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.exe">Windows单文件EXE</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-browser-extension.zip">浏览器扩展ZIP</a> ·
  <a href="docs/guide.zh-CN.md">使用指南</a> ·
  <a href="docs/mcp.md">MCP接入</a>
</p>

在Antigravity里改到一半，额度用完了。你用Codex打开同一个项目，代码还在，可刚才试过哪些办法、为什么这么改、还有哪一步没测，都留在上一段对话里。

**记忆坞把这些对话收在本机。** 找到原来的问答，可以先看一遍Codex会收到哪些内容，再导入整段正文。也可以只挑几条，写清下一步，交给另一个AI。过一阵子想查当初怎么定的，还能从项目记忆或附件回到原文。归档和检索免费，不用注册记忆坞账号，也不用安装模型。

**导入了对话，Claude里却找不到？** 升级到0.0.9，先退出Claude，选原对话和原项目再导入一次。记忆坞会核对已有正文，为兼容的桌面端补上Code列表项。[看看其他目标怎么选](#把整段对话交给哪个工具) · [从0.0.2至0.0.8升级](docs/guide.zh-CN.md#在应用内升级) · [从0.0.1手动安装](#下载安装)

## 在Antigravity停下，换Codex接着做

以图里的Atlas离线地图为例。用户希望列车进隧道、手机没信号时还能看上次保存的路线。Antigravity的最后一条回复说，地图视角已经单独保存。**还没验证的是，重新联网后地图会不会跳回起点。**

> **用 [atlas-zh.json](docs/examples/atlas-zh.json) 试一遍。** 保存原始JSON文件，拖进「导入到记忆坞」。在「附件」里搜 `route-test.txt`，点「查看原文」，你会回到第3条消息。可以从下面第2步继续，也可以[只试续聊稿](docs/guide.zh-CN.md#试用离线地图示例)，不用安装其他AI工具。示例里有4条模拟消息和一份测试说明，不含代码和工作目录。

![Atlas的原始问答和导入面板。目标是Codex，项目目录为 /Projects/Atlas，预览里能核对最后一次问答。](docs/images/handoff-zh.png)

1. **找回自己的对话。** 如果还没收录，先打开「本地同步」，点Antigravity旁边的「同步」。在Mac上按 `⌘ K`，在Windows上按 `Ctrl+K`，输入还记得的一句话，用方向键选中结果，按回车打开。返回「快速命令」时，搜索词还在。
2. **核对项目目录。** 打开对话，点「导入与续聊 → 导入会话 → Codex」。看一眼「目标项目」是否指向你正在改的那份代码。原对话的工作目录有变动，自动识别的路径会跟着同步。点「选择项目…」或「更改…」手选目录后，这次接力会沿用你的选择。图里的 `/Projects/Atlas` 只是示例。
3. **核对4条正文。** 「最近对话摘录」里只提到恢复联网后怎么保留地图视角。点「核对正文」，还能看到最初关于列车进隧道时断网的提问。这里每页最多显示8条自动遮盖后的消息。如果日志里还有不方便分享的内容，可以改用[续聊稿](#只给下一个ai看几条消息)。

![「核对正文」按顺序列出Atlas的4条消息，从进隧道时断网，到重连后还没做的测试。](docs/images/review-zh.png)

点「返回导入 → 导入Codex」。记忆坞会读回本机会话，核对历史。再次导入时，如果来源对话、正文和项目目录都匹配，就能复用已有会话。点「打开Codex会话」后，下一条消息由你自己发。

**Codex还缺什么？** 第3条消息里提到「测试步骤见附件」，但 `route-test.txt` 留在记忆坞里。如果项目目录里有对应的代码，可以把文件里的步骤写进下一条问题。

> 请先核对当前代码里地图视角存在哪儿。打开已保存的路线，断网，放大两次，再恢复联网。路线刷新后，地图中心和缩放级别还能保持吗？把实际测到的结果和没法验证的地方分开写。

| 原来有什么 | 导入后在哪儿 |
| --- | --- |
| 用户提问和助手回复 | 全部非空正文进入目标会话。记忆坞会遮盖常见凭据，写在正文里的路径、链接和日志仍可能带过去。 |
| 附件、单独保存的思考过程和工具记录 | 都不随正文导入。需要附件时，可以[找到原件](#从附件找回当时的对话)再单独分享。 |
| 代码和未提交的改动 | 留在原来的工作目录里。导入不会复制项目文件、恢复终端进程或重新执行工具。 |

Mac版通过本机Codex的实验性协议导入。在Windows上，先用Codex创建一条会话，记忆坞就可以把对话写入本地会话目录。[查看Windows的使用条件](docs/windows-build.md#which-windows-build-do-you-have)

## 只给下一个AI看几条消息

你可能只想请另一个AI补一条回归测试，开发记录里却还有私有路径、日志和无关讨论。这时可以在「导入与续聊」里切到「续聊稿」。

![续聊稿面板。可以选消息、填写接下来的目标、隐藏页眉中的目录和链接，再核对要复制的文字。](docs/images/draft-zh.png)

1. 选「自选消息」，点「清空」。试用Atlas示例时，只勾选最后两条讨论缩放和重连的消息。也可以直接选最近6、12或24条。
2. 在「接下来的目标」里写「补一条断网重连的回归测试」。按需隐藏页眉中的工作目录和原始链接，再点「编辑预览」删去正文里的私密内容。
3. 点「复制续聊稿」，粘贴到目标会话。用「复制并打开」时，记忆坞会尝试打开所选应用或网站，仍需你自己粘贴和发送。

**复制出去的是预览里的文字。** 试着改几句，点「完成编辑」，再点「全选」。这时4条消息都勾上了，预览里仍是你用第3、4条写的稿子。想把前两条也放进来，点「重新生成」并确认。新稿生成成功后才会替换原稿。

![Atlas的4条消息都已勾选，预览里仍是用最后两条写的稿子，右侧可点「重新生成」。](docs/images/preserved-zh.png)

即使同步后这段对话移出了可见区域，你也可以接着写。手写的内容、目标平台和隐私选项都会保留。原文有更新时，自选消息需要重新勾选。中途去看同一段对话里的附件原文，返回后草稿也还在。**如果你手动改过页眉**，记忆坞无法自动隐藏目录和链接时会暂停复制。先另存编辑内容，再重新生成，或取消隐藏并自行检查预览。[了解遮盖和重新生成规则](docs/guide.zh-CN.md#续聊稿)

**勾选和编辑只对续聊稿生效。** 切回「导入会话」，示例里的4条正文都会带过去。

## 把整段对话交给哪个工具

打开对话，点「导入与续聊 → 导入会话」。上方列出11个本机工具，也可以切到15个网页AI。原会话会留在记忆坞。

![Atlas在导入会话页选中DeepSeek Harness，项目目录、核对正文和一键导入同时可见。](docs/images/local-import-zh.png)

| 目标 | 在记忆坞里怎么做 | 导入后去哪找 |
| --- | --- | --- |
| Codex | 选项目，点「导入Codex」 | 点「打开Codex会话」 |
| DeepSeek Harness | 退出Harness，选项目，点「一键导入」 | 重新打开Harness，到该工作区找标题以MemoDock开头的会话。无需解压或选文件 |
| Claude Code | 退出Claude，选项目，点「一键导入」 | 到Claude的**Code**页查看。显示「仅命令行」时点「复制恢复命令」。[查看导入条件](docs/guide.zh-CN.md#导入会话) |
| Gemini CLI | 选项目，点「一键导入」 | 在同一目录用客户端的会话恢复功能打开 |
| Antigravity、Cursor | 先在目标工具里用过这个项目，退出后再导入 | 重新打开项目，查看历史列表。Antigravity仅适配部分v1轨迹库 |
| OpenCode、WorkBuddy、ZCode、千问办公 | 选择本机已有会话库的项目，点「一键导入」 | 打开对应项目的会话列表。[查看版本和账号限制](docs/guide.zh-CN.md#导入会话) |
| Grok Bot、15个网页AI | 在默认浏览器[安装并配对扩展](docs/guide.zh-CN.md#浏览器扩展)，再点「填入网页」 | 网页上会出现一份待发送的草稿。Grok Bot用Grok网页接收，桌面历史不会新增记录 |

![Claude已在运行时，按钮上方提示如何刷新Code列表，下方可复制恢复命令或打开Claude。](docs/images/claude-import-zh.png)

![网页AI选择页，选中ChatGPT，下方显示填入网页。](docs/images/web-import-zh.png)

**第一次使用先拿Atlas试一遍。** 直接导入会写入目标工具的本地目录或会话索引，客户端升级可能改变格式。遇到「会话库未就绪」或「项目未就绪」，请先在目标工具里建一条对话，再回记忆坞重新检查。需要留一份独立文件时，仍可为Harness保存ZIP、为Claude Code保存JSONL。

## 把散落的对话收进记忆坞

在左侧点「导入到记忆坞 → 立即同步」，就能把已启用工具的历史收进来。要指定某个工具，点「管理来源」。已有ZIP、JSON或笔记文件，也可以拖进同一页。

![「导入到记忆坞」页面列出能读取的对话归档和文档格式。](docs/images/archive-zh.png)

| 对话在哪儿 | 怎么收录 |
| --- | --- |
| 编程工具的本地历史 | 从 [11种本地来源](docs/guide.zh-CN.md#本地来源)读取会话文件。可按来源开关自动同步，也可以只同步一次。 |
| ChatGPT、Claude、DeepSeek或Gemini的导出文件 | 把支持的ZIP或JSON拖进「导入到记忆坞」。也能导入记忆坞自己的对话包。[查看格式](docs/guide.zh-CN.md#导入文件) |
| 浏览器里正在聊的内容 | 给Chrome或Edge扩展配对。扩展能收录 [15个网页AI服务](docs/guide.zh-CN.md#浏览器扩展)中当前页面能读到的消息。 |
| 需求说明和会议记录 | 选择UTF-8的Markdown或纯文本文件，预览后导入，再手动关联项目。 |

### 从附件找回当时的对话

记得测试文件叫什么，忘了发给哪个AI了？在Mac上按 `⌘ K`，在Windows上按 `Ctrl+K`，搜 `route-test.txt`。「快速命令」会在Atlas的标题下列出命中的文件名，按回车就能读到发文件时的那句话。

![在快速命令里输入route-test.txt，Atlas对话标题下显示附件名。](docs/images/commands-zh.png)

如果只记得当时问了什么，可以试试搜「列车 路线」。阅读器会定位到同时提到这两个词的第一条消息。也可以单独搜 `++` 或 `C++`。[查看搜索规则](docs/guide.zh-CN.md#搜索对话和附件)

**忘了文件名？** 打开桌面端的「附件」，输入Atlas对话标题里的「离线地图」。找到 `route-test.txt` 后，点「详情」能另存文件，点「查看原文」能回到当时的问题。

![附件列表只有一条匹配记录。route-test.txt来自Atlas对话，右边可以查看原文或文件详情。](docs/images/attachment-zh.png)

点「查看原文」后，阅读区直接定位到第3条消息。下一条回复说了还要测什么，在这里就可以发起续聊。

![阅读区定位到Atlas第3条消息，能看到测试文件和当时的回复。](docs/images/source-zh.png)

点「返回附件」会回到列表，刚才的搜索条件和滚动位置都会保留。长对话里点「回到最新」能读到最后一条。还想看刚才搜到的内容，再点一次左侧对话列表里的同一条结果就行。

如果截图名是一长串 `codex-clipboard-…`，列表会把来源对话放在第一行。鼠标停在文件上就能看到原名。长截图里的字太小，可以在预览里点「100%」按预览图的像素大小查看。附件支持按文件名或类型查找，例如 `png`，暂不识别截图里的字或PDF正文。[查看附件限制和补全原件的方法](docs/guide.zh-CN.md#搜索对话和附件)

### 过两周再回来，分清哪些已决定，哪些还没测

在「项目接力」里选项目的完整工作目录，不同工具在这个目录下的问答会归到一起。像Atlas示例这样没带目录的对话，可以手动关联。把「断网时先显示上次保存的路线」标成「已决定」，把「恢复联网后视角保持不变」标成「待验证」。点「记录进度」，下次选「上次之后」就能看见新收录的消息和改过的标记。

一条决定以后还会反复用到，就点「记住」，对照原文核对摘要。确认后，接入 [MCP](docs/mcp.md) 的助手可以用 `read_project_memory` 按项目查到摘要和出处。原文变化或决定被替代后，旧摘要会从[项目记忆的检索结果](docs/guide.zh-CN.md#下次怎么查到这条决定)里移除。

> 用记忆坞查一下这个项目对离线地图有什么要求。用 `recall` 找到当时的原话，标出是哪条消息。断网重连有人测过了吗，还是只提过下一步要测？

## 下载安装

[MemoDock 0.0.9](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.9) 可直接下载，无需登录GitHub。从下表选一个文件即可。请跳过GitHub自动生成的 **Source code**，里面只有源码。

| 系统 | 免安装 | 其他下载 |
| --- | --- | --- |
| 搭载Apple芯片的Mac，macOS 14及以上 | 解压[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.zip)，打开 `MemoDock.app`。 | 打开[DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.dmg)，把MemoDock拖到「应用程序」。 |
| Windows x64 | 下载[单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.exe)，双击运行。 | 想从开始菜单启动，可选[安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64-setup.exe)。也可下载[便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.zip)。 |

打开前请按[校验步骤](docs/guide.zh-CN.md#安装桌面应用)对照本版[SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/SHA256SUMS.txt)核对文件。Mac版采用临时签名，未经Apple公证。Windows程序均未签名。系统可能会拦截首次启动，请保持安全防护开启。

**还在用0.0.1？** 这个版本没有更新按钮。先[备份数据库和附件](docs/guide.zh-CN.md#备份与恢复)，另存没写完的稿子，退出记忆坞，再用上面的下载链接手动换到新版。

**正在用0.0.2至0.0.8？** 打开「数据与设置 → 常规」，点「检查更新」。Mac用户请先把[备份](docs/guide.zh-CN.md#备份与恢复)放在 `MemoDock.app` 外。如果数据目录也在应用包里，请先移出来再升级。从0.0.3起，更新按钮在「常规」页的「软件更新」分组。[Mac首次打开](docs/guide.zh-CN.md#安装桌面应用) · [升级和回退](docs/guide.zh-CN.md#在应用内升级)

桌面端默认跟随系统首选语言。在「数据与设置」里可以选简体中文或英文，重启后生效。两个平台都可以离线排版公式，例如把 `$x^2$` 显示为x²，同一段里的变量 `$HOME` 和金额 `$19` 保留原样。公式解析失败时显示原文。

## 数据存在哪儿，谁能读到

- **本机归档。** 首次启动默认自动同步支持的本地来源，可在「本地同步」调整来源和间隔。对话、索引和附件默认存在 `~/.memodock/`。补下载图片时会访问图片来源站点。
- **交给其他工具的内容。** 自动遮盖可能有遗漏，导入前请点「核对正文」。本机直导会在目标工具里增加会话，有些工具还需要写入项目索引。你继续提问时，历史可能随问题发给模型。网页从填入那一刻起就能读取正文。
- **检查更新。** 点击「检查更新」和下载前，记忆坞会向GitHub查询最新公开版本，不上传对话或附件。
- **客户端权限。** 浏览器访问本机服务需要配对。开启「严格配对」后，其他本机HTTP客户端也要提供令牌。只给可信客户端接入MCP，指定项目后，其他检索工具仍能查整个归档库。
- **备份。** 数据库快照保存项目关联、进度和记忆。完整对话ZIP带上已归档的附件原件。两类内容都要留时，请[分别备份](docs/guide.zh-CN.md#备份与恢复)。

## 从源码运行

在Apple芯片的Mac上安装Go 1.26或更高版本、Python 3.9或更高版本及Xcode命令行工具，到仓库根目录运行以下命令。桌面端无需Node.js。

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[使用指南](docs/guide.zh-CN.md) · [MCP配置和工具](docs/mcp.md) · [构建与测试](CONTRIBUTING.md) · [Windows交叉编译](docs/windows-build.md) · [报告安全问题](SECURITY.md)
