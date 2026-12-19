# AgeDesk

An offline desktop app (and command line) for [age](https://age-encryption.org) encryption, made for people who are not technical:
lock a file or folder so only the right people can open it, unlock files sent to you, keep your keys safe, and inspect what is inside an `.age` file.

- **Private by design.** No network code at all: no accounts, updates, telemetry or key servers. Everything happens on your computer.
- **Post-quantum by default.** New keys use age's hybrid post-quantum scheme (`age1pq1…`), so files stay safe against "harvest now, decrypt later". Classic X25519, SSH and passphrase locks work too.
- **Plain language.** A simple mode with "Lock a file / Unlock a file", an Advanced mode with the details (recipients, work factor, the equivalent `age` command).
- **Big files are fine.** Streaming encryption: a 10 GiB file used about 16 MiB of memory in the audit run (`docs/SECURITY-REVIEW.md`).
- **Folders** are packed on the fly (tar or zip) and unpacked safely.
- **Key vault** protected by a passphrase, locks itself, with backup and backup test. Hardware keys through `age-plugin-*` programs (e.g. YubiKey) are supported after you approve them.
- Windows and Linux. A command-line mode ships in the same program.

> Status: version 0.1.0, first release. Not yet tested by its authors on a real Windows computer or with real hardware keys; see `docs/MANUAL-TESTS.md`.
> There are no screenshots in this repository yet (`make screenshots` creates them locally from the mock backend).

## Install

Download from the project's *Releases* page and check the file against `SHA256SUMS` first (`sha256sum -c SHA256SUMS`, or `Get-FileHash` in PowerShell).

**Windows 10/11 (64-bit).** Run `AgeDesk-<version>-windows-amd64-setup.exe`. It installs for the current user only (no administrator rights), adds a Start menu entry,
associates `.age` files and adds *Encrypt with AgeDesk* / *Decrypt with AgeDesk* to the right-click menu (on Windows 11 under "Show more options").
Or unzip the portable `…-windows-amd64.zip` anywhere. Needs the WebView2 runtime (already part of current Windows; see `docs/WINDOWS.md` for offline machines).
Until the release is code-signed, Windows SmartScreen will warn: that is expected (`docs/SIGNING.md`). Installing with `scoop install agedesk/agedesk`
(`scoop bucket add agedesk https://github.com/insan-lab/agedesk` first) skips that warning, since Scoop downloads and runs the installer itself.

**Linux, `.deb` (Debian, Ubuntu and relatives).** `sudo apt install ./agedesk_<version>_amd64.deb`. Needs `libwebkit2gtk-4.1-0` and `libgtk-3-0` (installed automatically) and glibc 2.34 or newer.

**Linux, AppImage.** `chmod +x AgeDesk-<version>-x86_64.AppImage && ./AgeDesk-<version>-x86_64.AppImage`. It uses the system WebKitGTK 4.1 and GTK 3 and tells you if they are missing.

To add the file-manager entries without a package: `build/linux/install-user.sh`.

## Using it

Open AgeDesk, create your key in the first-run wizard (choose a vault passphrase and **back the key up**), then drop files on *Encrypt* or *Decrypt*.
A one-page guide for colleagues is in `docs/USER-GUIDE.md`.

### Command line

The same program runs without a window (on Windows use `agedesk-cli.exe`). Full reference: `docs/CLI.md`.

```bash
agedesk keygen -o key.txt                      # new post-quantum key; prints the public key
agedesk encrypt -r age1pq1… -o report.pdf.age report.pdf
agedesk encrypt -p -o notes.txt.age notes.txt  # passphrase, asked on the terminal
agedesk decrypt -i key.txt -o report.pdf report.pdf.age
agedesk inspect --json report.pdf.age
```

Passphrases are only ever asked on the terminal: never from arguments, stdin or environment variables.

### Interoperability

AgeDesk files are plain age v1 files. They open with the official `age` v1.4.0 and vice versa, for post-quantum, X25519, SSH and passphrase locks, binary and armored.
This is tested in CI against the official binary, the 147 C2SP CCTV test vectors and 41 negative tests (`make test-interop`). Encryption is done by the library
`filippo.io/age` v1.4.0; AgeDesk adds no cryptography of its own.

## Build from source

You need Go (the version in `go.mod`; Go downloads the pinned toolchain itself), Node 24 with npm, and the [Wails v2 CLI](https://wails.io) v2.17.3
(`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.3`).

**Linux.** Install GTK 3 and WebKitGTK 4.1 headers (Debian/Ubuntu: `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`).

```bash
make dev                            # live-reload development window
make build-linux                    # build/bin/agedesk  (wails build -tags webkit2_41 ...)
make package-linux VERSION=0.1.0    # .deb (needs nfpm) and AppDir/AppImage (needs appimagetool)
```

`-tags webkit2_41` selects WebKitGTK 4.1 (set in `WAILS_TAGS`); distributions that only ship 4.0 can use `make build-linux WAILS_TAGS=`.

**Windows.** The release is cross-built from Linux (no C compiler needed): `make package-windows VERSION=0.1.0` creates the portable zip and, if `makensis` and `zip` are installed, the installer in `dist/`.
Building on a Windows machine itself has not been tried by the authors; in principle: install Go, Node and Wails, then run `cd frontend; npm ci --ignore-scripts; npm run build; cd ..; wails build -platform windows/amd64 -trimpath` and, for the command-line program, `go build ./cmd/agedesk-cli`.

**Checks.**

```bash
make test vet frontend-check        # Go tests, go vet for three OSes, svelte-check + front-end tests
make test-interop                   # needs the official age v1.4.0 on PATH
make vulncheck                      # govulncheck (needs the Go module proxy)
```

Builds are reproducible: the same source gives the same binary (`docs/REPRODUCIBLE.md`).

## Security

See `SECURITY.md` for the threat model, limits and how to report a vulnerability, and `docs/SECURITY-REVIEW.md` for the audit.

## Documentation

`docs/USER-GUIDE.md` (end users), `docs/CLI.md`, `docs/WINDOWS.md`, `docs/SIGNING.md`, `docs/REPRODUCIBLE.md`, `docs/MANUAL-TESTS.md`, `docs/DECISIONS.md` (why things are the way they are), `CHANGELOG.md`.

## Licence

AgeDesk is released under the BSD 3-Clause licence: see `LICENSE`. It bundles third-party software under their own licences (BSD, MIT, Apache-2.0, SIL OFL): the complete texts are in
`THIRD_PARTY_LICENSES`, regenerated with `build/third-party-licenses.sh`. The age format and library are by Filippo Valsorda and contributors (`filippo.io/age`, BSD-3-Clause); "age" is not a product of this project.
