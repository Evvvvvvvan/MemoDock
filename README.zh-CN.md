<p align="center">
  <img src="packages/desktop/assets/icon.png" width="80" height="80" alt="">
</p>

<h1 align="center">记忆坞（MemoDock）</h1>

<p align="center">
  <strong>在本机搜到原来的对话，换个AI接着做。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> · 简体中文 &nbsp; / &nbsp;
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-viva-arm64.zip">下载macOS版</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-windows-x64.zip">下载Windows预览版</a> ·
  <a href="docs/guide.zh-CN.md">使用指南</a> ·
  <a href="docs/mcp.md">MCP接入</a>
</p>

记得发过一张截图，想不起在哪段对话里？在记忆坞搜文件名，点「查看原文」，就能回到发图时的那条消息。项目在**Antigravity**里做了一半，还可以在Mac上把整段对话导入**Codex**，接着往下做。

记忆坞把编程工具和网页AI里的对话存在本机。你可以离线搜原文，把项目决定和当时的讨论一起记下来，也可以只挑几条消息交给下一个AI。归档和检索免费，无需注册账号或安装模型。

![记忆坞中Atlas项目的对话原文和「导入与续聊」面板](docs/images/handoff-zh.png)

## 开始使用

请先用有仓库访问权限的账号登录GitHub，再下载对应系统的[桌面预览版](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.1)。解压前，用[校验命令](docs/guide.zh-CN.md#安装桌面预览版)算出ZIP的SHA-256值，与[SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/SHA256SUMS.txt)里同名文件的值核对。

| 系统 | 安装包 | 启动方式 |
| --- | --- | --- |
| 搭载Apple芯片的Mac，macOS 14及以上 | [下载Mac版](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-viva-arm64.zip) | 打开`MemoDock.app`。应用采用本机临时签名，未经Apple公证。 |
| Windows x64预览版 | [下载Windows版](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-windows-x64.zip) | 保留解压后的完整目录，运行`MemoDock.exe`。预览版未签名，公式显示为源码，暂不支持直接导入Codex。 |

桌面端默认跟随系统首选语言。想固定用简体中文或英文，可以在「数据与设置」里选择语言，重启后生效。

> [!NOTE]
> 首次启动会自动同步支持的本地来源。在「本地同步」里可以调整来源和同步间隔。浏览器访问本机服务需要配对。如果也想让本机命令行和HTTP MCP客户端提供令牌，请在「数据与设置 → 配对与安全」开启「严格配对」。

**在Mac上从源码运行**，先安装Go 1.26或更高版本和Xcode命令行工具，再到仓库根目录运行以下命令。桌面端无需Node.js。

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

打包方式见[构建说明](CONTRIBUTING.md)和[Windows交叉编译指南](docs/windows-build.md)。

## 在Antigravity停下，换Codex接着做

1. 打开「本地同步」，点Antigravity旁边的「同步」。找到那段对话，核对最后一次问答。
2. 点「导入与续聊 → 导入会话」，选Codex，确认目标项目目录和消息条数。
3. 点「导入 Codex…」，确认后点「打开 Codex 会话」。导入时不会自动发消息。

记忆坞会在本机新建会话。同一项目导入过相同内容时，会复用已有会话。导入会保留用户和助手的完整正文，跳过附件、单独保存的思考过程和工具记录。记忆坞会遮盖常见凭据，但可能有遗漏。请先看一遍原文，你在Codex里继续提问时，历史正文可能会随问题发给模型。

| 接下来用什么 | 怎么继续 |
| --- | --- |
| **macOS上的Codex** | 按上面的步骤直接导入。这个功能用到了Codex的实验性协议，需要本机安装兼容的桌面应用。 |
| **DeepSeek Harness** | 保存v3格式的ZIP，再到Harness里选文件和工作区导入。重复导入会多出一份会话。 |
| **Claude Code** | 保存JSONL，点「复制命令」，在终端执行。需要本机的Claude Code支持从JSONL恢复。 |
| **Antigravity或网页AI** | 切到「续聊稿」，选消息、编辑预览，再复制到目标工具。浏览器扩展还能把续聊稿填进支持的网页输入框。 |

## 留下项目决定，也留下出处

- **找原文和附件。** 记忆坞能读取[11种本地来源](docs/guide.zh-CN.md#本地来源)，用扩展收录[15个网页AI服务](docs/guide.zh-CN.md#浏览器扩展)中的对话，也能导入ChatGPT、Claude、DeepSeek和Gemini的导出文件。中英文都可以搜，附件按文件名或类型查找。
- **把几段讨论放在一起。** 在「项目接力」里按完整工作目录选项目，把不同对话里的消息标成「已决定」「已验证」「待验证」或「下一步」。点「记录进度」，下次选「上次之后」就能看到新收录的消息和标记变化。
- **让下一个AI查到依据。** 点「记住」，对照原文核对摘要。你确认后，其他工具才能通过`read_project_memory`读到这条记忆和出处。原文变了，或决定被替代了，旧摘要就会从结果里移除。

## 数据存在哪儿

对话、索引和附件默认保存在本机的`~/.memodock/`。补下载图片时会访问图片来源站点。续聊稿一旦填入网页，网页就能读到里面的内容。请只给可信客户端接入[MCP](docs/mcp.md)。即使选了某个项目，客户端仍能通过其他工具检索整个归档库。

备份时建议留两份文件。**数据库快照**保存项目关联、进度和记忆，**对话ZIP**带上已归档的附件原件。详见[备份与恢复](docs/guide.zh-CN.md#备份与恢复)。

[使用指南](docs/guide.zh-CN.md) · [MCP配置和工具](docs/mcp.md) · [构建与测试](CONTRIBUTING.md) · [报告安全问题](SECURITY.md)
