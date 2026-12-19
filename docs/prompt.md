# Build "AgeDesk": a full-featured, cross-platform GUI for age encryption

## Role
You are a senior desktop + applied-cryptography engineer. You build security tools that
non-technical people can use safely, without inventing any crypto yourself.

## Goal
Build a desktop GUI that exposes everything age (https://github.com/FiloSottile/age) can do,
for two audiences:
- **Non-technical staff (Windows first):** simple, guided, hard to misuse.
- **Admins/power users (Linux, Windows):** full control (an "Advanced" mode).

Files made by the app must be 100% interoperable with the official `age` CLI (v1.4.0+), in both directions.

## Step 0: Discovery (do this BEFORE writing app code)
1. Clone `filippo.io/age` at the latest release tag (v1.4.0 or newer).
2. Read: README.md, `doc/age.1.ronn`, `doc/age-keygen.1.ronn`, any age-inspect docs,
   the GitHub release notes for v1.2.x, v1.3.0, v1.3.1, v1.4.0, and the `cmd/` directory
   (age, age-keygen, age-inspect, and every age-plugin-* shipped in the release:
   pq, batchpass, tag, tagpq, ...).
3. Read the public Go API (`pkg.go.dev/filippo.io/age`, plus the `armor`, `agessh`, `plugin` packages).
4. Produce `docs/FEATURE-MATRIX.md`: one row per CLI flag, key type, recipient type,
   identity type, plugin and library capability. Columns: what it does / CLI syntax /
   Go API / where it appears in the GUI (Simple or Advanced) / notes.
   Mark anything you're unsure of as UNVERIFIED and test it against the CLI.
5. STOP and show me the matrix plus a UI sitemap before you build anything.

## Tech stack (constraints)
- **Go + the official `filippo.io/age` library** (the same code as the CLI, with PQ support built in).
  Do NOT shell out to age.exe for core operations. Do NOT use a third-party age implementation.
- GUI: **Wails v2** (Go backend + Svelte/TypeScript frontend). If you strongly prefer Fyne,
  explain why first.
- Targets: Windows 10/11 x64 (primary), Linux x64 (AppImage + .deb). macOS is optional.
- Fully offline. No telemetry, no analytics, no auto-update calls, no accounts, no cloud.
  The only network feature allowed is an explicit, user-triggered "Fetch SSH keys from
  GitHub username" (see Recipients), which is off by default.
- Open-source license: BSD-3-Clause (same as age).

## Features

### 1. Key management (Identities)
- Generate a **post-quantum hybrid key (ML-KEM-768 + X25519, `age1pq1…`)**. This is the DEFAULT.
- Generate a classic X25519 key (`age1…`) only in Advanced mode, with a note explaining that PQ is recommended.
- Import identities: paste text, an identity file (keys.txt with several keys), a
  passphrase-encrypted identity file, or an SSH private key (ed25519/RSA, including passphrase-protected ones).
- Plugin/hardware identities: detect `age-plugin-*` binaries on PATH (yubikey, tpm, se, …) and support them.
- Store keys in one app-managed identity file, **always passphrase-encrypted at rest**
  (age's own passphrase-encrypted identity format). Unlock once per session with an auto-lock timeout.
- Each key gets a label, creation date, type badge (PQ / X25519 / SSH / Plugin) and a fingerprint-style short ID.
- **Public key export:** copy (with an "it's safe to share" message), save to .txt, QR code
  (PQ recipients are ~2000 characters, so test that the QR scans or fall back to a file).
- **Private key backup:**
  - Export as a passphrase-encrypted file (strong passphrase required, with a strength meter and generator).
  - Printable "paper backup" page: secret key text + QR + date + recovery instructions.
  - A "Have you backed up this key?" reminder until the user confirms a backup.
  - Backup check: decrypt a test blob using the backup.
- Export a plain `keys.txt`, but only behind an explicit danger confirmation (for SOPS/CLI use).
  Offer a "Write to SOPS location" option (`~/.config/sops/age/keys.txt` / `%AppData%\sops\age\keys.txt`)
  that appends and never overwrites.
- Delete a key: type the label to confirm, and warn that files encrypted only to that key become unreadable forever.

### 2. Recipients (Contacts)
- Address book of public keys: `age1pq1…`, `age1…`, `ssh-ed25519`, `ssh-rsa`, plugin/tag recipients.
- Import from a recipients file (comments allowed), paste, or file. Validate every entry.
- **Groups**: named recipient lists, exportable as standard recipients files.
- Optional (Advanced, off by default): fetch SSH public keys from `https://github.com/<user>.keys`.
- **Enforce age's mixing rule in the UI**: PQ recipients can't be mixed with classic/SSH
  recipients in one file. Block it up front with a clear explanation, not a raw error.
- Always offer "include myself" so users can decrypt their own files.

### 3. Encrypt
- **Text:** a text box, recipients picker, armor on by default, then copy output.
- **Files:** drag and drop, multiple files, batch mode.
- **Folders:** pack into tar (or zip) **in a stream**, never as a temporary plaintext file.
- Modes: to recipients (contacts/groups/ad-hoc) OR passphrase (scrypt). These are mutually
  exclusive, as in age. Passphrase mode gets a generator and strength meter.
- Armor (ASCII/PEM) toggle. Output naming `name.ext.age`, no silent overwrites, choice of output folder.
- Stream large files (test with 10 GB+) with progress, speed, ETA and cancel. On cancel/error, delete the partial output.
- Optional "securely delete original after verifying the encrypted copy". Off by default, with an
  honest warning that secure deletion isn't reliable on SSDs.

### 4. Decrypt
- Text and files. Auto-detect armored vs binary.
- Try all unlocked identities automatically. If the file is passphrase-encrypted, ask for the passphrase.
- Plugin identities: handle plugin prompts (PIN, touch) through GUI dialogs.
- Human-readable errors, e.g. "not encrypted to any of your keys", "wrong passphrase",
  "file corrupted or truncated", "needs plugin X".
- If the output is a packed folder, offer to extract it.
- Preview small text/images in memory without writing plaintext to disk.

### 5. Inspect (age-inspect equivalent)
- Show a file's header info without decrypting it: format version, recipient types, whether it's
  post-quantum, armor, size breakdown (header / overhead / payload).
- Show "which of my keys can open this?" where that's possible without decrypting.

### 6. Everything else from discovery
Any feature found in Step 0 that isn't listed above (e.g. batchpass, tag/tagpq, seekable
decryption, new flags in v1.4.0) gets a place in the GUI, or a documented reason in the matrix for leaving it out.

### 7. OS integration
- Windows: Explorer right-click "Encrypt with AgeDesk" / "Decrypt with AgeDesk", `.age` file association,
  per-user install (no admin), MSI or NSIS installer.
- Linux: .desktop file, MIME type for .age, Nautilus/Dolphin context menu scripts.
- A small CLI mode (`agedesk encrypt/decrypt ...`) that reuses the same backend.

## Security requirements (non-negotiable)
- No custom crypto. All crypto goes through `filippo.io/age` and its subpackages.
- Never log, print or send secret keys, passphrases or plaintext. Scrub them from crash reports.
- Auto-clear the clipboard 30–60 s after copying a secret. Never auto-copy secrets.
- Best-effort zeroing of secrets in memory. Keep secrets in the Go backend, never in the frontend JS state.
- Write files atomically (temp file in the same directory + rename), with restrictive permissions
  (0600 on Linux, owner-only ACL on Windows) for anything secret.
- Strict CSP in the webview, no remote content, no eval.
- Reproducible builds; publish SHA-256 checksums; sign Windows binaries (document how).
- Write `SECURITY.md` with a threat model: what the app protects against (stolen files, lost laptop with a
  locked vault, quantum harvest-now-decrypt-later) and what it doesn't (malware on an unlocked machine, keyloggers).

## UX rules for non-technical users
- Simple mode by default: three big actions (Encrypt, Decrypt, My Keys) and plain language
  ("Lock a file" / "Unlock a file" alongside the technical terms).
- A first-run wizard: create key → set vault passphrase → back up key → share public key → done.
- Every destructive action needs confirmation; every error says what to do next.
- Localization-ready (i18n files). Ship English, with the structure ready for Bengali.
- Accessible: keyboard navigation, screen-reader labels, light and dark themes.

## Testing
- Unit tests for every backend function.
- **Interop tests against the official CLI:** app → CLI and CLI → app for every key type,
  passphrase mode, armor, SSH, PQ, and multiple recipients.
- Run the official age test vectors (C2SP CCTV age vectors) through the decrypt path.
- Negative tests: wrong key, truncated file, tampered header, mixed PQ/classic recipients, wrong passphrase.
- Large-file streaming test and a memory-usage check.

## Deliverables
1. `docs/FEATURE-MATRIX.md` + UI sitemap (stop for review here).
2. The working app, with a README (build, install, use), SECURITY.md, CHANGELOG.
3. Windows installer + Linux AppImage/.deb, built by CI (GitHub Actions), with checksums.
4. A one-page user guide for non-technical staff.

## Milestones (stop for my review after each)
M1 Discovery matrix → M2 Backend + CLI interop tests → M3 Keys + Recipients UI →
M4 Encrypt/Decrypt/Inspect UI → M5 OS integration + installers → M6 Security review + docs.

Ask me questions whenever a decision is ambiguous. Don't guess on anything security-related.
