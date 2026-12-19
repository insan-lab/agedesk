# AgeDesk: Roadmap and Task Briefs (M4 → M6)

This file is the only thing you need to resume work. Each `### Task` block below is a
self-contained brief for a sub-agent. Run them in the order given; two tasks in the same
milestone run one after another, not in parallel, because the second builds on the first.

Current position: **M4 done**, **M5-A done**, **M5-B done** (Windows installer, CI/release workflows, reproducible builds, signing + manual-test docs; unverified on Windows/CI, OQ-82); next: M6. M3 review items in §1 are still pending. Overall status: `docs/STATUS.md`.

---

## 0. How to resume

### Environment (this machine)
- Go 1.26 toolchain (auto-downloaded; module needs ≥ 1.25), Node 24, Wails v2 CLI (`~/go/bin/wails`).
- Linux GUI builds need `-tags webkit2_41` (the system has webkit2gtk-4.1).
- Official `age` v1.4.0 at `/usr/local/bin` (interop tests only). age source: `/tmp/age-src`
  (re-clone `https://github.com/FiloSottile/age` at tag `v1.4.0` if `/tmp` was wiped).
- `sops` 3.13.3 installed. No sudo. No Windows machine.

### Useful commands
```bash
make test            # go test ./...
make test-interop    # CLI interop (fails if age missing)
make test-large      # AGEDESK_LARGE=1, LARGE_SIZE=… (default 10 GiB; uses .large-tmp/)
make vet             # go vet linux + windows + darwin
make frontend-check  # svelte-check + i18n key check
make dev             # wails dev -tags webkit2_41
make build-linux
make screenshots     # headless Firefox → /tmp/agedesk-shots (mock backend)
make ui-check        # a11y/focus/CSP scripted checks
cd frontend && npx vitest run
```

### Launching a sub-agent (detached; survives the lead's tool calls)
```bash
# one-time helpers (recreate if /tmp was wiped)
mkdir -p /tmp/agedesk-logs
cat > /tmp/agedesk-logs/run.sh <<'E'
#!/bin/bash
cd /home/cm/Documents/lab/agedesk
exec pi -p --no-session --approve "Execute the task in @$2 exactly. Work autonomously; don't ask questions — record them in docs/OPEN-QUESTIONS.md. When done print your summary." > /tmp/agedesk-logs/$1.log 2>&1 < /dev/null
E
cat > /tmp/agedesk-logs/spawn.sh <<'E'
#!/bin/bash
systemd-run --user --unit=agedesk-$1 --collect -p WorkingDirectory=/home/cm/Documents/lab/agedesk \
  --setenv=PATH="$PATH" --setenv=HOME="$HOME" /tmp/agedesk-logs/run.sh "$1" "$2"
E
cat > /tmp/agedesk-logs/chain.sh <<'E'
#!/bin/bash   # wait for unit $1, then spawn $2 with task $3
while systemctl --user is-active --quiet agedesk-$1; do sleep 20; done
/tmp/agedesk-logs/spawn.sh "$2" "$3"
E
chmod +x /tmp/agedesk-logs/*.sh

# before spawning, make sure nothing is running (D-037)
systemctl --user list-units 'agedesk-*'; pgrep -x pi

# copy a Task block below into docs/tasks/<ID>.md, then:
/tmp/agedesk-logs/spawn.sh m4a docs/tasks/M4-A.md
systemd-run --user --unit=agedesk-chain-m4b --collect --setenv=PATH="$PATH" --setenv=HOME="$HOME" \
  /tmp/agedesk-logs/chain.sh m4a m4b docs/tasks/M4-B.md
tail -f /tmp/agedesk-logs/m4a.log
```
After each milestone: re-run `make test vet frontend-check`, look at the screenshots, commit
any uncommitted docs, update `docs/STATUS.md`, and stop for owner review.

### Rules every sub-agent must follow (put this in, or reference it from, every brief)
- Read first: `docs/prompt.md` (product brief), `docs/DECISIONS.md` (binding),
  `docs/OPEN-QUESTIONS.md` (all recommendations accepted unless a later decision says otherwise; apply
  errata `E-xx` wording fixes), `docs/APP-API.md`, `docs/SITEMAP.md`, `docs/FEATURE-MATRIX.md`.
