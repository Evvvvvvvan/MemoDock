# Working on MemoDock

Use a short branch and open a draft pull request against `main`. Describe the user action you changed, how to reproduce the previous behavior and what you verified. Keep screenshots and test inputs synthetic. English and Chinese reports are welcome.

[中文贡献流程](#中文贡献流程) · [Code of conduct](CODE_OF_CONDUCT.md) · [Bug reports and feature requests](https://github.com/Evvvvvvvan/MemoDock/issues/new/choose) · [Private security reports](SECURITY.md)

## First contribution

1. Check existing issues and pull requests for the same problem. Fork the repository, branch from the latest `main` and keep each pull request focused.
2. Include steps to reproduce the problem and a small test using invented data. List the platforms you checked and any you could not run.
3. First-time contributors may need a maintainer to authorize the test run. Update the same branch when responding to feedback. Request review when the change is ready.

## 中文贡献流程

先查已有Issue和PR，避免重复工作。请遵守[社区行为准则](CODE_OF_CONDUCT.md#中文)。漏洞请按[安全说明](SECURITY.md#中文说明)私下报告。

1. 从最新的`main`创建分支，外部贡献者先Fork。一个PR集中解决一个问题，先开草稿，说明复现步骤、验证结果和未验证平台。
2. 用虚构资料写回归测试。桌面端会扫描本机聊天目录，手测请使用隔离账号。涉及权限、文件格式、迁移或公开接口时，先和维护者讨论。
3. 首次贡献可能需要维护者放行CI。请在原分支补交修改，处理所有审查讨论，再申请合并。主分支要求更新到最新基线并通过`desktop`和`windows`检查。纯文档改动由`desktop`在Linux上核对版本、下载链接和更新日志，自动跳过三端构建和发布。更新日志会随程序打包，示例文件参与测试，这两类改动仍走完整流程。
4. 应用发版由维护者协调版本号。普通贡献者无需自行打标签或上传安装包。写[更新日志](CHANGELOG.md)时，按`### English · Headline`和`### 中文 · 标题`分节，每行用`- **操作** 用户能解决的问题、入口和限制`。桌面按此格式读取纯文本，下载链接放在要点之外。

## Desktop

Build on an Apple silicon or Intel Mac with macOS 14 or later, Xcode Command Line Tools, Python 3.9+ and Go 1.26+. The build uses the host architecture by default. The app bundle goes into `mac-arm64` on Apple silicon or `mac-x64` on Intel (x86_64). Run from the repository root.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py package
mac_arch=$(uname -m | sed 's/^x86_64$/x64/')
python3 -B scripts/check-desktop.py "packages/desktop/release/viva/mac-$mac_arch/MemoDock.app/Contents/MacOS/MemoDock" --launch
(
  cd packages/desktop/viva
  go vet ./...
  go test -race -count=1 ./...
  go test -tags vivahead -count=1 -run '^TestHandoffScreens$' .
)
```

The build prepares the platform icons and packages the app without Viva’s optional web host. `scripts/check-desktop.py` uses a disposable profile, checks packaged resources and asks the Stdio server for its tools. With `--launch`, it also compares Stdio and HTTP search results, original messages and invalid input, then checks that unpaired browser requests fail. The Viva driver imports both Atlas examples into temporary archives, checks the attachment jump and reimport, then exercises the handoff panel at several window sizes. To regenerate the guide images, export `MEMODOCK_DOC_IMAGES="$PWD/docs/images"` from the repository root before running the driver test.

The desktop reads local histories on launch. For manual tests, use a separate OS user with sample histories. Changing `MEMODOCK_DATA_DIR` moves the archive but does not isolate the source folders.

For the Windows build, follow the [cross-build guide](docs/windows-build.md). On a Windows test account, run `python -B scripts/check-desktop.py .\MemoDock\MemoDock.exe --launch` from a checkout containing the extracted folder. Verify the tray, keyboard commands, file dialogs and language switch by hand. The automated smoke test checks the service, window responsiveness and single-instance behavior. The Windows job also checks the packaged KaTeX script and uses a temporary Codex profile to verify local imports.

## Browser extension and TypeScript tools

Use Node.js 24 and npm for this section. Build the Mac app first to include the concurrent Stdio sync test. These steps also run compatibility tests against the earlier desktop service.

```sh
npm ci
npm run build:core
npm run build:mcp
npm --workspace=@memodock/extension run typecheck
npm run build:extension
npm test
```

See the [browser setup guide](docs/guide.md#browser-extension) to load the unpacked build in a test profile. Pair with an archive of sample data. Check both English and Chinese labels when editing the UI. Leave the original conversation and filenames in their source language.

## Before review

- Include a focused regression test. For archive changes, round-trip an export and check the original messages and attachments.
- Call out changes to permissions, file formats, migration behavior or client configuration. Ask the maintainer before changing a public interface.
- Keep local databases, chat exports, credentials, build output and personal paths out of commits. Follow [SECURITY.md](SECURITY.md) for sensitive reports.

## Merge checks

The protected `main` branch requires a pull request, resolved review conversations and passing `desktop` and `windows` checks against the latest base. Maintainers review the diff and merge through GitHub. Direct pushes, force pushes and branch deletion are blocked. Do not merge a release change while the package version still points to a different published commit.

The `desktop` check validates versions, release notes and download links on Linux. It compares the entire proposed merge with its base or the entire push with the previous tip, counting both paths of a rename. Changes limited to the root READMEs, community guides, issue and PR templates, documentation Markdown or README and guide artwork and sample downloads skip all three native jobs and publication. The required `windows` check is then marked skipped.

Changes to the CI workflows alone or together with documentation run the native tests without publishing. Changes to packaged files such as `CHANGELOG.md`, test inputs under `docs/examples/`, or application code require both native Macs and Windows. The `windows` check fails if either Mac job fails. Manual runs and pushes to `codex/windows-parity` keep the full platform checks.

For MCP changes, compare the tools and parameter limits returned by the TypeScript server with the Go contract. For KaTeX updates, keep the locked package, offline script, license and Windows digest together. Test a fraction, a root, superscripts and malformed input with packaged assets on both platforms.

## Desktop releases

Maintainers prepare the version on the release branch before merging. The series starts at `v0.0.1`. Keep the same version while fixing issues found before publication. Downloads and update checks must work without a GitHub account.

1. Run `python3 -B scripts/release.py bump` once. It increments the patch version in the root and desktop manifests, updates the lockfile, increments `buildNumber`, updates the download links and adds a heading to [CHANGELOG.md](CHANGELOG.md). Put direct links to both Mac app ZIPs and the standalone Windows EXE first. The desktop reads `### English · Headline` and `### 中文 · 标题`, each followed by one or more lines in the form `- **Action** What changes, where to find it and any limits.` Use plain text in these bullets. Put download and installation links under a separate heading.
2. Run `python3 -B scripts/release.py check` and review the tag it prints. For a local Mac release build, use `python3 -B packages/desktop/build-mac.py release` in a clean checkout. The build mounts the DMG read-only, checks the Applications link, compares the executable and verifies the signature.
3. Open a release pull request against `main` and wait for [Build and test](.github/workflows/ci.yml). The `codex/windows-parity` branch also runs the upgrade checks before merge. On Mac and Windows, [test the previous release](scripts/check-upgrade.py) for the same architecture in an isolated profile. Use the shipped helper from the previous build. Verify rejection of a corrupt download, rollback after a startup failure and a successful upgrade without reimporting the sample. For a Mac baseline of 0.0.2, also verify recovery when the archive is inside the app bundle. For the first Intel release (0.0.25), test a fresh install because there is no previous Intel package. On Windows check fresh installation, reinstallation, launch, uninstallation and data retention. Run the standalone EXE alone in an empty folder and compare it with the one in the portable ZIP. Build the extension with `npm run build:extension` and package it with `python3 -B scripts/release.py extension packages/desktop/release/viva`. The final artifact contains seven desktop packages, a browser extension ZIP and `SHA256SUMS.txt`.
4. Mark the tested pull request ready and merge through GitHub after resolving review threads and rechecking the head commit. All three builds run again. Only the publish job can write a release. It stages the tested files in a draft, checks GitHub's SHA-256 digests and publishes the release as **Latest**. Confirm the release tag points to the commit on `main` and wait for [both Mac architectures and Windows to download and run the published packages](.github/workflows/windows-preview.yml).
5. **Verify the local installation for every release.** Download the published files and [check their checksums](docs/guide.md#install-the-desktop-app). Save unfinished work and [back up the archive](docs/guide.md#backup-and-restore). On the machine you use every day, follow the [in-app upgrade steps](docs/guide.md#update-memodock) when available. Keep a copy of the previous app for rollback. Confirm **Settings &amp; data → General** reports the published version, open a familiar chat and check that its attachments still open. Record the running app path, version and result without including private chat content.

For a manual upgrade from 0.0.1 on the maintainer’s Mac, place the published DMG, Mac app ZIP and `SHA256SUMS.txt` in the same download directory. After quitting the old app, run `python3 -B scripts/release.py activate-mac <download-directory>` from the matching checkout, replacing `<download-directory>` with that path. The command backs up the previous app, activates the release at the project's usual local path and checks the running version. This step is specific to the maintainer's machine. Users start an update from settings.

For an interrupted upload, rerun the failed job at the same commit. A draft from another commit or a tag owned by another build stops publication. If a published version needs a fix, ship the next patch. Never replace a published download or move or delete a `v*` tag. To retest an existing release, run **Check published packages** with its tag. Keep earlier downloads available for rollback.
