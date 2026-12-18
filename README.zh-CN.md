<p align="center">
  <img src="packages/desktop/assets/icon.png" width="80" height="80" alt="">
</p>

<h1 align="center">记忆坞（MemoDock）</h1>

<p align="center">
  <strong>换个AI接着做，不用从头讲一遍。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文 &nbsp; / &nbsp;
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.2/MemoDock-1.0.0-viva-arm64.zip">下载macOS版</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.2/MemoDock-1.0.0-windows-x64.zip">下载Windows预览版</a> ·
  <a href="docs/guide.zh-CN.md">使用指南</a> ·
  <a href="docs/mcp.md">MCP接入</a>
</p>

在Antigravity里改到一半，额度用完了。你用Codex打开同一个项目，代码还在，可刚才试过哪些办法、为什么这么改、还有哪一步没测，都留在上一段对话里。

**记忆坞把这些对话收在本机。** 找到原来的问答，就能把整段正文导入Codex，或者只挑几条，写好下一步再交给另一个AI。过一阵子想查当初怎么定的，还能从项目记忆或附件回到原文。归档和检索免费，不用注册记忆坞账号，也不用安装模型。

## 在Antigravity停下，换Codex接着做

以图里的Atlas离线地图为例。用户希望列车进隧道、手机没信号时还能看上次保存的路线。Antigravity的最后一条回复说，地图视角已经单独保存。**还没验证的是，重新联网后地图会不会跳回起点。**

