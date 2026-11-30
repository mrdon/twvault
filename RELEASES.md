# Release Process

Releases are built by GitHub Actions (`.github/workflows/release.yml`) when a
`v*` tag is pushed:

```bash
git tag v0.1.0
git push origin v0.1.0
```

The workflow:

1. **test**: runs `gofmt -l`, `go vet`, and `go test -short` (the slow
   emulator tests are skipped).
2. **goreleaser**: cross-compiles `./cmd/twvault`, then creates the GitHub
   release with archives, single-file binaries, and `checksums.txt`
   (config: `.goreleaser.yaml`).
3. **dmg / msi**: download the binaries from that release, package them, and
   attach the result to the same release.

Only `twvault` is released. `cmd/twprobe` is a development tool and is not
built by GoReleaser.

## What Gets Built

| Platform | Assets |
|---|---|
| Linux (amd64, arm64) | `twvault_Linux_x86_64`, `twvault_Linux_arm64`, matching `.tar.gz` |
| macOS (universal) | `twvault_Darwin_universal`, `.tar.gz`, and `twvault_Darwin_universal.dmg` |
| Windows (amd64) | `twvault_Windows_x86_64.exe`, `.zip`, and `twvault_Windows_x86_64.msi` |

The single-file binary names are linked from the README, so keep them stable.

Packaging sources live in `packaging/`:

- `packaging/macos/README.txt` is included in the `.dmg` (built with `hdiutil` on a macOS runner).
- `packaging/windows/twvault.wxs` is the WiX v5 installer, which installs to
  Program Files and adds twvault to the system `PATH`. Its `UpgradeCode` must
  never change, or upgrades will install side by side.

Nothing is code-signed or notarized. macOS users clear the quarantine flag once,
and Windows SmartScreen may ask for confirmation.

## Rebuilding Packages

If a packaging job fails, fix it and rerun just the packaging for an existing
release from the Actions tab: run **Release** with the tag as input. That skips
the tests and GoReleaser and rebuilds the `.dmg` and `.msi`.

## Local Builds

```bash
make build             # bin/twvault with dev version info
make build-all         # snapshot of all platforms into dist/ (needs goreleaser)
make release-check     # validate .goreleaser.yaml
```

Version info is set via ldflags
(`-X main.version=... -X main.commit=... -X main.date=...`) and shown by
`twvault --version`.
