# AgeDesk — UI Sitemap (M1, reconciled with the mockup export of commit 2d0da6c)

Sources: all 32 `design/*.dc.html` artboards (text taken from the markup, with `<script>`/`<style>` stripped, plus
`data-props`, `href` and `value` attributes) and `design/canvas.json` (titles and notes). Feature references (`§n`)
point to `docs/FEATURE-MATRIX.md`. Copy and behaviour problems found in the mockups are listed in
`docs/OPEN-QUESTIONS.md` → **Mockup errata** (E-nn), and new owner questions are OQ-25 and up. `design/` was not edited (D-021).

Legend: **[S]** Simple mode, **[A]** Advanced mode only, **[S+A]** Simple with more controls in Advanced,
**[OS]** outside the app window (OS integration, M5). "Mockup" means a matching artboard exists. "NEW" means one still needs to be designed.

Note on `canvas.json`: it places 23 artboards. **9 artboards exist as files but aren't on the canvas**: AdvEncrypt, AdvKey,
AdvTools, DecryptText, EmptyHome, Errors, Explorer, SetupDone, VaultPass. They are treated as part of the design anyway (D-021).
The canvas note "Missing screens: app start, text, settings, first run, paper backup" is out of date, because all of those now exist.
The canvas title still says "(Simple mode)". The Adv* artboards render the Sidebar with `advanced={{ true }}`, so they are the Advanced references.

## 0. Artboard index (every `.dc.html`)

| # | Artboard | Canvas title | Screen / dialog | Mode | Sitemap § |
|---|---|---|---|---|---|
| 1 | Sidebar | Sidebar component | Shared sidebar | S (+A item "Tools") | §1 |
| 2 | Unlock | Unlock vault (app start) | Vault unlock screen | S | §2 |
| 3 | Welcome | First run: create your key | Wizard step 1 | S | §3 |
| 4 | VaultPass | *(not on canvas)* | Wizard step 2 | S | §3 |
| 5 | Backup | First run: back up your key | Wizard step 3 | S | §3 |
| 6 | SharePub | First run: share your public key | Wizard step 4 | S | §3 |
| 7 | SetupDone | *(not on canvas)* | Wizard step 5 | S | §3 |
| 8 | PaperBackup | Paper backup (print, A4) | Printed page (A4, 794×1123) | S | §3.1 |
| 9 | Main | Home | Home (returning user) | S | §4 |
| 10 | EmptyHome | *(not on canvas)* | Home (new user / setup unfinished) | S | §4 |
| 11 | Encrypt | Encrypt | Encrypt → Files & folders | S | §5 |
| 12 | EncryptText | Encrypt text with a passphrase | Encrypt → Text | S | §5 |
| 13 | AdvEncrypt | *(not on canvas)* | Encrypt, Advanced variant | A | §5 |
| 14 | Decrypt | Decrypt | Decrypt → Files (success + "not for you") | S | §6 |
| 15 | DecryptText | *(not on canvas)* | Decrypt → Text | S | §6 |
| 16 | Errors | *(not on canvas)* | Decrypt error cards (catalogue) | S | §6.1 |
| 17 | Inspect | Inspect | Inspect ("Check a file") | S | §7 |
| 18 | Keys | My keys | My keys list + detail | S | §8 |
| 19 | AdvKey | *(not on canvas)* | My keys → key detail, Advanced | A | §8 |
| 20 | Contacts | Contacts & groups | Contacts & groups | S | §9 |
| 21 | Settings | Settings | Settings | S | §10 |
| 22 | AdvTools | *(not on canvas)* | Tools | A | §11 |
| 23 | DlgPassphrase | Dialog: passphrase needed | File passphrase prompt | S | §12 |
| 24 | DlgNewKey | Dialog: new key | Create key | S (Classic option = A) | §12 |
| 25 | DlgImport | Dialog: import key | Import key | S | §12 |
| 26 | DlgAddContact | Dialog: add contact | Add contact | S | §12 |
| 27 | DlgQR | Dialog: public key QR | Public key QR | S | §12 |
| 28 | DlgPlugin | Dialog: hardware key prompt | Plugin PIN / touch | S | §12 |
| 29 | DlgProgress | Dialog: large file progress | Encrypt/decrypt progress | S | §12 |
| 30 | DlgExportPlain | Dialog: export unprotected key | Export plain keys.txt / SOPS | S (danger) | §12 |
| 31 | DlgDelete | Dialog: delete key | Delete key | S (danger) | §12 |
| 32 | Explorer | *(not on canvas)* | Windows Explorer context menu | OS | §13 |