> **用 [atlas-zh.json](docs/examples/atlas-zh.json) 试一遍。** 保存原始JSON文件，拖进「导入到记忆坞」。在「附件」里搜 `route-test.txt`，点「查看原文」，你会回到第3条消息。可以从下面第2步继续，也可以[只试续聊稿](docs/guide.zh-CN.md#试用离线地图示例)，不用安装其他AI工具。示例里有4条模拟消息和一份测试说明，不含代码和工作目录。

![Atlas的原始问答和导入面板。目标是Codex，项目目录为 /Projects/Atlas，预览里能核对最后一次问答。](docs/images/handoff-zh.png)

1. **找回自己的对话。** 打开「本地同步」，点Antigravity旁边的「同步」。回到「全部对话」，搜标题或还记得的一句话。已经自动同步过的对话可以直接搜。
2. **核对项目目录。** 打开对话，点「导入与续聊 → 导入会话 → Codex」。看一眼「目标项目」是否指向你正在改的那份代码。点「选择项目…」或「更改…」可以指定本机已有的目录。图里的 `/Projects/Atlas` 只是示例。
3. **看清要带走的内容。** 面板里显示的是「最近对话摘录」，底部是整段消息的条数。确认原文都适合交给Codex后，点「导入Codex…」并确认。
4. **接着往下做。** 点「打开Codex会话」，核对最后一轮问答。导入本身不会替你发消息。如果项目目录里有对应的代码，这时可以直接请Codex验证重连后的表现。

> 请先核对当前代码里地图视角存在哪儿。打开已保存的路线，断网，放大两次，再恢复联网。路线刷新后，地图中心和缩放级别还能保持吗？把实际测到的结果和没法验证的地方分开写。

记忆坞会在本机新建Codex会话。同一项目里已有匹配的导入记录时，会复用那条会话。带过去的是归档中用户和助手的完整正文，常见凭据会被遮盖，附件、单独存储的思考过程和工具记录会跳过。**代码和未提交的改动仍在原来的工作目录里。** 导入不会复制项目文件、恢复终端进程或重新执行工具。

Mac版通过本机Codex的实验性协议导入。在Windows上，先用Codex创建一条会话，记忆坞就可以把对话写入本地会话目录。[查看Windows的使用条件](docs/windows-build.md#which-windows-build-do-you-have)

## 只给下一个AI看几条消息

你可能只想请另一个AI补一条回归测试，开发记录里却还有私有路径、日志和无关讨论。这时可以在「导入与续聊」里切到「续聊稿」。

![续聊稿面板。可以选消息、填写接下来的目标、隐藏页眉中的目录和链接，再核对要复制的文字。](docs/images/draft-zh.png)

1. 选「自选消息」，点「清空」。试用Atlas示例时，只勾选最后两条讨论缩放和重连的消息。也可以直接选最近6、12或24条。
2. 在「接下来的目标」里写「补一条断网重连的回归测试」。按需隐藏页眉中的工作目录和原始链接，再点「编辑预览」删去正文里的私密内容。
3. 点「复制续聊稿」，粘贴到目标会话。用「复制并打开」时，记忆坞会尝试打开所选应用或网站，仍需你自己粘贴和发送。

长消息可能截断，较早的消息也可能省略。复制前看一眼预览里的提示。**勾选和编辑只对续聊稿生效。** 切回「导入会话」仍会带上示例里全部4条消息。附件留在记忆坞。如果接手的AI需要测试步骤，可以把步骤粘进续聊稿。

| 想在哪儿继续 | 在记忆坞里怎么做 | 还要做什么 |
| --- | --- | --- |
| **Codex** | 选项目，确认导入 | 打开目标会话，自己发下一条消息 |
| **DeepSeek Harness** | 选「保存ZIP…」，生成v3会话包 | 在Harness的「设置 → 通用设置 → 数据管理 → 导入DeepSeek会话」选择ZIP和工作区。重复导入会多一份副本 |
| **Claude Code** | 选项目，保存JSONL，点「复制命令」 | 核对项目路径，在支持从JSONL恢复的Claude Code终端执行命令 |
| **Antigravity、网页AI或其他聊天工具** | 选「续聊稿」，核对要复制的文字 | 粘贴到目标会话。可选的浏览器扩展也能把续聊稿填进支持的网页输入框 |

## 把散落的对话收进记忆坞

**左侧的「导入到记忆坞」** 读取你已有的对话文件。**对话里的「导入与续聊」** 把收录好的内容交给别的工具。如果你刚在这台电脑上用过Antigravity、Codex或Claude Code，通常直接同步就行，省去导出文件这一步。

![「导入到记忆坞」页面列出能读取的对话归档和文档格式。](docs/images/archive-zh.png)

| 对话在哪儿 | 怎么收录 |
| --- | --- |
| 编程工具的本地历史 | 从 [11种本地来源](docs/guide.zh-CN.md#本地来源)读取会话文件。可按来源开关自动同步，也可以只同步一次。 |
| ChatGPT、Claude、DeepSeek或Gemini的导出文件 | 把支持的ZIP或JSON拖进「导入到记忆坞」。也能导入记忆坞自己的对话包。[查看格式](docs/guide.zh-CN.md#导入文件) |
| 浏览器里正在聊的内容 | 给Chrome或Edge扩展配对。扩展能收录 [15个网页AI服务](docs/guide.zh-CN.md#浏览器扩展)中当前页面能读到的消息。 |
| 需求说明和会议记录 | 选择UTF-8的Markdown或纯文本文件，预览后导入，再手动关联项目。 |

### 从附件找回当时的对话

![在route-test.txt上点「查看原文」后，阅读区定位到第3条消息，下面是当时的回复](docs/images/source-zh.png)

忘了在哪段对话里发过断网截图，可以在「附件」搜文件名的一部分，或者直接搜 `png`。点「查看原文」，就能读到发图时的提问和后面的回复。如果当时只记录了文件路径，还可以在支持补全的记录里选回同名原件。附件搜索按文件名和类型匹配，暂不识别截图里的字或PDF正文。[查看附件限制](docs/guide.zh-CN.md#搜索对话和附件)

### 过两周再回来，分清哪些已决定，哪些还没测

在「项目接力」里选项目的完整工作目录，不同工具在这个目录下的问答会归到一起。像Atlas示例这样没带目录的对话，可以手动关联。把「断网时先显示上次保存的路线」标成「已决定」，把「恢复联网后视角保持不变」标成「待验证」。点「记录进度」，下次选「上次之后」就能看见新收录的消息和改过的标记。

一条决定以后还会反复用到，就点「记住」，对照原文核对摘要。确认后，接入 [MCP](docs/mcp.md) 的助手可以用 `read_project_memory` 按项目查到摘要和出处。原文变化或决定被替代后，旧摘要会从[项目记忆的检索结果](docs/guide.zh-CN.md#下次怎么查到这条决定)里移除。

> 用记忆坞查一下这个项目对离线地图有什么要求。用 `recall` 找到当时的原话，标出是哪条消息。断网重连有人测过了吗，还是只提过下一步要测？

## 下载安装

用有仓库访问权限的账号登录GitHub，下载[桌面预览版](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.2)。解压前，请用[校验命令](docs/guide.zh-CN.md#安装桌面预览版)把ZIP的SHA-256值与 [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.2/SHA256SUMS.txt) 里的记录核对。

| 系统 | 安装包 | 启动方式 |
| --- | --- | --- |
| 搭载Apple芯片的Mac，macOS 14及以上 | [下载Mac版](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.2/MemoDock-1.0.0-viva-arm64.zip) | 打开 `MemoDock.app`。应用采用本机临时签名，未经Apple公证。 |
| Windows x64 | [下载Windows预览版](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.2/MemoDock-1.0.0-windows-x64.zip) | 保留解压后的完整目录，运行 `MemoDock.exe`。预览版未签名。 |

桌面端默认跟随系统首选语言。在「数据与设置」里可以选简体中文或英文，重启后生效。两个平台都可以离线排版公式，解析失败时保留原文。

## 数据存在哪儿，谁能读到

- **本机归档。** 首次启动默认自动同步支持的本地来源，可在「本地同步」调整来源和间隔。对话、索引和附件默认存在 `~/.memodock/`。补下载图片时会访问图片来源站点。
- **交给其他工具的内容。** 整段导入时，自动遮盖可能有遗漏，请先检查原文。你在Codex里继续提问时，历史正文可能随问题发给模型。续聊稿一旦填入网页，网页就能读到里面的内容。
- **客户端权限。** 浏览器访问本机服务需要配对。开启「严格配对」后，其他本机HTTP客户端也要提供令牌。只给可信客户端接入MCP，指定项目后，其他检索工具仍能查整个归档库。
- **备份。** 数据库快照保存项目关联、进度和记忆。完整对话ZIP带上已归档的附件原件。两类内容都要留时，请[分别备份](docs/guide.zh-CN.md#备份与恢复)。

## 从源码运行

在Apple芯片的Mac上安装Go 1.26或更高版本、Python 3.9或更高版本及Xcode命令行工具，到仓库根目录运行以下命令。桌面端无需Node.js。

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

[使用指南](docs/guide.zh-CN.md) · [MCP配置和工具](docs/mcp.md) · [构建与测试](CONTRIBUTING.md) · [Windows交叉编译](docs/windows-build.md) · [报告安全问题](SECURITY.md)
