<p align="center">
  <img src="packages/desktop/assets/icon.png" width="80" height="80" alt="">
</p>

<h1 align="center">MemoDock</h1>

<p align="center">
  <strong>Search your AI chats locally. Pick up where you left off in another tool.</strong>
</p>

<p align="center">
  English · <a href="README.zh-CN.md">简体中文</a> &nbsp; / &nbsp;
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-viva-arm64.zip">macOS</a> ·
  <a href="https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-windows-x64.zip">Windows preview</a> ·
  <a href="docs/guide.md">User guide</a> ·
  <a href="docs/mcp.md">MCP</a>
</p>

You remember the screenshot you shared, but which chat was it in? Search for the filename in MemoDock and jump straight to the message. If you started the work in **Antigravity**, you can open that conversation in **Codex** on your Mac and ask the next question.

MemoDock keeps chats from coding tools and web apps in a local SQLite archive. Search offline, save a decision with a link to the original exchange, or give another assistant just the messages it needs. Archiving and search are free and require no MemoDock account or model.

![MemoDock showing the Atlas conversation and the options for continuing it in another tool](docs/images/handoff-en.png)

## Get started

Sign in to GitHub with an account that has access to this repository. Download the [desktop preview](https://github.com/Evvvvvvvan/MemoDock/releases/tag/v1.0.0-preview.1) for your system. Before extracting the ZIP, compare its SHA-256 hash with the matching entry in [SHA256SUMS.txt](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/SHA256SUMS.txt). [See the verification commands](docs/guide.md#install-the-desktop-preview).

| Platform | Download | Launch |
| --- | --- | --- |
| macOS 14+ on Apple silicon | [Mac ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-viva-arm64.zip) | Open `MemoDock.app`. The build uses an ad hoc signature and has no Apple notarization. |
| Windows x64 preview | [Windows ZIP](https://github.com/Evvvvvvvan/MemoDock/releases/download/v1.0.0-preview.1/MemoDock-1.0.0-windows-x64.zip) | Keep `Resources` beside `MemoDock.exe`. The executable is unsigned. The [preview](docs/windows-build.md#check-the-result) shows formulas as source text and doesn't support direct import into Codex. |

The desktop app follows your system language. To switch between English and Simplified Chinese, choose a language in settings and restart MemoDock.

> [!NOTE]
> On first launch, MemoDock automatically syncs supported local histories. Change the sources or schedule in **Local sync**. Browsers must pair with MemoDock. Enable **Strict pairing** to require a token from other local HTTP clients too.

**Building from source on a Mac?** Install Go 1.26+ and Xcode Command Line Tools, then run these commands from the repository root. The desktop build needs no Node.js runtime.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py build
packages/desktop/dist/MemoDock
```

See [build and packaging instructions](CONTRIBUTING.md) and the [Windows cross-build guide](docs/windows-build.md).

## From Antigravity to Codex

1. In **Local sync**, click **Sync** next to Antigravity. Open the archived conversation and check the last exchange.
2. Choose **Import &amp; continue → Import chat → Codex**. Check the target project folder and the message count.
3. Choose **Import into Codex…**, confirm, then **Open in Codex**. The import sends no new message.

MemoDock creates a local thread or reuses a matching import in the same project. It transfers the full text of user and assistant messages, excluding attachments, separate reasoning fields and tool logs. Review the original chat first. Automatic masking can miss sensitive details, and Codex may send the history to its model when you continue.

| Where you're going | What to do |
| --- | --- |
| **Codex on macOS** | Use the direct import above. It depends on a compatible local Codex app and its experimental protocol. |
| **DeepSeek Harness** | Save the v3 ZIP, then import it in Harness and choose a workspace. Importing twice creates a duplicate. |
| **Claude Code** | Save the JSONL file, click **Copy command** and run it in a terminal with a compatible Claude Code CLI. |
| **Antigravity or a web chat** | Choose **Handoff draft**, select messages, edit the preview and paste it into the destination. The optional browser extension can fill a supported chat box for you. |

## Find the original, keep the decision

- **Search across tools.** Sync from [11 local sources](docs/guide.md#local-sources), capture conversations on [15 web services](docs/guide.md#browser-extension), or import exports from ChatGPT, Claude, DeepSeek and Gemini. Search message text in English or Chinese. Find attachments by filename or file type.
- **Hand off a project.** In **Project handoff**, pull together messages from chats in the same working directory. Mark what you decided, what you verified and what still needs checking. Save progress to see what changed since the last handoff.
- **Keep a source for each memory.** Review a suggested summary alongside the message it came from. Once you confirm it, agents can retrieve it with `read_project_memory`. A changed source or superseded decision drops out of the results.

## What stays local

The default data directory is `~/.memodock/`. Downloading a missing image contacts its host. A website can read text you paste into it. Only connect trusted [MCP clients](docs/mcp.md). A project filter still lets a client use other tools to search the entire archive.

For backups, keep both a **database snapshot** for project memory and progress, and a **conversation ZIP** for chats and saved attachment files. [See what each backup contains](docs/guide.md#backup-and-restore).

[User guide](docs/guide.md) · [MCP setup and tools](docs/mcp.md) · [Build and test](CONTRIBUTING.md) · [Report a security issue](SECURITY.md)
