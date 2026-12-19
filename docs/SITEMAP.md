# AgeDesk — UI Sitemap (M1)

This sitemap is checked against the mockups in `design/*.dc.html` (text taken from the markup) and
`design/canvas.json`. The mockups are the **Simple-mode** reference (D-003). Feature references
(`§n`) point to `docs/FEATURE-MATRIX.md`.

Legend: **[S]** shown in Simple mode, **[A]** only in Advanced mode, **[S+A]** Simple with more controls in Advanced.
"Mockup" means a matching `design/` artboard exists. "New" means there's no mockup yet and one needs to be designed.

```
App window
├── Sidebar (persistent)                                   [S]   mockup: Sidebar.dc.html
├── Vault unlock screen (startup / after auto-lock)        [S]   NEW
├── First-run wizard (only when no vault exists)           [S]   mockup: Backup.dc.html (step 3)
│   ├── 1 Create key
│   ├── 2 Vault passphrase
│   ├── 3 Back up key
│   ├── 4 Share public key
│   └── 5 Done
├── Home                                                   [S]   mockup: Main.dc.html
├── Encrypt ("Lock files")                                 [S+A] mockup: Encrypt.dc.html
│   ├── Tab: Files & folders
│   └── Tab: Text
├── Decrypt ("Unlock files")                               [S+A] mockup: Decrypt.dc.html
│   ├── Tab: Files
│   └── Tab: Text
├── Inspect ("Check a file")                               [S+A] mockup: Inspect.dc.html
├── My keys                                                [S+A] mockup: Keys.dc.html
├── Contacts & groups                                      [S+A] mockup: Contacts.dc.html
├── Settings                                               [S+A] NEW
├── Advanced tools (sidebar item visible in Advanced only)  [A]   NEW
└── Global dialogs (modal)                                 [S]   NEW
```

---

## 1. Sidebar [S] (mockup: Sidebar.dc.html)

Items (from the mockup): **Home, Encrypt, Decrypt, Inspect, My keys, Contacts, Settings**. Plain-language
subtitles come from Home ("Lock a file", "Unlock a file", "Check a file").

| Element | Feature | Mode |
|---|---|---|
| Brand + "age v1.4.0 · offline" | `--version`, taken from the linked `filippo.io/age` build info (§2) | S |
| Nav items, with the active item as a prop | — | S |
| **Advanced tools** item (extra) | §18 below | A |
| "Vault unlocked · Locks itself in 9 min · Lock now" | Vault auto-lock (brief §1) | S |
| Simple / Advanced segmented toggle | Mode switch | S |

Reconciliation: the mockup has no "locked" state. Add a variant "Vault locked · Unlock" that opens the Vault unlock screen.

## 2. Vault unlock screen [S] (new)

- Passphrase field, an Unlock button, and a "Forgot passphrase? Restore from backup" link (goes to My keys → Import backup).
- Works while locked: Inspect (header only, §6), Encrypt to contacts (needs no secrets), and Encrypt with a passphrase.
  Needs the vault unlocked: Decrypt with keys, backup, and export.
- Scrypt runs on the vault file (work factor per D-011 / OQ-02). Show progress if it takes longer than about 1 s.

## 3. First-run wizard [S] (mockup: Backup.dc.html shows step 3; steps 1, 2, 4, 5 are new)

Stepper from the mockup: **Create key ✓ → Vault passphrase ✓ → Back up key → Share public key → Done**.

| Step | Content | Features |
|---|---|---|
| 1 Create key | Key name (label), with a "Post-quantum (recommended)" fixed badge. No classic option here. | `age.GenerateHybridIdentity` (§5, §8) |
| 2 Vault passphrase | Passphrase + confirm, strength meter, generator (BIP39 words like the CLI) | Vault = scrypt-encrypted identity file (§8, OQ-01/02) |
| 3 Back up key (mockup) | Choice: **Encrypted backup file (Recommended)** or **Paper backup**. Backup passphrase with "New words" generator. "After saving, check that the backup opens (recommended)" checkbox. Buttons Back / Remind me later / Save backup file… | Backup = scrypt-encrypted identity file, CLI-compatible (`age -d -i backup.age …`). Paper = secret key text + QR (77 chars, easy to fit). Backup test = decrypt the backup, then compare the recipient. |
| 4 Share public key | Copy (with a "safe to share" note), Save as .txt, Show QR (OQ-05) | `HybridRecipient.String()` (1959 chars) |
| 5 Done | Summary, with "Go to Home" | — |

