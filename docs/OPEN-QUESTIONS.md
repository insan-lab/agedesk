# AgeDesk — Open Questions for the Owner (M1)

Each item gives the context, the options, and **my recommendation**. Items marked **[SEC]** affect security,
and per the brief I won't decide them myself. Evidence references point to
`docs/FEATURE-MATRIX.md` (§n) or files under `/tmp/age-src`.

---

## OQ-01 [SEC] Vault file format
Context: the brief says to keep all keys in one app-managed file, "age's own passphrase-encrypted identity format".
That format (an age file with a single `scrypt` stanza wrapping a text identity list) can hold
`AGE-SECRET-KEY-PQ-1…`, `AGE-SECRET-KEY-1…`, `AGE-PLUGIN-…` lines and `#` comments. It **cannot hold SSH
private keys**, because the CLI only reads SSH keys from a separate PEM file (`cmd/age/parse.go` L168-240). Per-key
metadata (label, created date, backup status) also has no defined place.

Options:
- A. **One CLI-compatible vault**: `vault.age` = scrypt(identity lines + `# agedesk: {json}` comment lines carrying the metadata).
  `age -d -i vault.age file.age` works for native and plugin keys. SSH keys go in **separate** files,
  `ssh-<id>.age` = scrypt(PEM), under the same vault passphrase (one scrypt run per file at unlock time).
- B. **Single container**: scrypt-encrypted JSON or tar with everything, including SSH PEM and metadata. Not directly usable as `-i`.
  It needs an "Export for CLI" step.
- C. Like A, but the metadata lives in a separate **unencrypted** `vault-index.json` (labels, public keys, dates), so
  the public-key list and "Share my key" work while the vault is locked. This leaks key labels and count to anyone with disk access.

Recommendation: **A**, plus a small public index that holds only the **public keys** and their short IDs
(no labels), so locked-mode Encrypt and Inspect can work. Write atomically, 0600 / owner-only ACL, and keep one `.bak` of the previous version.

## OQ-02 [SEC] Vault passphrase policy, scrypt cost, auto-lock default
- Work factor: the age default is logN 18 (≈0.6 s and 256 MiB here). The CLI refuses anything above 22 when decrypting (≈14 s, **4 GiB RAM**).
  Options: 18 (CLI default) / 19-20 (stronger, ≈1.5-3 s, 0.5-1 GiB) / 22 (maximum the CLI can still open).
- Minimum passphrase strength: none (like age) / zxcvbn-style score ≥ 3 / at least N generated words.
- Auto-lock default: 5 / 10 / 15 min idle. Should the vault also lock on OS lock or suspend?

Recommendation: logN **18** (CLI parity, works on low-end Windows laptops). Require a zxcvbn score ≥ 3 *or* a generated passphrase.
Auto-lock after **10 min** idle, plus lock on screen lock and suspend where the OS reports it.

## OQ-03 [SEC] SSH private keys on import
Options:
- A. Store the **original PEM unchanged** (still passphrase-protected if it was) inside the vault. Ask for the SSH passphrase only when
  a file's stanza matches (CLI behaviour, `agessh.NewEncryptedSSHIdentity`). The `.pub` must be imported too for PEM/PKCS#1 keys (§8).
- B. Decrypt at import time and store the raw key, protected only by the vault passphrase. One passphrase, simpler UX.

