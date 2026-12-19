# AgeDesk — Project Status

_Last updated: end of M6-B (audit findings fixed, SECURITY/README/CHANGELOG/user guide written). Code is **tag-ready for v0.1.0 pending the owner's manual checks** (below); nothing was pushed or tagged._

## Milestones

| # | Milestone | State | Key commits |
|---|---|---|---|
| M1 | Discovery: feature matrix, sitemap, open questions | ✅ Done, approved | `7271df7`, `7fd0061` |
| M2 | Backend + CLI interop tests | ✅ Done, approved | `8a0ca74` … `70f3d87` |
| M3 | Keys + Recipients UI (app shell, wizard, My keys, Contacts, Settings) | ✅ Done, **awaiting owner review** (items D-041…D-053 below) | `965848f` … `cbd8e8c` |
| M4 | Encrypt / Decrypt / Inspect UI | ✅ Done, **awaiting owner review** (M4-A: crypto jobs + Encrypt; M4-B: Decrypt, Inspect, plugin dialogs, tools) | `e8a0966` … see `git log` |
| M5 | OS integration + installers + CI | ✅ Done (M5-A CLI mode + Linux integration + .deb; M5-B Windows installer, CI/release workflows); Windows/CI/AppImage unverified (OQ-82, OQ-83) | `4e4fdb4`, `9fb4f8c`, `aac6d85`, `df0d88a` |
| M6 | Security review + docs | ✅ M6-A audit (`432fbb2`: 0 High, 8 Medium, 5 Low, 2 Info); M6-B fixes + docs done (D-065…D-067, OQ-87…OQ-91): all Mediums fixed/mitigated, `SECURITY.md`, `README.md`, `CHANGELOG.md`, `THIRD_PARTY_LICENSES`, `docs/USER-GUIDE.md` (+ `.bn.md` placeholder) | see `git log` |

## M6-B final gate (2026-12-19, Linux, go1.26.12)
`make test vet frontend-check test-interop` pass; vitest 79 passed; svelte-check 0 errors, i18n 1318 keys; `go test -race ./internal/app ./internal/pack ./internal/vault ./internal/secure` pass.
One flaky pre-existing test: `test/negative` `TestDecryptFailures/tampered-stanza-body` flips a byte of a random key's header and fails (kind `malformed-header` instead of `no-match`) when the flip leaves the base64 alphabet; it failed once in ~13 runs, unrelated to M6-B. Fix: accept both kinds.
**Not run here:** `make vulncheck` (needs network, OQ-91), `make test-large` again (M6-A: 10 GiB pass; M6-B changed the temp-file path, run it once more), the fuzz targets again, GUI in a real window, anything on Windows.

## What exists today

**Backend (`internal/`, Go + `filippo.io/age` v1.4.0)**
- `secure`: atomic writes, 0600 / owner+SYSTEM DACL, best-effort zeroing.
- `keys`, `vault`: PQ (default) and X25519 keys; import of text, files, encrypted identity files,
  SSH and plugin keys. Passphrase-encrypted vault with auto-lock (10 min), a `.bak` copy and
  activity history; the decrypted vault is a valid `age -i` file. Backup, backup check and
  SOPS append.
- `recipients`: parsing and validation, the PQ/classic mixing rule, contacts and groups.
- `crypt`: streaming encrypt/decrypt, armor detection, progress and cancel, partial output
  removed on failure, human-readable error kinds.
- `pack`: streaming tar (default) and zip, safe extraction.
- `inspect`: output identical to `age-inspect --json`; "which of my keys can open this".
- `plugins`: discovery, trust on first use with a hash check, ClientUI bridge.
- `passgen`: word passphrases, strength meter.
- `app`: Wails-bound API layer. Secrets never reach JS; secret clipboard auto-clears after 45 s.
  **M4-B:** Decrypt services (`PlanDecrypt`, `StartDecrypt`, `Preview`, `DecryptText`, `Inspect`, `ConvertArmor`, `CheckRecipientsFile`; D-056).
  **M4-A:** `Crypto` jobs service: `CheckRecipients`, `Plan`, `StartEncrypt`/`Cancel` with `job:*` events, batch, text, delete-original
  after a full verify (only with "include myself"), PQ policy, plugin trust check, history (D-054).

