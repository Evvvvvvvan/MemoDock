# Working on MemoDock

Use a short branch and open a draft pull request against `main`. Describe the user action you changed, how to reproduce the previous behavior and what you verified. Keep screenshots and test inputs synthetic. English and Chinese reports are welcome.

## Desktop

Build on an Apple silicon Mac with macOS 14 or later, Xcode Command Line Tools, Python 3.9+ and Go 1.26+. Run from the repository root.

```sh
/usr/bin/python3 -B packages/desktop/build-mac.py package
python3 -B scripts/check-desktop.py packages/desktop/release/viva/mac-arm64/MemoDock.app/Contents/MacOS/MemoDock
(
  cd packages/desktop/viva
  go vet ./...
  go test -race -count=1 ./...
  go test -tags vivahead -count=1 -run '^TestHandoffScreens$' .
)
```

The build prepares the platform icons and packages the app without Viva’s optional web host. `scripts/check-desktop.py` uses a disposable profile, checks packaged resources and asks the Stdio server for its tools. The Viva driver imports both Atlas examples into temporary archives, checks the attachment jump and reimport, then exercises the handoff panel at several window sizes. To regenerate the guide images, export `MEMODOCK_DOC_IMAGES="$PWD/docs/images"` from the repository root before running the driver test.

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

## Desktop releases

Each completed change ships as a public GitHub release. The series starts at `v0.0.1`. Keep the same version while fixing issues found before publication. Downloads and update checks must work without a GitHub account.

1. Run `python3 -B scripts/release.py bump` once. It increments the patch version in the root and desktop manifests, updates the lockfile, increments `buildNumber`, updates the download links and adds a heading to [CHANGELOG.md](CHANGELOG.md). Fill in the English and Chinese release notes. Put direct links to the Mac app ZIP and standalone Windows EXE first. Describe the change the user will notice and any steps needed to upgrade.
2. Run `python3 -B scripts/release.py check` and review the tag it prints. For a local Mac release build, use `python3 -B packages/desktop/build-mac.py release` in a clean checkout. The build mounts the DMG read-only, checks the Applications link, compares the executable and verifies the signature.
3. Wait for [Build and test](.github/workflows/ci.yml) on `codex/windows-parity`. On Mac and Windows, [test the previous release](scripts/check-upgrade.py) in an isolated profile. Use the shipped helper from the previous build. Verify rejection of a corrupt download, rollback after a startup failure and a successful upgrade without reimporting the sample. For a Mac baseline of 0.0.2, also verify recovery when the archive is inside the app bundle. On Windows check fresh installation, reinstallation, launch, uninstallation and data retention. Run the standalone EXE alone in an empty folder and compare it with the one in the portable ZIP. Build the extension with `npm run build:extension` and package it with `python3 -B scripts/release.py extension packages/desktop/release/viva`. The final artifact contains five desktop packages, a browser extension ZIP and `SHA256SUMS.txt`.
4. Fast-forward `main` to the tested commit. Both platforms run again. Only the publish job can write a release. It stages the tested files in a draft, checks GitHub's SHA-256 digests and publishes the release as **Latest**. Confirm the release tag points to the commit on `main` and wait for [both platforms to download and run the published packages](.github/workflows/windows-preview.yml).
5. **Verify the local installation for every release.** Download the published files and [check their checksums](docs/guide.md#install-the-desktop-app). Save unfinished work and [back up the archive](docs/guide.md#backup-and-restore). On the machine you use every day, follow the [in-app upgrade steps](docs/guide.md#update-memodock) when available. Keep a copy of the previous app for rollback. Confirm **Settings &amp; data → General** reports the published version, open a familiar chat and check that its attachments still open. Record the running app path, version and result without including private chat content.

For a manual upgrade from 0.0.1 on the maintainer’s Mac, place the published DMG, Mac app ZIP and `SHA256SUMS.txt` in the same download directory. After quitting the old app, run `python3 -B scripts/release.py activate-mac <download-directory>` from the matching checkout, replacing `<download-directory>` with that path. The command backs up the previous app, activates the release at the project's usual local path and checks the running version. This step is specific to the maintainer's machine. Users start an update from settings.

For an interrupted upload, rerun the failed job at the same commit. A draft from another commit or a tag owned by another build stops publication. If a published version needs a fix, ship the next patch. Never replace a published download. To retest an existing release, run **Check published packages** with its tag. Keep earlier downloads available for rollback.