- No custom crypto; everything goes through `filippo.io/age`. Never log secrets, passphrases or plaintext.
  Secrets stay in Go: JS never receives private keys or decrypted secret material except
  explicit in-memory previews (OQ-18 rules). Zero `[]byte` secrets. Atomic writes via `internal/secure`.
- Every UI string goes in `frontend/src/i18n/en.json`, with the same key in `bn.json`. Keyboard + screen reader
  labels. Light + dark. No inline `style=` (CSP). Every destructive action is confirmed; every error
  says what to do next (`crypt.Classify` → `{kind, message key, next-step key}`).
- Mockups: serve `design/` with `python3 -m http.server` and view with `frontend/scripts/shoot.mjs`
  (plain `firefox --screenshot` captures before fonts load). Match layout and copy, corrected by the errata.
- Tests: Go unit tests for every new backend/app method; vitest for pure frontend logic.
  `make test vet frontend-check` and `npx vitest run` must pass before each commit.
- Commit only the paths you own, in sensible chunks. Append decisions as `## D-0xx (Mn) …`
  and questions as `## OQ-xx` (re-read the file first; append only). End with a ≤15-line summary.

---

## 1. Pending owner decisions (M3 review)
Adopted provisionally; confirm or change before (or while) running M4.

| Item | Lead recommendation |
|---|---|
| OQ-46 "Continue without unlocking" on Unlock | Keep: encrypting to contacts only needs public keys |
| OQ-45 "Start over" moves only vault files | Keep: contacts/settings are kept, nothing is deleted |
| Skipped backup check after saving | Tighten: key stays "backup not tested" and the Home reminder stays until a check passes (do this in M4-A step 0) |
| Dependencies: Wails, skip2/go-qrcode, golang.org/x/image, gozxing (Apache-2.0) | Approve |
| File Explorer tip on the last wizard screen | Add in M5-B |
| D-041 … D-053, OQ-45 … OQ-61 | Accept as recommended |

---

## 2. M4: Encrypt / Decrypt / Inspect UI

Mockups: `Encrypt`, `EncryptText`, `Decrypt`, `DecryptText`, `Inspect`, `DlgPassphrase`,
`DlgPlugin`, `DlgProgress`, `Errors`, `AdvEncrypt`, `AdvTools`, `Main` (the drop zone).
Backend already exists: `internal/crypt`, `internal/pack`, `internal/inspect`, `internal/plugins`
(Bridge). `internal/app/crypto.go` currently returns `not-implemented`.

### Task M4-A: crypto services + Encrypt screens
0. Do the "skipped backup check" tightening from §1.
1. `internal/app` crypto services (Wails-bound), replacing the stubs:
   - **Jobs model**: `StartEncrypt(req) jobID`, `StartDecrypt(req) jobID`, `Cancel(jobID)`; events
     `job:progress {id, bytes, total, speed, eta}`, `job:done`, `job:error {kind,…}`. One goroutine
     per job, a context for cancel, partial output removed (crypt already does it; assert in tests).
   - **Encrypt request**: paths (files and folders), or text; recipient selection = contact IDs + group
     IDs + ad-hoc pasted keys + "include myself" (my key IDs), OR passphrase mode (mutually exclusive);
     armor; output folder or "next to originals"; folder pack format (tar default, zip in Advanced);
     overwrite only in Advanced (OQ-30, still temp file + rename).
   - **Mixing rule up front**: `CheckRecipients` gives a typed result the UI renders as the mockup
     warning ("X's key is classic…" with "Ask X for a new key" / "Remove for now"). PQ policy
     setting (`AGE_PQC_REQUIRED` equivalent, Advanced; OQ-09: Simple allows classic with a confirmation).
   - **Plugin recipients**: trust check (`plugins.Require`) before starting; Bridge prompts routed
     to events (shared with decrypt).
   - **Batch**: multiple files → one job per file, queued, with an aggregate progress.
   - **Delete original after verifying** (OQ-16 / D-018): only allowed when "include myself" is on;
     verify = full decrypt + authenticate of the new file with my identity, then delete the original
     (plain delete, honest SSD warning, never call it "secure"). Off by default.
   - **Text**: encrypt to an armored string returned to JS (ciphertext is not secret); copying it does not
     auto-clear (OQ-31).
   - Activity history entries (if enabled).
