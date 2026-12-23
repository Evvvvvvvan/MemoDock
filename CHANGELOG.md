## MemoDock 0.0.20

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/MemoDock-0.0.20-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/MemoDock-0.0.20-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/MemoDock-0.0.20-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/MemoDock-0.0.20-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/MemoDock-0.0.20-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/SHA256SUMS.txt)

### Carry project context into a new session

- **Project handoff → Context** shows short facts and preferences drawn from local conversations. Check the original wording, hide an item or confirm it. The app marks assistant reports as unverified and holds conflicting or outdated suggestions for review.
- **Choose what to share.** Start a trusted client in the project folder with Project Stdio. For an integration limited to a single project, enable strict pairing and create a project key. Share an individual preference only with projects that opt in.
- **For developers**, six project tools, a CLI and a TypeScript SDK let independent clients read changes and submit proposals. Export memory as JSON and import it for review. [Examples and limits](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.20/docs/project-context.md)

Existing connections retain full archive access. Select the project connection explicitly. Local extraction needs no model download. A connected agent can send what it reads to its model provider.

### 换个Agent，接着做同一个项目

- 打开「项目接力 → 上下文」，查看从本机历史中提取的简短事实和偏好。点出处回到原文，也可以隐藏或确认。助手报告会注明待核实，冲突和过期项留给你核对。
- 在项目根目录用「项目Stdio」启动可信客户端。希望把访问限制在指定项目时，开启严格配对并签发项目密钥。个人偏好逐条选择共享，接收项目也要主动开启。
- 开发者可以通过6个项目工具、CLI和TypeScript SDK获取增量、核对证据、提交候选。记忆可以导出为JSON，导入后先审核。[接入示例和限制](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.20/docs/project-context.md#中文上手)

旧连接仍有全库访问权限，请按需选择项目接入。提炼在本机完成，无需下载模型。接入的Agent可能把读取的内容发给其模型服务。

**Upgrade / 升级**

From 0.0.2 or later, choose **Settings &amp; data → General → Check for updates**. On 0.0.1 install manually after backing up your archive. Use the [browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.20/MemoDock-0.0.20-browser-extension.zip) for a new browser installation. The extension stays at 1.2.6.

0.0.2及以上在「数据与设置 → 常规」检查更新。0.0.1请先备份再手动安装。扩展仍为1.2.6。Mac版采用临时签名且未经Apple公证，Windows版未签名，安装前请[核对下载文件](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.20/docs/guide.zh-CN.md#安装桌面应用)。The Mac app is ad hoc signed and unnotarized. Windows builds are unsigned.

## MemoDock 0.0.19

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/SHA256SUMS.txt)

**Trouble updating on a Mac?** Quit MemoDock, drag the app out of the disk image into Applications, eject the image and reopen it from Applications. If 0.0.15 still shows “Update failed”, back up your archive and install the ZIP above. Keep `~/.memodock`. If you chose a custom data directory inside the app, [move it out first](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.19/docs/guide.md#update-memodock).

- **Codex** picks up compressed and archived sessions. When a chat spans several files, MemoDock uses the links and event boundaries to reconstruct the conversation. Antigravity CLI and IDE logs are included too.
- **Pi CLI and oh-my-pi** have separate entries under Local agents. Choose the project, import the chat and run the copied command. Sync again to pick up new turns on that branch.
- **WorkBuddy** hides question wrappers in generated titles and previews. Sync once to repair archived titles, even if the original log has gone. Your messages are unchanged.
- **Reading** now puts questions on the right. Long prompts start collapsed. Search opens the full text, and jumping from an attachment brings that file into view.
- **Updates** detect read-only locations before downloading. When you launch from Finder or Start, the updater can use your system’s manual proxy. It distinguishes storage, folder access and updater launch problems.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-browser-extension.zip) · Reload version 1.2.6 separately to see oh-my-pi in the local source filters.

**Updating from 0.0.2–0.0.18?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.19/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

Thanks to [@xiaoyumuxi](https://github.com/xiaoyumuxi) for the [history import](https://github.com/Evvvvvvvan/MemoDock/pull/3) and [reader](https://github.com/Evvvvvvvan/MemoDock/pull/4) contributions.

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/SHA256SUMS.txt)

**Mac上点更新总是失败？** 先退出记忆坞，把应用从DMG拖到「应用程序」，推出磁盘映像，再从「应用程序」打开。0.0.15如果还提示「更新失败」，先备份，再用上面的ZIP手动安装。请保留 `~/.memodock`。如果把数据目录设在应用包内，[先把归档移出来](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.19/docs/guide.zh-CN.md#在应用内升级)。

- **找回早期对话。** 现在能收录Codex的压缩记录和已归档会话。一段对话分成好几个文件时，记忆坞会核对每一卷的来源和截止位置。Antigravity的CLI和IDE目录也会一起检查。
- **把对话带到Pi或oh-my-pi。** 在「本地Agent」里选好客户端和项目，导入后复制恢复命令，到终端运行。聊完再同步，就能接上这个分支的新消息。
- **WorkBuddy标题还带着`<user_query>`？** 再同步一次就能清理自动标题和预览里的标签。原日志已经移走也能修复，聊天正文照旧保留。
- **长提问先看开头。** 提问靠右显示，搜索命中折叠的部分时自动展开。从附件点「查看原文」，对应的文件也会滚到眼前。
- **升级前检查安装位置。** 从只读位置运行时，记忆坞会说明怎么安装。从访达或开始菜单打开时，更新器也会读取系统的手动代理设置。空间不足、目录没有写入权限或升级助手启动失败时，提示也会告诉你下一步怎么做。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.19/MemoDock-0.0.19-browser-extension.zip) · 如需在扩展的本地来源筛选里看到oh-my-pi，请单独更新到1.2.6。

**从0.0.2至0.0.18升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.19/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.18

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/SHA256SUMS.txt)

