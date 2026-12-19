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