2. Frontend: Encrypt page per `Encrypt.dc.html` (Files & folders tab: drop zone, file list with
   output names, options; "Who can open it?": People | Passphrase, a recipient picker with
   contacts/groups/paste, chips, mixing warning, recipient count + PQ badge summary, primary button
   disabled with a reason). `EncryptText.dc.html` tab. Passphrase mode with PassphraseInput
   (10-word generator, strength). `DlgProgress` (progress, speed, ETA, cancel). Advanced:
   `AdvEncrypt.dc.html` (output path, armor, pack format, overwrite, PQ policy, work factor if
   applicable). Drag & drop from the OS (Wails `OnFileDrop`) and Home's "drop anything" zone
   (`.age` → Decrypt, everything else → Encrypt).
3. Tests: Go tests for every service path (incl. cancel mid-stream, mixing rejection, batch,
   delete-original only with include-myself), vitest for picker/mixing/naming logic, interop
   check: a file encrypted via the app services decrypts with the `age` CLI (tar + `tar -t` for folders).
4. Screenshots light + dark for every new state; compare with the mockups; commit.

### Task M4-B: Decrypt, Inspect, plugin dialogs, Advanced tools
1. Decrypt services: try all unlocked identities (plugin identities one at a time, D-009);
   if the vault is locked, prompt to unlock; if the file is scrypt, ask for the passphrase
   (`DlgPassphrase`; work factor > 22 → explain, OQ-22); auto-detect armor; error mapping incl.
   `no-identity-matched` with "Copy my public key" + "Check this file" actions (`Decrypt.dc.html`),
   damaged/incomplete (OQ-42), unsupported-version (OQ-43), needs-plugin-X, wrong passphrase.
   Output naming per OQ-20/OQ-38; decrypted file perms per D-039.
2. Packed folders: offer "Extract folder" only for `.tar.age`/`.zip.age` (OQ-40), streamed via
   `pack` safe extraction straight to disk (no temp plaintext); "Keep as .tar instead".
3. Preview (OQ-18): small text (≤ 1 MiB) and images (png/jpg/gif/webp ≤ 10 MiB) decrypted in
   memory and shown without writing to disk; images as `data:` URLs within the CSP; cleared on navigation
   and on lock. Seekable decrypt for large binary files if useful.
4. Decrypt text tab (`DecryptText.dc.html`): paste armored text → plaintext shown in a
   read-only area with explicit "Copy" (secret clipboard, auto-clear 45 s) and a "Hide" control.
5. Plugin dialogs (`DlgPlugin.dc.html`): PIN/secret entry, public value request, confirm (yes/no),
   "touch your key" waiting message with cancel; wired to the `plugin:prompt` event and
   `Plugins.Respond/Cancel`. Test with the fake plugin from M2.
6. Inspect page (`Inspect.dc.html`), with the corrected copy (E-xx: ~1.6 KB per PQ recipient,
   realistic overhead, not "anonymous by design" for SSH/tag; "Header only, contents aren't
   checked until you unlock", OQ-17): format, armor, recipient types + counts, PQ yes/no,
   passphrase, size breakdown bar, "Can open: <key>" / "Probably for: <key> (tag match)" (OQ-06), and a
   "Try to unlock" button → Decrypt. Advanced: JSON view (age-inspect compatible) + copy.
7. `Errors.dc.html`: one consistent error component for every kind, with next steps.
8. `AdvTools.dc.html`: what's in scope now (inspect JSON, convert armor ↔ binary without
   decrypting if supported by the library, recipients-file validator, export group as
   recipients.txt). Key rotation / re-lock (OQ-32) is post-M6: show it disabled with "coming later" or hide it.
9. Tests: Go (every error kind end to end through the service, preview limits, extract
   safety, plugin prompt round trip), vitest, the CLI → app interop path through the services,
   screenshots, and a manual smoke test in `make dev` (encrypt a folder → decrypt → extract; a text
   round trip; a passphrase file made by `age -p`).

**M4 exit criteria**: every Encrypt/Decrypt/Inspect feature in `docs/prompt.md` §3–5 works in the real
app; all checks green; STATUS.md updated; owner review.

---

## 3. M5: OS integration + installers + CI

