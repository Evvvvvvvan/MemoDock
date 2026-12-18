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

Build both ZIPs from the same commit. Check each extracted package and its bundled dependency notices. Generate `SHA256SUMS.txt` with `shasum -a 256 MemoDock-*.zip > SHA256SUMS.txt` in a directory containing just the two current packages. Update the versioned links in both READMEs and the [release notes](CHANGELOG.md). Attach all three files to the private prerelease. Review the [Windows package check](.github/workflows/windows-preview.yml) and record which platforms were tested on hardware.