```
App window
├── Sidebar (persistent)                          [S]   Sidebar
├── Vault unlock screen (startup / after auto-lock) [S]  Unlock
├── First-run wizard (no vault yet)               [S]   Welcome → VaultPass → Backup → SharePub → SetupDone
│   └── Paper backup print page                   [S]   PaperBackup
├── Home                                          [S]   Main (returning) / EmptyHome (new user)
├── Encrypt ("Lock files")                        [S+A] Encrypt, EncryptText, AdvEncrypt
├── Decrypt ("Unlock files")                      [S+A] Decrypt, DecryptText, Errors
├── Inspect ("Check a file")                      [S+A] Inspect
├── My keys                                       [S+A] Keys, AdvKey
├── Contacts & groups                             [S+A] Contacts
├── Tools (sidebar item only in Advanced)         [A]   AdvTools
├── Settings                                      [S+A] Settings (Simple; Advanced sections NEW)
└── Dialogs (modal)                               [S]   Dlg* (9 mockups) + NEW ones in §12
OS integration (M5)
└── Explorer right-click submenu                  [OS]  Explorer
CLI mode                                           —    no mockup (by design)
```

---

## 1. Sidebar [S] (Sidebar.dc.html)

Props (from `data-props`): `active` ∈ {home, encrypt, decrypt, inspect, keys, contacts, tools, settings}, `advanced` (bool).
Items in order: **Home, Encrypt, Decrypt, Inspect, My keys, Contacts, [Tools, only when advanced], Settings** (D-022).

| Element | Feature (matrix row) | Mode |
|---|---|---|
| Brand + "age v1.4.0 · offline" | §2 "Version" (linked library version from build info) | S |
| Nav items, active item is a prop | — | S |
| **Tools** item | §11 below | A |
| "Vault unlocked · Locks itself in 9 min · Lock now" | vault auto-lock (brief §1, OQ-02) | S |
| Simple / Advanced segmented toggle | mode switch | S |

Gaps: no "Vault locked · Unlock" variant (NEW, opens §2). The "offline" badge must change if GitHub fetching is enabled (E-14).

## 2. Vault unlock screen [S] (Unlock.dc.html)

Entry points: app start when a vault exists; auto-lock timeout; "Lock now" in the sidebar; "Vault locked · Unlock" sidebar variant.
Exit: Home (`Main.dc.html`).

| Element | Feature | Notes |
|---|---|---|
| Vault passphrase + "Caps Lock is off" hint | §8 "Passphrase-encrypted identity file" (vault = scrypt identity file, OQ-01), §11 | Show progress if scrypt takes over ~1 s (D-011/OQ-02) |
| "Lock again after: 10 min idle / 30 min idle / When I close AgeDesk" | auto-lock setting (also in Settings) | |
| **"Unlock with YubiKey"** | §8 "Plugin identity" | **Conflicts with a scrypt-only vault** (an scrypt stanza must be the only one, §11). OQ-25 |
| "Forgot it? Restore from your key backup" | DlgImport → Backup file | |
| "3 keys in vault · encrypted with age (scrypt)" | public index (OQ-01) | Count must match My keys (Keys shows 4: E-07) |

While locked, these work: Inspect (header only, §6), Encrypt to contacts and with a passphrase (public keys only), Explorer "Lock for…".
Needs the vault: Decrypt with keys, backups, exports, Reveal.

## 3. First-run wizard [S] (Welcome, VaultPass, Backup, SharePub, SetupDone)

Entry point: app start when no vault exists. Stepper on every step: **Create key → Vault passphrase → Back up key → Share public key → Done**.
"Remind me later" (step 3) and an unfinished step 4 leave a checklist on Home (EmptyHome, D-025).