Pi CLI sessions now appear in Local agents. Sync the active branch, import a JSONL file, or send a chat to Pi and copy its resume command. Subsequent turns are added to the same archive. Web apps and local agents have separate lists in the desktop app and browser extension.

- **Trae CN** is detected on this computer. Import a Markdown export or opt into local hooks for new prompts and final replies. MemoDock leaves the protected history database alone. To continue in Trae CN, copy the draft, open the app and paste it.
- **ZCode** can read sessions stored across three tables. Sync again to retry databases previously marked empty.
- **WorkBuddy** titles skip system reminders. Sync repairs old automatic titles and keeps the original messages.
- **Windows** opens the local data folder after the settings page finishes drawing, avoiding a crash when Explorer starts.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-browser-extension.zip) · Update the unpacked extension separately to 1.2.5 for grouped filters.

**Updating from 0.0.2–0.0.17?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.18/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/SHA256SUMS.txt)

现在可以在「本地Agent」找到Pi CLI。同步当前分支、导入JSONL，或把另一段对话写进Pi，复制命令就能接着聊。下一次同步会把新消息追加到同一份归档。桌面端和浏览器扩展都把本地Agent与网页AI分开了。

- **Trae CN** 支持本机检测和Markdown历史导入。开启可选的本机钩子后，能收录新提问和最终回复。记忆坞不会读取受保护的历史库。续聊时复制草稿、打开应用，再自行粘贴。
- **ZCode** 支持会话、消息、正文分表存储的版本。曾显示0条的数据库会在下次同步时重读。
- **WorkBuddy** 标题跳过系统提示。同步会修复旧的自动标题，原文保留。
- **Windows** 在设置页面绘制结束后再打开本地数据目录，避免唤起资源管理器时闪退。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.18/MemoDock-0.0.18-browser-extension.zip) · 扩展需单独更新至1.2.5，才能使用分组筛选。

**从0.0.2至0.0.17升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.18/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.17

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/SHA256SUMS.txt)

