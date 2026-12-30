## MemoDock 0.0.31

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-windows-x64.zip) · [Chrome / Edge 1.2.10](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/MemoDock-0.0.31-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.31/SHA256SUMS.txt)

### 中文 · 按原项目找对话，换个账号接着聊

#### ✨ 新增功能

- **按项目浏览** [#42](https://github.com/Evvvvvvvan/MemoDock/issues/42) 在侧栏切换到「按项目」，搜索路径或展开上级目录。即使两个项目同名，也能分开查看，再按关键词、来源或时间筛选。
- **收录Orca里的对话** [#42](https://github.com/Evvvvvvvan/MemoDock/issues/42) 在「本地同步」分别为Codex和Antigravity添加Orca数据目录。可读取兼容的本地日志和会话库，保留能识别的工作目录，供项目接力引用。
- **导入豆包桌面端对话** [#41](https://github.com/Evvvvvvvan/MemoDock/issues/41) 在「文件导入」的豆包一行选择TXT或Markdown，也可以从剪贴板预览。确认角色和正文后即可搜索、关联项目和生成续聊稿。本版为手动导入。
- **让AI客户端知道如何使用CLI** 在「数据与设置 → 配对与安全」启用CLI后，可以为Codex、Claude Code、Gemini CLI或OpenCode逐个预览并添加指令。修改前会备份原文件，关闭CLI后仍能移除指令。

#### 🎨 体验优化

- **看懂导入条件** [#44](https://github.com/Evvvvvvvan/MemoDock/issues/44) 目标会话库未就绪时，可以重新检查或使用续聊稿。Trae CN换账号后可复制正文到新对话，不会迁移原账号的历史列表。

#### 🐛 问题修复

- **选择WorkBuddy目标账号** [#43](https://github.com/Evvvvvvvan/MemoDock/issues/43) 本机有多个账号时，选择已有会话的账号再导入。同一账号重复导入可复用原记录，选定账号失效后会停止写入。
- **Windows单文件版免改名启用CLI** 下载后可直接启用，下载目录里不会多出bin文件夹。「检测环境」会检查最新PATH，提示是否需要新开终端或处理同名命令冲突。

### English · Find chats by project and continue across accounts

#### ✨ New Features

- **Browse by project** [#42](https://github.com/Evvvvvvvan/MemoDock/issues/42) Choose Projects in the sidebar. Search paths or expand a parent folder to distinguish projects with the same name. Filter their chats by keyword, source or date.
- **Sync Orca chats** [#42](https://github.com/Evvvvvvvan/MemoDock/issues/42) In Local sync, add your Orca data folder separately for Codex and Antigravity. MemoDock reads compatible local logs and chat databases and keeps known working folders for project handoffs.
- **Import Doubao desktop chats** [#41](https://github.com/Evvvvvvvan/MemoDock/issues/41) Choose a TXT or Markdown file in the Doubao row under Files, or preview copied text. Confirm the speakers and messages to search, link a project and create a handoff draft. Import is manual.
- **Show AI tools how to use the CLI** Once the CLI is ready, preview a short note for Codex, Claude Code, Gemini CLI or OpenCode. Confirm each client separately. Existing files are backed up first. You can remove the note even after disabling the CLI.

#### 🎨 Improvements

- **See what a destination needs** [#44](https://github.com/Evvvvvvvan/MemoDock/issues/44) Check again or switch to a draft when a chat store is unavailable. In Trae CN you can paste the text into a new chat after switching accounts. Your history stays in the original account.

#### 🐛 Bug Fixes

- **Choose a WorkBuddy account** [#43](https://github.com/Evvvvvvvan/MemoDock/issues/43) Select an account with existing chats before importing. Repeat imports reuse the matching chat. If that account disappears, the import stops.
- **Enable the CLI on a standalone Windows download** Keep the original EXE name. The launcher stays out of Downloads. Check setup reads the latest PATH and tells you when to open a new terminal or resolve a naming conflict.

感谢Alicecs888贡献Windows CLI和可选指令功能。Thanks to Alicecs888 for [#45](https://github.com/Evvvvvvvan/MemoDock/pull/45) and [#46](https://github.com/Evvvvvvvan/MemoDock/pull/46).

## MemoDock 0.0.30

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-windows-x64.zip) · [Chrome / Edge 1.2.10](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/MemoDock-0.0.30-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.30/SHA256SUMS.txt)

### 中文 · 按账号整理对话，让新会话接着做

#### ✨ 新增功能

- **收录多个账号的对话** 在「导入与同步 → 本地同步」展开Claude Code或Antigravity，添加其他账号的来源目录。导入会话时可以选择目标会话库，写入前请核对账号和路径。
- **导入Alma对话** 把单条对话、多条对话的JSON或含threads.json的备份ZIP拖进「文件导入」。只收录用户和助手的文字，工具调用、思考过程和附件不导入。
- **从终端找回项目记录** 在「数据与设置 → 配对与安全」启用命令行工具。可以按来源搜索、翻看同一会话的消息，或提交一条记忆供审核。默认关闭。

#### 🎨 体验优化

- **接着导入旧对话** 以前通过通用格式导入或从记忆坞对话ZIP恢复的纯文本Alma对话，可以选择「Alma 关联」并提供原始导出。核对已有消息后再追加，保留已有标题和收藏。

#### 🐛 问题修复

- **保留更完整的历史** 多个来源有同一段对话时，切换来源不会用较短的旧副本截掉已保存的消息。普通同步仍尊重本机删除记录。

### English · Keep chats from multiple accounts and pick up a project in the terminal

#### ✨ New Features

- **Add more accounts** Open Claude Code or Antigravity under Import & sync → Local sync and add a source folder. When importing a chat into a client, check the destination account and folder before writing.
- **Import Alma chats** Drop a thread JSON file, an array of threads or a backup ZIP containing threads.json into Files. MemoDock imports user and assistant text only. Tool calls, reasoning and attachments are excluded.
- **Look up project history in the terminal** Enable the CLI under Settings & data → Pairing & security. Filter by source, page through a chat or propose a memory for review. The CLI is off by default.

#### 🎨 Improvements

- **Continue an earlier import** For plain-text Alma chats imported in an earlier version or restored from a MemoDock conversation ZIP, choose Alma: link and provide the original export. MemoDock checks the existing messages before appending and keeps your title and star.

#### 🐛 Bug Fixes

- **Keep the fuller history** Switching between sources for the same chat no longer replaces a longer history with a shorter copy. Regular sync respects local deletions.

## MemoDock 0.0.29

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-windows-x64.zip) · [Chrome / Edge 1.2.10](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/MemoDock-0.0.29-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.29/SHA256SUMS.txt)

### 中文 · 自己决定何时保存网页对话

#### ✨ 新增功能

- **先选择保存方式** 首次使用浏览器扩展1.2.10时，打开扩展弹窗或侧栏，选择「自动保存」或「仅手动保存」。选择前不会收录网页对话。已有的保存设置会保留。
- **按需保存** 自动保存会在回复结束后运行。选「仅手动保存」后，点「立即同步」才会保存当前对话。随时可以在扩展设置中切换。

#### 🎨 体验优化

- **减少浏览器权限** 扩展取消了通用标签页权限和未使用的localhost访问权限。配对后仍通过127.0.0.1连接本机桌面端。扩展内可以直接打开配对指南、桌面下载页和隐私说明。
- **单独更新扩展** 桌面端升级不会替换浏览器扩展。已手动安装的用户请下载本页的扩展ZIP，解压到原目录，再到Chrome或Edge的扩展管理页点「重新加载」。

#### 🐛 问题修复

- **统一项目工作台名称** 客户端内置的0.0.28更新日志已与官网和发布页一致。项目工作台仍从「项目接力」进入。

### English · Choose when to save browser chats

#### ✨ New Features

- **Choose a save mode** Open the popup or side panel in extension 1.2.10 and select Auto-save or Manual only. The extension waits for your choice before saving chats. Existing save preferences are preserved.
- **Save on demand** Auto-save runs after a reply finishes. In Manual only mode, select Sync now to save the current conversation. You can switch modes in extension settings.

#### 🎨 Improvements

- **Fewer browser permissions** The extension no longer requests the general tabs permission or unused localhost access. Pairing still uses 127.0.0.1 on your computer. Open the setup guide, desktop downloads and privacy notice from the extension.
- **Update the extension separately** Updating the desktop app leaves the browser extension in place. For unpacked installations, extract the extension ZIP from this page into the original folder and select Reload in Chrome or Edge extension settings.

#### 🐛 Bug Fixes

- **Consistent workspace name** The desktop release history for 0.0.28 now matches the website and release page. Open Workspace from Project handoff as before.

## MemoDock 0.0.28

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-windows-x64.zip) · [Chrome / Edge 1.2.9](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/MemoDock-0.0.28-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.28/SHA256SUMS.txt)

### 中文 · 项目工作台、设备互联二期与本地数据目录迁移

#### ✨ 新增功能

- **项目工作台** 在「项目接力」选中项目，点「项目工作台」。把记忆、对话和文档放在一起提问，点引用回到原文。团队共享使用自托管服务。
- **设备互联二期** 两台电脑都升级后，在「设备互联」邀请页点「允许跨网直连」，仅本次运行有效。直连受网络和路由器限制，连不上时可用自己的网盘。同步会共享整个对话归档，请只邀请自己的设备。
- **本地数据目录迁移** 在「数据与设置 → 数据与备份」点「更改目录…」，选择本机磁盘上的上级目录，例如从C盘迁到D盘。请先备份，避开网盘同步目录。重启后核对对话、附件和同步设置。原库会保留，确认无误后再自行清理以释放空间。

#### 项目工作台

- **记忆缺口** 把没搜到、匹配弱的问题按项目和提问工具归集。补入已核实的事实，再点「重新检索」验证。
- **统一检索与引用** 一次搜索已确认记忆、对话与文档。按编号查看引用和原文，不开模型也能查证据。
- **文档、附件与混合检索** 解析文字版PDF、TXT、Markdown、JSON、CSV、XML、HTML及所选归档附件。可在关键词检索上启用本机向量和重排。扫描件需先做OCR。
- **提炼与人工审核** 按项目选择规则、本机模型或已配置的Claude Code。可定时处理或回看历史，核对用户原文后再批准候选。
- **Agent逐轮追踪** 按调用者、会话和轮次查看检索引用、公开计划、决定与结果。可回看7天、30天或90天，Token用量为估算。
- **文件交付** 按原始字节存取文件，同内容去重，下载时校验。私有与团队区域分开，单份交付物限5 MiB。
- **仓库学习** 预览已提交代码的结构和Git历史，按需读取已合并PR、评审及讨论。入库前核对版本和出处。
- **记忆关系图** 查看问题、记忆、对话与文档段落之间的相似关系，点节点回到原文。
- **团队共享与联合检索** 为只读成员、编辑成员和项目Agent单独授权或撤权。仅共享选定资料，可按次查询自托管团队知识库。
- **Web、CLI与Linux** 可在浏览器、命令行或Linux独立服务使用。Linux提供Web与CLI，远程访问要求TLS和明确的主机名。
- **并行开发与审批** 每项任务使用独立Git工作树。分开确认方案、本地提交、评审、建PR和合并，结束时可把总结存入知识库。
- **独立MCP与旧接口兼容** 独立工作台MCP按权限提供14个项目Agent工具、8个编辑工具或5个只读工具。原有6个项目工具和10个全库工具保持原权限。

#### 🎨 体验优化

- **用原邀请通过网盘加入** 保持邀请页打开，两端分别授权同一专用同步文件夹或HTTPS WebDAV目录，在另一台电脑点「通过网盘加入」。邀请须在有效期内。恢复后优先直连。两端各自每5分钟检查一次，资料可能要到下一轮才能收到。

#### 🐛 问题修复

- **减少多余上传** 设备恢复直连时立即更新在线状态并撤回本机的备用请求，避免中心继续按旧请求上传。
- **保护访问凭据** 设备归档会拦截包含完整项目或工作台凭据的记录。工作台显示的项目内容会遮盖完整设备邀请。

### English · Project workspace, cross-network sync and local data migration

#### ✨ New Features

- **Project workspace** Select a project in Project handoff and open Workspace. Ask questions across memories, chats and documents. Follow citations to the original text. Teams can share selected knowledge through a self-hosted service.
- **Device sync, phase two** Update both computers. Choose Allow internet access on the Devices invite page for this session. Direct access depends on your network and router. Use your own cloud drive if needed. Only invite your own computers because sync shares your entire chat archive.
- **Move your local data folder** Back up your archive. Under Settings & data → Data & backup, choose Change folder… and select a local parent folder, for example on drive D instead of C. Avoid cloud sync folders. Check chats, attachments and sync settings after restart. Remove the old copy yourself only after verifying the new one.

#### Project workspace

- **Track memory gaps** Group empty and weak results by project and tool. Add a verified fact and run the search again.
- **Ask with sources** Search confirmed memories, conversations and documents together. Open numbered sources and read excerpts without a model.
- **Index documents and attachments** Add text PDFs, TXT, Markdown, JSON, CSV, XML, HTML and selected archived attachments. Combine keywords with optional local embeddings and reranking. Scans need OCR first.
- **Review extracted memories** Choose rules, a local model or your configured Claude Code. Review the original user messages before approving scheduled or historical proposals.
- **Inspect tool calls by turn** Review sources, public plans, decisions and results by agent, session or turn over 7, 30 or 90 days. Token figures are estimates.
- **Exchange artifacts** Store and retrieve original files with integrity checks and separate deduplication for personal and shared files. Each artifact is limited to 5 MiB.
- **Learn from a repository** Preview committed code outlines and Git history. Optionally include merged pull requests, reviews and discussions. Verify sources before importing.
- **Explore the memory map** See related questions, memories, conversations and document sections. Select a node to open its source.
- **Share selected knowledge** Grant and revoke reader, editor or project-agent access. Include a self-hosted team knowledge base in an individual search.
- **Use the web and command line** Open the browser workspace or use the project CLI. Linux supports the standalone web service and CLI. Remote access requires TLS and an explicit host.
- **Run parallel development tasks** Use a separate Git worktree per task. Review the plan, commit, changes, pull request and merge separately. Save a summary to the knowledge base.
- **Connect agents through MCP** The workspace offers 14 project-agent tools, 8 editor tools or 5 reader tools. The existing 6 project tools and 10 archive tools retain their permissions.

#### 🎨 Improvements

- **Join via cloud drive** Keep the invite open and authorize the same dedicated sync folder or HTTPS WebDAV directory on each computer. Use the unexpired invite and select Join via cloud drive. Direct access takes priority when available again. Each device checks every five minutes. New items may take another cycle to arrive.

#### 🐛 Bug Fixes

- **Stop unnecessary uploads** When direct sync resumes, the host sees the member online immediately and the member withdraws its previous fallback request.
- **Protect credentials** Device backups reject records containing complete project or workspace credentials. The workspace masks full device invitations in project excerpts.

## MemoDock 0.0.27

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-windows-x64.zip) · [Chrome / Edge 1.2.9](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/MemoDock-0.0.27-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.27/SHA256SUMS.txt)

### 中文 · 在第一台电脑上点一次，其他电脑用邀请加入

#### ✨ 新增功能

- **一键开启同步** 两台电脑都升级到0.0.27并连到同一网络。在常用电脑打开「设备互联」，点「一键开启同步」。记忆坞会自动取名、选择私网地址和空闲端口，在这台电脑保存加密备份，初始上限为8 GiB。
- **用邀请加入** 点「复制同步邀请」，私下发给自己的另一台电脑。保留管理页，在另一台电脑点「我有邀请」，粘贴后点「加入并同步」。每份邀请限用一次，5分钟内有效。再连接一台时，点「添加同步设备」。
- **了解同步范围** 同步设备可以读取整个资料库，包括对话、思考、附件、记忆和项目路径。请只邀请自己的电脑。开启后立即同步，以后在启动时及每5分钟同步一次，删除只在本机生效。请保持中心电脑在线并运行记忆坞。

#### 🎨 体验优化

- **按需配置** 跨网和仅手动收发可用「高级设置」。旧设备组邀请仍只用来入组。已有网盘和其他同步设置不会自动替换。双向同步的设备可以在「自动同步与备份」确认后复制恢复码，请另存到安全位置。

### English · Start sync on one computer and invite the others

#### ✨ New Features

- **Start syncing in one click** Update both computers to 0.0.27 and connect them to the same network. Open Devices on the computer you keep online and select Start syncing. MemoDock picks a device name, private address and free port. This computer hosts encrypted backups with an initial limit of 8 GiB.
- **Join with an invite** Choose Copy sync invite and send it privately to your other computer. Keep the management page open. On the other computer choose I have an invite, paste it and select Join & sync. Invites are single-use and expire in five minutes. Choose Add sync device to connect more computers.
- **Know what you share** Sync grants access to all chats, reasoning, attachments, memories and project paths. Only invite your own computers. Sync runs immediately, on startup and every five minutes. Deletions stay local. Keep MemoDock running on the host.

#### 🎨 Improvements

- **Choose your setup** Use Advanced for remote access or manual transfers. Regular invitations still only join a group. Existing cloud and sync settings are preserved. On a device with two-way group sync, open Sync & backup and confirm before copying the recovery code. Store it securely.

## MemoDock 0.0.26

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-windows-x64.zip) · [Chrome / Edge 1.2.9](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/MemoDock-0.0.26-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.26/SHA256SUMS.txt)

### 中文 · 在侧栏直接找到设备互联、导入和备份

#### 🎨 体验优化

- **连接另一台电脑** 在侧栏打开「设备互联」，直接管理设备组、局域网收发和自动同步与备份。新电脑没有项目也能加入。要发送当前项目时，仍可从「项目接力」进入。
- **集中管理对话来源** 在「导入与同步」切换文件导入、本地同步和网页扩展。在「数据与设置」管理外观、配对与安全、MCP接入及本机备份。Chrome和Edge扩展1.2.9同步更新了配对提示。
- **更快回到原文** 对话、收藏、附件和项目接力固定在侧栏。阅读页可以直接查找、查看目录、专注阅读或打开续聊预览。项目接力按整理交接、进度记录、记忆概览、待审核和上下文分组。
- **用快捷键直达功能** 按⌘K或Ctrl+K，输入配对码、WebDAV、网盘或MCP。按Esc可回到原页面，保留正在使用的设备邀请和接收预览。

#### 🛠 问题修复

- **避免误选** 切换发送方式和项目时重新勾选对话、记忆和设备。刷新列表时移除已经不符合筛选条件的批量选择。清理附件前请单独备份原件，数据库快照不含附件文件。

### English · Open Devices, imports and backups from the sidebar

#### 🎨 Improvements

- **Connect another computer** Open Devices for device groups, local transfers and automatic sync and backup. You can join a group with an empty library. Open Devices from Project handoff to send from the current project.
- **Manage sources in one place** Import & sync brings together files, local sources and the web extension. Open Settings & data for appearance, pairing and security, MCP and local backups. Chrome and Edge extension 1.2.9 updates the pairing instructions.
- **Find a source and pick up where you left off** Chats, starred chats, attachments and Project handoff stay in the sidebar. The reader brings search, outline, focus and continuation previews closer. Project handoff groups preparation, checkpoints, memories, review and context.
- **Jump to a task** Press ⌘K or Ctrl+K and search for pairing code, WebDAV, cloud or MCP. Press Esc to return without interrupting an active device invite or incoming preview.

#### 🛠 Fixes

- **Keep selections in scope** Switching transfer methods or projects clears selected chats, memories and recipients. Refreshing a list drops selections outside the results. Back up attachment files separately before cleanup. Database snapshots do not contain the files.

## MemoDock 0.0.25

**[Mac (Apple silicon) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-macos-arm64.zip) · [Mac (Intel) ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-macos-x64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-windows-x64.exe)** · [Mac (Apple silicon) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-macos-arm64.dmg) · [Mac (Intel) DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-macos-x64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-windows-x64.zip) · [Chrome / Edge 1.2.8](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/MemoDock-0.0.25-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.25/SHA256SUMS.txt)

### 中文 · 多台电脑一起用，在自己的存储里备份

#### ✨ 新增功能

- **让几台电脑同步同一份历史** 在「项目接力 → 设备互联 → 自动同步与备份」选择自己的同步文件夹、WebDAV或设备组中心。首台生成恢复码并单独保存，其他电脑填入同一码。可选双向同步、仅备份或仅拉取。也可以从自己的HTTPS地址读取加密备份。
- **用自己的电脑管理设备组** 选一台电脑建立中心，填写监听地址和其他设备可达的域名或IP及端口。用一次性邀请加入，查看在线设备，向多台发送或撤销成员。公网映射或VPN由你配置，记忆坞不提供中转服务。
- **临时分享几段对话** 在同一局域网内可直接发一次邀请。收件人核对标题和目标项目后再融合。可选的项目摘要先进入待审核。临时发送不含附件原件和独立思考字段。
- **在Intel Mac上运行记忆坞** macOS 14及以上版本可下载原生Intel版（x64）的ZIP或DMG。搭载Apple芯片的Mac请继续选用arm64版。以后在应用内更新时会自动选择对应架构。

#### 🎨 体验优化

- **侧栏按组展开** 「更多Agent」和「更多网站」始终显示在原位。来源缩进到各自的分组下，点选后保持原位。收起时把子项一起隐藏，父项会显示当前筛选。
- **离线后补齐新记录** 全库同步在启动时和每5分钟运行。不同版本有分歧时保留分支，不联动删除其他设备上的记录。用「立即同步」检查本机发布的内容，原件完好时可补传缺块。请保管好恢复码，记忆坞无法找回它。

### English · Sync multiple computers and back up to your own storage

#### ✨ New Features

- **Keep several computers in sync** Open Project handoff → Devices → Sync & backup. Choose a synced folder, WebDAV or your own device hub. Save the recovery code separately and use it on each computer. Choose two-way sync, backup only or pull only. You can also pull an encrypted backup from your own HTTPS address.
- **Run a device group** Pick a computer to host the hub. Set a listening address and an address reachable from the other computers. Use one-time invitations, see online devices, send to several members or revoke access. You control port forwarding or VPN access. MemoDock runs no relay.
- **Share selected chats** Use a one-time local network invitation. The recipient reviews titles and chooses a project before merging. Project summaries go to review. This transfer skips attachment files and separate reasoning fields.
- **Run MemoDock on an Intel Mac** On macOS 14 or later, download the native Intel (x64) ZIP or DMG. On Apple silicon, keep using arm64. In-app updates stay on the same architecture.

#### 🎨 Improvements

- **Keep your place in the sidebar** More agents and More sites now contain their own indented rows. Selecting one keeps it in place. Collapse the group to hide its children and see the selected filter on the parent row.
- **Catch up after going offline** Full archive sync runs at startup and every five minutes. Divergent versions stay separate. Deletions remain local. Sync now checks locally published records and can replace missing blocks from intact originals. Keep your recovery code safe. MemoDock cannot retrieve it for you.

## MemoDock 0.0.24

**[Mac ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/MemoDock-0.0.24-macos-arm64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/MemoDock-0.0.24-windows-x64.exe)** · [Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/MemoDock-0.0.24-macos-arm64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/MemoDock-0.0.24-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/MemoDock-0.0.24-windows-x64.zip) · [Chrome / Edge 1.2.8](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/MemoDock-0.0.24-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.24/SHA256SUMS.txt)

### 中文 · 找回长对话的前文，用备份补回附件

#### ✨ 新增功能

- **用完整备份补回附件** 如果以前保存的文件丢失或损坏，重新导入带原件的记忆坞ZIP。文件内容与备份记录一致时，记忆坞会把它补回原消息。重新导入后，点开已确认的决定仍能跳到原文。
- **看清网页对话有没有保存** 扩展会区分「已同步到桌面」和「已加入待同步队列」。离线搜索缓存写不下时会单独提示。待发队列已满时会提醒你打开记忆坞，先同步再重试，保留之前未发出的内容。

#### 🎨 体验优化

- **从搜索结果直接回到原话** 搜C++、带重音的文件名或一长串编号时，摘要会优先显示完整匹配。点开结果，更容易找到提到它的那句话或附件。
- **续聊时保留输入框里的草稿** 切换对话或输入框里已有草稿时，扩展会留住你写的内容。网页只接收了部分文字时，不再提示已完整填入。若提示已复制，可从剪贴板粘贴全文。

#### 🐛 问题修复

- **修复滚动网页后早期消息消失的问题** 网页分段加载时，记忆坞会用两次都能看到的消息对齐前后文。不同问题或不同图片得到同一句回复时，不会再把旧回答的附件、思考过程和决定套到新问题上。
- **Gemini标题能跟上网页改名** [#13](https://github.com/Evvvvvvvan/MemoDock/issues/13) 即使浏览器缓存写满过，扩展也会用上次成功同步的标题核对旧记录。你在桌面端手动改过的名字会保留。网页相关修复请同时更新扩展到**1.2.8**，再刷新已打开的页面。
- **重导无编号的旧对话时保留收藏和标签** [#15](https://github.com/Evvvvvvvan/MemoDock/issues/15) 即使导出顺序变了，只要能通过原文和附件认出同一条旧记录，重导就不会多出一份。遇到缺件或空白记录，会保留已有对话，继续导入其他完整记录。已有的重复记录不会自动删除。
- **来源归档状态能跟上客户端** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) 通过文件链接读取正在使用的会话库时，能看到刚提交的变化。遇到多个硬链接、无法核实最新内容时，会提示改用原路径或独立副本。Windows上查阅项目记忆时，桌面端也能继续保存对话。

### English · Keep earlier messages, restore files and preserve decisions

#### ✨ New Features

- **Recover a missing or damaged attachment** Import a MemoDock ZIP that contains the original file. MemoDock checks the contents and puts the file back on the right message. Confirmed decisions still point to the original text.
- **See where your chat was saved** The extension tells you whether a chat reached the desktop or is waiting to sync. It reports a full offline search cache separately. If the queue fills up, earlier chats stay queued. Open MemoDock, let them sync, then retry.

#### 🎨 Improvements

- **Find the message behind a search result** Search for C++, an accented filename or a long identifier. Previews favor complete matches and take you to the message or attachment that matched.
- **Keep your own draft when continuing a chat** If you switch conversations or the editor already contains text, the extension leaves your draft in place. It checks whether the site accepted the full text. If you see a clipboard confirmation, paste the complete draft from there.

#### 🐛 Bug Fixes

- **Keep earlier messages as you scroll** MemoDock uses matching messages to join overlapping sections of long chats. If two questions or images get the same reply, the new answer no longer inherits the old answer’s files, reasoning or confirmed decisions.
- **Keep Gemini titles up to date** [#13](https://github.com/Evvvvvvvan/MemoDock/issues/13) After a browser cache fills up, the next sync can still check the last title that reached the desktop. Manual renames are preserved. For the web fixes, update the extension to **1.2.8** and refresh existing tabs.
- **Keep stars and tags when importing older chats again** [#15](https://github.com/Evvvvvvvan/MemoDock/issues/15) MemoDock checks messages and attachments when a file has no chat IDs or the rows have moved. A unique match keeps the original record, stars and tags instead of adding a duplicate. Incomplete entries leave saved chats intact. Other entries still import. Existing duplicates are left alone.
- **Catch up with your agent’s archive status** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) When a database path is a symbolic link, MemoDock can read recent commits from the original location. It warns you if multiple hard links make the latest changes uncertain and suggests using the original path or a separate copy. On Windows, you can look up project memory while the desktop keeps saving chats.

感谢Alicecs888提供Windows兼容性修复和测试。Thanks to Alicecs888 for the Windows fixes and tests in [PR #25](https://github.com/Evvvvvvvan/MemoDock/pull/25).

## MemoDock 0.0.23

**[Mac ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-macos-arm64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64.exe)** · [Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-macos-arm64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-windows-x64.zip) · [Chrome / Edge 1.2.7](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/MemoDock-0.0.23-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.23/SHA256SUMS.txt)

### 中文 · 多个目录共用项目记忆，反重力新会话自动接手

#### ✨ 新增功能

- **让前端和后端共用一份项目记忆** 在「项目接力」选中前端目录，打开「上下文 → 目录管理 → 添加目录」，选择后端目录并确认。此后从任一目录都能查到双方已有和后续的对话与决定。仅在编辑器里同时打开两个目录不会自动共享。
- **在反重力新会话里接着做** 在「上下文 → 接入Agent」导出开场脚本，把复制的配置合入反重力的hooks.json并启用。新会话可自动带入已确认的决定和项目背景，省去反复粘贴。需要Node.js，开场内容可能随请求发送给所选模型。

#### 🎨 体验优化

- **随时调整共享范围** 在「目录管理」移出目录，原始对话和标记仍保留。任一目录原先关闭了自动提炼，关联后仍保持关闭。旧的HTTP项目密钥只能用于原来的目录集合，需要访问新范围时请重新签发。

#### 🐛 问题修复

- **修复反重力多目录对话可能只归到第一个目录的问题** 升级后同步反重力，记忆坞会重新核对已有会话的目录。所有目录属于同一项目时才会自动归入。暂时无法确定归属的对话仍可在全库搜索。

### English · Share project memory across folders and resume work in Antigravity

#### ✨ New Features

- **Use the same project memory for your frontend and backend** In Project handoff, select the frontend folder, then choose Context → Folders → Add folder and confirm the backend folder. Search past and future chats and decisions from either folder. Opening two folders in your editor alone does not link them.
- **Start a new Antigravity session with project context** Under Context → Connect an agent, save the startup script. Merge the copied entry into Antigravity’s hooks.json and enable it. New sessions can load confirmed decisions and project background without copying them by hand. This requires Node.js. Your client may send the context to its selected model.

#### 🎨 Improvements

- **Change which folders share memory** Remove a folder under Folders to separate it while keeping the original chats and marks. If extraction was off in any folder, it stays off when you link them. Existing HTTP project keys work only for their original folder set. Issue a new key to grant access to the changed set.

#### 🐛 Bug Fixes

- **Fixed Antigravity chats being assigned to the first folder only** Sync Antigravity after updating to recheck existing chats. A chat spanning several folders joins a project automatically only when all those folders belong to it. You can still find unassigned chats by searching the full archive.

## MemoDock 0.0.22

**[Mac ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/MemoDock-0.0.22-macos-arm64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/MemoDock-0.0.22-windows-x64.exe)** · [Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/MemoDock-0.0.22-macos-arm64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/MemoDock-0.0.22-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/MemoDock-0.0.22-windows-x64.zip) · [Chrome / Edge 1.2.7](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/MemoDock-0.0.22-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.22/SHA256SUMS.txt)

### 中文 · Trae CN在沙箱里也能收录新问答

#### ✨ 新增功能

- **只授权收录目录** [#18](https://github.com/Evvvvvvvan/MemoDock/issues/18) 如果Trae CN的Hooks运行日志提示拒绝写入，在「本地同步 → Trae CN」点击「授权收录目录」，无需关闭沙箱。确认后，所有项目的沙箱命令都能读写这个目录里的明文问答。可在同一位置撤销授权，已保存的对话会保留。

#### 🎨 体验优化

- **看清新对话有没有写入** [#8](https://github.com/Evvvvvvvan/MemoDock/issues/8) 检测到Trae CN后，如果已经登记收录命令但目录里还没有文件，记忆坞会显示「待写入」。展开来源即可看到在哪里打开全局Hooks、查看运行日志和验证同步。

#### 🐛 问题修复

- **修复开启收录后新问答仍可能缺失的问题** [#18](https://github.com/Evvvvvvvan/MemoDock/issues/18) 开启收录时会提前建好专用目录，也能识别带UTF-8签名的配置和事件。确认权限后，在Agent里新建一次问答，等回复完成再点「同步」。之前没写入的对话仍需从Trae CN导出Markdown后导入。

### English · Capture new Trae CN chats with the sandbox on

#### ✨ New Features

- **Grant access to the capture folder only** [#18](https://github.com/Evvvvvvvan/MemoDock/issues/18) If the Trae CN Hooks log reports a write denial, choose Local sync → Trae CN → Grant folder access. The sandbox stays on. Once you confirm, sandboxed commands across all projects can read and change plain-text chats in this folder. You can revoke access here without deleting saved chats.

#### 🎨 Improvements

- **See when capture is still waiting** [#8](https://github.com/Evvvvvvvan/MemoDock/issues/8) When MemoDock detects Trae CN and registers the commands but finds no capture files, it shows Waiting. Expand Trae CN to see where to enable global Hooks, check the run log and verify sync.

#### 🐛 Bug Fixes

- **Fixed missing messages after enabling capture** [#18](https://github.com/Evvvvvvvan/MemoDock/issues/18) MemoDock now prepares the capture folder up front and accepts configuration files and events with a UTF-8 byte order mark. After checking permissions, start a new Agent chat, wait for the reply and click Sync. To recover missed chats, export them from Trae CN as Markdown and import them into MemoDock.

### Install and give feedback · 安装与反馈

On 0.0.2 or later, use **Settings &amp; data → General → Check for updates**. On 0.0.1, back up your archive and install manually. On an earlier version, read this page before updating. The desktop updater does not replace the extension. The Mac build is ad hoc signed and unnotarized. Windows builds are unsigned. [Verify your download](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.22/docs/guide.md#install-the-desktop-app).

0.0.2及以上版本可在「数据与设置 → 常规」检查更新。0.0.1请先备份，再手动安装。使用旧版时，升级前可在本页阅读说明。桌面更新不会替换浏览器扩展。Mac版为临时签名，未经Apple公证，Windows版未签名。请按[安装指南](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.22/docs/guide.zh-CN.md#安装桌面应用)核对下载文件。

[Report a problem or suggest a feature · 报告问题或建议功能](https://github.com/Evvvvvvvan/MemoDock/issues/new/choose) — Both templates accept Chinese or English. 两种模板均可用中文或英文填写。

## MemoDock 0.0.21

**[Mac ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/MemoDock-0.0.21-macos-arm64.zip) · [Windows EXE](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/MemoDock-0.0.21-windows-x64.exe)** · [Mac DMG](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/MemoDock-0.0.21-macos-arm64.dmg) · [Windows installer / 安装包](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/MemoDock-0.0.21-windows-x64-setup.exe) · [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/MemoDock-0.0.21-windows-x64.zip) · [Chrome / Edge 1.2.7](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/MemoDock-0.0.21-browser-extension.zip) · [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v0.0.21/SHA256SUMS.txt)

### 中文 · 大包一次导入，归档对话也能找

#### ✨ 新增功能

- **支持按来源归档状态筛选对话** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) 现在可以单独查看在原AI工具中已归档、未归档的对话，并与来源、时间、标签、关键词等条件组合筛选。对于无法确认归档状态的对话，将单独标记为「状态未知」。
- **内置版本更新日志** 检查更新时即可预览新版本的功能变化和下载大小，决定是否升级。升级后首次启动会自动展示本次更新内容，之后也可随时在「数据与设置 → 常规 → 更新日志」中离线查阅历代版本的更新记录，支持中英文切换。

#### 🎨 体验优化

- **本地同步更透明，支持按来源重新扫描** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) 优化全部15个本地Agent的同步统计，清晰区分本机文件数、可识别会话数、已收录会话数和本轮未变化数量。展开来源即可查看文件缺失、解析失败、重复记录等情况，并单独重新扫描指定来源，尝试补录遗漏的对话。

#### 🐛 问题修复

- **修复ChatGPT大型导出文件无法导入及多分片漏导的问题** [#15](https://github.com/Evvvvvvvan/MemoDock/issues/15) 桌面端现在可以直接导入超过200 MiB的ChatGPT原始ZIP文件，无需手动解压或拆分。自动识别并按顺序读取全部对话分片，同时保存关联的图片和文档。单个附件仍限制为200 MiB。
- **修复Codex分叉会话可能被错误合并的问题** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) 从同一段对话分出的多个会话现在能够独立识别和收录。归档或取消归档后再次同步，对话状态会随之更新，避免重复收录或遗漏历史记录。
- **修复Gemini网页会话标题重复的问题** [#13](https://github.com/Evvvvvvvan/MemoDock/issues/13) 修复切换不同历史会话时，错误使用第一条会话标题的问题。重新同步时会自动纠正能够核实的旧错误标题，并保留用户手动修改的名称。需同时将浏览器扩展更新至**1.2.7**。

### English · Import large exports and find archived chats

#### ✨ New Features

- **Filter conversations by their original archive status** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) View conversations archived or active in their original AI applications. Combine archive status with source, date, tags, and keyword filters. Conversations without a reliable archive status are marked as Unknown.
- **Built-in changelog** Preview new features, improvements, and download sizes before deciding whether to update. After an upgrade, MemoDock automatically shows what’s new on the first launch. Browse the complete version history offline anytime under Settings & Data → General → Changelog, available in English and Chinese.

#### 🎨 Improvements

- **More transparent local sync and individual source rescanning** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) All 15 local agent integrations now distinguish between detected files, identifiable conversations, saved conversations, and unchanged items. Expand a source to investigate missing files, parsing errors, or duplicate records, and rescan individual sources to recover missing conversations.

#### 🐛 Bug Fixes

- **Fixed large ChatGPT ZIP imports and missing conversations in multi-part exports** [#15](https://github.com/Evvvvvvvan/MemoDock/issues/15) The desktop app now imports original ChatGPT ZIP archives larger than 200 MiB directly, without manual extraction or splitting. All numbered conversation files are processed in order, along with their associated images and documents. Individual attachments remain limited to 200 MiB.
- **Fixed incorrect merging of forked Codex conversations** [#16](https://github.com/Evvvvvvvan/MemoDock/issues/16) Conversations branched from the same history are now identified and saved independently. Archiving or unarchiving a conversation updates its status on the next sync, helping prevent duplicate entries and missing history.
- **Fixed duplicate conversation titles on Gemini** [#13](https://github.com/Evvvvvvvan/MemoDock/issues/13) Switching between Gemini conversations no longer causes them to inherit the first conversation’s title. Resyncing automatically corrects verifiable incorrect titles while preserving manually renamed conversations. Requires browser extension **1.2.7**.

### Install and give feedback · 安装与反馈

On 0.0.2 or later, use **Settings &amp; data → General → Check for updates**. On 0.0.1, back up your archive and install manually. On an earlier version, read this page before updating. The desktop updater does not replace the extension. The Mac build is ad hoc signed and unnotarized. Windows builds are unsigned. [Verify your download](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.21/docs/guide.md#install-the-desktop-app).

0.0.2及以上版本可在「数据与设置 → 常规」检查更新。0.0.1请先备份，再手动安装。使用旧版时，升级前可在本页阅读说明。桌面更新不会替换浏览器扩展。Mac版为临时签名，未经Apple公证，Windows版未签名。请按[安装指南](https://github.com/Evvvvvvvan/MemoDock/blob/v0.0.21/docs/guide.zh-CN.md#安装桌面应用)核对下载文件。

[Report a problem or suggest a feature · 报告问题或建议功能](https://github.com/Evvvvvvvan/MemoDock/issues/new/choose) — Both templates accept Chinese or English. 两种模板均可用中文或英文填写。

## MemoDock 0.0.20

### English · Switch agents mid-project

- **Skip the recap** After syncing, open Project handoff → Context to see short facts, recent requests and preferences extracted locally. Follow a reference to the original message or hide a detail. No model download is needed.
- **Check what is actually known** An assistant’s report stays unverified. Review conflicting or outdated items and agent proposals before accepting them. You can edit or withdraw an item.
- **Switch tools** Use the launch options in Context for Pi or oh-my-pi, or pipe the project prompt into Codex CLI. Some MCP clients still need to request context explicitly.
- **Limit access** Existing MCP connections can still read the whole archive. Use strict pairing and a project key to limit access. Sharing preferences requires both projects to opt in. Online agents can send context to their provider.
- **Connect another client** Use six project tools, the CLI or the TypeScript SDK to check sources, follow changes per client and propose entries. JSON imports wait for review and skip duplicates.

### 中文 · 让新Agent接手项目

- **少讲一遍项目背景** 同步历史后，在「项目接力 → 上下文 → 自动装载」查看项目事实、近期要求和偏好。点出处核对原话，不想再带入的内容可以隐藏。提炼在本机运行，无需下载模型。
- **分清结论和猜测** 助手说“已完成”会标为待核实。冲突、过期内容和外部提案进入「需要核对」，你可以编辑、确认或撤下。
- **换工具接着做** 在「接入Agent」查看启动方式。Pi和oh-my-pi可从项目目录带入背景，Codex CLI可从标准输入接收。只配置MCP时，有些客户端仍需主动读取上下文。
- **决定其他工具能看什么** 原有MCP仍可读全库。给第三方只开放一个项目时，开启严格配对，单独签发项目密钥。跨项目共享偏好需要两边都选中。接入在线模型时，客户端可能将读取的内容发给模型服务。
- **自己接入其他工具** 6个项目工具、命令行和TypeScript SDK都能查出处、按客户端读取变化并提交候选。导出的JSON可迁移记忆，导入后先审核，重复导入会跳过。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.20)

## MemoDock 0.0.19

### English · Recover chats and Pi branches

- **Find the earlier messages** Sync Codex or Antigravity again. MemoDock checks compacted and archived Codex logs, verifies where split files meet, and reads both Antigravity CLI and IDE folders.
- **Choose the right client** Select Pi or oh-my-pi under Local agents, import a chat and copy the resume command. Later syncs append to that branch. Extension 1.2.6 adds oh-my-pi to the source filter.
- **Read past the clutter** Resync WorkBuddy to remove query tags from automatic titles and previews. Search expands matching parts of long questions. Opening a source from an attachment also brings that file into view.
- **Understand update failures** If you opened a read-only disk image, the app explains where to copy it. Updates use manual system proxy settings and distinguish low space, write permissions and helper failures.

### 中文 · 找回旧对话，接续Pi分支

- **找回前半段** 再同步一次Codex或Antigravity。压缩和归档的Codex记录、分卷日志以及反重力的CLI和IDE目录都会检查，分卷接得上才合并。
- **选对续聊工具** 在「本地Agent」分别选择Pi或oh-my-pi，导入后复制对应恢复命令。继续问答并同步时，新消息会接在原分支。扩展1.2.6可在来源筛选中找到oh-my-pi。
- **清理标题，定位原话** 再同步WorkBuddy可去掉自动标题和预览里的query标签。长提问先显示开头，搜索命中时自动展开。从附件点「查看原文」也能定位具体文件。
- **看清升级为何失败** 从只读DMG启动时会提示先复制应用。更新器支持系统手动代理，并区分空间不足、无写权限和助手无法启动。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.19)

## MemoDock 0.0.18

### English · Pi, Trae CN and local sync

- **Continue in Pi** Sync Pi CLI, import a JSONL file or send another chat into Pi. Run the copied resume command and sync again to append replies to the same branch.
- **Choose the right source** The desktop and extension list local agents separately from web apps, so a web chat and its command-line counterpart are easier to tell apart.
- **Bring in Trae CN** Detect the app and import exported Markdown. An optional local hook records future questions and final replies across your projects. Protected history stays untouched. Paste your draft yourself to resume.
- **Fix empty lists and a Windows crash** Resync ZCode to reread split databases that showed zero chats. WorkBuddy skips system prompts in titles. Windows waits for drawing to finish before opening File Explorer.

### 中文 · Pi续聊与本地同步修复

- **在Pi里继续** 在「本地同步」选择Pi CLI或导入JSONL，也能把其他问答写入Pi。复制恢复命令到终端，续聊后再同步，新消息会追加到同一分支。
- **区分本地和网页来源** 桌面端和扩展将本地Agent与网页AI分开列出。同名工具有多种入口时，可以直接选中要查的来源。
- **收录Trae CN** 可检测本机应用并导入导出的Markdown。可选钩子只从启用后收录新提问和最终回复，覆盖当前用户的所有项目。历史加密库不会被读取，续聊需自行粘贴草稿。
- **解决空列表和闪退** ZCode曾显示0段时，再同步即可重读分表数据库。WorkBuddy会跳过系统提示生成标题。Windows打开本地数据目录时，先等页面绘制完成再唤起资源管理器。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.18)

## MemoDock 0.0.17

### English · MCP and math security updates

- **Keep your MCP settings** The TypeScript MCP service now uses Zod 4.6.7. Its ten tools keep their names, arguments and defaults, so existing clients can reconnect without edits.
- **Read equations offline** Both desktop apps ship KaTeX 0.19.1. Updating the app replaces the renderer while keeping your archive and its conversations.
- **Report sensitive issues privately** The repository explains how to contribute through protected branches, follow the community guidelines and send private security reports.

### 中文 · MCP和公式组件安全更新

- **MCP客户端照常用** TypeScript版MCP使用的Zod升级至4.6.7。原有10个工具的名称、参数和默认值保持一致，已接入的客户端无需重配。
- **离线阅读公式** 两端的KaTeX升级至0.19.1。升级桌面应用即可使用随包组件，保留原来的资料库，无需重新导入。
- **报告安全问题** 仓库补充了社区规范、受保护分支贡献流程及私密报告入口。遇到敏感问题时可以私下说明，避免把细节发在公开Issue。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.17)

## MemoDock 0.0.16

### English · Clear icons, steady pages

- **See the whole icon on Windows** Search, filter, select, settings and sync icons keep their top edges. The empty search view also shows the full magnifying glass.
- **Keep reading after an action** Saving, copying or changing the theme shows a temporary message over the page. Lists stay in place and attachment zoom stays put. Dismiss the message or let it fade.

### 中文 · 图标完整，页面不跳动

- **Windows图标显示完整** 搜索、筛选、多选、设置和同步按钮不再缺少顶部。搜索没有结果时，页面中央的放大镜也能完整显示。
- **操作后继续阅读** 保存、复制或切换外观时，提示悬浮在内容上方。页面保持原位，附件缩放不变。提示可手动关闭，也会自行消失。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.16)

## MemoDock 0.0.15

### English · Licenses in every package

- **Review terms offline** MemoDock’s own code uses the Apache License 2.0. Desktop packages and extension 1.2.4 include LICENSE and NOTICE. Third-party components keep their own licenses.
- **Keep the same archive** This release updates licensing and homepage links. Chat storage and reading behavior stay the same, and the extension asks for no additional browser permissions.

### 中文 · 离线查阅开源许可

- **确认使用和分发条件** 记忆坞自有代码采用Apache License 2.0。桌面安装包和扩展1.2.4都附带LICENSE和NOTICE，离线也能查阅。第三方组件保留各自许可。
- **继续使用现有资料库** 这版调整许可说明和首页入口，未改变对话的读取或存储方式，扩展也未增加浏览器权限。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.15)

## MemoDock 0.0.14

### English · Five workflows in pictures

- **Find the right control** Both homepages show chat migration, tracing a file to its source, continuing on the web, handing off a project and keeping decisions. Open the full-size images below the slideshow for details.
- **Already using 0.0.13?** This release focuses on the homepage and download links. View the examples online without reinstalling the app or updating the extension.

### 中文 · 图解五种常用操作

- **找对操作入口** 中英文首页用实际界面演示会话迁移、从附件找原话、网页续聊、项目接力和长期记忆。点轮播下面的高清图，可以看清按钮位置。
- **已经装了0.0.13** 这一版主要整理介绍和下载入口。直接读新版首页就能看示例，无需重装应用或更新扩展。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.14)

## MemoDock 0.0.13

### English · Find a past decision

- **Search across assistants** Try the everyday sample with five fictional chats and two attachments. A single search for the workshop finds the registration notice and the waitlist plan across assistants without an extension.
- **Keep the reasoning** Follow the workshop handoff to see why a room with 80 seats only accepts 60 attendees. Both languages use wording that fits writing, teaching and planning as well as coding.

### 中文 · 凭关键词找回决定

- **跨平台搜同一件事** 导入日常示例后搜“蓝染”，能同时找到ChatGPT的报名通知和Claude的候补安排。5段虚构对话和2个附件可直接试用，无需配对扩展。
- **保留决定背后的原因** 在活动交接稿中点出处，可以查到80个座位为何只开放60个名额。中英文交接稿改用通用措辞，写作、备课、办活动时也适用。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.13)

## MemoDock 0.0.12

### English · Bilingual handoffs

- **Share across languages** Headings, status labels and reference captions follow the interface language. Quotations and your own notes keep their original wording for review.
- **Try Atlas** Trace a test file to its question and see the same exchange in Hermes. Compare the handoff with confirmed memory to separate decisions from tests still to run.
- **Know what stays available** Extension 1.2.3 explains what it saves locally and what you can still search when the desktop disconnects. Local-only workflows do not require it.

### 中文 · 双语交接，保留原话

- **切换语言后放心交接** 标题、状态标记和出处说明跟随界面语言，引用的原话和手写内容保持原样。发给另一位同事前，仍能按原文核对。
- **用Atlas走一遍** 从测试附件回到提问，查看这段问答导入Hermes后的样子。对照交接稿和已确认记忆，就能区分已决定的事项和未完成的测试。
- **看清扩展保存范围** 扩展1.2.3说明了哪些网页内容会留在本机，以及桌面断开后仍能搜索什么。只用本地工具时无需安装扩展。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.12)

## MemoDock 0.0.11

### English · Continue a chat in Hermes

- **Find earlier answers** Choose Hermes in Local sync, search for a phrase and hand the result to another client. Extension 1.2.2 also recognizes Hermes as a source.
- **Reopen the imported chat** Review the project and messages before importing into Hermes. Use Open chat if the sidebar hasn’t refreshed, or copy the resume command for the same project and profile. You send the next message.
- **Open the registered Windows app** Hermes, WorkBuddy, ZCode and Grok Bot use registered applications. Links in chat text remain limited to HTTP and HTTPS.

### 中文 · Hermes双向续聊

- **从Hermes找原话** 在「本地同步」选择Hermes，搜一句还记得的话。找到原文后，可以像处理其他来源一样把问答交给另一款工具。扩展1.2.2也能筛选Hermes。
- **导入后直接接着聊** 选择Hermes作为目标，核对项目和正文后导入。侧栏未刷新时点「打开会话」，或复制命令回到原项目和配置。不会代你发送消息。
- **Windows按系统配置打开** Hermes、WorkBuddy、ZCode和Grok Bot可以通过已登记的应用打开。正文中的网页链接仍只允许HTTP和HTTPS。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.11)

## MemoDock 0.0.10

### English · Reopen imported chats

- **Supply the missing model** If OpenCode or Qianwen Office Flash shows only a title, choose a model in the target project and reimport the same messages into the same directory. MemoDock checks the match before filling missing fields.
- **Resume in your client** Harness shows titles on first launch. Cursor supports newer lists and split history. WorkBuddy opens the right folder. Copy a resume command for Gemini CLI or OpenCode, or fill a Grok Bot draft of up to 1,000 characters.
- **Avoid duplicate pastes** Update the extension to 1.2.1 separately. Keep the tab in front while it waits for an empty editor and checks that the entire draft remains. Send it when ready.

### 中文 · 导入后能继续对话

- **补齐模型信息** OpenCode或千问办公Flash只显示标题时，先在目标项目选好模型，再把相同正文导入原目录。记忆坞核对后补缺失项。
- **按工具恢复** DeepSeek Harness首次启动可见标题，Cursor适配新版列表和分块历史，WorkBuddy可在正确目录打开。Gemini CLI和OpenCode提供恢复命令，Grok Bot可填入最多1,000字符的未发送草稿。
- **减少网页重复粘贴** 单独更新扩展至1.2.1，让目标页留在前台。扩展等输入框空闲后填入，再核对草稿是否完整保留，最后由你决定发送。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.10)

## MemoDock 0.0.9

### English · Restore Claude listings

- **Restore a missing entry** Quit Claude and import the same messages into the same project. If the text matches, MemoDock restores the listing in a compatible desktop workspace, including imports made with 0.0.8.
- **Use the terminal when needed** If the workspace can’t be identified, the app marks it as CLI only and gives you a resume command. Importing sends no new prompt.

### 中文 · Claude列表找回会话

- **找回列表里缺少的记录** 退出Claude，把原对话重新导入同一项目。正文一致时，记忆坞会给兼容的桌面工作区补上缺少的列表项，0.0.8导入的也适用。
- **无法识别桌面工作区时** 看到「仅命令行」时，复制提供的恢复命令在终端继续。导入本身不会向Claude发送新问题。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.9)

## MemoDock 0.0.8

### English · Claude and DeepSeek imports

- **Transfer a conversation** Review a chat before writing it to a compatible session store. Ten of the eleven listed local tools support writes. Quit Harness, Cursor or Antigravity first. Antigravity support is experimental.
- **Continue on the web** Pair the extension in your default browser to fill drafts in 15 web apps. Grok Bot uses the Grok website. A site can read text once filled, so review the draft before transferring it.

### 中文 · 迁入Claude与DeepSeek

- **迁移整段问答** 从原文选择目标客户端，核对后直接写入兼容的本地会话库。11个本地工具中有10个支持写入。写入Harness、Cursor或Antigravity前请先退出目标程序，Antigravity仍为实验性支持。
- **在网页继续** 配对默认浏览器中的扩展后，可将内容填入15种网页AI的新对话。Grok Bot通过Grok网页继续。填入后网站就能读取内容，请先检查再决定是否发送。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.8)

## MemoDock 0.0.7

### English · Readable file actions

- **Tell the actions apart** The labels for viewing a source and retrieving an original file no longer clip at either end. The type size, button positions and filename column width stay the same.

### 中文 · 附件按钮不再缺字

- **看清操作再点击** 「附件」列表里的「查看原文」和「补全原件」完整显示首尾文字。原来的字号、按钮位置和文件名列宽保持不变。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.7)

## MemoDock 0.0.6

### English · Lighter Codex sync

- **Read large files incrementally** MemoDock reads Codex logs line by line and skips tool output that doesn’t belong in the archive. It no longer has to hold that large output in memory.
- **Join the right parts** If a chat spans several files, MemoDock checks where the parts meet before joining them. Existing conversations and files stay in place without a fresh import.

### 中文 · 大日志同步更省内存

- **处理大日志** 同步时逐行读取会话文件，跳过不需要归档的工具回执，避免为大段无关输出占用整块内存。
- **接上分卷** 一段对话分成多份日志时，先核对分卷的衔接位置再合并。原有对话和附件留在原位，升级后无需重新导入。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.6)

## MemoDock 0.0.5

### English · Resume long lists

- **Keep two reading positions** Scroll continuously through chats and files without closing the conversation on the right. Each list remembers its own position when you switch pages, follow a source or reopen the app.
- **Work with all matches** Search terms and filters stay on your device. Clear them to return to the full list. Select all results includes matches off screen, so check the filters before a bulk action.

### 中文 · 记住列表阅读位置

- **对话和附件分别记位置** 两个列表都能连续滚动。浏览列表不会关掉右侧正文，从附件跳回原文、切换页面或重启后都可以回到原来的位置。
- **筛选后批量处理** 搜索词和筛选条件保存在本机。清除条件回到完整列表。「全选结果」包含屏幕外的匹配项，批量操作前可先核对筛选范围。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.5)

## MemoDock 0.0.4

### English · Scroll through long chats

- **Scroll into earlier turns** Scroll up from the latest reply to load older messages. You can keep reading past each group of ten without switching pages.
- **Check the surrounding discussion** Open the source of a search result or an attachment, then scroll either way. Return to the latest message in one click when you’re done.

### 中文 · 长对话连续阅读

- **连续看早期消息** 从最新消息向上滚动，记忆坞会继续加载更早的问答，无需每10条翻一次页。
- **先看上下文，再回到最新** 从搜索结果或附件跳到原文后，向上或向下读前后讨论。看完点「回到最新」即可继续。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.4)

## MemoDock 0.0.3

### English · Find files and keep drafts

- **Search without a filename** Type part of the conversation title in Attachments. In the Atlas example, search for the offline map to find route-test.txt. Long titles have more room in narrow windows.
- **Keep working after a source changes** If a sync temporarily hides a chat, its text and draft stay on screen. When a project reference breaks, choose a valid source, confirm it and continue editing.
- **Review before copying** Path and link masking applies to the generated header. Copying pauses if your edits prevent safe masking. Check the body yourself for private information.
- **Recheck the download** The updater rechecks the release before downloading. On Mac, an archive inside the app bundle blocks replacement until you move your data outside it.

### 中文 · 找回附件，保留草稿

- **忘了文件名也能找** 在「附件」里输入对话标题中的词。例如搜Atlas示例的“离线地图”，就能找到route-test.txt。窄窗口也给长标题留出更多空间。
- **原文暂时不可用时** 同步后读不到对话时，保留屏幕上的原文和草稿。项目引用失效时，选好有效原文再点「已核对，继续编辑」，不用重写。
- **复制前检查隐私** 隐藏目录和链接只影响自动生成的页眉。手改页眉导致无法安全遮盖时会暂停复制。正文中的私密信息仍需自行检查。
- **升级前多一道检查** 下载前复查发布文件，避免安装已撤回的包。Mac归档放在应用包内时会阻止原位升级，先把资料移到应用外再试。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.3)

## MemoDock 0.0.2

### English · In-app updates and rollback

- **Coming from 0.0.1?** Back up the database and attachments, save your draft elsewhere, quit and install manually once. Confirm the version in Settings & data → General.
- **Check when it suits you** From 0.0.2 onward, use Check for updates in General and choose Update and restart when ready. The check reads public release information without uploading chats.
- **Understand rollback** MemoDock checks the download and backs up your database, saved attachments and settings. If startup fails, the helper tries to reopen the previous app while keeping the current database.

### 中文 · 应用内升级与回退

- **从首版过来** 0.0.1没有更新按钮。先备份数据库和附件，另存手写稿，退出旧版并手动换一次程序。打开「数据与设置 → 常规」确认版本。
- **下次点检查更新** 从0.0.2起，在「常规」检查GitHub最新版本，决定后再点「升级并重启」。只查询公开版本信息，不上传对话。
- **知道如何退回** 升级前校验下载并备份数据库、已保存的附件和设置。新版启动失败时尝试重开旧程序，当前数据库不会被旧快照覆盖。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.2)

## MemoDock 0.0.1

### English · Find your chats locally

- **Find a chat across tools** Collect or import conversations and search for a phrase on your desktop. Open a result to check the actual exchange or trace a file back to its discussion.
- **Continue in another AI** Review the exchange before importing it into a compatible client, or prepare a handoff with references to the original discussion.
- **Choose a desktop build** Use the app package or installer for Apple silicon with macOS 14 or later, or Windows x64. GitHub’s Source code archives contain source files. This first release requires manual upgrades.

### 中文 · 在本机找回AI对话

- **记得内容，忘了在哪问** 收录或导入不同工具里的对话，在桌面搜索一句关键词。打开结果可以核对原问答，也可以从附件回到当时的讨论。
- **换个AI继续** 先核对要交给另一个工具的问答，再选择兼容的客户端导入，或整理一份带出处的项目交接稿。
- **选对安装包** 首版支持Apple芯片的macOS 14及以上版本和Windows x64。下载应用包或安装程序，GitHub的Source code只含源码。首版升级需要手动安装。

[本版下载和原始说明 · Original release and downloads](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v0.0.1)