| Step | Artboard | Content (from mockup) | Features | Problems |
|---|---|---|---|---|
| 1 Create key | Welcome | Lock/key explainer, "Name this key", fixed **Post-quantum** choice, links "I already have a key backup" and "Use a YubiKey", **Create my key** | §5 "Generate PQ key", §8 "PQ hybrid identity". "I already have…" → DlgImport (Backup file / Paper). | "Use a YubiKey" makes a **classic-only** first key: OQ-26. Prototype link skips VaultPass (E-24). |
| 2 Vault passphrase | VaultPass | Passphrase + strength ("four or more words"), confirm, "Different from your backup passphrase", recovery note, Back / Continue | §8 vault, §11 "Passphrase rules", OQ-02 | No generator shown (sitemap had one). The "different from backup" check can only run at step 3 (E-23). |
| 3 Back up key | Backup | **Encrypted backup file (Recommended)** or **Paper backup**. Backup passphrase + "New words". "Write these 6 words down". "After saving, check that the backup opens". Back / Remind me later / Save backup file… | Backup = scrypt identity file, `age -d -i backup.age` compatible (§8). Paper → PaperBackup. Test = decrypt the backup and compare the recipient. | 6 words vs 10 (OQ-10, now decided: 10 for backups). Sample words aren't BIP39 (E-22). |
| 4 Share public key | SharePub | Shortened `age1pq1…` ("1,950 more characters"), Copy / **Save to Desktop** / Show QR. "Got a team list from IT?" → recipients.txt import showing "IT team · 8 post-quantum keys checked". Back / Finish setup | §9 "PQ hybrid" (1959 chars), §2 "Recipients file" (`-R` parsing, D-014), DlgQR (OQ-05) | Wrong hidden-character count (E-01). "Save to Desktop" vs "Save as .txt" elsewhere (E-25). |
| 5 Done | SetupDone | Checklist: PQ key in vault, backup saved and tested ("USB stick"), public key copied ("Send it now"), team list imported. Tip about right-click "Lock with AgeDesk". **Lock a test file** → Encrypt, **Open AgeDesk** → Home | — | Tip wording doesn't match the Explorer menu. "Open AgeDesk" from inside the app (E-26). |

### 3.1 Paper backup page [S] (PaperBackup.dc.html, A4 print)

Entry points: wizard step 3 (Paper backup), My keys → "Paper backup". Content: key name, type, created date, QR of the
secret key, the secret key "in groups of four", restore instructions (AgeDesk, or `age -d -i key.txt file.age` with age ≥ 1.3, check with
`age-keygen -y key.txt` → `age1pq1…`), rules, "Stored at / Checked on" blanks.
Features: §8 "PQ hybrid identity" (77 chars, uppercase only), §5 "Identity → recipient". Correct: "(age 1.3 or newer)", "all capitals", "the long public key is rebuilt from it".
Problems: grouped key can't be pasted into `key.txt` as-is (E-11). "Shred old copies when you make a new key" is unsafe (E-12). Restore wording vs the DlgImport tab (E-34).

## 4. Home [S] (Main.dc.html, EmptyHome.dc.html)

Entry points: sidebar Home, after unlock, after the wizard. EmptyHome is shown when there's no history yet and/or the setup checklist is unfinished.

| Element | Artboard | Features |
|---|---|---|
| "What do you want to do?" / "Welcome, let's lock your first file": Lock / Unlock / Check a file | both | Encrypt / Decrypt / Inspect |
| Drop zone: ".age files get unlocked, everything else gets locked" | Main | content sniffing, not extension (§3 "Armor auto-detect", D-012) |
| Recent activity (File, Action, Protection, When) | Main | app history (OQ-11). Protection = §6 classification |
| "Nothing locked yet… Only names and dates are kept, never contents" + "Lock your first file" | EmptyHome | OQ-11. Copy is incomplete (E-19) |
| "Your protection": key, backup status, team list, "Old classic key — Retire it" (→ My keys) | Main | §8, OQ-24. "IT team · 8 people" counts keys (E-31) |
| "Finish setting up · 2 of 4": create key, back up, send public key to IT (**Do it** → SharePub), import team list (**Import** → Contacts) | EmptyHome | wizard steps 3–4 deferred (D-025). "Until the team list is in, you can only lock files for yourself or with a passphrase" is too strong (E-19) |

## 5. Encrypt — "Lock files" [S+A] (Encrypt, EncryptText, AdvEncrypt)