**Frontend (Wails v2 + Svelte 5 + TS)**
- Shared sidebar, light/dark themes, strict CSP, i18n (`en` + `bn` skeleton, 1314 keys), a11y basics.
- Screens: Unlock, Home, first-run wizard, My keys (+ Advanced details and every dialog),
  Contacts & groups, Settings, **Encrypt** (files & folders, text, Advanced: options + age command, passphrase mode, recipient
  picker with the mixing warning, progress dialog with cancel / run in background, drop routing from Home).
  **M4-B:** Decrypt (files: needs-key / passphrase / packed-folder rows, passphrase dialog, extract folders safely, in-memory preview, results with
  "opened with"; text tab), plugin PIN / confirm / touch dialogs, Inspect (+ JSON in Advanced), the shared ErrorCard, Advanced tools page (D-057).

**Tests** (all passing)
- `go test ./...` (incl. cancel mid-stream, mixing rejection, batch, delete-original rules); `make vet` for linux, windows and darwin; svelte-check 0 errors; vitest 79 passed.
- Interop with the official `age` CLI in both directions (13 cases × binary/armored), plus files made by the app's Crypto service
  (binary, armor, folder → `age -d | tar -t`, passphrase, text).
- All 147 C2SP CCTV vectors; 41 negative tests.
- Large-file run at 2 GiB: ~280/330 MiB/s, ~14 MiB RSS. The 10 GiB run is still pending.

**M4-B tested:** every decrypt error kind end to end through the job service (no-match, wrong / missing passphrase, work factor > 22, truncated, corrupted,
tampered header, not an age file, empty, newer version, PowerShell-mangled, bad armor, needs-plugin, plugin not approved, plugin failed, vault locked,
cancel), no partial output left behind, preview limits (1 MiB / 10 MiB, type sniffing, no SVG/PDF), hostile tar (`../`, absolute, links, devices) through the
service, StripRoot, the fake plugin PIN / confirm / message prompt round trip (respond, cancel, cancel-the-job), and files made by the official `age` CLI
(`-r`, `-a`, `-p`, `tar | age`) decrypting through the services (`TestCLIToAppServices`). vitest: 79 passed. Against `wails dev` (real Go backend, driven through
the browser URL) the new bindings returned the expected shapes and events; decrypt + extract produced 0600/0700 outputs.

**M5-B done** (D-062 … D-064, OQ-82 … OQ-86; `docs/WINDOWS.md`, `REPRODUCIBLE.md`, `SIGNING.md`, `MANUAL-TESTS.md`): per-user NSIS installer (`build/windows/installer/project.nsi`: no admin,
HKCU `.age` association, Explorer Encrypt/Decrypt entries, Start menu, uninstaller that keeps `%AppData%\AgeDesk`); `make package-windows` cross-builds `agedesk.exe` + `agedesk-cli.exe`
from Linux (no mingw) into a portable zip (+ installer when `makensis` exists); `.github/workflows/ci.yml` (ubuntu + windows) and `release.yml` (tag `v*`, `SHA256SUMS`, draft release,
optional signing); actions pinned by SHA. **Verified here:** the Windows exe/zip and the Linux binary rebuild byte-identically (`make repro-check`, different directory), `make vet` (incl. GOOS=windows/darwin),
workflow YAML parses. **Not verified:** the `.nsi` was never compiled (no `makensis`), nothing ran on Windows, CI/release never ran (no remote), `actionlint` not available, AppImage not built locally (OQ-82, OQ-83).

**M5-A done** (D-058 … D-061, OQ-77 … OQ-81, `docs/CLI.md`): `agedesk encrypt|decrypt|inspect|keygen` in the same binary (and `cmd/agedesk-cli` for Windows), exit codes
0-6/130, `--vault` asks the vault passphrase on the TTY only; interop with age v1.4.0 for PQ, X25519, SSH ed25519/RSA, passphrase (pseudo-terminal) and armor, both directions
(`test/interop/cli_test.go`); `--encrypt` / `--decrypt` launch flags route to the right page (`TakeOpenMode`); `build/linux/` has the .desktop, shared-mime-info XML, icons,
Nautilus scripts, Dolphin menus and `install-user.sh`; `make package-linux` builds `dist/agedesk_0.1.0~dev_amd64.deb` (nfpm v2.41.3, layout checked with `dpkg -x`; the XML
detects binary, armored and `*.age` files with `gio`); File Explorer / file-manager tip on the last wizard screen (`en.json`, empty in `bn.json`).
**M5-A not verified:** the `.AppImage` was **not built** (`appimagetool` missing, OQ-78); only the AppDir exists, and the AppRun host-library check was not run. Not run on any real
desktop: Nautilus Scripts menu, Dolphin service menus, the launcher's Encrypt/Decrypt actions, double-clicking a `.age` file, installing the .deb with apt on a clean machine
(only `dpkg -x`), and the `--encrypt` window routing in a real Wails window (Home logic only type-checked; Go side unit-tested). The CLI passphrase prompts were tested through a
pseudo-terminal, not on a Windows console. "Show in folder" (OQ-64/74) is still open (OQ-81).

