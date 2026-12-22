# Reporting a security issue

[Report a vulnerability privately on GitHub](https://github.com/Evvvvvvvan/MemoDock/security/advisories/new) · [中文说明](#中文说明)

Use the private form for possible archive exposure, pairing or permission failures, unsafe imports and update integrity problems. Sign in and choose **Report a vulnerability** on the [Security page](https://github.com/Evvvvvvvan/MemoDock/security) if the direct link does not open. If GitHub is unavailable, contact the repository owner in a private channel you already use with them. Do not put sensitive details in an issue, pull request, screenshot or Actions log. If a credential was exposed, revoke it with its provider before sharing a report.

Include the MemoDock version, operating system, affected entry point and a minimal example using invented messages and files. Describe what access you expected and what happened. Omit your database, chat exports, pairing tokens, MCP configuration and home directory.

## Scope and follow-up

Identify the component and how you installed it. The Go desktop app includes its own MCP server and offline formula renderer. The optional TypeScript MCP server and browser extension have separate dependency paths. Include the extension version for browser issues and the transport (Stdio or HTTP) for MCP issues.

Maintainers check reports against the [latest stable release](https://github.com/Evvvvvvvan/MemoDock/releases/latest) and the current main branch. Please report issues found on older builds too. Earlier versions do not receive routine backports. Use the private thread for follow-up and coordinate disclosure there while a fix is being prepared. For ordinary bugs, use the [issue templates](https://github.com/Evvvvvvvan/MemoDock/issues/new/choose) with synthetic data.

## Local access

MemoDock keeps chats and attachments under your OS account. Treat the archive and exports like the conversations they contain. Anyone who can read those files may be able to read the original text.

- Browser requests require pairing. Enable strict pairing to require credentials for other local HTTP clients, including HTTP MCP. Stdio runs with your OS account’s permissions.
- Connect only trusted MCP clients. The project filter limits a particular query. Other tools can search the wider archive.
- Review the source and destination before transferring a chat. A pasted draft or imported thread can reach another provider when you continue there.

See [MCP access](docs/mcp.md) and the [backup guide](docs/guide.md#backup-and-restore).

## 中文说明

发现资料泄露、配对失效、异常导入或更新包校验问题时，请登录GitHub[私下报告漏洞](https://github.com/Evvvvvvvan/MemoDock/security/advisories/new)。也可以在[安全页](https://github.com/Evvvvvvvan/MemoDock/security)选择“Report a vulnerability”。无法使用GitHub时，请通过已有的私密渠道联系维护者。

请提供版本、系统、安装方式、涉及的组件、预期行为和最小复现步骤。MCP问题请区分桌面端和独立TypeScript服务，并标明Stdio或HTTP。使用虚构对话和文件，勿上传数据库、真实导出包、个人路径、配对令牌或客户端配置。凭据已泄露时请先撤销，再报告。

维护者会在最新正式版与主分支上核对。旧版发现的问题也可以提交，通常通过新版本修复。请在私密讨论中跟进并协商披露时间。一般使用问题可通过[问题模板](https://github.com/Evvvvvvvan/MemoDock/issues/new/choose)提交。
