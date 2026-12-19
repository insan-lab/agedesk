# AgeDesk Go ↔ UI API (M3-A, extended in M3-B)

Go: `internal/app` (one service per area, bound to Wails in `main.go`).
JS: `frontend/src/lib/api.ts` → `api.<Service>.<Method>()`; generated bindings in
`frontend/src/lib/wailsjs/` (regenerate with `wails generate module`). Wrap calls in
`call()` so failures reject with an `AppError` (`lib/errors.ts`).

## Rules
- DTOs carry public data only. Secret keys never leave Go: exports are written to files by Go,
  the paper backup is two PNG data URLs (QR + key text), shown once and dropped.
- Passphrases/PINs go *in* as strings; Go converts to `[]byte` and zeroes them. The UI clears its
  own variable right after the call. Exception: `Pass.Generate` returns the words (the user must see them).
- Errors: `{kind, message, next, technical?, params?}`; `message`/`next` are i18n keys
  (`errors.<kind>.message|next` in `frontend/src/i18n/en.json`); `technical` is the exact library/OS
  text (D-027). Every kind has strings (Go test `TestErrorKindsTranslated`).
- File paths come from `System.*Dialog` (native dialogs) and are passed back to the service.
  Nothing is ever overwritten silently (`exists` error with `params.suggestion`).

## Events (`api.on(event, cb)`)
| Event | Payload | When |
|---|---|---|
| `vault:locked` | – | manual lock, auto-lock, shutdown |
| `vault:unlocked` | – | after Create / Unlock |
| `vault:countdown` | `{deadlineMs, secondsLeft}` | every 5 s while unlocked |
| `plugin:prompt` | `plugins.Prompt {id, kind, plugin, text, yes, no, ref}` | plugin ClientUI callback; kinds `message` `secret` `public` `confirm` `waiting` `error` |
| `app:open-paths` | `string[]` | file drop on the window, second instance with paths |
| `clipboard:cleared` | – | a copied secret was cleared |
| `job:progress` | `{id, bytes, total, speed, eta, item, items, name}` | while a job runs (≤ 20/s); `total` -1 unknown, `eta` -1 unknown |
| `job:done` | `{id, results[{input, output, bytes, deleted, error, deleteError}], ok, failed}` | job finished (some items may have failed) |
| `job:error` | `{id, error, results[]}` | cancelled (`kind: canceled`) or nothing succeeded |

## Services
- **System**: `Info()`, `TakeOpenPaths()`, `TakeOpenMode()` ("encrypt" / "decrypt" / "" from the `--encrypt` / `--decrypt` launch flags, D-058), `ClassifyPaths(paths)` (age by content), `OpenFileDialog/OpenFilesDialog/OpenDirDialog/SaveFileDialog(FileDialog)` ("" = cancelled; Save defaults to Desktop).
- **Vault**: `Status()`, `Create(pass, confirm)` (score ≥ 3), `Unlock(pass)`, `Lock()`, `Touch()` (activity ping),
  `ChangePassphrase(old, new, confirm)`, `History()` (newest first), `ClearHistory()`, `SetHistoryEnabled(on)`,
  `StartOver()` (M3-B, OQ-45: moves the vault files to `old-vault-<date>-<time>/` in the data dir, returns that path).
- **Keys**: `List()`, `Generate(label, "pq"|"x25519")` (x25519 Advanced only), `Rename(id, label)`,
  `Delete(id, typedLabel)`, `SetBackedUp(id, bool)`, `CopyPublic(id)`, `SavePublic(id, path, overwrite)`,
  `PublicQR(id)` (level M), `ExportBackup(ids, pass, confirm, path, armored)` (strong, ≠ vault passphrase; marks backed up),
  `CheckBackup(id, path, pass)`, `PaperBackup(id, vaultPass)`, `ExportPlain(ids, vaultPass, path)`,
  `SOPSPath()`, `AddToSOPS(ids, vaultPass)`, `ImportText(text, ImportOptions)`, `ImportFile(path, ImportOptions)`.
  M3-B: `KeyDTO.backup {timeMs, kind: file|paper|restored|confirmed, testedMs}` (OQ-49); `ConfirmPaperBackup(id)`;
  `SavePublicQR(id, path, overwrite)` (PNG, level M); `Reveal(id, vaultPass)` (Advanced only, image, 30 s, OQ-27);
  `ImportQRImage(path, ImportOptions)` (paper-backup QR photo decoded in Go); `ImportOptions.fromBackup` marks imported
  keys "restored"; `ImportResult.plugins` lists plugins the added keys need that aren't approved (`trust: missing` if not installed).