This release updates [Zod](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5) to 4.6.7 in the TypeScript MCP server and [KaTeX](https://github.com/advisories/GHSA-238p-pmpm-9mq7) to 0.19.1 in the offline math renderer on both desktop platforms. The ten MCP tools keep their existing names, arguments and defaults. Existing archives and client settings need no migration.

Contributors can now follow the [protected pull request process](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.17/CONTRIBUTING.md), read the [code of conduct](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.17/CODE_OF_CONDUCT.md) and [report vulnerabilities privately](https://github.com/Evvvvvvvan/MemoDock/security/advisories/new).

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-browser-extension.zip) · The extension stays at 1.2.4. No extension update is needed.

**Updating from 0.0.2–0.0.16?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.17/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/SHA256SUMS.txt)

本次安全更新将TypeScript版MCP服务使用的[Zod](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5)升级至4.6.7，并将Mac和Windows桌面端的离线公式渲染库[KaTeX](https://github.com/advisories/GHSA-238p-pmpm-9mq7)升级至0.19.1。10个MCP工具的名称、参数和默认值保持一致。原有资料库和客户端配置可以继续使用。

补充了[社区行为准则](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.17/CODE_OF_CONDUCT.md#中文)和[受保护主分支的贡献流程](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.17/CONTRIBUTING.md#中文贡献流程)。发现安全问题时可以[私下报告](https://github.com/Evvvvvvvan/MemoDock/security/advisories/new)。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.17/MemoDock-0.0.17-browser-extension.zip) · 扩展仍为1.2.4，已装该版本的用户无需更新扩展。

**从0.0.2至0.0.16升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.17/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.16

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/SHA256SUMS.txt)

On Windows, search, filter, multi-select, settings and sync icons now show their full top edge. The fix also applies to the large search icon shown when no chats match.

On Windows and macOS, notifications float above the page. Changing the theme, saving or copying keeps controls in place. Attachment previews keep their zoom level when a notification appears or closes.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-browser-extension.zip) · The extension stays at 1.2.4. No extension update is needed.

**Updating from 0.0.2–0.0.15?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.16/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/SHA256SUMS.txt)

Windows上的搜索、筛选、多选、设置和同步等图标现在能完整显示。没有匹配对话时，页面中央的放大镜顶部也能正常显示。

Windows和macOS都改用悬浮轻提示。切换外观、保存或复制时，页面内容保持原位。提示出现和关闭时，附件预览的缩放比例也保持不变。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.16/MemoDock-0.0.16-browser-extension.zip) · 扩展仍为1.2.4，已装该版本的用户无需更新扩展。

**从0.0.2至0.0.15升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.16/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.15

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/SHA256SUMS.txt)

MemoDock’s original code is now available under the [Apache License 2.0](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.15/LICENSE). Both READMEs link to the [LINUX DO](https://linux.do/) community and the [copyright notice](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.15/NOTICE).

The desktop packages and browser extension include LICENSE and NOTICE. Third-party licenses remain in effect. This release makes no changes to how MemoDock reads or stores your chats.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-browser-extension.zip) · Version 1.2.4 includes the license files. No new permissions are required.

**Updating from 0.0.2–0.0.14?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.15/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/SHA256SUMS.txt)

记忆坞的自有代码采用[Apache License 2.0](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.15/LICENSE)开源。中英文首页都提供了[LINUX DO社区友链](https://linux.do/)和[版权声明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.15/NOTICE)。

桌面端和浏览器扩展的发行包都随附LICENSE和NOTICE。第三方组件沿用各自的许可证。此版本不改变对话的读取和存储方式。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.15/MemoDock-0.0.15-browser-extension.zip) · 1.2.4版随包提供许可文件，未增加浏览器权限。

**从0.0.2至0.0.14升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.15/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.14

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/SHA256SUMS.txt)

**See MemoDock in use.** The [English overview](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.14/README.md) cycles through five screens. Watch a session move to Codex, follow an attachment to the original message and see how a project decision keeps its source. Open the still images below the animation to inspect a screen at your own pace.

This release updates the project pages and download links. If you already have 0.0.13, you can read the new guides without reinstalling the app.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-browser-extension.zip) · The optional browser extension remains at 1.2.3.

**Updating from 0.0.2–0.0.13?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.14/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/SHA256SUMS.txt)

