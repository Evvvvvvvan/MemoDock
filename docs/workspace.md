# Project workspace and local data

[简体中文](workspace.zh-CN.md) · [User guide](guide.md) · [Project context](project-context.md)

Select a project under **Project handoff** and open **Workspace**. The desktop app opens the browser on this computer. The link works once for one minute. Access lasts up to eight hours. Reopen Workspace from the desktop after reloading or disconnecting. Keep the link and credentials private.

## Change the local data folder

For example, to move the archive from drive C to drive D on Windows, follow these steps.

1. Check the current folder under **Settings & data → Data & backup**. Keep a separate backup. Save drafts and close other MemoDock processes, MCP clients and standalone services using this archive.
2. Select **Change folder…** and choose a parent folder on a private local disk, such as `D:\Data`. MemoDock creates `D:\Data\MemoDock`. Choose a new destination outside the current data folder, application package, shared drives and cloud sync folders.
3. Check both paths and the estimated size before confirming. MemoDock quits, checks for other clients and available space, copies a consistent SQLite snapshot and local files, checks registered attachments, switches the active folder and restarts. Leave some writable space on the system disk for the location file.
4. Select **Open folder** to confirm the new path. Check recent chats, original attachments, project memory, workspace documents and snapshots. Reconnect clients and confirm they see the same archive.
5. **The original copy stays on disk.** Use **Open previous folder** and check its path and your backup before removing the old copy to free disk space. Keep `.memodock-location.json` and `.memodock-location.lock` in your home directory and `.memodock-volume` in the new folder.

If this computer hosts a device group, other devices will briefly lose their connection during the move. Check the group and sync status after restarting. Keep the local archive and recovery key outside sync folders. MemoDock checks the configured device sync folder and retained archive folders. Check other cloud drive paths yourself.

On Mac, choose the parent folder in the same way. Reconnect the original disk if the folder or marker is unavailable. Keep the location file intact. An existing destination, a busy archive, a missing attachment or an invalid digest prevents switching. If the last location write fails, an inactive copy may remain at the destination. Check the active path first.

The default folder is `~/.memodock`. Updated desktop, CLI, Stdio and Node clients follow a move even when configured with a previous managed path. An independent `MEMODOCK_DATA_DIR` override keeps its own path and hides the change button. External import sources, projects, existing Git worktrees and the application stay in their original locations. Access grants, model caches and extraction settings are local files. Database snapshots, conversation ZIPs and device sync cover different data. Keep a separate copy of the workspace when moving to another computer.

## From a question to a verified memory

1. In **Ask MemoDock**, enter a question and press Ctrl or ⌘ plus Enter. Search confirmed memory, conversations and documents together or filter the sources, platform and memory type. Offline mode shows excerpts. Use a citation number to locate evidence and **View source** to check it.
2. **Memory gaps** groups empty and weak matches by project, tool and question, ignoring case and extra whitespace. Filtered searches, federated searches, archive recalls without a project and undelivered results stay out of project gaps.
3. Use **Teach an answer** for a verified fact. Confirm to save the question and answer as a traceable source and memory. **Recheck** runs the appropriate lookup again. A later miss reopens the question. You can dismiss and restore entries.
4. Open **Memory map** to explore confirmed memory or enter a question to see matching sources. Select a node to inspect it. An edge indicates similarity. Check the evidence before drawing conclusions.

## Documents and artifacts

- **Knowledge** accepts PDFs with a text layer and UTF-8 TXT, Markdown, JSON, CSV, XML and HTML files up to 50 MiB each. Run OCR first for scans. Files are parsed locally. PDFs use a separate process with a timeout. Headings and paragraphs guide chunking. Citations include document names and section numbers.
- Use **Choose archived attachments** to index selected originals. A file must have a digest and belong to this project. Unlinking or replacing the source makes stale sections unavailable. Removing a document preserves the chat attachment.
- **Artifacts** stores original bytes, up to 5 MiB per file. Files are deduplicated by content and checked on retrieval. Only open files from sources you trust.
- Documents and artifacts are checked for complete device invitations, local recovery keys and workspace credentials. Remove sensitive data before uploading. If access is revoked while a file is being received, the sender must get a new grant before trying again.
- **Activity** filters the past 7, 30 or 90 days by caller, session and turn. Review delivered references, public plans, decisions and results. A match shows that material was returned. The agent may have ignored it. Token and trimming estimates cannot establish actual billing.

## Local models and extraction

Models are optional. Put a trusted `llama-server` on PATH or set `MEMODOCK_LLAMA_SERVER` to its absolute path and restart. Under **Local models**, confirm each download you want. MemoDock fetches a pinned revision from Hugging Face, checks size and SHA-256, then caches it under `models` in the data folder. You may also run trusted compatible services yourself.

| Purpose | Local model and port | Enable |
| --- | --- | --- |
| Semantic search | Qwen3-Embedding-0.6B Q8_0 · `local-embed` · 43651 | Connect in Knowledge. Embed on upload or choose **Embed missing sections**. |
| Answers, extraction and repository analysis | Qwen3-4B-Instruct-2507 Q4_K_M · `local-chat` · 43652 | Select the local model on the relevant page. |
| Document reranking | BGE-reranker-v2-m3 Q8_0 · `local-rerank` · 43653 | Enable under **Filters**. |