Reconciliation:
- The mockup says "Write these **6** words down". The CLI auto-generates **10** words (about 110 bits). The word count is an owner decision (OQ-10).
- The mockup's copy "Your secret key never leaves this computer unless you save a backup. AgeDesk has no servers." matches the offline policy.

## 4. Home [S] (mockup: Main.dc.html)

| Element | Features |
|---|---|
| "What do you want to do?" with three big actions: **Lock a file / Unlock a file / Check a file** | Encrypt / Decrypt / Inspect |
| Drop zone: "Drop anything here. .age files get unlocked, everything else gets locked." | Routing by **content sniffing** (age intro or armor header, §3), not by extension (D-012) |
| Recent activity table (File, Action, Protection, When) | App-level history. **Privacy question OQ-11.** "Protection" values: Post-quantum / Passphrase / Classic key, taken from the §6 classification. |
| "Your protection" panel: Your key (Work key · PQ), Backup status, Team list, "Old classic key — Retire it" | Key metadata. Backup reminder. Classic-key retirement nudge (§8, v1.4.0 deprecation). |

## 5. Encrypt — "Lock files" [S+A] (mockup: Encrypt.dc.html)

**Tab: Files & folders** [S]
1. *What to lock*: drop or browse. Each row shows the size and the output name (`name.ext.age`). Folders show "N files · packed into name.tar.age" (OQ-04).
   Options: **Text-safe output (armor)** (§12), **Save next to the originals** (otherwise choose a folder), **Delete originals after checking the locked copy** (off by default, with an SSD warning: OQ-16).