### Task M5-A: CLI mode + Linux integration
1. CLI mode in the same binary (`agedesk encrypt|decrypt|inspect|keygen|--help`), reusing
   `internal/*` (no GUI started when a subcommand is given). Flags mirror age where sensible
   (`-r/-R/-i/-p/-a/-o`, `--pq`), plus `--vault` to use unlocked vault identities (prompt for the vault
   passphrase on the TTY; never accept it as an argument). Exit codes documented. On Windows the GUI binary
   has no console: document `agedesk-cli.exe` (a separate console-subsystem build from the same
   code) or attach to the parent console; pick one and record a D-entry.
2. Interop tests: CLI mode ↔ official `age` for PQ/X25519/SSH/passphrase/armor.
3. Open-with plumbing: `agedesk --encrypt <paths…>` / `--decrypt <paths…>` / `<file.age>` open the
   GUI on the right page with the files queued (single-instance forwarding already exists: `app:open-paths`).
4. Linux: `build/linux/agedesk.desktop` (MimeType=application/x-age), shared-mime-info XML
   for `*.age` (`application/x-age`, armored magic `-----BEGIN AGE ENCRYPTED FILE-----`, binary
   magic `age-encryption.org/v1`), icons (png sizes + svg), Nautilus scripts
   (`~/.local/share/nautilus/scripts/Encrypt with AgeDesk`, `Decrypt with AgeDesk`), a Dolphin
   service menu `.desktop`, a per-user install script for the scripts.
5. Packaging: AppImage (linuxdeploy or appimagetool; the webkit2gtk runtime issue is documented),
   `.deb` via nfpm (depends on libwebkit2gtk-4.1-0, libgtk-3-0), both built from `make package-linux`.
   Install the .deb in a scratch root (`dpkg -x`) to check its layout. Record versions.
6. Last wizard screen: add the File Explorer / file manager tip (deferred from M3).

### Task M5-B: Windows integration + CI + reproducibility
1. Windows: per-user NSIS installer (no admin; `RequestExecutionLevel user`, installs under
   `%LOCALAPPDATA%\Programs\AgeDesk`), HKCU registry for: the `.age` association (ProgID `AgeDesk.age`),
   Explorer context menu "Encrypt with AgeDesk" (all files + folders, `*` and `Directory`) and
   "Decrypt with AgeDesk" (`.age`), Start menu shortcut, an uninstaller that removes all keys and
   leaves user data (with an option to show the data folder). Wails NSIS template under `build/windows/installer`.
   WebView2: bootstrapper (evergreen) and the offline-install note.
2. Plugin console windows on Windows (OQ-13): document the behaviour; if the age library allows
   no `SysProcAttr`, note the upstream issue text in docs/ for the owner to file.
3. Cross-compile Windows from Linux (`wails build -platform windows/amd64` with mingw if
   available; otherwise CI only) and `GOOS=windows go vet/test -c` for compile coverage.
4. GitHub Actions (`.github/workflows/`): `ci.yml` (push/PR: go test, vet ×3 OS, svelte-check,
   vitest, interop with age v1.4.0 installed from the official release + checksum, CCTV) on
   ubuntu + windows runners; `release.yml` (tag `v*`: build Linux AppImage + .deb, Windows NSIS + a
   portable zip; `SHA256SUMS`; upload release assets). Pin actions by commit SHA. Cache Go/npm.
   No telemetry.
5. Reproducible builds: `-trimpath`, `-buildvcs=false` or a fixed VCS stamp, `SOURCE_DATE_EPOCH`,
   `CGO` flags documented, `npm ci` with a lockfile, a fixed Wails version; `docs/REPRODUCIBLE.md` with
   steps to rebuild and compare hashes (double-build on Linux in CI and diff).
6. Signing: `docs/SIGNING.md`: Authenticode with signtool / Azure Trusted Signing / an OV/EV cert,
   where to put secrets in GitHub, signing the installer and the exe, timestamping, verifying with
   `Get-AuthenticodeSignature`; a CI step present but skipped when the secrets are absent.
7. `docs/MANUAL-TESTS.md`: the Windows checklist (install without admin, context menus, association,
   owner-only ACL on vault/backups via `icacls`, plugin consoles, WebView2 offline, uninstall),
   YubiKey (OQ-44), phone QR scanning, FAT/exFAT warning.