**M4-B not verified:** the real Wails window: native file dialogs, OS file drop into Decrypt / Inspect, and the PIN/touch dialogs with a real YubiKey (only the fake
plugin ran). The Decrypt page itself was only clicked through with the mock backend in headless Firefox (light + dark screenshots in `/tmp/agedesk-shots/`) because a
file path can't be injected into the dev-browser page. Do `make dev` once: drop a folder `.tar.age`, a `age -p` file and a text message.
**Open items from M4-B:** OQ-69 … OQ-76.

**M4-A not verified:** the real Wails window (native file dialogs, OS file drop, events) — checked only with the mock backend in
headless Firefox (light + dark screenshots in `/tmp/agedesk-shots/`) and Go tests. Plugin PIN/touch dialogs (DlgPlugin) are M4-B.
**Open items from M4-A:** OQ-62 … OQ-68 (file passphrases can't be zeroed, "Show in folder" → M5, folder deletion, `-R` file chips).

Run it: `make dev` (or `wails dev -tags webkit2_41`). Screenshots: `/tmp/agedesk-shots/`.

## Awaiting owner confirmation (M3 review)
Provisional items D-041 … D-053 and OQ-45 … OQ-61. Lead recommendations:
1. Keep "Continue without unlocking" (OQ-46): encrypting to contacts only needs public keys.
2. "Start over" moves only the vault files and keeps contacts and settings (OQ-45).
3. Tighten: if the backup check is skipped, keep the key "not tested" and keep the Home reminder.
4. Approve dependencies: Wails, skip2/go-qrcode, golang.org/x/image, gozxing (Apache-2.0).
5. File Explorer tip on the last wizard screen: add in M5.

## Remaining work

| Step | Scope | Sub-agents | Est. |
|---|---|---|---|
| M4 | ~~Encrypt, Decrypt, Inspect, plugin dialogs, Advanced tools~~ done (M4-A, M4-B) | 2 | done |
| M5 | `agedesk encrypt/decrypt` CLI mode; Windows Explorer menu, `.age` association, per-user NSIS; Linux .desktop, MIME type, Nautilus/Dolphin scripts, AppImage, .deb; GitHub Actions CI, checksums, reproducible builds, signing docs | 2 | ~2.5 h |
| M6 | Independent security audit and fixes; SECURITY.md threat model; README, CHANGELOG, one-page user guide; full 10 GiB test | 2 | ~2 h |

**Manual checks the owner must do** (can't be done in this environment; `docs/MANUAL-TESTS.md` A…G)
- Windows 10/11: installer, Explorer menu, ACLs, plugin console windows.
- A real YubiKey (hardware tag recipients, OQ-44).
- Phone scanning of the PQ public-key QR and the paper-backup QR.
- Windows code-signing certificate.
- A GitHub remote (`insan-lab/agedesk` (created)) so CI can run; fix what the first run reports (the `.nsi` was never compiled, `release.yml` never ran).
- Fill the security contact in `SECURITY.md`; `make vulncheck` once; decide the M3/M4 review items; then tag `v0.1.0` (the release workflow creates a draft).

**Deferred until after M6:** GitHub SSH key fetch, key rotation and re-locking files, live camera QR scanning, Bengali translation.

## Process
- Sub-agents run as `systemd-run --user --unit=agedesk-<task>` (see D-020/D-037); logs are in `/tmp/agedesk-logs/`.
- Task briefs: `docs/tasks/`; remaining work as self-contained briefs: `docs/ROADMAP.md`. Decisions: `docs/DECISIONS.md`. Questions/errata: `docs/OPEN-QUESTIONS.md`.
  API: `docs/APP-API.md`. Features: `docs/FEATURE-MATRIX.md`. Screens: `docs/SITEMAP.md`.