**先看看记忆坞怎么用。** [中文首页](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.14/README.zh-CN.md)用五张界面图演示会话迁移、从附件找原话、网页续聊、项目接力和长期记忆。想仔细看某一步，点轮播下方对应的高清原图。

本版更新项目介绍和下载入口。已安装0.0.13的用户可以直接阅读新文档，无需重装。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.14/MemoDock-0.0.14-browser-extension.zip) · 扩展仍为1.2.3版。

**从0.0.2至0.0.13升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.14/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.13

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/SHA256SUMS.txt)

**Find the one answer you remember, even if you forget which app you asked.** The [new sample](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/docs/examples/everyday-en.json) has five fictional chats and two attachments. Try searching for `indigo`. ChatGPT has the workshop invitation, Claude has the waiting list discussion, and the attached notes explain why sign-ups were capped at 60 in a room that seats 80.

**Keep the reason with the decision.** [See the workshop handoff](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/README.md#remember-why-you-decided) with links to the exact messages. Handoff instructions now work for events, study notes and writing projects without assuming you’re working on code.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-browser-extension.zip) · The optional extension stays at 1.2.3. You can [try the sample](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/docs/guide.md#try-five-everyday-chats) with the desktop app alone.

**Updating from 0.0.2–0.0.12?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/SHA256SUMS.txt)

**记得内容，忘了问过哪个AI？** [日常示例](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/docs/examples/everyday-zh.json)里有5段虚构对话和2个附件。搜「蓝染」，能同时找到ChatGPT里的报名通知和Claude里的候补安排。从活动清单回到原话，还能看出为什么教室有80个座位却只开放60个名额。

**把决定和理由一起留给下次。** [看看活动交接稿](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/README.zh-CN.md#过一阵子还记得为什么这么定吗)，每一条都能找到出处。交接稿的中英文说明也改成了通用写法，写稿、备课、办活动时不会再提示核对代码。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.13/MemoDock-0.0.13-browser-extension.zip) · 扩展仍为1.2.3版。只装记忆坞就能[试用日常示例](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/docs/guide.zh-CN.md#试用日常对话)。

**从0.0.2至0.0.12升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.13/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.12

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/SHA256SUMS.txt)

**Project handoffs now follow your language setting.** With the English interface, MemoDock writes the headings, labels and source references in English. It leaves quotes and your own writing in their original language.

**Try the [Atlas walkthrough](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.12/README.md#find-a-chat-by-its-attachment).** Find a test file, jump to the message that mentioned it and see the same conversation open in Hermes. [Compare the handoff with confirmed memory](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.12/README.md#come-back-two-weeks-later) to see why a planned test still needs a result.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-browser-extension.zip) · Version 1.2.3 clarifies what the extension saves and how to search while the desktop app is offline. Local agents work without the extension. The MCP tool descriptions now count Hermes among the 12 local sources.

**Updating from 0.0.2–0.0.11?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.12/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/SHA256SUMS.txt)

**项目交接稿的标题、标记和出处跟随界面语言。** 选英文后，这些说明会用英文。引用的原话和手写内容保留原来的语言。

**用[Atlas示例](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.12/README.zh-CN.md#从附件找回当时的对话)试一遍。** 从测试文件找到当时的提问，看看同一段问答导入Hermes后是什么样。再对照[项目交接稿和已确认记忆](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.12/README.zh-CN.md#过两周再回来分清哪些已决定哪些还没测)，分清哪些事已经定了，哪一步还没测。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.12/MemoDock-0.0.12-browser-extension.zip) · 1.2.3版说明了哪些网页对话会存到本机，断开桌面端后还能搜到什么。只用本机工具时无需安装扩展。MCP工具说明也已把Hermes计入12个本地来源。

**从0.0.2至0.0.11升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.12/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.11

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/SHA256SUMS.txt)

**Take a conversation into Hermes or bring it back.** Sync the active Hermes profile, search for a line you remember and continue in another tool. To go the other way, choose **Import chat → Hermes**, check the project folder and messages, then click **Import now**.

