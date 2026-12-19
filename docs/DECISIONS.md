# AgeDesk — Decision Log

Short, dated entries. Newest at the bottom. Each entry: context → decision → consequence.

## D-001 (M0) Working process
- Work is delegated to sub-agents (`pi -p`, non-interactive) per task; the lead agent
  briefs, reviews output, records decisions here, and commits.
- Milestones follow `docs/prompt.md`: M1 → M6, stopping for owner review after each.
  M1 (discovery matrix + UI sitemap) is done **before** any app code.

## D-002 (M0) Tech stack — as specified, no deviation
- Go + `filippo.io/age` (official library, v1.4.0+). No shelling out for core ops.
- GUI: Wails v2 + Svelte + TypeScript. Fyne not chosen: the mockups in `design/` are
  HTML/CSS designs and map directly onto a webview frontend.
- License BSD-3-Clause.

## D-003 (M0) Design source of truth
- `design/*.dc.html` (Home, Encrypt, Decrypt, My keys, Contacts & groups, Inspect,
  first-run Backup step, shared Sidebar) are the Simple-mode reference screens.
- Sidebar is one shared component with an active-item prop, Simple/Advanced toggle,
  vault lock status + auto-lock countdown, "age v1.4.0 · offline" badge.
- Plain-language labels ("Lock a file" / "Unlock a file" / "Check a file") as in mockups.

## D-004 (M0) Local environment
- Go 1.24.4, Node 24, official `age` v1.4.0 CLI at `/usr/local/bin` (used only for
  interop tests, never by the app).

## D-005 (M1) Pin age v1.4.0; Go ≥ 1.25 toolchain
- Upstream pinned at tag `v1.4.0`, commit `27282b6f4feedd127d810e21e119d1ca61fcbadb`.
- age's `go.mod` says `go 1.25.0` (its own toolchain line is go1.27.0). Local Go 1.24.4 can't build it with
  `GOTOOLCHAIN=local`, which was verified.
- Decision: the AgeDesk `go.mod` will declare `go 1.25.0` plus a `toolchain` line for a current 1.25+ patch release. CI uses
  `go-version-file`. Reproducible builds pin the exact toolchain.
- Consequence: dev machines either fetch the toolchain automatically (`GOTOOLCHAIN=auto`) or install Go ≥ 1.25.
  Wails v2 compatibility with Go 1.25+ is checked in M2.

## D-006 (M1) Inspect is reimplemented from public APIs
- `internal/inspect`, `internal/format` and `internal/stream` can't be imported.
- Decision: build Inspect from `armor.NewReader` + `age.ExtractHeader` (stanza lines `-> type args`) + the
  64 KiB / 16 B overhead maths. Copy the stanza classification tables (BSD-3, with attribution) from
  `internal/inspect/inspect.go` @ v1.4.0.
- Consequence: M2 golden tests compare AgeDesk output with `age-inspect --json` for every stanza type.

## D-007 (M1) Plugin prompts go through a GUI ClientUI
- The GUI implements `plugin.ClientUI` (`DisplayMessage`, `RequestValue`, `Confirm`, `WaitTimer`) on top of
  Wails events and channels, as modal dialogs. `plugin.NewTerminalUI` is used only in CLI mode.
  Callbacks show errors before returning them, because the library discards them.

## D-008 (M1) Mixing rule: the UI checks first, the library enforces
- The UI classifies each recipient (PQ: `age1pq1`, `age1tagpq1`, PQ-labelled plugins. Classic: `age1`, `ssh-*`,
  `age1tag1`, unlabelled plugins. Passphrase: exclusive) and blocks mixes before encrypting.
- `age.Encrypt` label checking stays the final authority. AgeDesk never wraps a recipient in a type that hides
  `WrapWithLabels`.

## D-009 (M1) How identities are tried when decrypting
- 1) Parse the header once (`ExtractHeader`). 2) Exactly one `scrypt` stanza → ask for the passphrase.
  3) Native vault keys via `DecryptHeader` (no interaction). 4) SSH keys whose 4-byte tag matches. Ask for the
  SSH passphrase only then. 5) Plugin identities **one at a time**, only if a stanza type or tag could
  belong to that plugin, catching per-plugin errors (missing plugin, cancelled PIN) so that one plugin can't abort
  the whole operation. 6) Decrypt the payload with `NewInjectedFileKeyIdentity` (or the identity that matched).
- File keys are zeroed after use (best effort).
- Reason: `age.Decrypt` stops at the first non-`ErrIncorrectIdentity` error (verified with a missing plugin).

