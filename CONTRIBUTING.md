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

For the Windows preview, follow the [cross-build guide](docs/windows-build.md). On a Windows test account, run `python -B scripts/check-desktop.py .\MemoDock\MemoDock.exe --launch` from a checkout containing the extracted folder. Verify the tray, keyboard commands, file dialogs and language switch by hand. The automated smoke test checks the service, window responsiveness and single-instance behavior. The Windows job also checks the packaged KaTeX script and uses a temporary Codex profile to verify local imports.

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

## Preview releases

Each completed change ships as a new private preview. Use one version for the whole change, including fixes made during review.

1. Increment the preview number in `packages/desktop/package.json` and its workspace entry in `package-lock.json`. Use the form `1.0.0-preview.N`. Update the download links in both READMEs and both guides. Add a bilingual section at the top of [CHANGELOG.md](CHANGELOG.md) with the matching heading `## MemoDock 1.0.0 Preview N`. Keep past release notes intact.
2. Run `python3 -B scripts/release.py check` and review the tag it prints. For a local Mac release build, use `python3 -B packages/desktop/build-mac.py release` in a clean checkout. The build mounts the DMG read-only, checks the Applications link, compares the executable and verifies the signature.
3. Check [Build and test](.github/workflows/ci.yml) on the candidate branch or PR. Windows builds the per-user installer from the verified portable ZIP. The runner checks installation, reinstallation, file hashes, launch, uninstallation and data retention. The final artifact contains the four downloads and `SHA256SUMS.txt`.
4. A push to `main` runs both platforms again. Only the publish job can write a release. It stages the tested files in a draft, checks GitHub's SHA-256 digests and publishes the prerelease at the tested commit. [Post-release checks](.github/workflows/windows-preview.yml) download and run the packages on macOS and Windows.

For an interrupted upload, rerun the failed job at the same commit. A draft from another commit or a tag owned by another build stops publication. If a published version needs a fix, ship the next preview. Never replace a published download. To retest an existing release, run **Check published packages** with its tag. Keep the previous downloads available for rollback.
