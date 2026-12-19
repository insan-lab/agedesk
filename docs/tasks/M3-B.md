# Sub-agent M3-B: first-run wizard, My keys, Contacts & groups UI
Repo /home/cm/Documents/lab/agedesk. Read docs/prompt.md §1-2 + UX rules, docs/DECISIONS.md
(binding), docs/SITEMAP.md, docs/OPEN-QUESTIONS.md (accepted; apply errata E-xx wording fixes),
and the M3-A app shell/API (internal/app, frontend/). View mockups by serving design/ with
`python3 -m http.server` and `firefox --headless --screenshot`; match their layout, spacing and copy
(fixed per the errata). Reuse M3-A components/tokens/i18n; every string in en.json (+ bn.json key).

## Screens & dialogs (Simple unless noted)
- First-run wizard: Welcome → create key (PQ default; YubiKey only as an additional key later, OQ-26)
  → VaultPass (8-word generator, strength ≥ threshold, OQ-10/39) → Backup (Backup.dc.html:
  encrypted file with 10-word passphrase + optional verify, or PaperBackup) → SharePub → SetupDone.
  "Remind me later" keeps a not-backed-up reminder.
- My keys (Keys.dc.html): list with type badges, short ID, created, backup status; detail panel:
  share public key (copy with "safe to share" note, save .txt, QR via DlgQR, level M + fallback
  note for long PQ keys, OQ-05), backup (file / paper / test a backup), Export plain keys.txt
  (DlgExportPlain, danger confirmation + vault passphrase), Add to SOPS keys.txt (append-only, show
  resolved path), Delete (DlgDelete: type the label to confirm, warning). New key (DlgNewKey; X25519 is
  Advanced-only with a PQ-recommended note). Import (DlgImport: paste, identity file,
  passphrase-encrypted file, SSH private key + passphrase/.pub, paper key typed or QR image file).
  Plugin/hardware keys: list detected plugins and add plugin identities (trust confirmation dialog).
  AdvKey.dc.html details in Advanced mode (Reveal 30 s per OQ-27, no copy).
- Contacts & groups (Contacts.dc.html, DlgAddContact): contacts table, add (paste/file/recipients.txt
  import with per-line results), edit label, delete; groups create/rename/delete, add/remove
  members, mixing rule enforced with plain-language explanation, export group as recipients.txt.
  "Me" pseudo-contact (include myself).
- Settings (Settings.dc.html) for what exists now: auto-lock minutes, theme, language, mode,
  history on/off + clear, plugins list with path + SHA-256 + trust, PQ policy (Advanced),
  decrypted-file perms (Advanced), change vault passphrase.
Every destructive action is confirmed; every error shows what to do next. Keyboard + screen reader
labels throughout. Add Go tests for any new internal/app methods, and frontend unit tests (vitest)
for pure logic. svelte-check, build, go test, make vet must pass. Screenshot every screen in light +
dark into /tmp/agedesk-shots, compare with the mockups, and fix mismatches. Run the real app
(`wails dev -tags webkit2_41` or the built binary) once to smoke-test the wizard end to end, then
check with the `age` CLI that a key exported from the app decrypts a CLI-encrypted file.
Commit in chunks with specific paths. Append decisions as D-0xx (M3). ≤15-line summary at the end.