Entry points: sidebar Encrypt, Home "Lock a file", Home drop zone (non-age files), SetupDone "Lock a test file", Explorer "Lock for…".

**Tab Files & folders [S] (Encrypt.dc.html)**
1. *What to lock*: drop/browse. Rows show size and output name (`Q4-budget.xlsx → Q4-budget.xlsx.age`, `contracts/ 38 files → packed into contracts.tar.age`).
   Toggles: **Text-safe output (armor)** (§2 "Armor", §12), **Save next to the originals** (§2 "Output path", D-013), **Delete originals after checking the locked copy** (OQ-16).
2. *Who can open it?*: **People | Passphrase** (§2 "Passphrase": exclusive). Chips: IT team · 8, Me (work key), IT recovery key, Nadia · classic key. Field "Add a person, group or pasted key" (§2 "Recipient" dispatch, D-014).
   Mixing block for Nadia with "Ask Nadia for a new key" / "Remove her for now" (§10 "Label equality", D-008).
   Count "10 people can open these files" (wrong after de-duplication: E-05).
3. Summary bar: **Post-quantum** badge, "2 items · 44 MB · ML-KEM-768 + X25519", disabled **Fix the key warning to lock**.
4. → DlgProgress.

**Tab Text [S] (EncryptText.dc.html)**: message box → "Lock with People | Passphrase" → passphrase + "New words" + separate-channel warning →
"Locked text · Armored · 612 characters" with Copy / Save as .age and "cleared from the clipboard after 45 seconds".
Features: §2 "Armor" (always on for text), §11 scrypt, §2 "Passphrase" generator.
Problems: size is wrong (E-04), 5-word sample passphrase (OQ-10, E-22), auto-clearing *ciphertext* (OQ-31).

