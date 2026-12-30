<h1 align="center">
  <img src="packages/desktop/assets/icon.png" width="34" height="34" alt=""> MemoDock 记忆坞
</h1>

<p align="center">
  <strong>换个AI，聊天记录和记忆能跟着我走吗？</strong>
</p>

聊了30轮，换一家，我只想从第31轮接着聊。

> 那就按第二种来。

就这么一句。可**「第二种」在上一个窗口里**，我为什么放弃第一种也写在那儿。

所以我做了**记忆坞**，把散在各处的对话收在自己的电脑上。换个AI，可以[挑几句原话接着聊](#换个ai接着聊)，也可以[把整段问答搬过去](#把整段对话搬进另一个客户端)。反复交代过的要求，确认后就能存进[项目记忆](#项目记忆)。接入记忆坞的Agent，得到你的授权后也能查。

<p align="center">
  <strong>免费开源</strong> · 本地归档和搜索不用注册或配API Key
</p>

<p align="center">
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.zip"><img src="docs/readme/macos.svg" width="156" height="46" alt="下载Mac版ZIP（Apple芯片），7.6 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.zip"><img src="docs/readme/macos-x64.svg" width="156" height="46" alt="下载Mac版ZIP（Intel），8.5 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe"><img src="docs/readme/windows.svg" width="156" height="46" alt="下载Windows安装包，8.7 MiB"></a>
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-browser-extension.zip"><img src="docs/readme/extension.svg" width="156" height="46" alt="下载Chrome和Edge扩展，0.34 MiB"></a>
  <a href="https://docs.qq.com/doc/DUFpJcFBHdWNkVm9G" title="记忆坞微信交流群，在腾讯文档查看进群二维码"><img src="docs/readme/wechat-zh.svg" width="156" height="46" alt="记忆坞微信交流群，在腾讯文档查看进群二维码"></a>
</p>

<p align="center">
  <a href="https://memodockai.com/">官网</a> ·
  <a href="https://memodockai.com/downloads/">全部下载</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="CHANGELOG.md">更新日志</a> ·
  <a href="#支持的平台">支持平台</a> ·
  <a href="#技术实现">技术实现</a> ·
  <a href="docs/guide.zh-CN.md">指南</a> ·
  <a href="README.md">English</a>
</p>

**官网指南** · [体验示例](https://memodockai.com/guides/) · [浏览器扩展](https://memodockai.com/browser/) · [项目记忆与MCP](https://memodockai.com/project-memory/) · [设备互联](https://memodockai.com/devices/) · [价格](https://memodockai.com/pricing/) · [隐私说明](https://memodockai.com/privacy/)

**功能指南** · [项目工作台](docs/workspace.zh-CN.md) · [设备互联二期与网盘备用](docs/devices.zh-CN.md#不在同一网络) · [本地数据目录迁移](docs/workspace.zh-CN.md#更改本地数据目录)

<p align="center">
  <a href="docs/readme/overview-zh.gif"><img src="docs/readme/overview-zh.gif" width="940" alt="记忆坞实机轮播，依次展示向Codex迁移会话、从附件回到原文、填入网页草稿、项目接力和已确认的记忆"></a>
</p>

<p align="center">
  桌面端基于<a href="https://github.com/vivaui/viva"><strong>Viva</strong></a>构建<br>
  <sub>高清原图 &nbsp; <a href="docs/images/handoff-zh.png">会话迁移</a> · <a href="docs/images/source-zh.png">原文定位</a> · <a href="docs/images/web-import-zh.png">网页续聊</a> · <a href="docs/images/project-zh.png">项目接力</a> · <a href="docs/images/memory-zh.png">长期记忆</a></sub>
</p>

<a name="核心功能"></a>

## 换个AI，接着聊

[示例里](docs/readme/cases/chats-zh.json)，我开了一堆AI窗口，每个都聊了一半。今天只想把一件事做完。ChatGPT建议我先按主题整理旧对话，或者反过来，先挑一件要做完的事，只找跟它有关的几句话。

> 第一种我试过。光整理就花了一晚上，最后什么都没做。

换到Claude，我想直接问第二种怎么做。在记忆坞里勾上ChatGPT的建议和我这句回复，把续聊稿贴过去，两条消息就够了。

[![ChatGPT给了两个办法，下一条回复说第一种已经试过了](docs/readme/cases/original-zh.png)](docs/readme/cases/original-zh.png)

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

上面那段「两个办法，先试哪一个」也可以整段带走。[导入Codex后](docs/readme/cases/import-zh.png)，往上翻，3轮问答、6条消息都在。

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

> 以后我问一个问题，先把答案告诉我。想知道为什么，我会再问。

这是示例里我跟[Claude说的原话](docs/readme/cases/preference-zh.png)。找Gemini改稿时，我还特意交代过，尽量保留我原来的语气。下次换个AI，这些话我不想再说一遍。

在「项目接力」里把这几段对话关联到同一个项目。找到想留下的那句话，点「记住」，对照原文改好摘要，再点「确认记忆」。

把另一个Agent接入记忆坞，授权它读取这个项目，它就能查到这些要求。用普通聊天窗口也行。勾上这次要用的几条，核对预览，点「复制交接稿」，再贴到新对话里。

[![「我的偏好」交接稿汇集了在Claude、Gemini和DeepSeek里提过的要求，每条都能点回原文](docs/readme/cases/memory-zh.png)](docs/readme/cases/memory-zh.png)

<details>
<summary>以前让AI每一步都解释，现在只想先看答案，怎么办？</summary>

把新旧两条要求都标成「已决定」，再用「替代旧决定」选中旧的那条。交接稿里就只留「先说答案」。想看以前怎么说的，打开「含历史」就能找到原话。

[![左侧旧要求已被替代，右侧交接稿采用了「先说答案」](docs/readme/cases/history-zh.png)](docs/readme/cases/history-zh.png)

</details>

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

<a name="以前聊过的几百条记录也能搬进来"></a>

## 只记得「第一步」三个字

前几天改过一句开头，忘了在哪个AI里改的。搜「第一步」，这组示例里有四段对话都提过这三个字。点开Claude那段，草稿下面就是我当时拍板的那句话。

> 就用这版。“早就开始了”这几个字留着，后面那段解释删掉。

[![搜「第一步」找到四段对话，Claude里还留着草稿、修改要求和最后定下的开头](docs/readme/cases/search-dark-zh.png)](docs/readme/cases/search-dark-zh.png)

要是只记得文件名，搜 `开头草稿.txt` 也能找到这段对话。在「附件」里点「查看原文」，就能回到发文件的那条消息。已经存到本机的内容，换了账号也能离线看。

把ChatGPT、Claude、DeepSeek或Alma的导出包，或Google Takeout里的Gemini活动记录拖进「导入与同步 → 文件导入」。Markdown和纯文本笔记也可以一起收进来。[支持的格式](docs/guide.zh-CN.md#导入文件)

ChatGPT导出包超过200 MiB，或者里面有多份编号JSON？直接选原始ZIP，桌面端会按编号读取分片，并提取对话引用的附件。[大小限制和异常处理](docs/guide.zh-CN.md#导入文件)

想找在原工具里归档的对话，打开「筛选 → 来源归档状态」。怀疑同步少了几条，可以在「导入与同步 → 本地同步」展开对应工具，查看识别结果、未收录原因，再决定是否[单独重扫](docs/guide.zh-CN.md#本地来源)。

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

| 平台 | 下载v0.0.31 | 其他格式 |
| --- | --- | --- |
| macOS 14+ · Apple芯片 | [应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.dmg) |
| macOS 14+ · Intel处理器（x86_64） | [应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.zip) | [DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.dmg) |
| Windows x64 | [安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe) | [单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.exe) · [便携ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.zip) |
| Chrome / Edge 116+ | [浏览器扩展](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-browser-extension.zip) | [安装与配对](docs/guide.zh-CN.md#浏览器扩展) |

各安装包大小见[发布页](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.31)。Mac版采用临时签名，未经Apple公证，Windows版未签名。打开前请按[安装指南](docs/guide.zh-CN.md#安装桌面应用)核对[SHA-256](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/SHA256SUMS.txt)。

1. **打开桌面端。** Mac用户请先把MemoDock拖到「应用程序」，从那里打开。[旧版提示更新失败？](docs/guide.zh-CN.md#在应用内升级) 首次启动会自动同步支持的本机历史。在「导入与同步 → 本地同步」里可以逐个开关来源。如果只想看示例，请使用没有个人历史的独立系统账号。
2. **按需配对浏览器扩展。** 解压扩展，在浏览器的扩展管理页开启开发者模式，加载解压后的目录。首次打开扩展时选择「自动保存」或「仅手动保存」。在桌面端打开「导入与同步 → 网页扩展」，点「生成配对码」，把6位数字填到扩展侧栏。自动保存会在回复结束后运行，手动模式下请点「立即同步」。
3. **找回原文。** 打开侧栏顶部的「快速命令」（`⌘ K` 或 `Ctrl+K`），搜一句话或一个文件名。打开结果，点「导入与续聊」就能选择下一个AI。
4. **多台电脑一起用。** 两台电脑都装好0.0.31并连到同一局域网。在常开的电脑上点「设备互联 → 我的设备组 → 一键开启同步」，点「复制同步邀请」。在另一台点「设备互联 → 我有邀请」，粘贴后点「加入并同步」。两台电脑会双向同步整个资料库，请只把邀请私下发给自己的设备。[跨网连接、网盘同步和换机恢复](docs/devices.zh-CN.md)。

**试试上面的例子。** 打开[9段虚构对话和2个文本附件](docs/readme/cases/chats-zh.json)，点 **Download raw file**，把JSON拖进「导入与同步 → 文件导入」。搜「第一步」，打开「那句开头我想留着」。想试项目记忆，把「回答能不能再短一点」和「改完还得像我自己写的」关联到同一个项目，自己选出要记住的几句。

[用蓝染体验课的报名通知和候补安排练习区分「已决定」和「待验证」](docs/guide.zh-CN.md#试用日常对话) · [查看交接稿](docs/images/decisions-zh.png)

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

**同一工具用了多个账号？** 在[本地同步](docs/guide.zh-CN.md#本地来源)展开Claude Code或Antigravity，添加其他账号的来源目录。导入会话前可选择目标库。

**在终端里接手项目。** 在「数据与设置 → 配对与安全」启用[命令行工具](docs/agent-cli.md)，进入项目根目录，运行 `memodock context` 查看上下文，或用 `memodock search "关键词"` 找到原文。

## MCP接入

**换一个Agent继续。** 在「项目接力 → 上下文」看它能带走什么，再从项目根目录启动。项目Stdio和HTTP项目密钥提供6个工具，可以读取上下文、只取上次之后的变化、核对证据和提交候选。查看[开场命令、SDK与记忆交换格式](docs/project-context.md#中文上手)。

原有全库连接提供[10个工具](docs/mcp.md#tools)。在「数据与设置 → MCP接入 → 客户端」选择要接入的工具，预览配置并确认写入，然后在客户端重新加载MCP。用Stdio可以按需启动服务，使用本机Streamable HTTP时请保持桌面端运行。

| Agent要做的事 | 工具 | 返回或写入的内容 |
| --- | --- | --- |
| 查项目记忆 | `read_project_memory` | 按项目完整路径读取已确认且出处仍有效的摘要。 |
| 核对原话 | `recall` | 按估算的Token预算取回原文片段和出处。沿用同一个 `processId` 可跳过已读片段。 |
| 提交新经验 | `propose_project_memory` | 附上来源会话和消息序号，等你在桌面端确认。 |

**只接入可信客户端。** 使用全库连接时，项目筛选只限定当前查询。其他MCP工具仍可检索全库，客户端也可能把取到的内容发送给模型。

[连接步骤](docs/mcp.md#接入步骤) · [客户端配置](docs/mcp.md#clients) · [接口定义](packages/desktop/viva/backend/mcp.json)

## 技术实现

我希望记忆坞能一直开着，想查一句话时随手就能查。我用Go和[Viva](https://github.com/vivaui/viva)构建了桌面端。Mac版ZIP（Apple芯片）为7.6 MiB，Windows安装包为8.7 MiB。全文检索在本机运行，不用先下载模型。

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

在运行macOS 14及以上版本的Mac上安装Go 1.26+、Python 3.9+和Xcode命令行工具。构建脚本会根据本机的Apple芯片或Intel处理器生成对应版本。在仓库根目录执行以下命令。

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