## D-010 (M1) Environment hygiene
- At startup, AgeDesk unsets `AGEDEBUG`, because `plugin` would copy the protocol (file keys, PINs) to stderr.
- The GUI ignores `AGE_PQC_REQUIRED` / `AGE_PQC_WARNINGS` and uses its own setting instead. CLI mode honours them for parity.

## D-011 (M1) Scrypt work factors
- Encryption default logN = 18 (age default). Advanced allows 15–22. Decryption max = 22 (age default).
  Never above 22, so every file AgeDesk writes stays decryptable by `age -d`.
- The vault work factor is still open (OQ-02).

## D-012 (M1) Detect files by content, not by extension
- Armor: same check as `cmd/age` (peek 1024 + len(header) bytes, TrimSpace, HasPrefix `armor.Header`).
  Binary: the `age-encryption.org/` intro. Also copy the CLI's PowerShell-mangling check (CRLF or UTF-16 intro)
  so the user gets a helpful message.

## D-013 (M1) Output files
- Never overwrite silently. Write to a temp file in the destination folder, fsync, then rename. On error or cancel, delete the temp file.
- Decrypted output is renamed into place only after the stream has authenticated to EOF.
  This is stricter than the CLI's lazy-open behaviour.

## D-014 (M1) Recipient and identity parsing parity with cmd/age
- Copy `cmd/age/parse.go`: prefix dispatch order (`age1tag1`/`age1tagpq1` → `age1pq1` → plugin
  `age1<name>1` → `age1` → `ssh-`), recipients files with `#` comments, 16 MiB and 8 KiB limits, UTF-8 only,
  unsupported SSH keys skipped with a reason, identities in a recipients file rejected, errors that never
  echo key material.
- Export recipients files as UTF-8 **without BOM**, LF line endings, `# label` comment lines. The CLI rejects a BOM
  (verified). On import, AgeDesk strips a leading BOM and normalises CRLF.

## D-015 (M1) Shipped helper plugins aren't used
- `age-plugin-batchpass`, `age-plugin-pq`, `age-plugin-tag`, `age-plugin-tagpq` aren't invoked by AgeDesk.
  Their functions are native in the library or (batchpass) replaced by interactive passphrase entry that writes identical
  `scrypt` stanzas. Advanced may offer an "export as AGE-PLUGIN-PQ-1" conversion later.

## D-016 (M1) Key type badges
- PQ (`age1pq1` / `AGE-SECRET-KEY-PQ-1`), Classic X25519, SSH ed25519 / SSH RSA, Hardware · PQ
  (`age1tagpq1`), Hardware · classic (`age1tag1`), Plugin (`age1<name>1` / `AGE-PLUGIN-…`).
  A badge's PQ status follows the inspect classification tables (D-006).

## D-017 (M1) SSH scope
- Only `ssh-ed25519` and `ssh-rsa` (≥ 2048 bits), as recipients and as private key files (OpenSSH, PKCS#1,
  PKCS#8, optionally passphrase-protected). ECDSA, `sk-*`, ssh-agent and hardware SSH keys are rejected with an
  explanation (the library doesn't support them).

## D-018 (M2) Open questions resolved
- Owner accepted **all recommendations** in `docs/OPEN-QUESTIONS.md` (OQ-01 … OQ-24) as binding.
- Sub-questions decided by lead: OQ-15 GitHub key fetch is deferred to after M4 (Advanced,
  off by default). OQ-16 "Delete original after verifying" requires "Include myself" so the
  new file can be fully decrypted and authenticated before the original is removed.

## D-019 (M2) Go module + package layout
- Module `github.com/rafidalhaque/agedesk`, Go toolchain >= 1.25 (age v1.4.0 requirement).
- Backend lives in `internal/` (one package per concern) so the Wails app and the CLI mode
  share it: `secure` (atomic write, perms/ACL, zeroing), `keys`, `vault`, `recipients`
  (parsing, mixing rule, contacts/groups store), `crypt` (stream encrypt/decrypt, progress,
  cancel, human errors), `pack` (streaming tar/zip, safe extraction), `inspect`, `plugins`
  (discovery, trust, ClientUI bridge), `passgen` (generator + strength).
- Interop/vector/negative tests in `test/` (build tag-free, skip when `age` CLI missing).

## D-020 (M2) Sub-agent runs
- Sub-agents are launched fully detached (`setsid nohup pi -p …`) with logs under
  `/tmp/agedesk-logs/`. Parallel agents own disjoint package directories and commit only
  their own paths.