**Open chat** asks Hermes Desktop to jump to the saved session, even if its list is stale. For the CLI, copy the command to resume that session in the same project and profile. Nothing is sent automatically. [See the steps](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.11/docs/guide.md#hermes)

Windows now sends the Hermes, WorkBuddy, ZCode and Grok Bot actions to their registered desktop apps. Links in messages still open only HTTP or HTTPS pages.

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-browser-extension.zip) · Update separately to 1.2.2 to see Hermes as a source. Local transfers work without the extension.

**Updating from 0.0.2–0.0.10?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.11/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/SHA256SUMS.txt)

**Hermes和其他工具之间可以双向续聊了。** 在「本地同步」里选Hermes，搜一句还记得的话，找到原文后可以交给其他工具。反过来，打开任意一段对话，选「导入会话 → Hermes」，核对项目和正文后点「一键导入」。

即使Hermes侧栏还没刷新，也可以点「打开会话」跳到刚才的记录。命令行用户可以复制恢复命令，在同一项目和配置下继续。记忆坞不会帮你发送新消息。[查看步骤](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.11/docs/guide.zh-CN.md#hermes)

Windows版通过系统登记的应用打开Hermes、WorkBuddy、ZCode和Grok Bot。聊天正文里的链接仍然只允许打开HTTP或HTTPS网页。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.11/MemoDock-0.0.11-browser-extension.zip) · 单独更新到1.2.2后，扩展面板也能识别Hermes来源。只用本机工具时无需安装扩展。

**从0.0.2至0.0.10升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.11/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.10

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/SHA256SUMS.txt)

**Open the chat you imported.** OpenCode and Qwen Work Flash could list a title and then refuse to load the first message. Choose a model in that project and reimport the same chat to the same folder to repair missing model IDs. DeepSeek Harness now shows a title on first launch. Cursor can read its updated chat index, including histories split into chunks. WorkBuddy uses the project’s actual directory name and has an **Open chat** action.

For Gemini CLI and OpenCode, copy the command that resumes the exact session. Grok Bot takes an unsent draft up to 1,000 characters. Sign-in and store compatibility still vary by client. [Check your destination](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.10/docs/guide.md#import-chat).

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-browser-extension.zip) · Install version 1.2.1 separately. Keep the destination tab active while the extension checks for an empty composer and confirms the draft stayed in place. It never presses Send.

**Updating from 0.0.2–0.0.9?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.10/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/SHA256SUMS.txt)

**导入后能看到标题，点进去却打不开？** OpenCode和千问办公Flash可能缺少模型信息。先在目标项目里选好模型，把同一段正文再导入原目录，记忆坞会核对后补齐缺失项。DeepSeek Harness首次启动就能显示标题。Cursor兼容新版全局列表和分块历史。WorkBuddy按真实目录保存，导入后可以点「打开会话」。

Gemini CLI和OpenCode可复制命令恢复原会话。Grok Bot可填入最多1,000字符的未发送草稿。部分客户端仍需登录，支持范围取决于本机会话库版本。[按工具查看操作步骤](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.10/docs/guide.zh-CN.md#导入会话)。

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.10/MemoDock-0.0.10-browser-extension.zip) · 请单独更新到1.2.1。让目标标签留在前台，扩展会等待空输入框，填入后再检查整段草稿是否仍然保留。消息由你发送。

**从0.0.2至0.0.9升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.10/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.9

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/SHA256SUMS.txt)

**Find imported conversations in Claude Desktop.** Quit Claude and import your chat to the original project. MemoDock checks the existing transcript and adds a missing Code sidebar entry in compatible workspaces. This also repairs imports made in 0.0.8. [How to reopen a chat](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.9/docs/guide.md#import-chat)

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-browser-extension.zip) · If the desktop workspace can’t be confirmed, MemoDock labels the import **CLI only** and provides the exact resume command. No prompt is sent.

**Updating from 0.0.2–0.0.8?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.9/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/SHA256SUMS.txt)