All three files together use about 3.77 GB. Managed processes listen on loopback only. Projects share running processes and authorize data access individually. Stop a model or quit the service to end managed processes. Cached weights stay on disk. Keyword results and sources remain available when models are offline. Claude Code requires a configured account. Confirming a Claude action may send excerpts to a provider and incur charges.

**Extract & review** starts disabled. Choose local rules, a local model or Claude Code. Select a general or coding profile, instructions and schedule. The default check runs every five minutes. Each batch considers up to 24 user turns from one conversation. Include unprocessed history if desired. Review proposals against their sources and approve or dismiss them. Only approved items enter confirmed memory. Failed messages get up to five attempts. Processing pauses at 100 pending proposals. Authorize again after changing the project folder set. Disabling extraction stops future runs.

## Access and MCP

Issue one credential per person or client in **Access & MCP**. The default lifetime is 30 days, up to 365 days. Member credentials are shown once. The server stores a digest. Revoking access or changing the project folder set invalidates the old credential for future requests. Recipients keep files already downloaded.

| Role | Access |
| --- | --- |
| Reader | Search and read shared documents and download shared artifacts |
| Editor | Reader access plus team uploads and public turn notes |
| Project agent | Dedicated MCP only, including private project sources, proposals, document uploads and artifact exchange |
| Owner | Workspace management, models, grants, reviews and development tasks |

Owner and project agent uploads start private. Share files or publish a copy of a confirmed fact explicitly. Update or unshare each copy separately when the original changes. Archived chat attachments cannot be shared directly. Editor uploads are visible to the team.

In **Ask MemoDock → Connect team knowledge**, enter a second MemoDock service's HTTPS address and a member credential. After you check the destination, only the query and credential go to that server. Shared matches are labeled. Credentials stay out of local configuration. If the team service is unavailable, local results remain visible. Selecting an external answer model may send retrieved excerpts to that provider.

For standalone MCP use `POST /work/mcp` with `Authorization: Bearer <member credential>` and `Content-Type: application/json`. Discover authorized tools through `tools/list`. Existing project and archive connections keep their original six and ten tools and credentials.

- `context_search` searches the authorized scope. `knowledge_list`, `knowledge_chunk` and `knowledge_put` list, read and upload documents.
- `artifact_list`, `artifact_get` and `artifact_put` exchange deliverables. Both upload tools accept `name` and `contentBase64`, with a decoded limit of 5 MiB. Keep local file paths out of tool calls.
- Add `session` and `turn` to correlate activity. `turn_note` also requires `note` and a `stage` of `plan`, `decision` or `result`. Provide a short public summary. Keep credentials and private reasoning out of notes.
- Trusted local clients may explicitly use `--project /path/to/project work-stdio` for the 14 project agent tools. The original `stdio` entry still serves six.

## Learn a repository and run parallel tasks

History entries with only a title remain searchable. Each model proposal must quote the corresponding passage. Use **Source** to check the Git revision, quotation and excerpt before deciding whether the evidence supports the claim.

1. Select a trusted Git root. **Learn repository** previews 40 files per batch by default. Check the relative folder, history window, commit, sources and files. Only committed code outlines enter the index. Choose local Git history or use an authenticated GitHub CLI for up to 100 recent merged PRs, reviews and discussions, filtered by folder. The default window is 24 months. Confirm to index the material. Model findings require approval.
2. In **Agent tasks**, choose manual mode or a configured Codex CLI, Claude Code, OpenCode or Kiro CLI. Each task uses its own local branch and worktree under `MemoDock-worktrees` next to the data folder. Use separate tabs for parallel tasks. Worktrees isolate file changes. Clients retain operating system permissions and may contact providers and use paid quotas.
3. Enter or generate a design, review it and approve it. Preview source changes, including new files, and confirm a local commit. Review staged, special, potentially sensitive, large or unsupported changes manually in the worktree. Git commit hooks still run.
4. Submit a clean worktree with a new commit for review. Inspect diffs, quote lines, comment or request changes. Approval binds to the reviewed commit. Confirm the push and PR creation separately from the merge. MemoDock checks the repository, target branch, reviewed commit and merge state, then verifies the squash merge.
5. Close the task and optionally save a summary to Knowledge. The worktree and branch remain available.

## Linux and the standalone service

Use Go 1.26, a C compiler and SQLite development files with FTS5 and JSON support. Build from the repository root.

```sh
cd packages/desktop/viva
go build -o memodock-web ./cmd/memodock-web
./memodock-web --project /srv/projects/atlas --listen 127.0.0.1:43280
```

Open the printed `/work/` address. Sign in with the owner credential from the temporary file named in the output. It expires when the service exits or after 30 days. The default listener is local. Remote access requires a TLS certificate, key and hostname matching the browser address. Limit network access and issue individual member credentials.

```sh
./memodock-web --project /srv/projects/atlas --listen 0.0.0.0:43280 \
  --host atlas.example.org:43280 --cert /secure/server.crt --key /secure/server.key
```

The standalone listener serves the project workspace and its MCP endpoint only. Linux supports the web and command-line interfaces. These commands also work with the desktop executable. `ask` uses excerpts. `gaps` lists recent open questions. `extract` runs one batch with the authorized settings and may call the configured model.

```sh
./memodock-web --project /srv/projects/atlas upload guide.md map.pdf
./memodock-web --project /srv/projects/atlas ask "Why are offline routes blue?"
./memodock-web --project /srv/projects/atlas gaps
./memodock-web --project /srv/projects/atlas extract
./memodock-web --project /srv/projects/atlas work-stdio
```
