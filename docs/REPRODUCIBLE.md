# Reproducible builds

Goal: the same source + the same toolchain give byte-identical binaries, so anyone can check a release.

## What is fixed
| Thing | Setting |
|---|---|
| Paths | `-trimpath` (no build directory in the binary) |
| VCS stamp | `GOFLAGS=-buildvcs=false` |
| Build ID | `-ldflags "-buildid="`; `-s -w` strips symbols (no DWARF paths) |
| Time | `SOURCE_DATE_EPOCH` (release: the tag commit's time). Go itself embeds no time; it fixes the zip entry mtimes and sorted file order |
| Version | `-X main.version=<tag without v>` |
| Go toolchain | `go.mod` (`go 1.26.0` + `toolchain go1.26.12` in `go.mod`; CI uses `go-version-file: go.mod`, which setup-go resolves to the toolchain line) |
| Wails CLI | `v2.17.3` (`go install …/wails/v2/cmd/wails@v2.17.3`; library pinned in `go.mod`) |
| Frontend | `npm ci` from `frontend/package-lock.json`; Node 24. `dist/` is embedded, so Vite output must match too |
| nfpm | `v2.41.3` (the .deb) |
| CGO (Linux GUI only) | gcc + libgtk-3 + libwebkit2gtk-4.1 headers; the linked result depends on the compiler/glibc, so compare Linux binaries only on the same image (CI: `ubuntu-24.04`). Windows and `agedesk-cli` use `CGO_ENABLED=0` and don't have this limit |

Not reproducible by design: Authenticode-signed files (the signature carries a timestamp; compare the unsigned bytes: `osslsigncode remove-signature`), and the NSIS
installer unless NSIS version and inputs match (not tested for byte equality).

## Check it yourself
```bash
git checkout v0.1.0
make frontend-build                       # npm ci is run by the Makefile when package-lock.json changed
make repro-check                          # builds the Windows exe/zip twice, the 2nd time from a copy in another directory, then diffs hashes
# Compare with a release:
make package-windows VERSION=0.1.0 SOURCE_DATE_EPOCH=$(git log -1 --format=%ct)
sha256sum dist/AgeDesk-0.1.0-windows-amd64.zip     # == the line in SHA256SUMS
```
Verified locally (2026-12-19, Debian 13, go1.26.0, Wails 2.17.3): `agedesk.exe`, `agedesk-cli.exe` and the portable zip identical across two directories; the Linux
`build/bin/agedesk` identical across two builds. CI repeats both on every push (`ci.yml`, "Reproducibility" steps). Not yet verified: a rebuild on a different machine.

## The age binary used by the interop tests
`ci.yml` installs official `age` v1.4.0 and checks the tarball against a pinned sha256 (`63d2f666…` for `linux-amd64`). The age project publishes no checksum file, so
that hash was computed once from the GitHub release over TLS (and equals the `age` used in development). Re-derive it with `curl -L …/age-v1.4.0-linux-amd64.tar.gz | sha256sum`.
