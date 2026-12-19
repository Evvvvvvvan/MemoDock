## MemoDock 1.0.0 Preview 4

**Find the message that went with a file.** In [the Atlas example](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.4/README.md#find-a-chat-by-its-attachment), look up `route-test.txt` in **Quick actions**. Its filename appears under the chat title. In **Attachments**, choose **Source** to open message 3. **Go back** restores your search and file type. In a long chat, **Jump to latest** takes you to the end.

- Fixed a crash when switching to **Custom** and selecting a message after an edited draft synced. A sync keeps your edits, destination, privacy settings and chosen project folder. Reselect custom messages before regenerating. [See what gets copied](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.4/README.md#share-just-the-messages-that-matter).
- Multiword searches prioritize messages that contain all the terms together. Searching for `C++`, `++` or an emoji on its own keeps the symbols in the search.

**中文示例** · 在[Atlas离线地图](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.4/README.zh-CN.md#从附件找回当时的对话)里搜「列车 路线」回到最初的问题，搜 `route-test.txt` 找到测试步骤。手写续聊稿后，同一段对话同步或跳回附件原文都会保留编辑。本版修复了同步后切到「自选消息」再勾选时可能崩溃的问题。

Before upgrading, [back up your database and attachments](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.4/docs/guide.md#backup-and-restore) and quit the old app. Compare your ZIP's SHA-256 with this release's `SHA256SUMS.txt`. Earlier previews use the same filenames. Keep the unsigned Windows x64 executable next to `Resources`. The Apple silicon build requires macOS 14 or later and has an ad hoc signature without notarization.

On first launch, MemoDock reads supported local histories automatically. Importing into Codex sends no new message. Continuing the chat may send its history to the model.

## MemoDock 1.0.0 Preview 3

**See what the next agent will read.** In **Import &amp; continue → Import chat**, choose **Review messages**. Read the masked text in pages of up to eight messages before importing into Codex or saving a DeepSeek Harness ZIP or Claude Code JSONL. If a private detail remains, switch to **Handoff draft** and edit it out.

- Find a file by name in **Attachments** and choose **Source** right in the results. The [Atlas walkthrough](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.3/README.md#from-antigravity-to-codex) shows why the test instructions in `route-test.txt` stay behind when you transfer all four messages.
- Keep a hand-edited draft when the same chat syncs or the options change. **Regenerate** asks before replacing it. Check the text before copying, especially after changing a privacy option.
- Open a search result with the arrow keys and Enter in **Quick actions**. Return to the query without changing your chat list filters.
- Read supported formulas offline even when the message also contains prices or shell variables. Copy the original to keep the formula source.

**中文示例** · 打开[Atlas离线地图](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.3/README.zh-CN.md#在antigravity停下换codex接着做)，从测试附件回到第3条消息。点「核对正文」能看到整段4条问答。只想分享最后两条，可以改用续聊稿。手改过的稿子不会因同一对话同步或选项变化而被替换。

Save a [database snapshot and a conversation ZIP](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.3/docs/guide.md#backup-and-restore) before upgrading, then quit the old app. Download the ZIP for your platform and compare its SHA-256 with this release's `SHA256SUMS.txt`. Earlier previews use the same filenames. Keep the unsigned Windows x64 executable next to `Resources`. The Apple silicon build requires macOS 14 or later and has an ad hoc signature without notarization.

On first launch, MemoDock reads supported local histories automatically. Importing into Codex sends no new message. Continuing the chat may send its history to the model.

## MemoDock 1.0.0 Preview 2

**Pick up an interrupted chat in Codex on Windows.** Open an archived conversation, choose **Import & continue → Import chat → Codex**, and check the destination folder and the last exchange. Once you confirm, MemoDock saves a local conversation. Repeating the same import into the same project reuses it. You decide when to send the next message.

- Create a local Codex session first. The [Windows guide](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.2/docs/windows-build.md) explains the local storage requirements and how to resume from PowerShell. On macOS, the app keeps using the local Codex app server.
- Read supported formulas offline on both platforms. The original message stays intact if a formula cannot be displayed.
- Try the [Atlas example](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.2/docs/guide.md#try-atlas) to find a test file, jump to its source and compare a full import with a two-message draft. The [中文示例](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.2/docs/guide.zh-CN.md#试用离线地图示例) includes the same four messages in Chinese.

Download one ZIP from this release and compare its SHA-256 with `SHA256SUMS.txt`. The filenames match Preview 1, so use the checksums from this release. Quit the old app first. Keep the extracted Windows folder together. The Windows x64 build is unsigned. The Apple silicon build requires macOS 14 or later and has an ad hoc signature without notarization.

MemoDock automatically reads supported histories on first launch. Save a database snapshot and a conversation ZIP before upgrading. Review what you transfer. A destination app may send the conversation to its provider when you resume.

## MemoDock 1.0.0 Preview 1

**Pick up a conversation in another tool.** Find a chat by a line you remember or the filename of a screenshot. Jump to the original message, then choose how much history to carry over.

- On a Mac, open an Antigravity conversation in Codex as a local thread. Review the proposed import first. Importing sends no new message.
- Export a DeepSeek Harness v3 ZIP or Claude Code JSONL. For other destinations, edit a handoff draft and copy it.
- Group chats by project folder. Save decisions with their sources and let a trusted MCP client recall confirmed memories.
- Use the desktop and browser extension in English or Simplified Chinese. Desktop language changes take effect after a restart.

### Install

Download one ZIP and compare its SHA-256 with `SHA256SUMS.txt`. The desktop includes its own local service. You can use it without Node.js or a MemoDock account.

| System | Package | Preview limits |
| --- | --- | --- |
| macOS 14+ on Apple silicon | `MemoDock-1.0.0-viva-arm64.zip` | Ad hoc signature. No Apple notarization. Direct import requires a compatible local Codex app. |
| Windows x64 | `MemoDock-1.0.0-windows-x64.zip` | Unsigned. Extract the whole folder. Keep `Resources` next to `MemoDock.exe`. Formulas appear as source. Use a handoff draft for Codex. |

On first launch MemoDock reads supported local histories. To keep an existing archive safe before upgrading, save a database snapshot and a conversation ZIP.

[English guide](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.1/docs/guide.md) · [中文指南](https://github.com/Evvvvvvvan/MemoDock/blob/v1.0.0-preview.1/docs/guide.zh-CN.md)