**导入Claude后，能在Code页找到会话了。** 先退出Claude，把原对话导入同一个项目。记忆坞核对正文，在兼容的桌面工作区里补上缺失的列表项。0.0.8写入的会话也可以这样找回。[查看操作步骤](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.9/docs/guide.zh-CN.md#导入会话)

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.9/MemoDock-0.0.9-browser-extension.zip) · 无法确认桌面工作区时，记忆坞会标明「仅命令行」，并提供恢复这条会话的命令。导入不会发送消息。

**从0.0.2至0.0.8升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.9/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.8

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/SHA256SUMS.txt)

**Import a chat directly into DeepSeek Harness or Claude Code.** Choose from 11 local tools or 15 web apps. Ten local adapters can create sessions in compatible stores. Quit Harness, Cursor or Antigravity first. Antigravity support is experimental. Grok Bot uses Grok on the web. [Destination requirements](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.8/docs/guide.md#import-chat)

[Browser extension ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-browser-extension.zip) · Pair the extension in your default browser to fill an empty chat. The site can read the text immediately. You decide when to send it. Narrow windows and side panels now have room for labels, attachments and settings.

**Updating from 0.0.2–0.0.7?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.8/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/SHA256SUMS.txt)

**把对话直接导入DeepSeek Harness或Claude Code。** 本机工具列表有11项，其中10项可写入兼容的本地会话库。请先退出Harness、Cursor或Antigravity。Antigravity为实验性支持。Grok Bot转到Grok网页填入。[查看各工具的条件](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.8/docs/guide.zh-CN.md#导入会话)

[浏览器扩展ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.8/MemoDock-0.0.8-browser-extension.zip) · 在默认浏览器配对后，可以把正文填进15个网页AI的新对话。网站能读取正文，由你决定是否发送。窄窗口和扩展侧栏里的按钮、附件信息和设置也更容易看清。

**从0.0.2至0.0.7升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.8/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.7

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/SHA256SUMS.txt)

**Attachment buttons now show their full labels.** Some letters at the edges of the buttons could be cut off, particularly in Chinese. The text now fits without shrinking the font or narrowing the filename column.

**Updating from 0.0.2–0.0.6?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.7/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/MemoDock-0.0.7-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.7/SHA256SUMS.txt)

**修复附件按钮文字缺笔。** 「查看原文」和「补全原件」两端的字现在能完整显示，字号、按钮位置和文件名列宽保持不变。

**从0.0.2至0.0.6升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.7/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.6

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/SHA256SUMS.txt)

**Lower memory use when syncing long Codex chats.** MemoDock now reads large session logs one line at a time. It skips the contents of tool output and checks the boundary between log files before combining them.

Your archive stays in place. There’s no need to import old chats again. [Scroll through chats and attachments](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.6/docs/guide.md#search-and-attachments) and return to your place after a restart.

**Updating from 0.0.2–0.0.5?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.6/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/MemoDock-0.0.6-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.6/SHA256SUMS.txt)

**同步长篇Codex会话时，内存占用更低。** 记忆坞逐行读取会话日志，跳过工具回执中不需要归档的内容。遇到同一会话分成多份日志时，先核对分卷交接的位置，再合并记录。

已有对话和附件保留在原来的位置，无需重新导入。[对话和附件列表](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.6/docs/guide.zh-CN.md#搜索对话和附件)都支持连续滚动，重启后可以接着看。

**从0.0.2至0.0.5升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.6/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.5

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/SHA256SUMS.txt)

**Scroll through chats and attachments.** Browse the entire list without changing pages. Check an attachment’s source, switch views or quit and reopen MemoDock. The chat list and the attachment list each remember your position. Scrolling through the list leaves the conversation you’re reading open.

Current search terms and filters are saved locally with the layout. Clear them to return to the full list. **Select all** includes all matching chats, even those off screen. [How list positions work](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.5/docs/guide.md#search-and-attachments)

**Updating from 0.0.2–0.0.4?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.5/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/MemoDock-0.0.5-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.5/SHA256SUMS.txt)

**对话和附件列表都能连续滚动了。** 浏览中间的列表时，右边正在读的对话会保持打开。查看附件原文后返回、切换页面或重启应用，两个列表都会回到各自读到的位置。

