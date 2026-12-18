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
