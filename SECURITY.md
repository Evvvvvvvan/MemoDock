# Reporting a security issue

Contact the repository owner in a private channel you already use with them. Do not put sensitive details in an issue, pull request, screenshot or Actions log. If a credential was exposed, revoke it with its provider before sharing a report.

Include the MemoDock version, operating system, affected entry point and a minimal example using invented messages and files. Describe what access you expected and what happened. Omit your database, chat exports, pairing tokens, MCP configuration and home directory.

## Local access

MemoDock keeps chats and attachments under your OS account. Treat the archive and exports like the conversations they contain. Anyone who can read those files may be able to read the original text.

- Browser requests require pairing. Enable strict pairing to require credentials for other local HTTP clients, including HTTP MCP. Stdio runs with your OS account’s permissions.
- Connect only trusted MCP clients. The project filter limits a particular query. Other tools can search the wider archive.
- Review the source and destination before transferring a chat. A pasted draft or imported thread can reach another provider when you continue there.

See [MCP access](docs/mcp.md) and the [backup guide](docs/guide.md#backup-and-restore).