当前搜索词和筛选条件会随布局保存在本机。清除筛选可以回到完整列表。「全选结果」包括屏幕外所有符合条件的对话。[查看操作说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.5/docs/guide.zh-CN.md#搜索对话和附件)

**从0.0.2至0.0.4升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.5/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.4

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/SHA256SUMS.txt)

**Scroll through long chats.** Open a chat at the latest message and scroll up as far as you like. The reader no longer stops every ten messages. From a search hit or an attachment’s source, scroll in either direction to read the surrounding conversation. **Jump to latest** takes you back to the end.

**Updating from 0.0.2 or 0.0.3?** Choose **Settings &amp; data → General → Check for updates**. Version 0.0.1 needs a manual install. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.4/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/MemoDock-0.0.4-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.4/SHA256SUMS.txt)

**长对话不用翻页了。** 打开对话后，从最新消息一直往上滚动就能看到更早的内容，不会每10条就停一次。从搜索结果或附件跳到原文，也可以上下滚动看前后聊了什么。点「回到最新」就能回到最后一条。

**从0.0.2或0.0.3升级**，打开「数据与设置 → 常规」，点「检查更新」。0.0.1需要手动安装。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.4/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.3

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/SHA256SUMS.txt)

**Find a file by chat title.** In **Attachments**, try `Offline maps` from the Atlas example. Narrow windows leave more space for long titles. This search is available in the desktop app.

**Keep your draft while you check the source.** If a sync temporarily fails to reload the chat, the last text and draft stay visible. Hide the folder and link in the generated header without rewriting the body. If you edited the header and MemoDock can’t hide it safely, copying pauses. Review the body for private details. If a project reference goes stale, check the draft, select a valid message and choose **Resume editing**.

