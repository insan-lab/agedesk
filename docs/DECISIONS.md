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
- Module `github.com/insan-lab/agedesk`, Go toolchain >= 1.25 (age v1.4.0 requirement).
- Backend lives in `internal/` (one package per concern) so the Wails app and the CLI mode
  share it: `secure` (atomic write, perms/ACL, zeroing), `keys`, `vault`, `recipients`
  (parsing, mixing rule, contacts/groups store), `crypt` (stream encrypt/decrypt, progress,
  cancel, human errors), `pack` (streaming tar/zip, safe extraction), `inspect`, `plugins`
  (discovery, trust, ClientUI bridge), `passgen` (generator + strength).
- Interop/vector/negative tests in `test/` (build tag-free, skip when `age` CLI missing).

## D-020 (M2) Sub-agent runs
- Sub-agents are launched fully detached (`systemd-run --user` unit wrapping `pi -p`; plain nohup/setsid children are killed by the harness) with logs under
  `/tmp/agedesk-logs/`. Parallel agents own disjoint package directories and commit only
  their own paths.

## D-021 (M1) Mockup set after export 2d0da6c
- All 32 `design/*.dc.html` files are the design reference, including the 9 not placed on `canvas.json`. This supersedes the screen list in D-003.
  Artboards whose Sidebar has `advanced={{ true }}` (AdvEncrypt, AdvKey, AdvTools) are the **Advanced-mode** references. Explorer is the M5 OS-integration reference.
- `design/` is never edited by agents. Copy and behaviour problems go in `OPEN-QUESTIONS.md` → "Mockup errata" (E-nn), and the app uses the corrected copy.

## D-022 (M1) Sidebar order and the "Tools" item
- Order: Home, Encrypt, Decrypt, Inspect, My keys, Contacts, **Tools** (Advanced only), Settings, as in `Sidebar.dc.html`.
  "Advanced tools" in the earlier sitemap is renamed **Tools**. The sidebar also gets a "Vault locked · Unlock" state (no mockup yet).

## D-023 (M1) Folder extraction follows D-013
- A decrypted tar/zip is extracted into a hidden staging folder **inside the destination folder** and renamed to the final name only after the
  age stream has authenticated to EOF. On error or cancel, the staging folder is deleted. Nothing goes to the system temp folder, so the Decrypt copy
  "No plain copy was left in a temp folder" stays true. OQ-19 path rules still apply.

## D-024 (M1) "Equivalent age command" panel
- The command is shown for the current platform's shell (PowerShell on Windows, POSIX sh elsewhere) with correct quoting and line continuation.
  Long keys are shortened only in the display. If the full command would exceed 8191 characters (the cmd.exe limit), Copy produces a
  `-R recipients.txt` form and offers to save that file. The panel never runs anything.

## D-025 (M1) First-run wizard and setup checklist
- 5 steps as mocked: Create key → Vault passphrase → Back up key → Share public key → Done. Steps 1–2 are required. "Remind me later" at step 3
  and skipping the team-list import at step 4 leave a "Finish setting up · n of 4" checklist on Home (`EmptyHome.dc.html`) until it's done or dismissed.
- The first key is always post-quantum (whether YubiKey is allowed as an extra key is OQ-26).

## D-026 (M1) Displayed numbers are computed
- Shortened-key "N more characters", recipient and key counts, sizes and armored lengths are always computed from real data. Recipient counts
  are taken **after** de-duplication by recipient string, and they count *keys*, not people. Fixes E-01, E-04, E-05, E-06, E-07.

## D-027 (M1) Error cards show the real message
- Each decrypt/encrypt error card has a plain explanation and one next step (Errors.dc.html layout). The small technical line is the **exact**
  library or OS error string (§16), never a paraphrase. Where AgeDesk adds context (e.g. stanza types), it is appended in brackets, clearly separate.

## D-028 (M1) Plugin dialogs mirror the ClientUI calls
- Each `plugin.ClientUI` callback gets its own dialog state: RequestValue (masked when `secret`), Confirm, DisplayMessage (toast), WaitTimer
  ("Touch your security key…", Cancel only). The plugin's prompt text is shown verbatim (the library sanitises it), labelled with the plugin name.
  AgeDesk adds no claims the protocol doesn't provide (tries left, PIN caching, plugin version). Extends D-007, fixes E-18.

## D-029 (M1) Mockup sample data is not binding
- Names, keys, counts, sizes and file names in the mockups are placeholders. The app takes layout, wording and flow from the mockups, but shows real data
  and applies the corrected copy from the errata (E-01 … E-34). Errata marked "Sample data only" (E-21, E-28, E-33) need no app work beyond D-026.

## D-030 (M2) Late open questions OQ-25 … OQ-33 and mockup errata
- Raised after the owner's approval (from the new mockups). The lead adopts their
  recommendations **provisionally** so work isn't blocked. They're flagged for owner
  confirmation at the M2 review and not treated as final until then.
- Mockup errata (E-xx in OPEN-QUESTIONS.md): fix in the implementation, not in `design/`.

## D-031 (M2-B) Vault layout details (implements OQ-01 A + public index)
- `vault.age` plaintext = identity lines, each preceded by `# agedesk-key: {json}`; settings in
  `# agedesk-vault: {json}` (version, scrypt logN, SSH epoch, history on/off); history in
  `# agedesk-history: {json}` lines. All metadata are comments, so the decrypted vault is a valid `age -i` file (tested).
- SSH keys: `ssh-<shortid>-<epoch>.age` = scrypt(original PEM) under the vault passphrase. The epoch bumps on
  passphrase change; `vault.age` is the commit point, so a crash mid-change leaves a consistent set.
- `vault.age.bak` = previous `vault.age`. Exception: **key deletion, passphrase change, clearing/disabling history
  replace the `.bak` with the new vault too** ("purge"), so deleted secrets, old passphrases and cleared history don't linger.
  Orphaned SSH files are garbage-collected (kept while the `.bak` references them).
- `index.json` = `{id, public}` only (no labels, no types). Plugin keys without a known recipient aren't indexed.
- Vault scrypt logN default 18, accepted 15–22. The passphrase-strength policy (OQ-02) is enforced by the caller (UI, passgen), the vault only rejects empty.
- History is buffered in memory and written on Lock / `FlushHistory` (avoids one scrypt run per operation); a crash loses unflushed entries. Max 500 entries.
- "Lock on screen lock / suspend" (OQ-02) is the GUI's job: it calls `Vault.Lock()`.

## D-032 (M2-B) Keys
- Short ID = RFC 4648 base32 (uppercase, no padding) of SHA-256(canonical recipient), first 16 chars, `XXXX-XXXX-XXXX-XXXX`.
  Plugin keys without a recipient: same over `"agedesk-plugin-identity:" + identity` (never shown as a public ID).
- SSH private keys are stored as the original PEM (OQ-03). Encrypted PEM/PKCS#1 without embedded public key needs the `.pub`
  or the SSH passphrase once at import (used only to derive the public key, then discarded).
- Backups: native/plugin keys → scrypt(keys.txt layout incl. `# label:`), usable with `age -d -i`. An SSH key is backed up
  **alone** as scrypt(PEM) (restore with `age -d backup.age > id_x`), because an identity list can't hold PEM.