**Advanced [A] (AdvEncrypt.dc.html)** "Lock files · Advanced": recipient list with types (`-R FILE` C:\IT\team-recipients.txt "8 PQ keys", `age1pq1` ×2, `ssh-ed25519` "Can't mix with PQ"),
"+ Add file (-R)", "+ Paste", toggles **Armor (-a)**, **Pack folders as tar | zip** (OQ-04), **Output name `[name].age`**, **Overwrite existing**, and
"Same thing on the command line" with **Copy command** ("Long post-quantum keys are shortened here. The copied command has them in full.").
Features: §2 "Recipients file" (use once), §2 "Recipient", §2 "Armor", §2 "Output path", §10, OQ-04, OQ-20. Chip labels don't match Contacts (E-33).
Problems: "Overwrite existing" vs D-013 (OQ-30). The command uses POSIX `\` continuation with a Windows path, and full PQ keys overflow `cmd.exe`'s 8191-char limit (E-08, D-024).
Not in the mockup (still [A], NEW): passphrase work factor (§11), `-e -i` encrypt to an identity file, `-j` data-less plugin, PQ-policy note (§4).

## 6. Decrypt — "Unlock files" [S+A] (Decrypt, DecryptText)

Entry points: sidebar Decrypt, Home "Unlock a file", Home drop zone (.age content), Inspect "Try to unlock", Explorer (Unlock on .age files), `.age` file association (M5).

**Tab Files [S] (Decrypt.dc.html)**: drop/browse. Result cards:
- Success "contracts.tar.age · Unlocked · 41.8 MB in 1.2 s", Opened with "Work key · post-quantum", Inside "A packed folder · 38 files", Saved to, Open folder, **Keep as .tar instead**,
  "Unpacked straight to disk. No plain copy was left in a temp folder." Features: §15.1 "Streaming decrypt", D-009, OQ-04, OQ-19. Extraction uses a staging folder (D-023).
- Failure "board-minutes.pdf.age · Not locked for you": "None of your 3 keys… locked for 3 people with post-quantum keys", steps, **Copy my public key**, **Check this file** (→ Inspect), raw line
  `age error: no identity matched any of the recipients`. Features: §15.1 "Errors" (`NoIdentityMatchError.StanzaTypes`), §16. Problems: "people" → "keys" (E-06), key count (E-07).

**Tab Text [S] (DecryptText.dc.html)** "Unlock text": paste box with detection chip "age text · passphrase", Paste / Clear,
"Unlocked message · Opened with your passphrase", Copy / Hide / Save as .txt, "Hidden again after 2 minutes or when you leave this screen. Never saved unless you choose Save."
Features: §3 "Armor auto-detect", §3 "Passphrase auto-detect" (→ DlgPassphrase), §12 "Reader", clipboard auto-clear (brief), OQ-18 (plaintext in the webview).
Problem: the sample armor has 48-char lines, which the strict reader would reject (E-21, cosmetic).

**Advanced [A] (NEW, no mockup)**: "Use an identity file once" (§2 "Identity (decrypt)"), `-j` (§2 "Data-less plugin"), "Extract one file from a packed zip" (§15.1 "Seekable decrypt"), PQ policy `YES` (§4).

### 6.1 Decrypt error catalogue [S] (Errors.dc.html)

"Every age error gets a plain explanation and one next step. The technical message stays visible for IT."

| Card | Action | Technical line in mockup | Real source (§16) |
|---|---|---|---|
| File is damaged or incomplete | Ask for a new copy | `failed to decrypt payload` | `failed to decrypt and authenticate payload chunk, file may be corrupted or tampered with` (also `…final chunk`) — E-09 |
| File was changed after locking | Report to IT | `header MAC mismatch` | `bad header MAC` — E-09 |
| Not a locked file | Open normally | `no age header found` | `parsing age header: unexpected intro…` — E-09. "Open normally" is risky (E-10) |
| Needs your YubiKey | I plugged it in | `plugin: age-plugin-yubikey` | the plugin's own `error` text (§14) |
| Can't save the unlocked file | Choose another folder | `write: no space left on device` | OS error text (Windows wording differs) — E-09 |
| Locked for an SSH key | Import SSH key | `recipient type: ssh-ed25519` | derived from stanza types, not an age message — E-09 |

Missing cards (NEW): wrong passphrase (in DlgPassphrase), scrypt work factor > 22, armor error (text), PowerShell-damaged file, plugin not installed
(`plugin.NotFoundError`), PQ policy refusal, header > 2 MiB / > 1024 stanzas.

## 7. Inspect — "Check a file" [S+A] (Inspect.dc.html)

Entry points: sidebar Inspect, Home "Check a file", Decrypt "Check this file", Explorer "Check file".

| Mockup field | Source (§6) |
|---|---|
| Badge "Quantum-safe" (NEW: "Not quantum-safe" / "Unknown") | `postquantum` yes/no/unknown |
| Format "age-encryption.org/v1" | `version` |
| Encoding "Binary (not armored)" | `armor` |
| Locked for "3 recipients" | count of `stanza_types` |
| Recipient type "mlkem768x25519 × 3" | grouped `stanza_types` |
| Post-quantum "Yes. ML-KEM-768 + X25519 hybrid" | classification |
| Passphrase "No" | `stanza_types == ["scrypt"]` |
| Who are they? "Hidden. age recipients are anonymous by design." | true only for X25519/PQ/scrypt (E-03) |
| Size breakdown 2.39 MB / 18.7 KB / 3.4 KB | `sizes.*` — wrong numbers (E-02) |
| Try to unlock | → Decrypt |
| NEW: "Which of my keys can open this?" | OQ-06 |
| NEW: "Header checked only, contents not verified" | OQ-17 |

[A] (NEW): Copy as JSON, raw stanza list.

## 8. My keys [S+A] (Keys.dc.html, AdvKey.dc.html)

Entry points: sidebar My keys, Home "Your protection" (key / backup / Retire it).

**Simple (Keys)**: "Import key" (→ DlgImport), "+ New key" (→ DlgNewKey). Table Name · Type · Public key · Created · Backup:
Work key (Post-quantum, Backed up), Old key (Classic X25519), YubiKey 5C (Hardware, `age1yubikey1q…`, On the device), Laptop SSH (SSH ed25519, Imported, Not backed up).
Detail: **Share your public key** (Copy, Save as .txt, Show QR → DlgQR) and **Backup & private key** ("Last backup: 12 Dec 2026, encrypted file. Test passed.",
Backup file, Paper backup → PaperBackup, Test a backup, Export plain keys.txt → DlgExportPlain, Add to SOPS keys.txt → DlgExportPlain, Delete key… → DlgDelete).
Features: §5, §8 (all identity types), §9 (shown public keys), D-016 badges, OQ-08 (SOPS), OQ-05 (QR).
Problems: "1,950 more characters" (E-01). "Hardware" badge with no PQ status: a YubiKey (`piv-p256`) key is classic (E-15, D-016).

**Advanced (AdvKey)** "Work key · Advanced details": Type "Hybrid ML-KEM-768 + X25519", full recipient (shortened), Identity prefix `AGE-SECRET-KEY-PQ-1`,
Created, Stored "Vault, scrypt passphrase", In groups ("IT team, Board": E-32). **Secret key** masked with **Reveal for 30 s** ("Asks for your vault passphrase. Screen capture is blocked while it's shown.") — OQ-27.
Actions: **Export recipient (age-keygen -y)** (§5 "Identity → recipient"), **Export identity, passphrase-protected** (§8 "Passphrase-encrypted identity file"),
**Add to SOPS keys.txt** (OQ-08), **Rename**, **Replace this key / Start key rotation** ("Makes a new key, then helps you lock your files again for it") — OQ-24 B, OQ-32.
Not in the mockup (still [A], NEW): "Export as AGE-PLUGIN-PQ-1 for older age versions" (§7), SSH fingerprint, plugin identity import details.

## 9. Contacts & groups [S+A] (Contacts.dc.html, DlgAddContact.dc.html)

Entry points: sidebar Contacts, EmptyHome "Import the team list", SharePub team-list import, Encrypt "Add a person…".
Top: **Import recipients.txt** (§2 "Recipients file", D-014), **+ Add contact** (→ DlgAddContact). Groups: IT team 8, Board "1 classic" 3, IT recovery 1, All contacts 14, **+ New group**.
Group header: "All post-quantum" chip, **Export as recipients.txt** (D-014), **Add member**. Table Name · Key type · Public key · Added (IT team contains **Me (work key)** and **IT recovery key**).
Footer: "Showing 6 of 8. Every key was checked when it was added. Groups can't mix post-quantum and classic keys."
Features: §2 "Recipient"/"Recipients file", §9, §10, OQ-09. Problem: "Board · 1 classic" is impossible now that mixed groups are blocked (OQ-09 resolved by D-018) → E-29.
[A] (NEW): GitHub SSH-key fetch is mocked in **Tools**, not here (§11). Per-contact SSH fingerprint, import-result dialog (skipped unsupported SSH keys, §2), New group dialog.

## 10. Settings [S+A] (Settings.dc.html)

Entry point: sidebar Settings. Header: "AgeDesk never connects to the internet. These settings stay on this computer."

| Section (mockup) | Controls | Features / notes |
|---|---|---|
| Security | Lock the vault after (10 minutes idle); Clear copied secrets after (45 seconds); **Ask for vault passphrase before any key export** (checkbox); Change vault passphrase › | OQ-02, OQ-23. Export toggle: OQ-28 |
| Defaults | New keys are (Post-quantum, recommended); Lock files for (IT team + me); Text-safe output (armor) for files | §5, §2 "Armor" |
| Language | English / বাংলা | i18n |
| This computer | Right-click menu in File Explorer; Open .age files with AgeDesk; SOPS key file `%AppData%\sops\age\keys.txt` | M5, OQ-08 (must show the `SOPS_AGE_KEY_FILE` override) |
| Hardware & plugins | age-plugin-yubikey "Found · v0.5.0", age-plugin-tpm "Not installed", age-plugin-pq "Not needed, built in" | §7, §14 "Plugin discovery", OQ-14. Version display: E-13 |
| About | "AgeDesk 0.1.0 · age library 1.4.0", Licenses, "Network access: None. No telemetry, no updates." | §2 "Version". Network copy vs GitHub fetch: E-14 |

Not in the mockup (NEW): Theme; recent-activity on/off/clear (OQ-11); Advanced sections: PQ policy (§4, OQ-09), scrypt work factor (§11, D-011),
archive format (OQ-04), output location, plugin path/SHA-256/allow (OQ-14), network opt-in for GitHub (OQ-15).

## 11. Tools [A] (AdvTools.dc.html)

Entry point: sidebar **Tools** (Advanced only). "Power features for admins. Each one maps to a plain age command."

| Card (mockup) | Button | Feature | Notes |
|---|---|---|---|
| Build a recipients file | Build file | §2 "Recipients file" export (D-014) | "that age -R and SOPS can read": SOPS takes comma-separated `--age` / `.sops.yaml`, not a file (E-16) |
| Re-lock files for new people | Choose folder | Decrypt + Encrypt (app-level) | not in the matrix. OQ-32 |
| Lock a whole folder | Choose folder | §15.1 "Streaming encrypt" per file | not in the matrix (app-level batch) |
| SSH keys from GitHub | Fetch keys | §2 "`github:` recipients" replacement, OQ-15 | "The only feature that uses the internet. Off until you turn it on." Deferred until after M4 (D-018) → E-30 |
| Protect an identity file | Choose keys.txt | §8 "Passphrase-encrypted identity file" (= `age -p keys.txt`) | must refuse SSH PEM content (§8) |
| Plugins: "Found: age-plugin-yubikey 0.5.0" | Manage plugins | §14 "Plugin discovery" | E-13 |

Matrix [A] tools with no mockup yet (NEW): `age-keygen -y` on an arbitrary file / pasted key, `-e -i` encrypt to identity file, `-j` data-less plugin,
`-i` identity file once, Inspect JSON / raw stanzas, extract one file from a zip, convert to AGE-PLUGIN-PQ-1.

## 12. Dialogs

| Dialog | Artboard | Trigger (entry points) | Features | Problems |
|---|---|---|---|---|
| Passphrase needed | DlgPassphrase | Decrypt/DecryptText when the only stanza is `scrypt`. Also backups and encrypted key files | §3 "Passphrase auto-detect", §11, §16 "wrong passphrase" | — |
| Create a new key | DlgNewKey | My keys "+ New key" | §5 "Generate PQ key" [S], "Generate classic key" (marked "Advanced." in the dialog), **Hardware key (YubiKey)** | Classic is visible in Simple (E-17). Hardware option = OQ-26 |
| Import a key | DlgImport | My keys "Import key", Unlock "Forgot it?", Welcome "I already have a key backup" | Tabs **Backup file** (§8 encrypted identity file), **Paste text** (§8 identity file format), **SSH key** (§8, §13, OQ-03), **Paper / QR** (§8 PQ identity) | Plugin identity import [A] not shown. QR camera scanning: OQ-33 |
| Add a contact | DlgAddContact | Contacts "+ Add contact", Encrypt paste | §2 "Recipient" dispatch, §9, "Valid post-quantum key. Not already in your contacts." | "(1,950 more characters)" (E-01) |
| Public key QR | DlgQR | "Show QR" in Keys, SharePub | OQ-05: "about 2,000 characters… dense QR code", Save as image / Save as .txt | "Scan it with AgeDesk on another device" needs a camera scanner (OQ-33) |
| Hardware key prompt | DlgPlugin | `plugin.ClientUI` callbacks during decrypt/encrypt | §14 "Client UI callbacks", D-007 | Shows PIN and touch at the same time, tries-left and "once per session" claims, plugin version (E-13, E-18) |
| Large file progress | DlgProgress | Encrypt/decrypt of big or many files | §15.1 streaming, D-013 ("If you cancel, the half-written file is deleted"), **Run in background** | "IT team (10 people)" (E-05) |
| Export unprotected key | DlgExportPlain | My keys "Export plain keys.txt" / "Add to SOPS keys.txt" | §5 "Output file" (0600, no overwrite), OQ-07, OQ-08. Vault passphrase to confirm | — |
| Delete key | DlgDelete | My keys "Delete key…" | type the name + "I have a backup" checkbox | — |

Dialogs with **no mockup** (NEW): SSH key passphrase (§13), plugin **Confirm** (yes/no and acknowledge-only) and **DisplayMessage** toast (§14),
first use of a plugin binary (OQ-14), name clash / overwrite (D-013), classic-recipient confirmation (OQ-09 B), import results (skipped keys),
backup test result, change vault passphrase, new group, GitHub fetch confirmation with fingerprints (OQ-15), delete-originals confirmation (OQ-16).

## 13. OS integration [OS] (Explorer.dc.html)

"Right-click in File Explorer. AgeDesk adds one submenu, so people don't have to open the app at all."
Submenu **AgeDesk ›**: Lock for IT team · Lock for… · Lock with a passphrase · Check file. "On .age files this menu shows Unlock first."
Features: Settings "Lock files for" default, Encrypt (public keys only, works with the vault locked), Inspect, Decrypt. M5.
Note: on Windows 11 a classic submenu sits under "Show more options" unless AgeDesk ships an `IExplorerCommand` handler with package identity (M5, UNVERIFIED).

## 14. CLI mode (`agedesk encrypt|decrypt|inspect|keygen …`) — no mockup by design

Same backend, `plugin.NewTerminalUI` for prompts, honours `AGE_PQC_*` (D-010). Details in M5.

---

## 15. Coverage check

### 15.1 Matrix features with no mockup

| Matrix row | Planned placement |
|---|---|
| §2 Identity (encrypt) `-e -i` | Encrypt [A] / Tools |
| §2 Data-less plugin `-j` | Encrypt/Decrypt [A] / Tools |
| §2 Identity (decrypt) "use once" `-i` | Decrypt [A] / Tools |
| §3 PowerShell mangling detection, §16 armor / work factor / not-found / too-many errors | Errors catalogue (more cards) |
| §4 PQ policy (`AGE_PQC_REQUIRED`) | Settings [A] |
| §4 PQ warnings (verbose non-PQ list) | Encrypt / Decrypt badges; Inspect "Not quantum-safe" variant |
| §5 Generate classic key | DlgNewKey [A] only (E-17) |
| §5 Identity → recipient on any file/pasted key | Tools [A] (AdvKey covers only vault keys) |
| §6 JSON output, raw stanzas | Inspect [A] |
| §6 Inspect "Not quantum-safe"/"Unknown"; "Which of my keys" (OQ-06); "header only" (OQ-17) | Inspect variants |
| §7 age-plugin-pq conversion | My keys [A] / Tools |
| §8 SSH encrypted-key passphrase prompt | Dialog |
| §8 Plugin identity import | DlgImport [A] tab |
| §9 Tag recipients (`age1tag1`/`age1tagpq1`, Hardware · PQ / classic badges), OQ-21 note | Contacts, Keys |
| §9 Unsupported SSH keys "Skipped" list | Import results dialog |
| §11 Scrypt work factor | Settings / Encrypt [A] |
| §14 ClientUI Confirm and DisplayMessage | Dialogs |
| §14 Plugin trust / hashes (OQ-14) | Settings [A] |
| §15.1 Seekable decrypt: preview (OQ-18), extract one file | Decrypt |
| Vault locked sidebar variant; name-clash dialog (D-013) | Sidebar, dialog |

### 15.2 Mockup features not in the matrix (app-level, no age API beyond Encrypt/Decrypt)

Key rotation / re-lock a folder for a new recipient list (AdvKey, AdvTools → OQ-32), lock a whole folder file by file (AdvTools),
"Run in background" (DlgProgress), Unlock with YubiKey (Unlock → OQ-25), Reveal secret key (AdvKey → OQ-27), QR camera scanning (DlgImport, DlgQR → OQ-33),
Explorer submenu (M5), default recipients "IT team + me" (Settings).

### 15.3 Conflicts with FEATURE-MATRIX facts

All listed with fixes in `OPEN-QUESTIONS.md` → **Mockup errata**: E-01 (shortened-key character counts), E-02 (Inspect sizes), E-03 (anonymity),
E-04 (armored text size), E-05 ("10 people" after de-dup), E-06 ("people" vs keys), E-07 (key counts), E-08 (command line), E-09 (error strings),
E-13 (plugin version), E-14 (network wording), E-15 (hardware key PQ status), E-16 (SOPS recipients file), E-18 (plugin dialog sequence),
E-21 (armor line length), E-29 (mixed "Board" group vs OQ-09), E-30 (GitHub card before it ships), E-31 ("8 people" in the team list),
E-32 (Work key in Board), E-33 (AdvEncrypt chip labels vs Contacts), E-34 (paper restore wording vs DlgImport tab). Plus behaviour conflicts raised as OQ-25 … OQ-33.