**Updating from 0.0.2?** Use **Settings &amp; data → General → Check for updates**. If you keep data inside `MemoDock.app`, [back it up](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.3/docs/guide.md#backup-and-restore) and move it outside the app first. Version 0.0.1 needs a manual install. In 0.0.3, **Software update** asks you to review a changed release before downloading. [Updates and rollback](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.3/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/MemoDock-0.0.3-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.3/SHA256SUMS.txt)

**忘了文件名，就搜对话标题。** 在桌面端「附件」里搜Atlas示例标题中的「离线地图」，就能找到 `route-test.txt`。窗口较窄时，列表也会给长标题多留些空间。

**改过的正文可以保留。** 同步后暂时读不到对话时，上次的原文和草稿仍留在屏幕上。隐藏目录和链接只改记忆坞生成的页眉。手动改过页眉、无法自动隐藏时，记忆坞会暂停复制。正文里的私密信息还要自己检查。同一项目里引用的原文失效时，手写稿会留在核对页。选好有效原文后，点「已核对，继续编辑」。

**从0.0.2升级**，请在「数据与设置 → 常规」点「检查更新」。如果数据存在 `MemoDock.app` 内，请先[备份](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.3/docs/guide.zh-CN.md#备份与恢复)，把归档移出应用包再升级。0.0.1需要手动安装。从0.0.3开始，下载前如果发布内容有变，「软件更新」会请你重新核对。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.3/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.2

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-windows-x64.exe)**

[Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-macos-arm64.dmg) · [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/SHA256SUMS.txt)

**Using 0.0.1?** It has no update button. [Back up your archive](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.2/docs/guide.md#backup-and-restore), save your drafts, quit MemoDock and [install 0.0.2](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.2/docs/guide.md#install-the-desktop-app) manually. Check **Settings &amp; data → General** for `0.0.2`. Downloads are public and require no sign-in.

**For future releases**, choose **Check for updates** in General, then **Update and restart**. MemoDock checks GitHub’s latest public release and verifies the download without sending your conversations. It keeps a database snapshot, stored attachments and settings in the local `backups` folder. If the new build fails its startup check, the previous app reopens. Your current database stays in place. [Update and rollback guide](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.2/docs/guide.md#update-memodock)

The Windows executables are unsigned. The Mac app has an ad hoc signature and no Apple notarization. If macOS only warns about an unverified developer, verify the source and checksum first. If you trust this copy, try opening the app, then choose **System Settings → Privacy &amp; Security → Open Anyway** for MemoDock. Stop if the checksum differs or macOS reports damage or malware. [Apple’s instructions](https://support.apple.com/en-us/102445)

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-windows-x64.exe)**

[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-macos-arm64.dmg) · [Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-windows-x64-setup.exe) · [Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/MemoDock-0.0.2-windows-x64.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.2/SHA256SUMS.txt)

**从0.0.1升级**需要手动换一次程序，旧版没有更新按钮。先[备份数据库和附件](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.2/docs/guide.zh-CN.md#备份与恢复)，另存手写稿，退出记忆坞，再[安装0.0.2](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.2/docs/guide.zh-CN.md#安装桌面应用)。在「数据与设置 → 常规」确认版本号为 `0.0.2`。下载无需登录。

**下次升级**，在「常规」里点「检查更新」，有新版时点「升级并重启」。记忆坞从GitHub查询最新版本并校验下载内容，不上传对话。升级前会把数据库快照、已保存的附件和设置留在本机的 `backups` 目录。新版启动失败时会自动重新打开旧版，保留当前数据库。[升级与回退说明](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.2/docs/guide.zh-CN.md#在应用内升级)

Windows程序未签名。Mac版采用临时签名，未经Apple公证。如果Mac只提示“无法验证开发者”，先核对下载来源和校验值。确认信任后，尝试打开一次记忆坞，再到「系统设置 → 隐私与安全性」找到MemoDock，点「仍要打开」。校验值不符、应用已损坏或系统提示有害时，请停止打开。[Apple官方说明](https://support.apple.com/zh-cn/102445)

## MemoDock 0.0.1

**[Mac app ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-macos-arm64.zip) · [Windows standalone EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.exe)**

On Apple silicon with macOS 14 or later, extract the ZIP and open `MemoDock.app`. On Windows x64, double-click the EXE. You can also download the [Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-macos-arm64.dmg), [Windows installer](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64-setup.exe) or [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.zip). Skip **Source code** unless you plan to build the app yourself.

**First desktop release.** Choose a package above. This version has no in-app updater.

1. [Back up your archive](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.1/docs/guide.md#backup-and-restore), save any unfinished draft and quit MemoDock. [Check the download](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.1/docs/guide.md#install-the-desktop-app) against [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/SHA256SUMS.txt).
2. On Mac, keep a copy of the old app and replace it at its usual location. If you used the Windows installer, run the new installer under the same account to update it in place.
3. After launch, check **Settings &amp; data → General** for `0.0.1`.

The Mac app has an ad hoc signature and no Apple notarization. The Windows executables are unsigned. Your system may block the first launch. Keep system protections enabled.

**[Mac应用ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-macos-arm64.zip) · [Windows单文件EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.exe)**

搭载Apple芯片、运行macOS 14及以上版本的Mac，解压后打开 `MemoDock.app`。Windows x64用户双击EXE即可运行。也可选择[Mac版DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-macos-arm64.dmg)、[Windows安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64-setup.exe)或[Windows便携版ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/MemoDock-0.0.1-windows-x64.zip)。请跳过GitHub自动生成的 **Source code**，里面只有源码。

**首个桌面版本。** 从上方选择一个安装包。这个版本还没有应用内更新入口。

1. [备份数据库和附件](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.1/docs/guide.zh-CN.md#备份与恢复)，把没写完的续聊稿另存一份，退出记忆坞。按[校验步骤](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.1/docs/guide.zh-CN.md#安装桌面应用)对照[SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.1/SHA256SUMS.txt)核对下载文件。
2. Mac用户先留一份旧应用，再在原位置替换 `MemoDock.app`。Windows安装版用户用日常账号运行安装包。
3. 重新打开后，在「数据与设置 → 常规」确认版本号是 `0.0.1`。

Mac版采用临时签名，未经Apple公证。Windows程序均未签名。系统可能拦截首次启动，请保持安全防护开启。