- **Contacts**: `List()`, `Validate(text)` (live check; secret keys rejected, never echoed), `Add(name, key, note)`,
  `Update(id, name, note)`, `Remove(id)`, `ImportFile(path, namePrefix, groupName)` (per-line results),
  `AddGroup(name, members)`, `UpdateGroup(id, name, members)`, `RemoveGroup(id)`, `CanAddToGroup(group, contact)`,
  `ExportGroup(id, path, overwrite)`, `GroupCommaList(id)` (SOPS), `Me()` (own public keys, works locked), `CheckMix(keys)`.
  M3-B: `ContactDTO.mine`; `ValidateFile(path)` (one public key from a file; `several-keys` if it's a list);
  `EnsureMe(public, name)` (contact for one of your own keys, so "Me" can be a group member).
- **Settings**: `Get()`, `Save(Settings)`, `SetMode`, `SetTheme`, `SetLanguage`, `SetAutoLock(minutes)` (0 = on close),
  `MarkPublicShared()`, `DismissSetup()`.
- **Plugins**: `List()` (name, path, SHA-256, trust), `Approve(name, sha256)`, `Revoke(name)`,
  `Respond(promptId, {value, yes, cancel})`, `Cancel(promptId)`, `CancelAll()`.
- **Pass**: `Policy()` (8 vault / 10 backup / 10 file words, min score 3), `Generate(words)`, `Estimate(pass)`.
- **Clipboard**: `CopyPublic(text)` (no clear), `CopySecret(text)` (cleared after 30–60 s if unchanged).
- **Crypto** (M4-A, D-054): `CheckRecipients(RecipientSel)` → `RecipientsCheck {keys, class, items, offenders, tags, plugins,
  needsClassicConfirm, error}`; `Plan(paths, outDir, pack, overwrite)` → `PlanItem[] {path, name, isDir, size, files, output, outName,
  renamed, replaces, error}`; `StartEncrypt(EncryptRequest)` → job id (see Events); `Cancel(jobId)`; `EncryptText(TextRequest)` →
  `{armored, chars, keys}`; `SaveText(armored, path, overwrite)`; `ReadRecipientsFile(path)` → `{keys, skipped}`.
  `RecipientSel = {contacts, groups, keys, includeMyself}`.
  `EncryptRequest = {paths, recipients, passphrase, workFactor, armor, outDir, pack, overwrite, deleteOriginal, acceptClassic}`.
  Error kinds added: `classic-blocked`, `classic-confirm`, `delete-needs-myself`, `verify-failed`, `output-not-folder`, `empty-text`, `not-locked-text`.

## Frontend building blocks (M3-A)
`components/`: Button, Dialog (focus trap, Esc, inert shell), Toaster (+ `lib/toasts.svelte.ts`), Badge (+ `badgeFor`),
KeyText, PassphraseInput (show/hide, Caps Lock, strength, generator, copy-with-clear), EmptyState, Sidebar, Icon.
`lib/`: `session.svelte.ts` (vault/settings/route state, `navigate`), `routes.ts`, `i18n.svelte.ts` (`t`), `format.ts`,
`focus.ts`, `theme.ts`, `mock.ts` (dev/mock builds only). Dev: `npm run dev` (mock backend at `?mock=full|new|locked|setup`),
`make dev` (real backend), `#/gallery` in mock builds, `scripts/screenshots.sh`, `scripts/a11y-check.sh`.

## Frontend building blocks (M3-B)
`components/`: Stepper, Alert (incl. AppError with technical line), TextField, Tabs (WAI-ARIA tabs), ChoiceCard,
Checkbox, KeyBox, ConfirmDialog, FilePick (drop zone via `app:open-paths` + browse), ShareActions (copy/save/QR),
BackupFileForm (10-word backup + optional check), ImportPanel (backup/paste/SSH/paper-QR/hardware tabs), PaperSheet.
`dialogs/`: DlgNewKey, DlgImport, DlgQR, DlgDelete, DlgExportPlain (file or SOPS), DlgBackupFile, DlgTestBackup, DlgPaper,
DlgReveal, DlgText (rename / new group), DlgTrustPlugin, DlgAddContact, DlgImportRecipients, DlgAddMember, DlgChangePass.
`pages/`: Setup (+ `setup/*Step`), Keys (+ KeyDetails, Advanced), Contacts, Settings. `lib/`: `keys.ts`, `mixing.ts`,
`wizard.ts` (pure, vitest), `files.ts`, `dev.ts` (`?open=…&step=…` screenshot switches, mock builds only).
Screenshots: `scripts/screenshots.sh [outdir] [filter]` with the job list in `scripts/shot-list.mjs`.

## Frontend building blocks (M4-A)
`components/WhoCanOpen.svelte` (People/Passphrase picker, live `CheckRecipients`), `dialogs/DlgProgress.svelte` (mounted in `App.svelte`).
`pages/Encrypt.svelte` + `pages/encrypt/FilesTab.svelte`, `TextTab.svelte`. `lib/`: `encrypt.ts` (chips, picker options, lock blocker,
names), `command.ts` (age command per shell), `drop.ts` (Home drop routing), `jobs.svelte.ts` (job store + events), `incoming.svelte.ts`
(paths handed between screens), `format.ts` (`formatBytes`, `etaParts`). Mock: `lib/mock.ts` simulates jobs (`?freeze=1` pins the dialog
mid-way, `?drop=<paths>` pre-fills Encrypt, `?pick=<names>`, `?mode=pass`, `?delete=1`, `?text=`).

## Crypto: decrypt, preview, inspect, tools (M4-B, D-056)
- `PlanDecrypt(paths, outDir, extract, overwrite)` → `DecryptItem[] {path, name, size, armor, passphrase, workFactor, canExtract, extract, output, outName,
  renamed, replaces, error}` (header only). `StartDecrypt({paths, passphrase, outDir, extract, overwrite})` → job id; events as for encrypt, with
  `JobResult {input, output, bytes, kind: file|folder, files, skipped, openedWith, openedClass: yes|no|passphrase|unknown, error}`. A `no-match` error has
  `params {keys, recipients, pq, stanzaTypes}`; plugin errors have `params.plugin` (and `path`/`sha256` for not-trusted).
- `Preview(path, passphrase)` → `{kind: text|image, name, size, text | dataUrl, mime}`; limits 1 MiB / 10 MiB; errors `too-large`, `no-preview`, `passphrase-required`, `wrong-passphrase`, `vault-locked`.
- `DecryptText({text, passphrase})` → `{text, chars, openedWith, openedClass, passphrase}`; `SavePlainText(text, path, overwrite)`.
- `Inspect(path)` → `{path, name, dir, size, version, postquantum, armor, stanza_types, sizes{header, armor, overhead, minPayload, maxPayload, …}, types[{type, count,
  postquantum, algorithm, linkable}], passphrase, workFactor, workFactorTooHigh, recipients, matches[{index, label, confidence: can-open|probably, stanza}], checked, json}`.
- `ConvertArmor(path, outPath, overwrite)` → whether the new file is armored; `CheckRecipientsFile(path)` → `{lines[{line, text, kind, class, label, error}], keys, class, error}`.
- Error kinds added: `not-archive`, `zip-armored`, `archive-too-many-entries`, `archive-too-large`, `archive-unsafe`, `archive-unsupported`, `no-preview`; `needs-plugin` also for an approved-but-missing plugin key.
- `ExtractOptions.StripRoot` (Go, `pack`): see OQ-69.

## Frontend building blocks (M4-B)
`pages/Decrypt.svelte` (+ `decrypt/FilesTab`, `TextTab`), `pages/Inspect.svelte`, `pages/Tools.svelte`; `dialogs/DlgPassphrase`, `DlgPlugin`; `components/ErrorCard`.
`lib/`: `decrypt.ts` (blocker, previews, paste detection), `errorActions.ts`, `prompts.ts` + `prompts.svelte.ts` (plugin prompt queue), `inspect.ts` (bar segments,
recipient kinds). Mock: `lib/mock.ts` steers by file name (`wifi` = passphrase file, `board` = not for me, `broken` = damaged, `*.tar.age` = folder,
`png` = image, `ssh` = SSH recipient); presets `?prompt=secret|confirm|waiting`, `?preview=1`, `?ctext=1`.