Recommendation: **A** for keys that already have a passphrase (don't weaken what the user set up). **B** is the natural result for keys without a passphrase.
Require the `.pub` (or ask for the SSH passphrase once at import to get the public key) for PEM-encrypted keys.

## OQ-04 Folder packing: tar vs zip, compression
Context: folders must be packed **in a stream**. The mockups use `contracts.tar.age` and offer "Keep as .tar instead".
- tar: matches the age README idiom (`tar cvz … | age`), CLI-friendly (`age -d x.tar.age | tar x`), keeps POSIX metadata.
  Windows 11 Explorer can open .tar, Windows 10 needs `tar.exe` (**UNVERIFIED** for Explorer on Win10).
- zip: Windows users can double-click it. With `age.DecryptReaderAt` plus `zip.NewReader` you can **list and extract one file without decrypting everything** (binary .age only, not armored).
- Compression: gzip/deflate before encryption leaks some information through the output size. It's small for files, but don't enable it by default.

Recommendation: **tar (uncompressed) as the default**, matching the mockups and CLI composability. Zip in Advanced. No compression by default.

## OQ-05 QR code for PQ public keys (1959 chars; age1tagpq1 is 2015)
Facts: QR version 40 holds 2953 bytes in byte mode (level L) or 2331 (M), and 4296 / 3391 alphanumeric chars (L/M).
Bech32 is case-insensitive by spec, but **the age CLI and API reject uppercase** (V). So an uppercase QR
(alphanumeric mode, much denser) is only safe if the scanning side lowercases it before parsing.
How well a version-40 QR (177×177 modules) scans from a phone or webcam is **UNVERIFIED**.

Options: A. Byte-mode QR at level L/M, with a "Save as .txt" fallback. B. Uppercase alphanumeric QR at level M (smaller), meant for AgeDesk-to-AgeDesk scanning. C. No QR for PQ keys (file / copy only); QR only for the 77-char secret key on paper backups.

Recommendation: **A** with level M, plus a visible "If scanning fails, use Save as .txt" note. Test with 2-3 phones before M3 sign-off.
The paper-backup QR (secret key, 77 chars) is easy and recommended.

## OQ-06 [SEC] "Which of my keys can open this?"
Facts (V):
- X25519 / PQ / scrypt stanzas are **anonymous**. The only way to know is to try to unwrap, either with `age.DecryptHeader(header, id)` per identity,
  or with `Identity.Unwrap`. That needs the unlocked secret key and **produces the file key**, which must be zeroed right away.
- `ssh-ed25519` / `ssh-rsa` stanzas carry `base64(SHA-256(pubkey)[:4])`. They can be matched against **public** keys (mine and my contacts') with no secrets.
- `p256tagv2` / `mlkem768p256tagv2` tags can be matched with `tag.Recipient.TagV2(enc)` from the public recipient alone.
- Plugin identities (YubiKey etc.) would need the plugin, which may prompt for a PIN or touch.

Options: A. Show only the non-secret matches (SSH/tag) in Inspect, and do the unwrap-based check only when the user clicks Unlock. B. In Inspect, also run the unwrap check for native keys when the vault is unlocked (no interaction, fast), but never call plugins.

Recommendation: **B**. Label it "Can open: Work key" or "Probably for: Laptop SSH (4-byte tag match)". Never launch plugins from Inspect.

## OQ-07 [SEC] Windows file protection for secrets
Need: an owner-only ACL on the vault, backups and exported keys.txt. Options: A. Explicit DACL via `golang.org/x/sys/windows` (`SetNamedSecurityInfo`, protected DACL, a single ACE for the current user SID, plus SYSTEM?). B. Rely on `%AppData%` inheritance (it's per-user, but admins and backup tools can read it).
Questions: include SYSTEM and Administrators? What about files the user saves on USB or FAT32 (no ACLs)?
Recommendation: **A** with current user + SYSTEM, protected (no inheritance). On FAT/exFAT, warn the user that the file is readable by anyone with the drive.

## OQ-08 [SEC] SOPS integration
Facts: `sops 3.13.3` is installed locally and **can encrypt to `age1pq1…` and decrypt with a plain `AGE-SECRET-KEY-PQ-1` keys.txt** (V in `/tmp/m1`).
Older SOPS versions may not (**UNVERIFIED**). A passphrase-encrypted keys.txt didn't work non-interactively (V. Interactive use is UNVERIFIED).
Paths: Linux `~/.config/sops/age/keys.txt` (or `$XDG_CONFIG_HOME`), Windows `%AppData%\sops\age\keys.txt`. `SOPS_AGE_KEY_FILE` overrides both.
Questions: allow exporting classic keys too? Allow plugin identities? Check the installed sops version?
Recommendation: append-only with a `# added by AgeDesk <date> <label>` comment, file mode 0600 / owner ACL, a danger confirmation,
honour `SOPS_AGE_KEY_FILE` if set (and show the resolved path). Allow PQ and classic. Warn that SOPS before PQ support can't use PQ keys.

## OQ-09 [SEC] Classic (non-PQ) encryption policy
Facts: age v1.4.0 encrypts to classic keys by default but warns, and says "Future versions of age will block encrypting with legacy non-PQ keys"
(`AGE_PQC_REQUIRED=ALLOW_ONLY_DECRYPT` is "the future default"). The Encrypt mockup shows a classic contact in Simple mode.
Options for the **Simple-mode** default: A. Allow with a warning (like CLI v1.4.0). B. Allow only after an explicit "I understand this isn't quantum-safe" confirmation each time.
C. Block (like `ALLOW_ONLY_DECRYPT`). Classic only in Advanced.
Also: can a contact *group* be saved with mixed PQ and classic keys?
Recommendation: **B** for Simple mode (classic contacts can still be used, with friction), and an Advanced setting with all three `AGE_PQC_REQUIRED` values.
Default is `ALLOW_INSECURE` plus confirmation. Block adding mixed members to a group.

## OQ-10 [SEC] Generated passphrase length (vault / backup / file)
The CLI generates **10** BIP39 words (≈110 bits). The Backup mockup says "Write these **6** words down" (≈66 bits, which with scrypt 2^18 is
still a lot of work offline, but well below 128 bits). Options: 6 / 8 / 10 words.
Recommendation: **10 words for backup files** (backups live on USB or cloud, so they're exposed to offline attack forever), 8 for the vault (it's on the device, and
there's also an OS login), and 10 for file passphrases (matches the CLI).

## OQ-11 [SEC] Recent activity history (Home mockup)
It stores file names, actions and protection types on disk, which leaks metadata on a lost laptop.
Options: A. Memory only (cleared on lock or exit). B. Stored inside the encrypted vault. C. Plain file.
Recommendation: **B**, with a setting to turn it off and a "Clear history" button. It's shown only while the vault is unlocked.

## OQ-12 Short key ID ("fingerprint-style")
age has no fingerprint concept. Proposal: `base32(SHA-256(recipient string))[:16]`, grouped `XXXX-XXXX-XXXX-XXXX` (80 bits).
If users compare IDs over the phone to verify contacts, short IDs (e.g. 32 bits) are open to collision attacks.
Recommendation: 16 chars (80 bits). For SSH, also show the OpenSSH `SHA256:` fingerprint. Never present the ID as a substitute for the full key in exports.

## OQ-13 [SEC] Plugin subprocesses: Windows console windows, cancellation
Facts: `plugin` runs `age-plugin-*` with `exec.Command` and no way for the caller to set `SysProcAttr`, a context or a timeout (`plugin/client.go` L427-481).
On Windows a GUI-subsystem parent may flash a console window per plugin call (**UNVERIFIED**). "Cancel" during a touch or PIN wait can't
kill the process through the API (**UNVERIFIED** in practice: returning an error from a ClientUI callback makes the plugin get `fail`).
Options: A. Accept it (document the flash, and have the Cancel button stop waiting). B. Propose an upstream API change (e.g. `ClientUI` exec hook). C. Copy the plugin client protocol into AgeDesk (protocol code, not crypto, but it duplicates security-sensitive parsing).
Recommendation: **A** for M2-M4, test on Windows in M5, and open an upstream issue for B. Avoid C.

## OQ-14 [SEC] Plugin trust
Any `age-plugin-*` on PATH is executed when a matching recipient or identity is used (that's age's model). A GUI makes it easier to trigger by accident.
Recommendation: list detected plugins in Settings with their full path and SHA-256. Ask the user to confirm the **first use of each plugin binary** (and again
if its hash changes). Never run plugins from Inspect. Unset `AGEDEBUG` (D-010).

## OQ-15 [SEC] "Fetch SSH keys from GitHub"
Recommendation: Advanced only, off by default, HTTPS only to `https://github.com/<user>.keys` (no redirects to other hosts), a 64 KiB limit,
the same filtering as `-R` (unsupported types skipped and listed), and show each key's SHA256 fingerprint for confirmation before saving. Label them "not quantum-safe".
Question: is this needed at all for M3, or can it wait until after M6?

## OQ-16 [SEC] "Securely delete original"
On SSDs, copy-on-write filesystems and cloud-synced folders, overwriting isn't reliable. Options: A. Overwrite once, then unlink, with an honest warning. B. Unlink only (call it "Delete original"), plus the warning.
Recommendation: **B** ("Delete original after verifying"), where verifying = decrypt the new file with a fresh identity check, or for recipient-only encryption, re-read and authenticate the whole stream. Avoid promising "secure" deletion.
Question: for recipient-only encryption, AgeDesk may not hold a key that can decrypt the new file. Is verifying the stream structure enough, or should "delete original" require that "Include myself" is on?

## OQ-17 Inspect doesn't authenticate
`age-inspect` happily reports a truncated or tampered file (V). Recommendation: always show "Header only, the contents aren't checked until you unlock" and don't use a green "OK" badge for integrity.

## OQ-18 [SEC] Plaintext preview in the webview
Previewing text or images means sending decrypted bytes to the frontend JS (against "keep secrets in the backend").
Options: A. No preview. B. Preview up to N MB, sent as a blob URL that is revoked on close, never persisted, CSP-restricted. C. Backend renders a raster thumbnail only.
Recommendation: **B** with a 10 MB limit, text and PNG/JPEG/GIF/WebP only (no SVG or PDF, too much active content), opt-in per file.

## OQ-19 [SEC] Folder extraction safety
Path traversal (`../`), absolute paths, symlinks or hardlinks inside an archive, device files, and huge file counts.
Recommendation: refuse entries with `..`, absolute paths or drive letters. Skip symlinks, hardlinks and devices (report them). Extract into a new folder only, no overwrite.
Pack symlinks as skipped (don't follow them) by default.

## OQ-20 Output naming
CLI convention: `x.age` for both binary and armored. Recommendation: `name.ext.age` for both (detection is by content). If the name is taken, use `name (2).ext.age`. Decrypt strips `.age`.
For text output, the file name is the user's choice. Question: should armored output use `.age.asc` / `.age.txt` so email clients treat it as text?

## OQ-21 Hardware plugins and v2 tag stanzas
v1.4.0 encrypts `age1tag1` / `age1tagpq1` recipients with **new** `p256tagv2` / `mlkem768p256tagv2` stanzas. "Hardware plugins need to be updated to decrypt files encrypted with this version" (release notes).
Recommendation: when encrypting to a tag recipient, show a one-time info note ("The recipient needs an up-to-date age-plugin-yubikey / -se / -tpm"). Question: should AgeDesk record the plugin version it detects?

## OQ-22 Passphrase-encrypted files from others with work factor > 22
The library default refuses them (`scrypt work factor too large`). Allowing more would need up to 2^30 work (over 100 GB RAM). Recommendation: keep 22, and show the error message from §16.

## OQ-23 [SEC] Clipboard and secret display
Brief: never auto-copy secrets, and clear the clipboard after 30-60 s. Question: should there be **any** "Copy secret key" button? Recommendation: no copy button in Simple mode.
Secrets appear only on the paper backup page (print preview) and in the keys.txt export, both behind danger confirmations. Public keys can be copied without auto-clear.
Decrypted *text* output is copied with auto-clear.

## OQ-24 Retiring classic keys (Home: "Old classic key — Retire it")
Define "retire": A. Mark the key as decrypt-only (never offered as a recipient, and "Include myself" uses the PQ key). B. Also offer to re-encrypt selected files to the PQ key (decrypt then encrypt, streaming).
Recommendation: A in M3, B as an Advanced batch tool later. Never delete the classic key automatically.

---

# M1b additions (mockup export 2d0da6c)

OQ-01 … OQ-24 above are resolved (D-018: recommendations accepted). The errata fixes below follow those answers
(e.g. OQ-10 = 10 words for backups and files, 8 for the vault). OQ-25 and up are new and still open.

## OQ-25 [SEC] "Unlock with YubiKey" on the vault unlock screen (Unlock.dc.html)
Facts: the vault is planned as an age file with a single `scrypt` stanza (OQ-01 A). An `scrypt` stanza must be the **only** stanza
(`an scrypt recipient must be the only one`, §11), so one vault file can't be opened by both a passphrase and a YubiKey.
Options: A. Drop the button for M3. B. Two-layer vault: `vault.age` is encrypted to an internal PQ "vault key", and that vault identity is stored twice:
`vault-key.age` = scrypt(passphrase) and `vault-key.yubikey.age` = YubiKey recipient. It stays CLI-openable (`age -d -i vault-key.age vault.age`)
but has more files and more failure modes, and the YubiKey layer is **classic** (`piv-p256`), so it isn't post-quantum.
Recommendation: **A** for M3. Revisit B after M4, and only with a clear "not quantum-safe" note on the YubiKey path.

## OQ-26 [SEC] YubiKey as a key in Simple mode (Welcome "Use a YubiKey", DlgNewKey "Hardware key (YubiKey)")
Facts: `age-plugin-yubikey` keys are **classic** (`piv-p256`, or `p256tag` via `age1tag1`), see §6/§9. They have the empty label set, so they
**can't be in the same file as PQ keys** (§10). A user whose only key is a YubiKey can't be added to a PQ team group, and "Include myself" next to PQ
contacts fails. Creating a YubiKey key isn't an age library function: it means running `age-plugin-yubikey` with its own CLI flags (slot, PIN/touch policy),
outside the plugin protocol (UNVERIFIED on this host: no device).
Options: A. Simple mode only **uses** an existing YubiKey identity (import its identity file). Generation is Advanced and runs the plugin's own setup. Welcome drops "Use a YubiKey".
B. Keep both in Simple, with a clear "not quantum-safe, can't join post-quantum groups" warning. C. Allow a YubiKey only as an *additional* key next to a PQ key.
Recommendation: **A + C**. The first key is always PQ. A YubiKey can be added later as an extra key, badged "Hardware · classic".

## OQ-27 [SEC] "Reveal for 30 s" secret key (AdvKey.dc.html)
Conflicts with OQ-23 (secrets only on the paper page and in danger-confirmed exports). "Screen capture is blocked while it's shown" is only possible on
Windows (`SetWindowDisplayAffinity(WDA_EXCLUDEFROMCAPTURE)`, Win10 2004+). It isn't available on Linux and needs checking through Wails (UNVERIFIED).
Recommendation: allow it in Advanced only, behind the vault passphrase, with no Copy button. Show the capture-block sentence only where the OS call succeeded,
otherwise say "Make sure nobody can see your screen."

## OQ-28 [SEC] Settings "Ask for vault passphrase before any key export" checkbox
A checkbox implies the passphrase check can be turned off for plain exports (DlgExportPlain asks for it). Recommendation: the passphrase is **always** required for
plain/SOPS exports and Reveal (no setting). The checkbox could control only *protected* exports (backup file, passphrase-protected identity), or be removed.

## OQ-29 Network wording vs GitHub fetch
Settings says "AgeDesk never connects to the internet" and "Network access: None", the sidebar says "offline", and Tools offers "SSH keys from GitHub" (opt-in).
GitHub fetch is deferred until after M4 (D-018), so M3 can ship "None" as-is. Recommendation for later: keep "None" while the GitHub feature is off. When it's on, Settings shows "Only when you fetch SSH keys from GitHub", and the sidebar badge drops "offline" in favour of a neutral badge. See E-14.

## OQ-30 "Overwrite existing" in Advanced encrypt (AdvEncrypt.dc.html) vs D-013
D-013: never overwrite silently. Recommendation: keep the Advanced toggle (CLI parity: `-o` overwrites) but still write to a temp file and rename.
Never overwrite an input file (CLI rule), and show a one-line "N files will be replaced" confirmation before starting.

## OQ-31 [SEC] Clipboard auto-clear for *locked* text (EncryptText.dc.html)
The mockup clears the copied ciphertext after 45 s. Ciphertext isn't secret, and clearing it can break a paste into a slow chat client. Recommendation: no auto-clear
for armored ciphertext or public keys. Auto-clear only plaintext and secrets (DecryptText Copy). Drop the sentence from EncryptText, or change it to "Your original message isn't saved anywhere."

## OQ-32 Key rotation and "Re-lock files for new people" (AdvKey, AdvTools)
Not in the matrix. It's decrypt followed by encrypt for each file, streaming, with D-013 temp-and-rename. Questions: scope (M4 or later)? Keep the old `.age` until the new one is
verified? What happens to files the user can't decrypt? Recommendation: after M4, Advanced only. Write new files next to the old ones and delete old ones only on explicit confirmation (same rules as OQ-16).
Never delete the old key automatically (OQ-24).

## OQ-33 [SEC] QR scanning with a camera (DlgImport "Paper / QR", DlgQR "Scan it with AgeDesk on another device")
Scanning means webcam access in the webview (`getUserMedia`, a WebView2 permission prompt) and decoding frames that may contain a **secret key**.
Recommendation: M3 supports **typing** the paper key and **importing a QR image file**. Live camera scanning comes later, decoded in memory, never saved, with the camera released right away.
DlgQR copy becomes "Scan it with a phone or save it as a file" until then.

## Mockup errata (copy and behaviour, design/ left unchanged)

Fix these in the next mockup pass, or in the app copy if the mockup isn't updated. "V" = checked with the v1.4.0 CLI here.

| # | Artboard(s) | Mockup says | Problem | Recommended fix |
|---|---|---|---|---|
| E-01 | Keys, SharePub, DlgAddContact | "age1pq1qz7mrx4n0wd9k2hx6c8yv5lf3jt7… **1,950** more characters …u4ks0g8pv2ehk3d9"; "age1pq1x3kaj8w0p7v2…(**1,950** more characters)…n6dq4l7rtp" | A PQ recipient is **1959** chars (V). 51 shown + 1950 = 2001. 29 shown + 1950 = 1979 | Compute it: 1959 − shown (here **1,908** and **1,930**). Never hard-code (D-026) |
| E-02 | Inspect | Overhead **18.7 KB**, Header (3 PQ) **3.4 KB**, "about **1.1 KB** each" | V: 1627 B for one PQ recipient + 1557 B each → **4.7 KB**. Overhead for 2.39 MB = 16 + 37×16 = **608 B** | "Encryption overhead 0.6 KB", "Header 4.7 KB", "about 1.6 KB each" |
| E-03 | Inspect | "Hidden. age recipients are anonymous by design." | False for `ssh-*` and tag stanzas (4-byte tag, §9/§13) | Use this copy only for X25519/PQ/scrypt. For SSH/tag: "Linked to an SSH/hardware key (probably: Laptop SSH)" (OQ-06) |
| E-04 | EncryptText | "Armored · **612** characters" | V: the same 86-byte message with a passphrase gives **434** chars | Compute from the real output. Sample: ~430 |
| E-05 | Encrypt, DlgProgress | "**10** people can open these files", "for IT team (**10** people)" | IT team (8) already contains "Me (work key)" and "IT recovery key" (Contacts). After de-duplication (§3) it's **8**, and Nadia is blocked | Count unique recipient strings after de-dup: "8 keys can open these files" |
| E-06 | Decrypt | "It was locked for **3 people**" | The header lists stanzas, not people. One person can have several keys, and a plugin can emit several stanzas | "locked for **3 keys**" |
| E-07 | Decrypt, Unlock, Keys | "None of your **3** keys", "**3** keys in vault" | My keys lists **4** (Work, Old, YubiKey, Laptop SSH) | Derive every count from the vault index. Decide whether hardware stubs count (they live in the vault: yes) |
| E-08 | AdvEncrypt | `age \` … `-R C:\IT\team-recipients.txt \` … "The copied command has them in full." | POSIX `\` continuation with a Windows path. Doesn't work in cmd.exe or PowerShell. Each PQ key is 1959 chars: 5+ keys overflow cmd.exe's 8191-char limit | Shell-specific rendering (PowerShell backtick / cmd `^` / POSIX `\`). Over the limit, emit `-R recipients.txt` and offer to save that file (D-024) |
| E-09 | Errors | `failed to decrypt payload`, `header MAC mismatch`, `no age header found`, `recipient type: ssh-ed25519`, `write: no space left on device` | Not real age strings | Show the real text verbatim: `failed to decrypt and authenticate payload chunk, file may be corrupted or tampered with`, `bad header MAC`, `parsing age header: unexpected intro…`, `no identity matched any of the recipients` (+ stanza types), the actual OS error (D-027) |
| E-10 | Errors | "Not a locked file → **Open normally**" | Launches an arbitrary file with its default handler. A `.age` name may even loop back to AgeDesk | "Show in folder" |
| E-11 | PaperBackup | "Secret key… IN GROUPS OF FOUR" + "save the key line in a file named key.txt and run age -d -i key.txt" | `age` rejects a key with spaces. Grouped text can't be used as-is | Print the exact 77-char line on one line (fits A4 in mono), optionally the grouped form as a reading aid. Instruction: "type it without spaces". AgeDesk import strips spaces |
| E-12 | PaperBackup | "Shred old copies when you make a new key." | The old key is still needed for files locked to it (DlgDelete says so) | "Shred it only after this key is deleted from AgeDesk and no files need it." |
| E-13 | DlgPlugin, Settings, AdvTools | "Prompt from age-plugin-yubikey **v0.5.0**", "Found · v0.5.0" | The plugin protocol and `ClientUI` give only the plugin **name**. A version needs running the binary outside the protocol (OQ-14 trust) | Show name, path and SHA-256. Show the version only if AgeDesk decides to run `--version` after first-use approval (OQ-14) |
| E-14 | Settings, Sidebar, Main, EmptyHome | "never connects to the internet", "Network access: None", "offline" | Tools has an opt-in GitHub fetch | See OQ-29 |
| E-15 | Keys, DlgNewKey, Welcome | YubiKey 5C type "**Hardware**" | YubiKey keys are classic (`piv-p256`). D-016 needs "Hardware · classic" / "Hardware · PQ" | Badge "Hardware · classic" plus the mixing note. OQ-26 |
| E-16 | AdvTools | "recipients.txt that age -R **and SOPS** can read" | SOPS 3.13.3 takes recipients as a comma list (`--age`, `SOPS_AGE_RECIPIENTS`, `.sops.yaml`), not a file (V: `sops --help`) | "…that age -R can read. For SOPS, copy them as a comma-separated list." Add that copy button |
| E-17 | DlgNewKey | "Classic (X25519) … **Advanced.**" shown in the Simple dialog | The matrix puts classic generation in Advanced only (§5) | Hide the option in Simple. Show it in Advanced with the not-quantum-safe note |
| E-18 | DlgPlugin | Touch wait and PIN field at the same time. "Asked once per session. **3 tries left**". "Continue" | `ClientUI` calls are sequential (RequestValue, then WaitTimer after 5 s). Tries left and PIN caching aren't reported by the protocol, and each file starts a new plugin process | Two states: (1) PIN request showing the plugin's prompt text verbatim, (2) "Touch your YubiKey" with Cancel only. No invented claims (D-028) |
| E-19 | EmptyHome | "Only names and dates are kept, never contents." / "Until the team list is in, you can only lock files for yourself or with a passphrase." | Main also shows action and protection type (OQ-11). You can also paste a key or add one contact | "Only names, dates and how files were protected are kept, inside your vault." / "…lock files for yourself, with a passphrase, or for a key someone sent you." |
| E-20 | Decrypt | "Unpacked straight to disk. No plain copy was left in a temp folder." | Folder extraction must still follow D-013 (no files in place until the stream authenticates to EOF) | Keep the copy. Extract into a hidden staging folder **in the destination** and rename it at the end (D-023) |
| E-21 | DecryptText, EncryptText | Sample armor lines of 48 chars | The armor writer uses 64 columns and the strict reader rejects short inner lines (§12) | Sample data only. Use real `age -a` output in the next pass |
| E-22 | Backup, EncryptText | "river-lantern-copper-ankle-meadow-prism" (6), "maple-orbit-tunic-cobalt-ferry" (5) | The CLI generator uses BIP39 words (lantern, prism, tunic, cobalt, ferry aren't in it) and 10 words (OQ-10) | Use the word count picked in OQ-10, with BIP39 sample words |
| E-23 | VaultPass | "Different from your backup passphrase." at step 2. No generator | The backup passphrase is chosen at step 3. The sitemap planned a generator | Make it static guidance at step 2 and enforce it at step 3. Add a "New words" generator (OQ-10) |
| E-24 | Welcome | Link goes to `Backup.dc.html` | Skips step 2 (VaultPass) | Prototype link only. The app goes 1→2→3 |
| E-25 | SharePub vs Keys | "Save to Desktop" vs "Save as .txt" | Same action, two labels | "Save as .txt…" with the Desktop as the default folder |
| E-26 | SetupDone | Tip "choose **Lock with AgeDesk**". Button "**Open AgeDesk**" | The Explorer menu is "AgeDesk › Lock for…". The user is already in AgeDesk | Tip: "choose AgeDesk › Lock for IT team". Button: "Go to Home" |
| E-27 | canvas.json | 23 artboards. Note "Missing screens: app start, text, settings, first run, paper backup". Title "(Simple mode)" | 9 artboards are missing from the canvas. The note is out of date. Adv* screens are Advanced | Owner: add them to the canvas, remove the note, add an "Advanced" row |
| E-28 | DlgProgress | "contracts.tar.age 2.8 GB of 4.1 GB" plus a separate "contracts/ (38 files)" row | Encrypt shows contracts/ as 41.6 MB. The rows look like the same item twice | Sample data only. One row per output file |
| E-29 | Contacts | Group "Board · **1 classic** · 3" next to "Groups can't mix post-quantum and classic keys." | OQ-09 is resolved (D-018): mixed groups are blocked, so a group with 1 classic + 2 PQ members can't exist (§10 label rule) | Show Board as "Board · classic · 3" (all classic), or keep the PQ members and list the classic contact outside the group with a "needs a new key" note |
| E-30 | AdvTools, Settings | "SSH keys from GitHub… Fetch keys" card shown as available | OQ-15 is resolved: the GitHub fetch is deferred until after M4 (D-018) | Hide the card in M3/M4. When it ships, show it disabled until the network opt-in is on (OQ-29) |
| E-31 | Main, SetupDone | "Team list · IT team · **8 people**" | The IT team group holds 8 *keys*, and two of them are "Me (work key)" and "IT recovery key" (Contacts). That's 6 other people, not 8 | "IT team · 8 keys" (D-026) |
| E-32 | AdvKey | Work key "In groups: IT team, **Board**" | Board has a classic member (E-29). Putting your own PQ key in it makes the group mixed again (§10) | Derive this field from the real group membership. With E-29 fixed, the sample becomes "IT team" |
| E-33 | AdvEncrypt vs Contacts | The chip "Me" shows `age1pq1v8hd…0m2a` and the chip "Recovery" is an `ssh-ed25519` key | In Contacts, `age1pq1v8hd…0m2a` is the **IT recovery key** (PQ), and Me is `age1pq1qz7m…k3d9`. Both chips are also already inside team-recipients.txt (de-dup, §3) | Sample data only: Me = `age1pq1qz7m…k3d9`. Use an unnamed pasted `ssh-ed25519` key for the mixing example, and show a "Already in team-recipients.txt" note for duplicates |
| E-34 | PaperBackup vs DlgImport | "choose I already have a key backup, then **Scan or type a paper backup**" | The DlgImport tab is labelled "Paper / QR". Camera scanning is deferred (OQ-33) | "…then **Paper / QR** and type the key (or open a photo of the QR code)." |

---

# M2-B additions (keys, vault, recipients, plugins)

## OQ-34 Plugin PQ classification without running the plugin
`recipients` treats `yubikey`, `se`, `tpm` plugin recipients as classic (OQ-26) and every other plugin as "unknown"
(allowed in groups and selections, warned, library decides at encrypt time). Should unknown plugins instead be blocked from
PQ groups until a successful encryption has revealed their labels (AgeDesk could cache the label set per plugin)?
Recommendation: cache labels after the first successful wrap (M4), keep "warn, don't block" until then.

## OQ-35 SOPS and SSH recipients in the comma-list export (E-16)
`recipients.CommaList` omits `ssh-*` keys because their encoding contains spaces. Whether SOPS 3.13 accepts SSH
recipients in `--age` / `.sops.yaml` is **UNVERIFIED**. Recommendation: verify in the M2 interop tests; if supported, export them in `.sops.yaml` form instead.
**Result (M3-A, D-041): supported.** sops 3.13.3 accepts `ssh-ed25519`/`ssh-rsa` in `--age` comma lists and `.sops.yaml`,
mixed with PQ keys; `CommaList` now includes them (`test/interop/sops_test.go`).

## OQ-36 [SEC] Vault `.bak` purge semantics (D-031)
The `.bak` is replaced by the current vault after key deletion, passphrase change and history clearing, which means
those three operations have no "undo" on disk. Is that the desired trade-off (vs. keeping a true previous version)?
Recommendation: yes — "deleted means deleted" and an old passphrase must not keep working.

## OQ-37 SSH key backups aren't `age -i` files
An SSH backup is scrypt(PEM); `age -d -i backup.age` doesn't work for it (the CLI expects an identity list inside).
The paper/backup instructions must say "decrypt it first: `age -d backup.age > id_ed25519`". OK, or should SSH keys be excluded from "Back up" in Simple mode?

---

# M2-A additions (secure, crypt, pack, inspect, passgen)

## OQ-38 Decrypt output name when the input doesn't end in `.age`
`crypt.DecryptedName` strips `.age`; anything else gets `.decrypted` appended (`notes.txt` → `notes.txt.decrypted`). The CLI has
no default (needs `-o`). Alternatives: ask with a Save dialog every time, or use `name (decrypted).ext`. Recommendation: keep
`.decrypted` as the pre-filled name in the Save dialog.

## OQ-39 [SEC] Strength score thresholds (OQ-02 "zxcvbn score ≥ 3")
The built-in estimator scores in bits: 0 <25, 1 <40, 2 <55, **3 <70**, 4 ≥70. So "score ≥ 3" means ≥ 55 estimated bits
(≈ 5 random BIP39 words; a random 10-char alphanumeric password ≈ 59 bits). zxcvbn's own thresholds are much lower (score 3 ≈ 27–33 bits).
The estimator has only a small dictionary (BIP39 + ~150 common passwords), so for unknown words it assumes ~2.5 bits/letter
(pessimistic for random letters). Confirm the thresholds, or require generated passphrases only for the vault/backups.

## OQ-40 Detecting packed folders on decrypt
`pack.Detect` recognises tar (`ustar` magic) and zip (`PK\x03\x04`). Office files (.docx/.xlsx), .jar, .apk are also zip, and a
user can encrypt a plain .tar. Recommendation: offer "Extract folder" only when the encrypted name ends in `.tar.age`/`.zip.age`
**and** the content matches; otherwise just save the file. Zip inside **armored** files can't be extracted without a temp
file (no random access), so AgeDesk refuses (`ErrZipArmored`) — acceptable since folders are armored only in Advanced?

## OQ-41 Packing errors: skip or abort?
Unreadable files (permission denied) and files that change during packing currently **abort** the whole folder encryption
(partial output removed). `tar` would warn and continue. Recommendation: keep aborting in Simple mode (the user expects a
complete copy, especially before "delete original"); Advanced could offer "skip unreadable files".

## OQ-38 (process) Duplicate M2-B agent run
Two M2-B agents ran at the same time: an earlier `nohup`/`setsid` launch (PID 458982, still logging to `/tmp/agedesk-logs/m2b.log`) and the
`agedesk-m2b.service` unit. They overwrote each other's files in `internal/keys`. The `systemd-run` instance withdrew its own files, waited for the
earlier one to exit, and then verified its commits (d00c8c8, 56790de, b2e67c5, 57f504b). The same thing happened with M2-A (PID 458981).
D-020's statement that plain nohup/setsid children are killed is **not true** on this host. Lead: check `pgrep -f "^pi"` before you spawn agents.
M2-A side (`agedesk-m2a.service`): it restored the duplicate's `internal/secure` files that it had briefly overwritten (they were never committed), deleted its own
uncommitted files, waited for PID 458981 to exit, and then verified that agent's commits (8a0ca74, 220f19e, 1146ecd, a262b84, d58d122, 5cf4d4b):
vet (linux/windows/darwin), `-race` tests and the `AGEDESK_LARGE=1` 1 GiB test (peak HeapInuse 1.4 MiB) all pass. No code changes were needed.

## OQ-42 Wording for "corrupted" vs "truncated" (M2-C)
age reports a file cut off in the middle of a chunk exactly like a modified one ("failed to decrypt and authenticate
payload chunk" → `corrupted`); only cuts at a chunk boundary or inside the header become `truncated`. A truncated
download is the most common real cause. Recommendation: the `corrupted` message says "The file is damaged or incomplete
(for example an interrupted download or copy). Get a fresh copy from the sender."; `truncated` uses the same text.

## OQ-43 Files from a newer age format version (M2-C)
`age-encryption.org/v2` (CCTV `version_unsupported`) is reported as `not-age-file`, like the CLI ("unexpected intro").
Should AgeDesk detect the `age-encryption.org/` prefix with another version and say "made with a newer version of age
— update AgeDesk"? Recommendation: yes, a separate kind `unsupported-version` (small change in `crypt.Describe`), M3.

## OQ-44 Hardware tag recipients can't be decrypted in tests (M2-C)
`age1tag1`/`age1tagpq1` interop is tested for encryption and headers only (AgeDesk ↔ CLI, `age-inspect`, tag matching);
decryption needs a hardware plugin (yubikey/se/tpm). Recommendation: accept; add a manual test with a real YubiKey to
the release checklist.

---

# M3-A additions (app shell, Go ↔ UI API)

## OQ-45 [SEC] "Forgot it? Restore from your key backup" (Unlock)
Without the vault passphrase the vault can't be opened, so "restore" means: start a new vault and import the backup. The old vault
(and any key not in the backup) would be lost. Recommendation (M3-B): "Start over from a backup" moves the old data dir aside
(`AgeDesk.old-<date>`, never deleted automatically), runs Create with a new passphrase and imports the backup file. M3-A shows a
"coming soon" toast.

## OQ-46 "Continue without unlocking" on the Unlock screen
Not in the mockup. Encrypt to contacts/passphrase, Inspect, Contacts and Settings work while locked (sitemap §2), and the sidebar's
"Vault locked · Unlock" variant (D-022) is only reachable this way. Recommendation: keep it; designer to confirm wording/placement.

## OQ-47 [SEC] Which exports need the vault passphrase
Implemented (D-042): plain keys.txt, Add to SOPS, paper backup. Not required: the encrypted backup file (it requires a new strong
passphrase instead) and public-key copy/save/QR. Confirm, or also require it for the backup file.

## OQ-48 Secret shown as an image is not screen-reader accessible
The paper backup (and later Reveal, OQ-27) shows the secret key as a PNG so it never becomes DOM text/JS state. Screen readers can't
read it, and alt text mustn't contain it. Recommendation: accept; alt text says what it is and how many characters it has.

## OQ-49 Backup date and test result aren't stored
Home ("Backed up 12 Dec") and My keys ("Last backup: … Test passed.") need a date, kind (file/paper) and last test result; the vault only
keeps `backedUp` (bool). Recommendation: M3-B adds `backup: {time, kind, testedAt}` to the per-key vault metadata.

## OQ-50 Bengali translations
`bn.json` has every key with an empty value (English fallback). A translator is needed before Bengali can be offered in Settings.

## OQ-51 [SEC] Clipboard history keeps copied secrets
KDE Klipper / GNOME clipboard managers and Windows clipboard history (Win+V, cloud sync) store copies regardless of the 45 s clear. Windows
supports opt-out formats (`ExcludeClipboardContentFromMonitorProcessing`, `CanIncludeInClipboardHistory`=0, `CanUploadToCloudClipboard`=0),
which the Wails clipboard API can't set. Recommendation: M5 native Windows clipboard write with those formats; document the Linux limitation.

## OQ-52 Second-instance working directory
Wails' `SecondInstanceData.WorkingDirectory` is the executable's folder, not the caller's current directory, so relative paths passed to a
second `agedesk` launch resolve wrongly. File-manager integrations pass absolute paths. Recommendation: M5 CLI/launcher makes paths absolute
before handing them over.

## OQ-53 What counts as activity for auto-lock
Only input inside the AgeDesk window (pointer, keys, wheel, touch) restarts the countdown, throttled to one ping per 10 s; background work
(a long encryption) doesn't. Recommendation: M4 also touches the vault while a job that uses vault keys is running.

---

# M3-B additions (wizard, My keys, Contacts & groups, Settings)

## OQ-54 Explorer tip on SetupDone
The tip "right-click any file … AgeDesk › Lock for …" describes the M5 context menu, which doesn't exist yet. M3-B leaves the tip
out (D-044). Recommendation: show it again in M5 once the menu ships, worded per OS ("File Explorer" / "your file manager").

## OQ-55 [SEC] "I've printed it" is self-reported
A paper backup is recorded when the user presses "I've printed it"; there's no reliable print-success signal from the webview.
Recommendation: accept; "Test a backup" only works for files, so the Home reminder stays satisfied by the user's word.

## OQ-56 Removing a contact from a group isn't confirmed
It's not destructive (the contact stays, it can be re-added). Deleting a contact or a group is confirmed. Recommendation: keep.

## OQ-57 Start over moves only the vault files (narrower than OQ-45)
OQ-45 said "move the data dir aside". M3-B moves only `vault.age`, `.bak`, `index.json`, `ssh-*.age` into `old-vault-<date>/`
inside the data dir, keeping contacts, settings and plugin approvals (D-046). Recommendation: confirm — contacts are public data the
user would otherwise lose.

## OQ-58 [SEC] QR picture decoding: new dependency, phone photos untested
`gozxing` (Apache-2.0) decodes paper-backup QR pictures in Go (D-047). Generated/clean images decode; real phone photos of a printed
page haven't been tested, and the library's detector misreads some large codes. Alternatives: no picture import (typing only), or a
different decoder. Recommendation: keep, and add "photo of printed paper backup" to the M5 manual test list.

## OQ-59 [SEC] Skipping the backup check after the words were cleared
After "Save backup file", the generated words are cleared from the screen and the check asks the user to type what they wrote
down. "Skip the check" leaves a backup whose passphrase the user may not have recorded. Recommendation: keep (it nudges writing the
words down); optionally show the key as "Backed up · not tested" more prominently on Home in M4.

## OQ-60 "Me" rows for every own key
All contacts lists a "Me (<key>)" row for each own key not yet in Contacts, including classic, SSH and hardware keys. Recommendation:
keep (include myself must work for classic groups too); revisit once "retired" keys exist (OQ-24).

## OQ-61 Wails dev window and allowed hosts
During `wails dev` the log showed `Dev server request rejected: Host "wails.localhost:34115" is not an allowed host`; the smoke test
was driven through the browser URL instead. Recommendation: check the dev window on the next `make dev` and, if needed, document
`WAILS_DEV_ALLOWED_HOSTS=wails.localhost:34115` in the Makefile (dev only; production uses the embedded asset server).

---

# M4-A additions (encrypt services and screens)

## OQ-62 [SEC] File passphrases can't be zeroed
`age.NewScryptRecipient` takes a Go `string`, so the file passphrase (and the pre-filled generated words) stay in memory until GC, on the
Go side, and in the JS variable until the job's dialog is closed. Vault/backup passphrases stay `[]byte`. Recommendation: accept (same as
the CLI); the UI forgets the passphrase when the job dialog closes and when the mode changes.

## OQ-63 Weak file passphrases in Simple mode
Simple mode refuses a passphrase below the policy score (≥ 3, ≈ 55 bits). The CLI accepts anything. Recommendation: keep in Simple (the
generator is one click away), warn only in Advanced.

## OQ-64 "Show in folder" after locking
The result list shows the output names but has no "Show in folder" button: opening a file manager needs a per-OS call (xdg-open /
explorer /select / open -R) that belongs with the M5 OS integration. Recommendation: add it in M5 together with E-10's "Show in folder".

## OQ-65 Plugin prompts while locking
Plugin recipients are trusted-checked and encrypted through the shared prompt bridge, but the PIN/touch dialogs (DlgPlugin) are M4-B, so a
plugin recipient that asks for input during a job will wait until M4-B ships (Cancel releases it). Tag recipients (age1tag1…) need no
plugin binary and work now. Recommendation: confirm the M4-B scope.

## OQ-66 Packing aborts instead of skipping unreadable files
Unchanged from OQ-41: an unreadable file inside a folder fails that folder's item (the job continues with the other items) and, with
"delete originals", the folder is never deleted. Advanced "skip unreadable files" is still open.

## OQ-67 Deleting a folder original
"Delete originals after checking the locked copy" also removes whole folders (`RemoveAll`) once the `.tar.age` has been fully verified.
Recommendation: keep, with the explicit confirmation dialog ("N originals will be deleted"). Alternative: files only.

## OQ-68 Recipients files in the Advanced picker become single key chips
"+ Add file (-R)" reads the keys of the file and adds each as a pasted-key chip (a 60-key file gives 60 chips) instead of one "file"
chip. Recommendation: acceptable for M4-A; a grouped chip is a later polish.

---

# M4-B additions (decrypt, inspect, plugin dialogs, tools)

## OQ-69 Extracted folder = the archive's one top-level folder (StripRoot)
`pack` extracts into `destDir/<name>/` and keeps the archive's own top-level folder inside, so `contracts.tar.age` would unpack to
`contracts/contracts/…`. Decrypt now strips a single top-level folder (new opt-in `ExtractOptions.StripRoot`); an archive with several top-level
entries is extracted as is. Recommendation: keep (matches what people expect from "Extract here" in a file manager).

## OQ-70 Decrypt works with the vault locked
A passphrase file needs no key, so the Decrypt route no longer forces the Unlock screen. Key files show a banner with "Unlock vault". The
paths are kept across the Unlock screen, but after unlocking the user lands on Home and opens Decrypt again. Recommendation: accept; later,
return to the page that asked for the unlock.

## OQ-71 Wrong passphrase is a per-file result
Go can't tell that a passphrase is wrong without spending the scrypt time, so the check happens in the job: the file fails with
`wrong-passphrase` and the UI reopens the passphrase dialog for those files only (one retry costs one more scrypt run, work factor ≤ 22).
Recommendation: accept; a separate "check passphrase" call would pay the same cost twice.

## OQ-72 Previews and decrypted text live in JS memory
Preview text/images and the decrypted text message are plain JS strings in the webview until Hide, navigation, vault lock (and 2 minutes for text).
They can't be zeroed. This is the OQ-18 B trade-off (caps 1 MiB text / 10 MiB image, allow-list of types, opt-in per file). Recommendation: accept.

## OQ-73 Plugin keys that aren't approved are skipped on decrypt
Instead of running an unapproved binary, `Decrypt` leaves that key out and, if nothing else matches, returns `plugin-not-trusted` (with the SHA-256) so the
UI can open the approval dialog. A trusted plugin may still prompt (PIN, touch) through DlgPlugin. Only `trust.Require` stands between a PATH
binary and execution, as in encrypt. Recommendation: confirm.

## OQ-74 "Open folder" / "Show in folder" after unlocking
Still M5 with OQ-64 (needs a per-OS call). The result card shows where the file or folder is. Recommendation: add in M5-A/B.

## OQ-75 Preview of passphrase files asks for the passphrase twice
Preview and Unlock each run scrypt; the page keeps the passphrase it was given until the files are done, so the user types it once per screen visit.
Recommendation: accept.

## OQ-76 Decrypting a file twice names the second copy "(2)"
Unlocking a file whose output already exists never replaces it (Advanced can ask to overwrite, with a confirmation). Recommendation: keep.

## OQ-77 Plugin keys in CLI mode
`agedesk encrypt/decrypt` refuse plugin recipients and skip plugin keys in the vault: the trust approval (D-010) and the PIN/touch prompts live in the GUI. A terminal
version (approve by hash on the TTY, prompts on the TTY) is possible but is new security surface. Recommendation: not in v0.1; use the app or `age` with the plugin.

## OQ-78 appimagetool is not installed here; AppImage not built
`make package-linux` produced the `.deb` and an AppDir, but no `.AppImage`: `appimagetool` isn't on this machine and there is no sudo; fetching its release binary from
GitHub without a checksum to compare against was judged not acceptable unattended. Owner: install it (or approve a pinned download with SHA-256 in CI, which M5-B does anyway)
and run `make package-linux`; set `PACKAGES_REQUIRED=1` in CI. Also decide whether an AppImage that needs the host's webkit2gtk-4.1 is acceptable (D-060). Recommendation: yes, with the
.deb as the main Linux download.

## OQ-79 Linux file-manager entries are per-user for Nautilus
Nautilus has no system-wide scripts folder, so "Encrypt with AgeDesk" appears only after `install-user.sh` (also shipped in `/usr/share/agedesk/integration/`). Dolphin entries are
system-wide through the .deb. A native Nautilus extension (Python or C) would avoid the Scripts submenu but needs `python3-nautilus`. Recommendation: scripts are enough for v0.1.

## OQ-80 `--decrypt` / `--encrypt` on a folder or mixed selection
`--encrypt` sends everything (folders included) to Encrypt; `--decrypt` sends everything to Decrypt, where a non-age file shows the normal "not an age file" result. Nothing is
filtered by extension. Recommendation: keep.

## OQ-81 "Open folder" / "Show in folder" (OQ-64, OQ-74) not done in M5-A
Left for M5-B with the Windows `explorer /select` call so both OSes land together (Linux: `xdg-open` on the folder; the FileManager1 DBus call to select a file isn't universal).

## OQ-82 Nothing in M5-B has run on Windows or on GitHub
The installer (`makensis` not installed here: the .nsi has **never been compiled** locally; CI's "Windows cross-build" step is its first compile), the registry entries, the
`windows-2022` CI job, `release.yml` and `actionlint` (not installed; `go run` of it from the network was refused by the sandbox) are unverified. YAML parses; shell scripts pass `sh -n`.
Owner: push to a GitHub remote and fix whatever the first CI run reports; then `docs/MANUAL-TESTS.md`. Recommendation: do that before M6.

## OQ-83 AppImage built only in CI
`release.yml` downloads `appimagetool` 1.9.1 (sha256 pinned, verified against the GitHub asset digest by downloading it here; I did not run it locally). OQ-78 stays open for local builds.

## OQ-84 Windows 11 compact context menu and PATH checkbox
Entries are under "Show more options" on Windows 11 (a modern menu needs a packaged COM `IExplorerCommand`); the PATH checkbox from D-059 is not done (D-062). Recommendation: accept both for v0.1.

## OQ-85 "Show in folder" (OQ-81) still not done
Left out of M5-B to keep scope to the roadmap steps 1-7. Recommendation: do it in M6-B with the UI fixes (`explorer /select,<path>` on Windows, `xdg-open <dir>` on Linux).

## OQ-86 CI actions and `age` checksum trust
Actions pinned by SHA from upstream tags (D-064); age v1.4.0's sha256 is trust-on-first-use because upstream publishes no checksums. Recommendation: accept; add Dependabot for actions after the repo exists.

## OQ-87 Lock on OS screen-lock / suspend events (F-04)
Only the wall-clock check is in. Windows (`WM_POWERBROADCAST`, `WTS_SESSION_LOCK`) and Linux (logind `PrepareForSleep`/`Lock` over D-Bus) hooks were not written because neither can be tested here. Recommendation: do it after the first Windows test; accept for v0.1 (SECURITY.md says so).

## OQ-88 Zip-bomb opt-in and unpacked size in the plan (F-05)
A legitimate zip above 200:1 and 64 MiB unpacked (e.g. a huge sparse log) is refused with "archive too large" and no way around it. Recommendation: accept for v0.1; add an Advanced "allow highly compressed archives" switch (`ExtractOptions.MaxRatio = -1` already exists) and show `ListZip`'s unpacked size on the Decrypt plan later.

## OQ-89 Tell the user when `index.json` was repaired (F-06)
`Vault.Unlock` silently rewrites a tampered index. A visible notice ("your public-key list had an unexpected entry and was repaired") and a short-ID display of "me" on Encrypt while locked need UI strings and a design. Recommendation: after v0.1.

## OQ-90 Warning for secret files on FAT/exFAT (F-09, OQ-07)
`secure.SupportsOwnerOnly` still has no caller. Recommendation: before exporting keys.txt/backup to a removable drive, call it and show a confirm dialog; v0.1.1.

## OQ-91 `govulncheck` was not re-run after the toolchain bump
No network/tool available in the M6-B session. Owner: run `make vulncheck` once (and let CI do it); expect no stdlib findings with go1.26.12, but a newer patch may exist by release day: bump `toolchain` then.
