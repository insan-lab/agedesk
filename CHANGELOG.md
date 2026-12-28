# Changelog

All notable changes to AgeDesk are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.2] - 2026-12-28

### Added
- "Paste" button on existing-passphrase fields (unlock, change passphrase) for password managers that cannot autofill the desktop app; it clears the clipboard afterwards.

## [0.1.1] - 2026-12-28

### Changed
- Vault passphrase forms (unlock, setup, change passphrase) carry a hidden username so password managers can pair the credential.

## [0.1.0] - 2026-12-19

First release.

### Added
- Desktop app (Go, Wails v2, Svelte 5) for Windows and Linux; first-run wizard, light and dark themes, keyboard and screen-reader basics, English interface (Bengali translation is a placeholder).
- Encrypt files, folders (streamed tar or zip), and text to post-quantum (`age1pq1…`), X25519, SSH (ed25519/RSA), hardware-tag and passphrase recipients, ASCII armor, batches, progress with cancel, optional "delete original" after a full verification.
- Decrypt files, folders (safe extraction) and text; in-memory preview of text and images; "which key opened it".
- Inspect any `.age` file (output identical to `age-inspect --json`); check which of your keys can open it.
- Key vault: passphrase-encrypted, auto-lock, backup and backup test, paper backup with QR, import of keys (text, files, SSH, encrypted identity files, plugins), export, SOPS helper.
- Contacts and groups with the post-quantum / classic mixing rule enforced.
- Plugins (`age-plugin-*`) with trust-on-first-use by path and SHA-256, PIN and touch dialogs.
- Command-line mode (`agedesk encrypt|decrypt|inspect|keygen`, `agedesk-cli.exe` on Windows) with documented exit codes; passphrases only from the terminal.
- OS integration: Windows per-user installer, `.age` association and Explorer menu; Linux `.deb`, AppImage recipe, desktop entry, MIME type, Nautilus and Dolphin entries.
- Reproducible builds, `SHA256SUMS`, CI (Linux and Windows) and release workflows with actions pinned by commit SHA, optional Authenticode signing.
- Documentation: `README.md`, `SECURITY.md`, `docs/USER-GUIDE.md`, `docs/CLI.md`, `THIRD_PARTY_LICENSES`.

### Security
Findings of the M6 audit (`docs/SECURITY-REVIEW.md`) fixed before this release:
- Go toolchain pinned to 1.26.12 (14 reachable standard-library vulnerabilities in 1.26.0); `make vulncheck` runs in CI and before a release (F-01).
- The UI framework no longer logs call arguments (passphrases, text) on an error (F-02).
- Temporary files and extraction folders are recorded and swept at the next start; SIGTERM/SIGHUP cancel running jobs (F-03).
- The vault also locks when the wall clock passes the idle deadline, i.e. after a suspend (F-04).
- Zip extraction refuses archives that unpack to more than 200 times their size, and every extraction is capped by 64 GiB and the free disk space (F-05).
- "Include myself" uses the keys inside the unlocked vault; a tampered `index.json` is repaired at unlock (F-06, partial: see `SECURITY.md`).
- "Delete original" keeps a folder if anything in it (links, special files, new files) was not locked (F-07).
- Release workflow: signing secrets only in the signing steps, tests and `govulncheck` gate publishing, no persisted checkout token, `npm ci --ignore-scripts` (F-08, F-12).
- Panics in jobs and the CLI are contained (no stack trace, CLI exit code 1); core dumps disabled on Linux/macOS; clipboard comparison uses a keyed MAC (F-10, F-11, F-13).

### Known limitations
- Not yet tested on a real Windows computer, with a real hardware key, or by scanning the QR codes with phones (`docs/MANUAL-TESTS.md`).
- No lock on OS screen-lock; no warning when saving secret files to FAT/exFAT drives; unsigned contacts/trust/settings files (`SECURITY.md`).
- Windows builds are unsigned until the owner supplies a certificate.

[Unreleased]: https://github.com/insan-lab/agedesk/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/insan-lab/agedesk/releases/tag/v0.1.0