2. *Who can open it?*: segmented **People | Passphrase** (they can't be combined, §2 `-p`).
   - People: chips for contacts, groups, "Me (…)" (Include myself, on by default), pasted keys. Add field: "Add a person, group or pasted key".
   - **Mixing block** (mockup): "Nadia's key can't be mixed with the others…", with actions "Ask Nadia for a new key" / "Remove her for now" (§10).
   - Count line: "10 people can open these files. Anyone not listed, including AgeDesk, can't."
   - Passphrase: field + confirm, generator, meter (§11).
3. Summary bar: protection badge (Post-quantum / Classic / Passphrase), "2 items · 44 MB · ML-KEM-768 + X25519", and the primary button, which is disabled with a reason ("Fix the key warning to lock").
4. Progress dialog: per-file progress, speed, ETA, Cancel. The partial output is deleted on cancel (brief §3, D-013).

**Tab: Text** [S]: textarea → recipients (same picker) → armored output with a Copy button (armor on by default).

**Advanced additions** [A]:
- Classic recipients allowed according to the PQ policy setting (§4, OQ-09), with a verbose list of non-PQ keys.
- "Use a recipients file once" (`-R` without importing). "Encrypt to a key file / identity" (`-e -i`). "Use a plugin without a key" (`-j`).
- Scrypt work factor (15–22, §11). Archive format tar/zip (OQ-04). "Show equivalent age command".

Reconciliation:
- The mockup shows "Nadia · classic key" in Simple mode. So Simple mode **does** list classic contacts and explains the mixing rule. Whether Simple may encrypt to an all-classic set is OQ-09.

## 6. Decrypt — "Unlock files" [S+A] (mockup: Decrypt.dc.html)

**Tab: Files** [S]: drop `.age` (binary or armored, detected by content). Each file gets a result card:
- Success: "Unlocked · 41.8 MB in 1.2 s", **Opened with** <key label · type>, **Inside** (a packed folder · N files), **Saved to** <path>, Open folder, "Keep as .tar instead", and the note "Unpacked straight to disk. No plain copy was left in a temp folder." (OQ-04, OQ-19).
- Failure "Not locked for you": "None of your 3 keys can open this file. It was locked for 3 people with post-quantum keys…", with next steps (copy my public key, check this file), and the raw error line in small text (§16).
- Passphrase files: a passphrase dialog (only when the header has exactly one `scrypt` stanza, §3).
- Hardware keys: plugin dialogs (§14, Global dialogs below).
- Preview [S]: small text or images in memory, no disk write (`DecryptReaderAt` for big binaries, §15.1; OQ-18).

**Tab: Text** [S]: paste the armored block, the output is shown in a read-only box with Copy (clipboard auto-clear, brief §Security).

**Advanced additions** [A]: "Use an identity file once" (`-i` without importing, including encrypted identity files and SSH keys),
`-j` data-less plugin, "Extract one file from a packed zip" (`DecryptReaderAt`), the PQ policy `YES` blocking classic decrypts.

Reconciliation: the mockup's "It was locked for 3 people" should say **"3 keys"**. The header has stanzas, not people, and a plugin may emit more than one stanza per recipient (§16).

## 7. Inspect — "Check a file" [S+A] (mockup: Inspect.dc.html)

| Mockup field | Source (§6) |
|---|---|
| Badge "Quantum-safe" / (new) "Not quantum-safe" / "Unknown" | `postquantum` yes/no/unknown |
| Format "age-encryption.org/v1" | `version` |
| Encoding "Binary (not armored)" / "Text (armored)" | `armor` |
| Locked for "3 recipients" | count of `stanza_types` |
| Recipient type "mlkem768x25519 × 3" | grouped `stanza_types`, with friendly names (§6) |
| Post-quantum "Yes. ML-KEM-768 + X25519 hybrid" | classification |
| Passphrase Yes/No | `stanza_types == ["scrypt"]` |
| Who are they? | **Anonymous** for X25519/PQ/scrypt. **Linkable** for ssh-* and tag stanzas, matched against contacts and keys by their 4-byte tag (OQ-06) |
| Size breakdown: Your data / Encryption overhead / Header | `sizes.min_payload`, `sizes.overhead`, `sizes.header` (+ `sizes.armor`) |
| "Try to unlock" | goes to Decrypt |
| (new) "Which of my keys can open this?" | needs the vault unlocked. Per-key `DecryptHeader` (§15.1, OQ-06) |
| (new) "Header checked only — the contents aren't verified until you unlock" | inspect doesn't authenticate (OQ-17) |

[A]: "Copy as JSON" (`age-inspect --json` schema) and the raw stanza list (type + args, no bodies).

Mockup copy that needs fixing (checked against the CLI):
- "about **1.1 KB** each" PQ recipient → measured **≈1.6 KB** (1627 B header for 1 recipient, +1557 B for each extra). Classic X25519 ≈ 0.1 KB is correct.
- "Header (3 PQ recipients) 3.4 KB" → it would be about **4.7 KB** (V: 4741 B).
- "Encryption overhead 18.7 KB" for 2.39 MB → about **0.6 KB** (16 B per 64 KiB chunk + 16 B nonce; V: 2.5 MB → 640 B).
- "Hidden. age recipients are anonymous by design." Only true for X25519/PQ/scrypt. Show different copy for SSH and tag stanzas.

## 8. My keys [S+A] (mockup: Keys.dc.html)

List columns (mockup): Name · Type · Public key (shortened) · Created · Backup.
Type badges: **Post-quantum**, **Classic X25519**, **Hardware** (plugin / tag), **SSH ed25519 / SSH RSA**.
Backup values: Backed up / Not backed up / "On the device" (hardware).
Top buttons: **Import key**, **+ New key**.

Detail panel:
- **Share your public key** (Safe to share): shortened display "age1pq1qz7…, 1,950 more characters, …k3d9", **Copy**, **Save as .txt**, **Show QR** (OQ-05).
- **Backup & private key** (Never share): last backup status, **Backup file**, **Paper backup**, **Test a backup**, **Export plain keys.txt** (danger confirmation), **Add to SOPS keys.txt** (append-only, OQ-08), **Delete key…** (type the label to confirm).

Dialogs:
- New key [S]: label → PQ key. [A]: a "Classic X25519 (not quantum-safe)" option with an explanation.
- Import key [S]: paste text / identity file (keys.txt with several keys) / passphrase-encrypted key file / SSH private key (ed25519, RSA, optionally passphrase-protected, plus its `.pub` when needed) / restore from AgeDesk backup.
  [A]: plugin identity file (AGE-PLUGIN-…), plugin detection, and a "Run plugin setup" hint (plugins such as age-plugin-yubikey have their own interactive setup in a terminal).
- [A] per key: "Export as AGE-PLUGIN-PQ-1 for older age versions" (§7), "Show public key derivation" (`age-keygen -y`).

Reconciliation: the mockup lists "YubiKey 5C | Hardware | age1yubikey1q…". Current plugins (v1.3+) may present `age1tag1…`/`age1tagpq1…` instead. Show whichever recipient the plugin gives, and badge PQ-ness by prefix and labels.

## 9. Contacts & groups [S+A] (mockup: Contacts.dc.html)

- Top: **Import recipients.txt**, **+ Add contact** (paste or file. Every entry is validated using the CLI dispatch, §2 `-r`/`-R`).
- Left: Groups (IT team 8, Board "1 classic" 3, IT recovery 1, All contacts 14), **+ New group**.
- Group header: a PQ status chip ("All post-quantum" / "Mixed, can't be used together"), **Export as recipients.txt** (LF, no BOM, `# name` comments, D-014), **Add member**.
- Table: Name · Key type · Public key · Added.
- Footer copy (mockup): "Every key was checked when it was added. Groups can't mix post-quantum and classic keys."
- [A]: **Fetch SSH keys from GitHub username** (off by default, explicit opt-in. The only network call. OQ-15), and per-contact SSH fingerprint display.

Reconciliation: the mockup shows group "Board" with "1 classic", while the footer says groups can't mix. Decide whether a mixed group can be **saved** (as an error state) or is blocked when adding (OQ-09). Recommendation: block when adding a member, but keep imported mixed groups with a red "can't be used until fixed" state.

## 10. Settings [S+A] (new)

| Section | Controls | Mode |
|---|---|---|
| General | Language (English; Bengali-ready), Theme (light/dark/system), Simple/Advanced | S |
| Security | Auto-lock timeout, clipboard clear (30–60 s), recent activity history on/off/clear (OQ-11), "Change vault passphrase" | S |
| Defaults | Armor default for files, output location, archive format (OQ-04) | S / A |
| Post-quantum policy | Allow classic (warn) / Encrypt PQ only / PQ only for both (mirrors `AGE_PQC_REQUIRED`, §4) | A |
| Passphrases | Scrypt work factor for new passphrase files (15–22) | A |
| Plugins | Detected `age-plugin-*` on PATH: name, path, SHA-256, allow/deny (OQ-14) | A |
| Network | "Allow fetching SSH keys from GitHub" (off) | A |
| OS integration | Context menu, `.age` association (M5) | S |
| About | age library version, AgeDesk version, license, build checksums | S |

## 11. Advanced tools [A] (new)

| Tool | age feature |
|---|---|
| Get public key from a key file / pasted key | `age-keygen -y` (+ SSH, plugin) |
| Encrypt to an identity file (symmetric) | `age -e -i` |
| Use a data-less plugin | `age -e/-d -j NAME` |
| Use an identity file once | `age -d -i PATH` |
| Inspect JSON / raw stanzas | `age-inspect --json` |
| Extract one file from a packed zip | `DecryptReaderAt` + `zip.NewReader` |
| Convert key for older clients | `age-plugin-pq -identity` |
| Equivalent CLI command panel (shown in Encrypt/Decrypt) | all flags (shows a command line, never runs it) |

## 12. Global dialogs [S] (new)

| Dialog | Trigger | Feature |
|---|---|---|
| Passphrase prompt | scrypt file, or an encrypted identity/backup | §11 |
| SSH key passphrase | a matching encrypted SSH key | §13 |
| Plugin: request value | `ClientUI.RequestValue`, masked when `secret` | §14 |
| Plugin: confirm | `ClientUI.Confirm` (Yes/No, or acknowledge-only if `no == ""`) | §14 |
| Plugin: message toast | `ClientUI.DisplayMessage` | §14 |
| Plugin: waiting ("Touch your security key…") | `ClientUI.WaitTimer` | §14 |
| Overwrite / name clash | output exists: "Keep both (rename)", "Choose another folder" (no silent overwrite) | D-013 |
| Danger confirmations | export plain keys, delete key (type the label), delete originals | brief §1/§3 |
| Progress | encrypt/decrypt streams | brief §3 |

## 13. CLI mode (`agedesk encrypt|decrypt|inspect|keygen …`) — CLI-mode only

The same backend, `plugin.NewTerminalUI` for prompts, honours `AGE_PQC_*`. Details come in M5.