**M5 exit criteria**: `make package-linux` produces a working AppImage + .deb locally; CI
workflow files pass `actionlint` (if available); Windows artefacts are built in CI (once a remote
exists); manual test list ready; owner review.

---

## 4. M6: Security review + docs

### Task M6-A: independent security audit (review-only agent, then report)
Audit against the "Security requirements" section of `docs/prompt.md` and `docs/DECISIONS.md`. Write
`docs/SECURITY-REVIEW.md` with findings (severity, file:line, fix). Check at least:
- Secrets reaching JS (grep the Wails bindings and DTOs; every method returning strings), logs,
  panics/crash output (a scrub-on-panic handler), `fmt.Print*`, error messages containing paths with secrets.
- Zeroing coverage; passphrase lifetimes; clipboard auto-clear only clears our own value.
- File writes: every write goes through `secure`; permissions on vault, backups, keys.txt, SOPS,
  decrypted output; no-clobber; temp-file cleanup on crash (startup sweep of `.agedesk-tmp-*`).
- CSP (prod and dev), no remote URLs anywhere in the bundle (`grep -r https:// frontend/dist`),
  no eval / `new Function` (bundle scan), Wails asset-server headers.
- Network: there must be zero network code paths (GitHub fetch deferred); `go list -deps` audit of
  net/http users; `govulncheck ./...`; `npm audit --omit=dev`.
- Plugins: AGEDEBUG unset, trust prompt on first use and on hash change, never launched from Inspect, PATH handling on Windows (cwd not searched).
- Extraction safety (zip-slip, symlinks), the preview size limits, the auto-lock + lock on suspend paths.
- Fuzz: `go test -fuzz` for recipient parsing, identity parsing, inspect header parsing, the
  pack extractor (short runs, seeds committed).
- Run the full 10 GiB `make test-large` and record time + memory.

### Task M6-B: fixes + documentation
1. Fix every High/Medium finding from M6-A (with tests); document accepted Lows.
2. `SECURITY.md` (repo root): the threat model. It protects against: stolen files, a lost laptop
   with a locked vault, quantum harvest-now-decrypt-later (PQ by default). It does not protect against:
   malware on an unlocked machine, keyloggers, a compromised OS, a weak vault passphrase, screen
   capture, swap/hibernation leaks (best-effort zeroing), SSD remnants. Plus a vulnerability
   reporting contact, supported versions, crypto provenance (`filippo.io/age` v1.4.0), and plugin trust.
3. `README.md`: what it is, screenshots, install (Windows / AppImage / .deb), build from
   source (Linux + Windows prerequisites, `-tags webkit2_41`), CLI mode usage, interop
   statement, licence (BSD-3), third-party notices (`THIRD_PARTY_LICENSES` generated from go-licenses + npm).
4. `CHANGELOG.md` (Keep a Changelog, `0.1.0` initial).
5. `docs/USER-GUIDE.md`: one printable page for non-technical staff (plain language, "Lock a
   file / Unlock a file", backup reminder, what to do if a file won't open, never share the secret key),
   in English with a `docs/USER-GUIDE.bn.md` placeholder.
6. Final pass: `make test test-interop vet frontend-check`, vitest, screenshots, update
   `docs/STATUS.md` (all milestones), tag-ready.

**M6 exit criteria**: no open High/Medium findings; all docs present; owner final review → tag `v0.1.0`.

---

## 5. Owner-only manual checks (any time after M5)
- Windows 10 and 11: the `docs/MANUAL-TESTS.md` checklist.
- A real YubiKey: hardware tag recipients (OQ-44), PIN/touch dialogs.
- 2–3 phones: scanning the PQ public-key QR (version 37) and the paper-backup QR (on screen and printed).
- Code-signing certificate + GitHub secrets.
- Create the GitHub repo (`rafidalhaque/agedesk`), push, and let CI build the release artefacts.

## 6. Backlog (after v0.1.0)
- Fetch SSH keys from a GitHub username (OQ-15; Advanced, off by default, HTTPS only, 64 KiB cap, fingerprint confirmation).
- Key rotation and "Re-lock files for new people" (OQ-32).
- Live camera QR scanning (OQ-33).
- Bengali translation (`bn.json` filled in, plus font check).
- Vault unlock with a YubiKey (OQ-25), with a "not quantum-safe" note.
- macOS build (optional in the brief).
