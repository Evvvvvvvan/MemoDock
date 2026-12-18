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