- Backup check: random-blob round trip for keys usable without interaction; byte comparison for passphrase-protected SSH and plugin keys (no prompts, no plugin execution).
- SOPS export: allowed for PQ and X25519 only. The new file = old bytes + appended blocks (`# added by AgeDesk <date> <label>`),
  written atomically 0600/owner-ACL; already present keys skipped; symlinked keys.txt is followed; aborts with
  `ErrSOPSChanged` if the file changed between read and write. Path: `SOPS_AGE_KEY_FILE`, else `os.UserConfigDir()/sops/age/keys.txt`
  (sops' own rule; `$XDG_CONFIG_HOME` on macOS).
- Pasted identities: inner whitespace is removed and all-lowercase keys are uppercased (paper backups, E-11).

## D-033 (M2-B) Recipients, contacts, groups
- `recipients.Parse` is strict (CLI parity); `ParseLenient` strips BOM/whitespace/CRLF, lowercases an all-uppercase
  Bech32 key and drops a trailing `# comment`. Imports collect per-line skips (unsupported SSH type, malformed,
  duplicate, too long) instead of aborting; a secret key line aborts the whole import (line number only).
- Mixing classes: PQ (`age1pq1`, `age1tagpq1`), classic (`age1`, `ssh-*`, `age1tag1`, plugins `yubikey`/`se`/`tpm`),
  passphrase, unknown-plugin (all other plugins). Unknown plugins never block in `CheckMix` (only the plugin knows its
  labels; `age.Encrypt` stays final); the UI should warn.
- `contacts.json` is written atomically **with owner-only permissions** although public keys aren't secret: it reveals who the user works with.

## D-034 (M2-B) Plugins
- Trust store `plugin-trust.json` (data dir, owner-only): name → {path, sha256, approved_at}. `Require(name)` resolves
  like the library (`exec.LookPath("age-plugin-"+name)`) and returns a `*PluginTrustError` (Is `ErrNotTrusted` / `ErrTrustChanged`) carrying path+hash for the dialog.
  Residual TOCTOU: the library resolves PATH again when it starts the plugin (accepted, OQ-13).
- `Bridge` implements `plugin.ClientUI` via an `emit(Prompt)` callback + `Respond/Cancel/CancelAll`; every callback
  error is emitted as a `KindError` prompt before being returned (D-007). Prompts never carry secrets.
- Tests use the test binary itself as a fake `age-plugin-uitest` (re-exec with `AGEDESK_FAKE_PLUGIN=1`), mirroring M1's uiplug.

## D-035 (M2-A) secure / crypt
- `secure`: temp file `.agedesk-tmp-<name>-*` in the destination folder; secret → 0600 (Unix, verified by re-stat) or a
  protected DACL with exactly two ACEs, current user + SYSTEM (Windows, `SetNamedSecurityInfo`). Non-secret outputs get 0644.
  No-clobber commit is atomic: `link(2)` on Unix (fallback check-then-rename where hard links aren't supported),
  `MoveFileEx` without `REPLACE_EXISTING` on Windows. `ErrPermsUnsupported` + `SupportsOwnerOnly(dir)` let the UI warn on FAT/exFAT (OQ-07).
- `crypt.Decrypt*` implement D-009 steps 1–3/6 generically: header parsed once, scrypt-only files use the passphrase, other
  identities are tried **one at a time** with `age.DecryptHeader` (native first, stable order); a hard failure of one identity
  (missing plugin, cancelled prompt) is recorded in `NoMatchError.Failures` and the next identity is tried. A bad header MAC
  after a successful unwrap stops immediately. The payload is then decrypted with `NewInjectedFileKeyIdentity`; the file key is zeroed.
  Plugin pre-filtering by stanza type/tag (D-009 step 5) stays with the caller (plugins package).
- Decrypted file output is not owner-only by default (`DecryptFileOptions.Private` opt-in), matching CLI behaviour; ciphertext outputs 0644.
- Progress: plaintext bytes for encryption, (armored) ciphertext bytes read for decryption; throttled to 50 ms + one final call.
- `Classify`/`Describe` map errors to stable kind keys (`"wrong-passphrase"`, `"needs-plugin"`, …) for i18n; `Info.Technical`
  keeps the exact library text (D-027). Error strings were verified by tests against age v1.4.0.
- Text helpers always armor; in-memory limit 16 MiB plaintext. Seekable access (`NewReaderAt`/`OpenSeekable`) refuses armored files.
- Mixing pre-check: `RecipientClass` by concrete type (HybridRecipient/tag hybrid → PQ; X25519/SSH/tag classic/label-less → classic;
  Scrypt → passphrase; plugin → unknown, left to `age.Encrypt`). `CheckClasses` lets the recipients package pass string-based classes.

## D-036 (M2-A) pack / inspect / passgen
- `pack`: tar entries are `<folder>/<rel path>`; uid/gid/uname/gname and atime/ctime are **not recorded** (privacy). Symlinks,
  devices, sockets and pipes are skipped and reported, never followed. A file that shrinks/grows while packing aborts the job.
  Zip is stored (no compression) unless `Compress` (Advanced).
- Extraction (OQ-19, D-023): staging folder `.agedesk-extract-*` inside the destination, writes via `os.Root`; unsafe paths
  (`..`, absolute, drive letters, UNC, NUL; on Windows also reserved names, `:`, trailing dot/space, `<>"|?*`) and special entries are
  **skipped and reported** (not fatal); duplicates never overwrite. Limits: 100 000 entries, 1 TiB total (caller can tighten) → error.
  The age stream is drained to EOF before the staging folder is renamed (no-clobber: `renameat2(RENAME_NOREPLACE)` on Linux,
  `MoveFileEx` on Windows). Binary files are extracted via `DecryptReaderAt` (zip or tar); armored files stream (tar only).
  Extracted file modes are `(mode & 0755) | 0600` (setuid/setgid/sticky and group/other write dropped).
- `inspect`: built on `crypt.ReadHeader` (`age.ExtractHeader` + armor detection). `CompatJSON()` is byte-identical to
  `age-inspect --json` (golden test against the installed v1.4.0 binary, file and stdin modes, all native stanza types plus
  plugin/grease/unknown). Extended JSON adds `agedesk_*` fields only. Key matching (OQ-06 B): unwrap with X25519/PQ/unencrypted-SSH
  identities only (never plugins, passphrases, encrypted SSH keys), tag match for ssh-* and p256tag(v2)/mlkem768p256tag(v2) from
  public keys. A bad header MAC after an unwrap sets `HeaderTampered`.
- `passgen`: BIP39 English list embedded from age v1.4.0 `cmd/age/wordlist.go` (BSD-3, attributed; SHA-256 checked in tests),
  `-` separator, same as the CLI. No new dependency: strength is a built-in zxcvbn-style DP estimator (wordlist words, a small
  common-password list, leet, case, repeats, sequences, keyboard rows, years, pessimistic letter runs, brute force). Score
  thresholds in bits: 0 <25, 1 <40, 2 <55, 3 <70, 4 ≥70 (stricter than zxcvbn's guess thresholds; see OQ-39).

## D-037 (M2) Sub-agent launch correction (supersedes D-020 wording)
- `setsid nohup` children were NOT killed. They show up in `ps` as `pi`, not `pi -p`, so the
  lead's check missed them and launched duplicates. Duplicate M2-A/M2-B agents ran in parallel;
  the final tree was verified (vet linux+windows, all tests pass).
- From now on: launch only via `systemd-run --user --unit=agedesk-<name>` (one unit name per
  task, so a duplicate fails to start). Check with `systemctl --user list-units 'agedesk-*'`
  and `pgrep -x pi` before spawning.
- Late OQ-34 … OQ-41 and D-031 … D-036 are provisionally adopted (as D-030) for the M2 review.

## D-038 (M2-C) Cross-package tests, CCTV vectors, crypt fix
- `test/` holds black-box tests of the backend: `test/interop` (age v1.4.0 CLI, both directions, binary + armor, for
  PQ, X25519, ssh-ed25519, ssh-rsa, passphrase typed on a terminal and via `age-plugin-batchpass`, multiple PQ /
  multiple classic recipients, recipients files, identity files with several keys, passphrase-encrypted identity
  files, tag/tagpq (encrypt + header only: no software identity exists), folder `age -d | tar -t`; every file is also
  compared with `age-inspect --json`), `test/cctv` (all 147 C2SP CCTV age vectors), `test/negative`, `test/large`,
  helpers in `test/testutil`. CLI tests skip without the CLI; `make test-interop` fails instead of skipping.
- The CLI's passphrase prompts are driven through a real pseudo-terminal (`testutil.RunPTY`, Linux only, via
  `/dev/ptmx` + x/sys/unix; no new dependency). Other OSes skip those rows.
- CCTV vectors are vendored in `test/testdata/cctv/age` (commit b88c4b2, 0BSD/CC0/Unlicense — used under 0BSD, licence
  text in its README; `.gitattributes` `-text` keeps them byte-exact). They're run through `crypt.NewDecryptReader` and
  `crypt.DecryptToFile` (no output may remain on failure). Kinds per expectation: no match → no-match/wrong-passphrase;
  HMAC → tampered-header; header → malformed-header/not-age-file/header-too-large; payload → corrupted/truncated;
  armor → invalid-armor/truncated. Documented per-vector aliases: unrecognisable armor → not-age-file (same detection
  as cmd/age), `header_crlf` → powershell-mangled, missing nonce → truncated, logN 23 → work-factor-too-high,
  `Scrypt` (uppercase) + passphrase → not-passphrase-file.
- **crypt fix:** `FindFileKey` treated an invalid stanza found by a *native* identity (X25519/PQ/scrypt: short share,
  low-order point, bad work-factor encoding, wrong file-key length, …) as a per-key failure and went on, ending in
  "no-match". age.Decrypt fails the whole file in that case. It now returns `ErrMalformedStanza` immediately
  (→ `KindMalformedHeader`); "scrypt work factor too large" keeps its own kind. Plugins / encrypted SSH keys still
  fail per key (D-009). Unit test `TestMalformedNativeStanza`; found by the CCTV x25519_*, hybrid_* and scrypt_* malformed-stanza vectors.
- Truncation: age can't distinguish a payload cut mid-chunk from tampering ("failed to decrypt and authenticate" →
  corrupted); a cut at a chunk boundary / after the header / in the header → truncated; truncated armor mid-line →
  invalid-armor. The UI text for corrupted must therefore say "damaged or incomplete" (OQ-42).
- Large files: `make test-large` (default 10 GiB, `LARGE_SIZE=2GiB` to shrink) uses a sparse zero source, hashes the
  plaintext instead of writing it, and asserts peak HeapInuse ≤ 64 MiB and VmHWM ≤ 256 MiB, monotonic progress with a
  constant total, and that cancelling encryption/decryption half-way leaves no file. Working dir `.large-tmp/` in the
  repo (not tmpfs `/tmp`), removed afterwards and git-ignored. 2 GiB run: encrypt 7.3 s (280 MiB/s), decrypt 6.2 s
  (332 MiB/s), peak HeapInuse 2.9/3.8 MiB, VmHWM 13.4/14.1 MiB.
- `Makefile`: `test`, `test-interop`, `test-large`, `vet` (linux, windows, darwin).

## D-039 (M3) M2 review outcome (owner approved)
- Every provisional item (OQ-25 … OQ-44, D-031 … D-038) is accepted as recommended, with two changes:
  1. Decrypted output files: owner-only (0600) by default on Linux/macOS. Windows keeps normal
     inherited ACLs so sharing in Documents still works. Advanced setting to change it.
  2. Activity history may be lost on a crash (no flush per operation, because each vault save
     costs a full scrypt run). Accepted.
- The "ask for passphrase before export" setting is removed; export always requires it (OQ-28).
- Copied ciphertext is not auto-cleared (OQ-31); secrets always are (30–60 s).
- OQ-43: new error kind `unsupported-version` ("made by a newer version, update AgeDesk").
- OQ-44 plus the Windows ACL, plugin console and Explorer checks go on the M5 manual-test checklist.

## D-040 (M3) Frontend build environment
- Wails v2 CLI via `go install github.com/wailsapp/wails/v2/cmd/wails@latest`; Linux builds
  use `-tags webkit2_41` (system has webkit2gtk-4.1, not 4.0).
- Svelte + TypeScript + Vite. Visual checks: Vite dev server + `firefox --headless --screenshot`.

## D-041 (M3-A) Backend follow-ups from the M2 review
- OQ-43: `crypt.KindUnsupportedVersion` (`"unsupported-version"`). `Describe` recognises age's quoted intro
  `"age-encryption.org/vN"` with N ≠ 1 (also when the file ends after the intro line); anything else that
  isn't an age intro stays `not-age-file`. CCTV `version_unsupported` is now an alias for this kind.
- D-039 perms: `crypt.DefaultPrivateOutput` (= `GOOS != "windows"`) is the GUI default for
  `DecryptFileOptions.Private`; new `pack.ExtractOptions.Private` makes extracted folders 0700 and files
  `mode & 0700 | 0600` (exec bit kept). The app setting `privateOutput` (Advanced) changes it.
- OQ-35 verified with sops 3.13.3: `ssh-ed25519` and `ssh-rsa` recipients work in `--age` comma lists and in
  `.sops.yaml` `creation_rules[].age` lists, mixed freely with `age1pq1…` (sops wraps the data key once per
  recipient, so age's mixing rule doesn't apply across them). Decryption uses `SOPS_AGE_KEY_FILE` for age keys and
  `SOPS_AGE_SSH_PRIVATE_KEY_FILE` (or `~/.ssh/id_ed25519` / `id_rsa`, per sops docs, not tested) for SSH keys.
  `recipients.CommaList` now includes SSH keys (canonical `type base64`, no comment). Test: `test/interop/sops_test.go`.

## D-042 (M3-A) Go ↔ UI API layer (`internal/app`)
- Layout: `main.go` (Wails v2.17.3) at the root; `internal/app` holds one bound service per area: System, Vault, Keys,
  Contacts, Settings, Plugins, Pass, Clipboard, Crypto (M4 stub). Surface and events: `docs/APP-API.md`. The Wails runtime is
  behind a `Runtime` interface (emit, clipboard, dialogs, show window), so all of `internal/app` is unit-tested with a fake (86 % coverage).
- Errors reach JS as `{kind, message, next, technical, params}` with i18n keys `errors.<kind>.message|next`. Wails 2.17 wraps the
  `ErrorFormatter` result in `new Error(x)`, so the formatter returns the JSON text and `lib/errors.ts` parses `Error.message`.
- Secrets: DTOs are public data only (tests marshal DTOs and assert no `AGE-SECRET-KEY`). Passphrases arrive as JS strings, are copied
  to `[]byte` and zeroed after use; the UI clears its variable right after the call (JS strings themselves can't be wiped).
  Deliberate exception: `Pass.Generate` returns the generated words, which the user must see and write down.
  Paper backup: Go renders the QR (level M) and the key text (Go Mono via `golang.org/x/image`) as PNG data URLs; the UI shows them once.
- Secret exports need the vault passphrase (`vault.VerifyPassphrase`, constant-time, no scrypt run): plain keys.txt, SOPS, paper backup
  (OQ-28). The encrypted backup file needs a new passphrase with score ≥ 3 that differs from the vault passphrase (E-23); a successful
  export or `CheckBackup` marks the key backed up. Labels: 1–80 characters, one line. Deleting needs the exact label typed.
- Passphrase policy (OQ-02/OQ-39): vault create/change and backups require passgen score ≥ 3 (≥ 55 estimated bits) and a matching confirmation.
- Clipboard: `CopySecret` clears after `clipboardClearSeconds` (default 45, 30–60) only if the clipboard still holds the value (compared by
  SHA-256; the secret isn't retained), and immediately on lock / exit. Public keys and ciphertext are never cleared (OQ-31).
- Auto-lock: the vault's own timer; the UI pings `Vault.Touch` at most every 10 s on pointer/key/wheel/touch input; `vault:countdown` every
  5 s plus a local 1 s tick; `vault:locked` sends the UI to the Unlock screen; Shutdown locks (flushes history). Lock on screen lock / suspend is M5.
- Settings live in `settings.json` (owner-only, outside the vault because theme/language/auto-lock are needed before unlocking): theme,
  language, mode, `autoLockMinutes` ∈ {0 (= when AgeDesk closes), 1, 5, 10, 15, 30, 60}, `clipboardClearSeconds`, `privateOutput` (D-039),
  `pqPolicy` (`allow-insecure` | `allow-only-decrypt` | `yes`, OQ-09), `armorFiles`, setup-checklist state. A damaged file falls back to defaults.
- Plugins: `Approve(name, sha256)` only approves the binary whose hash the user was shown; prompts go out as `plugin:prompt`
  (`plugins.Prompt`), answers via `Respond/Cancel`; pending prompts are cancelled on lock.
- Startup: `plugins.SanitizeEnv()` first; Wails `SingleInstanceLock` (`io.github.rafidalhaque.agedesk`); file paths from argv, a second
  instance and Wails file drop (webview drop disabled) are queued (`System.TakeOpenPaths`) and announced (`app:open-paths`) for M4/M5.
  `AGEDESK_DATA_DIR` overrides the data directory.
- New dependencies: `github.com/wailsapp/wails/v2` v2.17.3, `github.com/skip2/go-qrcode` (MIT; picks the best mask, unlike rsc.io/qr),
  `golang.org/x/image` (BSD; Go Mono font + rendering).
- QR (OQ-05): a 1959-char PQ public key at level M is QR version 37 (165 modules); both it and the paper-backup QR (77 chars, alphanumeric
  mode) decode with a software decoder (jsQR). Phone scanning is still to be tested.

## D-043 (M3-A) Frontend shell
- Svelte 5 (runes) + TypeScript + Vite 8, no UI framework. Fonts bundled (@fontsource Inter + JetBrains Mono, latin/latin-ext); nothing remote.
- CSP `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none';
  base-uri 'none'; form-action 'none'; frame-ancestors 'none'` (+ worker/frame/media none) as an asset-server header (all builds except
  `wails dev`, which relaxes style-src/connect-src for Vite) and as a `<meta>` in production builds. **No inline style attributes**: component
  CSS is compiled to the bundled stylesheet (`css: 'external'`); the few dynamic values use Svelte `style:` directives, which set CSSOM
  properties and aren't subject to CSP. No eval. Verified: the headless screenshot run records `securitypolicyviolation` events (none), and
  the production binary renders under the header.
- Design tokens (`styles/tokens.css`) are the mockup values; the dark palette is derived (no dark mockups). `html[data-theme]` follows the
  OS (`prefers-color-scheme`, live) unless Settings overrides it. Body line-height is `normal` like the mockups.
- Hash router with guards: no vault → `#/setup` (wizard placeholder for M3-B); locked → `#/unlock` for Home, Decrypt, My keys; Encrypt,
  Inspect, Contacts and Settings stay reachable while locked (sidebar "Vault locked · Unlock" variant); Tools only in Advanced.
- i18n: flat `src/i18n/en.json` / `bn.json` (same keys; bn values empty → English fallback), `t(key, {params})`, plurals via `.one/.other`
  and `Intl.PluralRules`. `npm run check` = svelte-check + key parity + unknown-key scan; vitest covers the pure helpers.
- a11y: skip link, `nav`/`main` landmarks, focus moves to `#main` on navigation, one `:focus-visible` ring, toasts in polite/assertive
  live regions with the technical line, Dialog with focus trap, `inert` app shell, Esc and focus restore (scripted check `make ui-check`).
- Dev tooling: in-memory mock backend (`lib/mock.ts`) only in `vite dev` and `--mode mock` builds (absent from production bundles);
  `#/gallery` shows the components; screenshots use `scripts/shoot.mjs` (WebDriver BiDi on headless Firefox) because
  `firefox --screenshot` captures before web fonts render (the mockup screenshots had the same blank-text problem).
- Home follows Main.dc.html when there is history and EmptyHome.dc.html otherwise; the right column is the setup checklist (D-025, with a
  "Hide this list" dismiss) until done, then "Your protection". The Unlock screen has no YubiKey button (OQ-25) and adds
  "Continue without unlocking" (OQ-46).

## D-044 (M3-B) First-run wizard flow
- The vault is created at step 2 (VaultPass) and the post-quantum key is generated right after it; between steps 1 and 2 only
  the label lives in the UI. A failed key generation can be retried (the vault stays). While the wizard runs, the router keeps
  `#/setup` although the vault now exists (`resolve(…, wizard)`); an auto-lock mid-wizard ends it and Home's checklist takes over.
- Step 1 has no "Use a YubiKey" (OQ-26: first key is always PQ). "I already have a key backup" → step 2 (new vault) →
  a Restore step (backup file / paper typed or QR picture / pasted text); restored keys are recorded as backed up ("restored")
  and the wizard skips to step 4. "Create a new key instead" falls back to the normal path.
- Step 2 offers an 8-word generator (OQ-10, E-23) but doesn't prefill it; "They match" is live; the backup-passphrase rule is
  static guidance here and enforced in Go at step 3.
- Step 3: the 10-word backup passphrase is prefilled (generated in Go) and shown; a "Type it again" field appears only if the
  user types their own. After saving, the optional check clears the words from the screen and asks the user to type what they
  wrote down (`CheckBackup`), so the test also proves the words were recorded. Paper backup opens DlgPaper. "Remind me later"
  goes on to step 4 and leaves the Home reminder (D-025).
- Step 5 (SetupDone) is built from real data (key, backup kind/test, public key shared, team group with key count, E-31).
  The Explorer tip is left out until the M5 context menu exists (OQ-54); the button is "Go to Home" (E-26).

## D-045 (M3-B) Backup details in the vault (implements OQ-49)
- `keyMeta.backup = {time, kind, tested_at}` with kinds `file` (ExportBackup), `paper` (user confirms "I've printed it"),
  `restored` (imported with `ImportOptions.fromBackup`), `confirmed` (legacy `SetBackedUp(true)`). `CheckBackup` sets
  `tested_at` (a test without an earlier record counts as `file`). `SetBackedUp(false)` clears the details.
- My keys shows "Last backup: <date>, encrypted file. Test passed (<date>)." etc.; Backup column "On the device" for plugin keys
  that have no backup record.

## D-046 (M3-B) Start over from a backup (implements OQ-45, narrowed)
- `Vault.StartOver()` locks and moves only the vault files (`vault.age`, `.bak`, `index.json`, `ssh-*.age`) into
  `old-vault-<YYYYMMDD-HHMMSS>/` inside the data dir (vault.age last, so a failed move can be repeated). Contacts, settings and
  plugin approvals stay; the setup checklist is reset. Nothing is deleted; the old folder still opens with the old passphrase.
- Unlock → "Restore from your key backup" asks for confirmation with an "I have a backup of my key" checkbox, then runs the wizard.

## D-047 (M3-B) QR codes: save and import
- `Keys.SavePublicQR` writes the level-M QR as PNG ("Save as image"). DlgQR shows the dense-code note and the ".txt" fallback
  (OQ-05) and says "Scan it with a phone or save it as a file" (OQ-33).
- Paper-backup import from a picture: `Keys.ImportQRImage(path)` decodes in Go with `github.com/makiuchi-d/gozxing` v0.1.1
  (Apache-2.0, pure Go; pulls `golang.org/x/xerrors`). Limits: 32 MiB file, 50 MP, PNG/JPEG/GIF/WebP. The finder-pattern
  detector is tried first (photos), then pure-barcode mode (clean images), because the detector misreads some large generated
  codes (seen with versions 26 and 37). The decoded secret stays in Go (zeroed best effort); errors `not-image` / `qr-unreadable`.
  Phone-photo decoding is untested (OQ-58).

## D-048 (M3-B) Reveal for 30 s (implements OQ-27)
- Advanced only, vault passphrase every time, native one-line keys only. Go renders the secret as an image (`Reveal`), the UI
  shows it for 30 s (countdown, "Hide now") and drops it; no text, no copy. `captureBlocked` is always false until a Windows
  `SetWindowDisplayAffinity` call exists (M5), so the dialog says "Make sure nobody can see your screen."

## D-049 (M3-B) Plugin / hardware keys in the UI
- Import has a "Hardware" tab in Simple and Advanced (OQ-26 A): detected plugins (name, path, trust) are listed, the user pastes
  the identity printed by the plugin (with its `Recipient:` line) or picks its identity file. Importing never runs the plugin.
- DlgNewKey offers "Hardware key (YubiKey)" only when a PQ key already exists (OQ-26 C); it opens the Hardware tab.
- `ImportResult.plugins` lists the needed plugins that aren't approved; DlgTrustPlugin shows name, full path and SHA-256 and
  approves exactly that hash (OQ-14). "Not now" leaves it for first use (M4). A plugin that isn't installed only gets an explanation.
- Settings → Hardware & plugins: path, SHA-256, trust state, "Review and allow…" / "Stop allowing"; age-plugin-pq "Not needed, built in".

## D-050 (M3-B) Contacts & groups UI
- Contacts opens the biggest group (Contacts.dc.html opens the team list); "All contacts" lists every contact plus "Me (<key>)"
  rows for own keys that aren't contacts yet. Adding "Me" to a group calls `EnsureMe`, which creates/reuses a contact for one of
  the user's own public keys (marked `mine`, "You").
- The mixing rule is applied in the UI before the backend (`lib/mixing.ts`, unit-tested): Add member disables keys that would mix
  PQ and classic with the reason; Add contact disables such groups in "Add to group"; unknown plugins are allowed with a warning.
  Group chips: "All post-quantum" / "All classic" (E-29); counts are keys (D-026).
- Group actions: Export as recipients.txt, Copy for SOPS (Advanced, E-16), Add member, Rename, Delete group (confirmed). Row
  actions: Rename; Remove (from the group, not confirmed: the contact stays) or Delete (confirmed). recipients.txt import shows
  added / already present / skipped lines with reasons and the group result (a mixed file can't become a group).

## D-051 (M3-B) Paper backup page and printing
- PaperSheet follows PaperBackup.dc.html, but the secret is printed full width: first line exactly as typed (one line, E-11),
  then the same key in groups of four as a reading aid; QR + "AgeDesk can read this code" beside it. Rules text: no photos/scans
  kept, shred only after the key is deleted and no files need it (E-12); restore wording uses "Paper / QR" (E-34).
- Printing is `window.print()` with print CSS that hides everything except the sheet (A4, no margins). "I've printed it" is the
  user's confirmation and records a paper backup (AgeDesk can't tell whether printing worked).

## D-052 (M3-B) Settings scope in M3
- Implemented: auto-lock (1/5/10/15/30/60/on close), clipboard clear 30/45/60 s, change vault passphrase, recent activity on/off +
  clear (confirmed), armor default, theme, language, mode, SOPS path (+ env note), data folder, plugins, About, network "None".
  Advanced: classic-key policy (OQ-09 values) and owner-only decrypted files (D-039). "New keys are" is read-only (always PQ).
- Not shown: "Ask for vault passphrase before export" (removed, D-039), Explorer menu / .age association (M5), "Lock files for"
  default (M4). বাংলা is listed but disabled "(coming soon)" until bn.json is translated (OQ-50).

## D-053 (M3-B) Dev switches and verification
- `lib/dev.ts devParam()` reads `?open=<dialog>&step=<wizard step>&key=&group=` only in dev/mock builds (null in production; the
  production bundle was checked to contain neither the mock nor these switches). The mock backend covers every M3 call.
- Verified: wizard end to end against the real Go backend (`wails dev`, driven from headless Firefox at :34115): vault + key
  created, Remind me later, Copy, Finish, Home; Add to SOPS keys.txt → `age-keygen -y` + `age -r … | age -d -i keys.txt` with
  the official CLI decrypts. Paper backup, QR and contacts/groups (incl. EnsureMe) also exercised against the real backend.

## D-054 (M4-A) Jobs model and encrypt services (`internal/app/crypto.go`)
- `Crypto.StartEncrypt(req)` validates everything first (mode, mixing rule, PQ policy, plugin trust, delete-original rules, output
  folder) and returns a job id, or fails with a typed `*Error` before any file is touched. One goroutine and one context per job;
  `Cancel(id)` cancels the context (and any pending plugin prompt). Events: `job:progress {id, bytes, total, speed, eta, item, items,
  name}` (every ≤50 ms from `crypt`, speed smoothed, ETA -1 if unknown), `job:done {id, results[], ok, failed}`, `job:error {id,
  error, results[]}` (cancelled, or nothing succeeded). `StartDecrypt` stays M4-B; the model is shared.
- A batch is **one job, files processed in order, each into its own output** (not one job per file): aggregate progress over all
  bytes, `item/items` for the row in progress. A file that fails doesn't stop the rest; its `JobResult.error` says why. Cancel stops
  everything and removes the partial output (earlier finished outputs stay). `Plan(paths, outDir, pack, overwrite)` names outputs
  (`name.ext.age`, `folder.tar.age`/`.zip.age`, `name (2).ext.age` when taken, never a silent overwrite, OQ-20); `StartEncrypt`
  re-plans itself and never trusts UI-supplied output paths.
- `CheckRecipients(sel)` resolves contacts + groups + pasted keys + include-myself, de-duplicates, applies `recipients.CheckMix`,
  and returns items with class and key count, `offenders` (the classic entries when PQ and classic meet), tag count, plugins needing
  approval, `needsClassicConfirm`. It never fails; problems are in `error`. Include-myself is skipped while the selection is itself
  mixed (fix that first). Counts are unique keys (E-05).
- PQ policy (OQ-09): `allow-only-decrypt` and `yes` both refuse classic recipients on encrypt (`classic-blocked`); with
  `allow-insecure` Simple mode requires `acceptClassic` (`classic-confirm`), Advanced doesn't. Passphrase mode isn't affected.
- Passphrase mode: exclusive with recipients (`passphrase-not-alone`); Simple mode requires strength ≥ policy (same estimator as
  the meter, `weak-passphrase`), Advanced only warns. The passphrase must travel as a Go `string` into `age.NewScryptRecipient`, so it
  can't be zeroed (the vault/backup paths keep `[]byte`).
- Advanced-only (`advanced-only` otherwise): zip, overwrite, work factor. Overwrite still goes through temp file + rename (OQ-30);
  `Plan` flags `replaces` and the UI confirms; the output can't be one of the batch's own inputs.
- **Delete original (OQ-16, D-018)**: allowed only with "include myself", never with a passphrase, and only with the vault unlocked.
  After each output is committed it's fully decrypted and authenticated with the identities of the user's keys that were in the
  recipient list (`verify-failed` otherwise); only then the original is removed (`os.Remove`, or `RemoveAll` for a folder). A
  failed check or delete leaves the original and reports `deleteError`. It's a plain delete, the copy says so (not "secure").
  A long job with delete counts as vault activity (OQ-53).
- Text: `EncryptText` returns armored ciphertext (not secret; copy doesn't auto-clear, OQ-31); `SaveText` writes it without clobbering.
  History records `encrypt` with name (empty for text; Home shows "Text message") and protection (`pq`, `classic`, `passphrase`).
- Plugin recipients: `trust.Require(name)` before the job (`plugin-not-trusted` / `plugin-changed` with name, path, SHA-256 for
  DlgTrustPlugin). Plugin prompts during a job use the shared bridge (`plugin:prompt`); their dialogs are M4-B.
- `Crypto.ReadRecipientsFile(path)` reads a recipients file for one-off use (Advanced "Add file (-R)"); nothing is saved.

## D-055 (M4-A) Encrypt screens
- `pages/Encrypt.svelte` = tabs Files & folders / Text. Simple and Advanced share the screens; Advanced adds recipient type tags,
  "+ Add file (-R)", an Options card (pack tar|zip, output name, overwrite, PQ-policy line, scrypt work factor in passphrase mode) and
  the "Same thing on the command line" panel (`lib/command.ts`, shell-specific continuation and quoting, `-R recipients.txt` when
  the shell's line limit would be hit, E-08/D-024). Groups appear as `-R <group>-recipients.txt` (export from Contacts first).
- `WhoCanOpen.svelte` is the shared "Who can open it?": People (combobox over contacts/groups, pasted key validated in Go before it
  becomes a chip, chips, mixing warning with "Ask X for a new key" (copies a ready-made message, nothing is sent) and "Remove for
  now", count line, tag/plugin/classic notes) or Passphrase (10-word generator, strength, warning). Default selection is "Me" when the
  vault has a key. The button says why it's disabled (`lockBlocker`, unit-tested).
- Jobs live in `lib/jobs.svelte.ts` (module state + one set of event listeners), so progress survives navigation. `DlgProgress` is
  mounted in `App.svelte`: bytes, speed, ETA, one row per output (E-28), Run in background (banner on the page + toast when done),
  Cancel, then a per-file result list with kept originals and why. After success the locked files leave the list and the passphrase
  is forgotten when the dialog closes; failed files stay.
- File drop: Home routes dropped paths by content (`lib/drop.ts`: all `.age` → Decrypt, otherwise Encrypt with the `.age` files left
  out and a note); the paths travel through `lib/incoming.svelte.ts`. Encrypt itself takes `System.TakeOpenPaths()` on mount and on
  every `app:open-paths`. Paths only, never content, reach JS.
- Skipped backup check (OQ-59, owner review item 3): a file backup with no passed test is "Backed up, not tested" in My keys, and
  Home keeps the setup step ("Test your key backup") and the Protection row ("Saved, not tested. Test it") until a check passes.
  Paper, restored and "I backed it up" backups can't be tested and count as done.

## D-056 (M4-B) Decrypt, preview, inspect and tool services (`internal/app/decrypt.go`)
- **Same jobs model as encrypt.** `Crypto.StartDecrypt(req)` returns a job id; `job:progress/done/error` are unchanged. The loop moved into
  `runItems`, shared by encrypt and decrypt (`JobResult` gained `kind`, `files`, `skipped`, `openedWith`, `openedClass`). `PlanDecrypt(paths,
  outDir, extract, overwrite)` reads only each header and returns what the file needs (key / passphrase + work factor / packed folder) and the
  output name (`.age` stripped, `.decrypted` when there is no `.age`, `(2)` when taken, OQ-38/OQ-20). Nothing is written or unlocked.
- **Keys**: all unlocked identities are tried one at a time, native first (D-009, `crypt.FindFileKey`). A plugin key is used only if its plugin is
  approved (`trust.Require`); if the file then matches nothing, the error is the plugin's (`plugin-not-trusted` with name/path/SHA-256 for
  DlgTrustPlugin, or `needs-plugin` when it isn't installed) instead of a misleading "not locked for you". Passphrase files need no vault.
  The job's result says which key opened each file (label + PQ class) and counts as vault activity while running.
- **Errors**: a file that fails does not stop the batch; `job:error` is only for "nothing succeeded" and cancel. A `no-match` error carries
  `keys` (tried), `recipients` and `pq` for the "None of your 3 keys can open this" text, and `stanzaTypes`. Work factor above 22 is refused while
  planning (`work-factor-too-high`, OQ-22). New kinds: `not-archive`, `zip-armored`, `archive-too-many-entries`, `archive-too-large`,
  `archive-unsafe`, `archive-unsupported` (from `pack`) and `no-preview`.
- **Folders (OQ-40, OQ-19)**: "Extract folders" applies only to names ending `.tar.age`/`.zip.age`. It streams through `pack.DecryptAndExtract`
  into a hidden staging folder that is renamed into place after the whole stream authenticated; unsafe names, links, devices are skipped and
  counted, never written. AgeDesk's own packs have one top-level folder, so extraction passes the new `ExtractOptions.StripRoot` (otherwise the
  result would be `contracts/contracts/…`); the default of the `pack` package is unchanged. "Keep as .tar instead" decrypts the same file as a file.
  Extraction never overwrites (a taken name gets `(2)`), even in Advanced.
- **Preview (OQ-18)**: `Crypto.Preview(path, passphrase)` decrypts in memory (reader limited to the cap + 1 byte, so a too-big file is
  refused without reading it all): text ≤ 1 MiB (valid UTF-8, no NUL), png/jpg/gif/webp ≤ 10 MiB whose content sniffs as that type
  (`data:` URL, CSP already allows `img-src data:`). SVG, PDF, archives and Office files are never previewed. It is opt-in per file; the UI keeps
  the result only in page state and drops it on Hide, on leaving the screen and when the vault locks.
- **Text**: `DecryptText({text, passphrase})` trims the paste, reads the header first (`passphrase-required` so the UI can ask, work factor
  check), then decrypts in memory (`crypt.DecryptText`, ≤ 16 MiB). Non-UTF-8 plaintext is refused (`not-utf8`). The page shows it read-only, Copy
  uses `Clipboard.CopySecret`, Hide / leaving / lock / 2 minutes drop it. `SavePlainText` writes it only on an explicit Save (owner-only perms).
- **Inspect**: `Crypto.Inspect(path)` = `inspect.InspectFile` + OQ-06 B: with the vault unlocked, native keys are unwrapped ("Can open: Work key");
  my keys' and contacts' public keys give "Probably for: … (tag match)" for SSH/tag stanzas; never calls a plugin. `json` is exactly
  `age-inspect --json`. `checked` says whether the vault was unlocked. Header only, no green "OK" (OQ-17).
- **Tools** (Advanced): `ConvertArmor(path, out, overwrite)` copies header + payload between armored and binary through a temp file without
  decrypting; `CheckRecipientsFile(path)` reports each line (key, label, class, or why it was skipped) and the mixing result; "Build a
  recipients file" uses the existing `Contacts.ExportGroup`. Re-lock for new people, lock whole folder, GitHub keys, protect an identity file,
  key rotation are shown disabled with "Coming later" (OQ-32 stays post-M6).

## D-057 (M4-B) Decrypt / Inspect / Tools screens, plugin dialogs, ErrorCard
- `pages/Decrypt.svelte` = Files | Text. Files: list with what each file needs, "Extract folders", output folder, Advanced overwrite (confirmed), a
  summary bar whose button says why it's disabled (`decryptBlocker`, unit-tested). A passphrase file asks `DlgPassphrase` before the job; a wrong
  passphrase comes back as that file's result (`wrong-passphrase`) and the dialog opens again for just those files. The passphrase lives in the page
  variable until the files are done and is dropped on completion, cancel and leaving. Results stay on the page: opened with (key + badge),
  inside (file / packed folder · N files), saved to; the progress dialog closes itself for decrypt jobs while the Decrypt page is open.
- `route decrypt` no longer needs the unlocked vault (a passphrase file doesn't); key files show "Your vault is locked" with an Unlock vault button
  (the paths are handed over through `incoming` so they survive the Unlock screen).
- `components/ErrorCard.svelte` + `lib/errorActions.ts`: every error kind renders title (if `errors.<kind>.title` exists), what happened, the next step,
  buttons (Copy my public key, Check this file, Ask for a new copy [copies a ready-made message, nothing is sent], Copy details for IT, Enter
  passphrase, Unlock vault, Try again, Choose another folder, Plugins / approve plugin via DlgTrustPlugin) and the technical line (D-027).
  `Alert` stays for inline notices.
- `dialogs/DlgPlugin.svelte` (mounted in `App.svelte`) shows the current `plugin:prompt` (`lib/prompts.ts` decides the queue: questions first,
  one "touch your key" notice per plugin, an `error` prompt closes its `ref`). Secret/public values go out through `Plugins.Respond`, Cancel through
  `Plugins.Cancel`; Cancel on "touch your key" cancels the running job. `message` prompts become toasts. The progress dialog hides while a prompt is up.
- `pages/Inspect.svelte` follows Inspect.dc.html with the corrected copy (E-03: "Hidden" only for anonymous recipients; ~1.6 KB per PQ recipient;
  "Header only, contents aren't checked", OQ-17); Advanced adds the JSON view + copy. "Try to unlock" hands the path to Decrypt.
- `pages/Tools.svelte` (Advanced) implements check / build recipients file, armored ↔ binary, header JSON and links to plugins; the rest is disabled.

## D-058 (M5-A) CLI mode and open-with launch flags
- `main.go` checks `cli.IsCLI(os.Args[1:])` before touching Wails: `encrypt | decrypt | inspect | keygen | help | --help | -h | --version` run `internal/cli`
  and exit with its code; no window, no webkit init. Everything else starts the GUI as before. Code: `internal/cli` (flags, commands, TTY prompts, exit codes),
  user documentation in `docs/CLI.md`.
- Flags mirror age: `-r`, `-R`, `-i`, `-p`, `-a`, `-o` (+ `--force`, `--vault`, `--vault-dir`, `--json`, keygen `--pq=false` / `-y`). Input is a file or stdin, output
  `-o` (atomic, never replaces without `--force`, `Private` perms for plaintext) or stdout. Stdout decryption streams like age (damage is only detected at the end: exit 4;
  `-o` is all-or-nothing). Binary output to a terminal is refused. Folders aren't packed in CLI mode (use the app or `tar`).
- **Secrets**: passphrases (`-p`, passphrase files, identity-file and SSH-key passphrases, the vault passphrase) are read only from the controlling terminal (`/dev/tty`,
  `CONIN$`), never from an argument, stdin or an environment variable; with no terminal the command fails with exit 1 and says why. `--vault` on `decrypt` asks the vault
  passphrase, unlocks, decrypts, locks again. On `encrypt` it adds the vault's public keys (works while locked, no prompt).
- Plugin recipients/identities (including plugin keys in the vault) are **not** supported in CLI mode: the trust-on-first-use approval (D-010) lives in the app. Plugin
  keys in the vault are skipped by `--vault`. (OQ-77)
- Exit codes: 0 ok · 1 failure · 2 usage (also the mixing-rule errors) · 3 no matching key / wrong or missing passphrase · 4 not an age file or damaged ·
  5 output exists · 6 vault missing/locked/wrong passphrase · 130 interrupted.
- **Open with**: `agedesk --encrypt <paths…>` / `--decrypt <paths…>` (also on a second launch, through the single-instance lock) set a one-shot mode,
  `SystemService.TakeOpenMode()`; Home's `route()` sends the queued paths to that page instead of classifying them. `agedesk <file.age>` keeps working through the
  existing content-based routing (`.age` → Decrypt, anything else → Encrypt). The paths still travel through `TakeOpenPaths` / `app:open-paths`.

## D-059 (M5-A) Windows console for CLI mode: a separate `agedesk-cli.exe`
- The Windows GUI exe is linked as a windows-subsystem program (no console), so `agedesk.exe encrypt …` from `cmd` would print nothing and can't prompt. Options:
  attach to the parent console (`AttachConsole`) or ship a second console-subsystem exe. **Chosen: `agedesk-cli.exe`**, built from `cmd/agedesk-cli` (the same
  `internal/cli`, no Wails, no CGO, ~5 MB). Reasons: pipes and redirects behave like any console program (AttachConsole breaks `> file` and `| age`), the shell waits for
  it, the passphrase prompt on `CONIN$` works, and there's nothing to get wrong with handle inheritance. The GUI exe still dispatches to the same code if given a subcommand
  (output is lost there; docs say to use `agedesk-cli`). M5-B ships `agedesk-cli.exe` next to `agedesk.exe` in the installer and the portable zip (and on PATH if the
  user ticks that box). On Linux `agedesk encrypt …` works directly in the one binary; `go build ./cmd/agedesk-cli` gives a GUI-less build.

## D-060 (M5-A) Linux packaging
- `make package-linux` = `make build-linux` + `build/linux/package-linux.sh VERSION`: a `.deb` through nfpm (`build/linux/nfpm.yaml`; Debian version `0.1.0~dev`;
  `Depends: libwebkit2gtk-4.1-0, libgtk-3-0`) and an AppDir for appimagetool. The binary needs glibc ≥ 2.34 (built on Debian 13), so older distros are out of scope.
- The .deb installs `/usr/bin/agedesk`, the `.desktop` (with Encrypt/Decrypt actions), `/usr/share/mime/packages/agedesk.xml` (dpkg triggers refresh the databases),
  hicolor icons 16–512 + SVG, KDE service menus system-wide, and the per-user pieces (Nautilus scripts, `install-user.sh`) under `/usr/share/agedesk/integration/`
  because Nautilus only reads scripts from `~/.local/share/nautilus/scripts`.
- AppImage: **host libraries model**. WebKitGTK's helper processes and sandbox paths are compiled in and its dependency tree is huge, so the AppDir does not bundle
  webkit2gtk/GTK; `AppRun` checks for `libwebkit2gtk-4.1.so.0` / `libgtk-3.so.0` and shows a clear message (zenity/kdialog/stderr) if missing. The AppImage is built with
  `appimagetool` only if it is on PATH (or `APPIMAGETOOL=`); otherwise the script warns loudly and leaves the AppDir (fails with `PACKAGES_REQUIRED=1`, for CI).
  appimagetool was not available here and downloading an unverified binary was not done (OQ-78). Versions used: nfpm v2.41.3, Go 1.26.0, Wails v2.17.3.
- Per-user install without a package: `build/linux/install-user.sh [--bin PATH]` (and `--uninstall`) writes only under `~/.local`, using the absolute path of the binary
  in the `.desktop`, Nautilus scripts and Dolphin menus because file managers often lack `~/.local/bin` on PATH. Keys and settings are never touched.

## D-061 (M5-A) File-manager tip on the last wizard screen
- `DoneStep` shows one info line under the checklist, chosen by `System.Info().os`: Windows → "right-click in File Explorer: Encrypt with AgeDesk / Decrypt with AgeDesk"
  (the entries M5-B's installer registers), Linux → the same for "your file manager" (Files: Scripts). Other OSes show nothing. Keys `wizard.done.tipExplorer` and
  `wizard.done.tipFiles` exist in `en.json`; `bn.json` has them empty like every other key until the Bengali pass.

## D-062 (M5-B) Windows installer: standalone per-user NSIS script, WebView2 not bundled
- `build/windows/installer/project.nsi` is written from scratch (Wails' generated `wails_tools.nsh` defaults to admin/HKLM and was deleted); it is built with plain
  `makensis -D…` from `build/windows/package-windows.sh`, not `wails build --nsis`. Behaviour: `docs/WINDOWS.md` (no admin, HKCU only, `.age` through `OpenWithProgids`,
  Encrypt on `*` + `Directory`, Decrypt on `.age`, Start menu shortcut only, uninstaller keeps `%AppData%\AgeDesk` and offers to open it).
- WebView2: **not bundled**. The evergreen bootstrapper has no stable hash to pin and downloading it at install time would add an online step; the installer detects the
  runtime (HKLM/HKCU `EdgeUpdate\Clients`) and shows the offline-install note if it is missing.
- **Deviation from D-059:** `agedesk-cli.exe` is installed next to `agedesk.exe` but the "add to PATH" checkbox is not implemented (PATH editing in NSIS without plugins is
  fragile and I could not run `makensis` end to end here); `docs/WINDOWS.md` has a one-line PowerShell command. Revisit after the first Windows test.
- Windows artefacts are cross-built on Linux (`wails build -platform windows/amd64`, no CGO, no mingw): `make package-windows` → portable zip + installer in `dist/`.

## D-063 (M5-B) Plugin console windows on Windows (OQ-13): accept and document
Option A of OQ-13. `filippo.io/age/plugin` offers no `SysProcAttr` hook; the possible console flash is documented in `docs/WINDOWS.md` with upstream issue text for the owner,
plus an untested fallback (hidden console). To be checked on Windows (`docs/MANUAL-TESTS.md` §A).

## D-064 (M5-B) CI, release, reproducibility, signing
- `ci.yml`: ubuntu-24.04 (frontend-check, `make vet` for 3 OSes, `make test`, `make test-interop` incl. CCTV with age v1.4.0 from the official release checked against a
  pinned sha256, Windows cross-build + `makensis` compile of the installer, reproducibility double-builds for Windows and Linux) and windows-2022 (`go vet`, `go test`, CLI smoke).
- `release.yml` (tag `v*`): linux job (.deb + AppImage with `appimagetool` 1.9.1 pinned by sha256), windows job (cross-built zip + installer, optional signing), publish job
  (`SHA256SUMS`, `gh release create --draft`; only this job has `contents: write`). No third-party actions; no telemetry; draft so the owner publishes.
- **Actions are pinned by full commit SHA**, each read from the action repository's own tag with `git ls-remote` on 2026-12-19 (checkout v7.0.1, setup-go v7.1.0,
  setup-node v7.2.0, upload-artifact v7.0.2, download-artifact v8.0.2). Tags can in principle be re-pointed: this is as trustworthy as the GitHub source itself; Dependabot or manual bumps follow.
- Reproducible flags (`-trimpath`, `-buildvcs=false`, `-buildid=`, `-s -w`, `SOURCE_DATE_EPOCH`, fixed zip order/mtime) → `docs/REPRODUCIBLE.md`. Signing → `docs/SIGNING.md`:
  a step that runs only when `WIN_SIGN_PFX_B64` and `WIN_SIGN_PASSWORD` exist.

## D-065 (M6-B) Toolchain pin and vulnerability gate (F-01)
`go.mod` gets `toolchain go1.26.12` (available in the module cache; `go` switches to it automatically; `actions/setup-go` with `go-version-file` honours the directive). `make vulncheck`
runs `govulncheck` v1.11.0 via `go run` (needs the module proxy, so CI and the release `verify` job, not `make test`). A test (`test/toolchain`) fails if the pin is older than 1.26.12.

## D-066 (M6-B) Behaviour changes from the audit
- F-02: `app.QuietLogger` replaces Wails' logger entirely (no logs at all, also in dev).
- F-03: temp files are tracked in `<data dir>/pending-tmp.json` (pid + path, 0600); `Sweep()` at GUI and CLI start deletes entries of dead pids, only if the name starts with `.agedesk-tmp-` / `.agedesk-extract-`. The journal is read-modify-write without a cross-process lock (rare lost entry accepted).
- F-04: wall-clock check in the 5-second countdown loop instead of OS power/session hooks (which need Windows and logind to test): a resumed machine locks within ~5 s. See OQ-87.
- F-05: zip ratio limit 200:1 (applies only above 64 MiB unpacked), folder cap = min(64 GiB, free − 1 GiB, at least 1 MiB). No user opt-in yet (OQ-88).
- F-06: the vault is authoritative for "me" while unlocked; `index.json` rewritten at unlock when it differs. Other stores stay trusted (documented in SECURITY.md).
- F-07: "delete original" for a folder also requires that nothing was skipped and a re-walk matches the packed file/dir counts; otherwise the original stays and `DeleteError.kind = not-all-packed`.
- F-10/F-11/F-13: `recover` in jobs and `cli.Run`, traceback off, `RLIMIT_CORE=0` on Unix, keyed HMAC for the clipboard comparison. `PR_SET_DUMPABLE` deliberately not used.
- CI/release: `npm ci --ignore-scripts` everywhere (the frontend toolchain needs no install scripts; checked), `verify` job before publishing, signing secrets scoped to two steps.

## D-067 (M6-B) Release documents
`SECURITY.md` has a **placeholder** for the reporting contact (the owner must fill it; nothing was invented). `THIRD_PARTY_LICENSES` is generated by `build/third-party-licenses.sh` from the Go module cache and `frontend/node_modules`
(go-licenses is not installed and the network was not used): 19 Go modules (Linux + Windows builds) and 3 bundled npm packages, with full licence texts. No screenshots are in the README because none were taken from the real app. `docs/USER-GUIDE.bn.md` is a placeholder.

## D-068 Releases are published automatically
`release.yml` no longer creates a draft: a pushed `v*` tag publishes the GitHub release at once (tags containing `-`, such as `v0.2.0-rc1`, are marked pre-release). Supersedes the "draft so the owner publishes" note in D-062..D-064. Consequence: pushing a tag is the publish decision; run the manual checks and CI before tagging.
