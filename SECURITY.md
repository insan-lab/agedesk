# Security policy

AgeDesk is an offline desktop and command-line front end for [age](https://age-encryption.org) file encryption. It makes no network
connections of its own: no updates, no telemetry, no key servers. This document says what it protects, what it does not, and how to report
a problem. The detailed audit is in `docs/SECURITY-REVIEW.md`.

## Reporting a vulnerability

**Contact: `<OWNER: add a security contact address or a private GitHub security-advisory link here before publishing>`**

Please do not open a public issue for a vulnerability. Send a description, the version (`agedesk --version`), your OS, and steps to reproduce.
Never attach real keys or passphrases. This project is run by volunteers: expect an acknowledgement within about a week; there is no bug bounty.

## Supported versions

| Version | Supported |
|---|---|
| 0.1.x | yes (latest release only) |
| anything older / development builds | no |

Security fixes are released as a new patch version. Only the newest release is supported; there are no back-ports.

## Cryptography and provenance

- All encryption is done by the official Go library **`filippo.io/age` v1.4.0** (`age` format v1, post-quantum recipients `age1pq1…`, X25519, SSH
  ed25519/RSA, scrypt passphrases, plugins). AgeDesk implements no cryptography of its own.
- Files are interoperable with the official `age` v1.4.0 command line in both directions; this is tested on every build (`make test-interop`, the C2SP
  CCTV vectors and negative tests).
- New keys are post-quantum (hybrid ML-KEM-768 + X25519) by default, to resist "harvest now, decrypt later". Classic X25519 and SSH recipients are still
  accepted (default policy `allow-insecure`; the Simple screens ask for confirmation, and a file can never mix the two kinds, as age requires).
- The key vault is itself an age file encrypted to your **vault passphrase** (scrypt). Anyone who learns that passphrase and gets the vault file has all your keys.
- Releases are built reproducibly (`docs/REPRODUCIBLE.md`), listed in `SHA256SUMS`, and (once the owner has a certificate) Authenticode-signed on Windows (`docs/SIGNING.md`).
  Check the checksum before installing.

## What AgeDesk protects against

- **Stolen or copied files.** Encrypted files, backups and the vault are useless without the right key or passphrase. Output files are owner-only (0600 / a protected ACL) by default for secrets.
- **A lost or stolen laptop with a locked vault** (screen locked or AgeDesk locked, disk not otherwise unlocked): keys stay encrypted. The vault locks itself after an idle time
  (default 10 minutes), also after the computer was suspended (checked on the wall clock), and when the app closes.
- **Quantum "harvest now, decrypt later"**, for files locked with the default post-quantum keys.
- **Mistakes**: nothing is overwritten without asking, partial output is removed on failure or cancel, "delete original" only happens after the copy was fully decrypted and checked
  and never if anything in the folder was not locked, unsafe archive paths (`..`, links, devices) are refused, and hostile archives are capped (entry count, size, free disk space, compression ratio).
- **Leaks through the app itself**: secret keys never reach the user-interface layer as text, nothing secret is written to logs, passphrases are never taken from command-line arguments or environment variables,
  and the clipboard is cleared 30-60 seconds after copying a secret, only if it still holds that secret.
- **Malicious plugins**: a plugin runs only after you approve that exact file (path + SHA-256), again if it changes, and never while only inspecting a file.

## What AgeDesk does NOT protect against

- **Malware or an attacker on your unlocked computer**: it can read keys from memory, the screen, or files you decrypt. Keyloggers see your passphrase.
- **A compromised operating system, firmware, or another user with administrator rights.**
- **A weak vault passphrase.** AgeDesk checks length and shows a meter, but cannot make a guessable phrase safe.
- **Screen capture, shoulder surfing and photographs** of text, QR codes and paper backups.
- **Swap, hibernation files and crash dumps.** Secrets are zeroed from memory on a best-effort basis (Go strings and the age library keep some copies), and core dumps are disabled on Linux/macOS builds, but the OS may still page memory to disk. Use full-disk encryption.
- **SSD remnants and backups of the drive.** "Delete original" is an ordinary delete, not a secure wipe. The decrypted copies you create are ordinary files.
- **Clipboard history tools** (KDE Klipper, Windows Win+V, cloud clipboards) keep their own copy, out of AgeDesk's reach. Do not copy secrets with those enabled.
- **Tampering with AgeDesk's own data folder** (see below) by someone who can already write to your account.
- **Metadata**: age files reveal their size, the recipient types and (for hardware or SSH keys) a key tag. File names are not hidden unless you pack a folder.

## Known limits and accepted risks (v0.1.0)

- **Plain-JSON stores are only protected by OS permissions.** `index.json` (your public keys), `contacts.json`, `plugin-trust.json` and `settings.json` are not signed. Someone who can write
  your data folder once (a synced folder, a shared account, an unattended laptop) could add their key to a contact, pre-approve a plugin binary or change the post-quantum policy.
  Mitigation: while the vault is unlocked, "Include myself" uses the keys inside the encrypted vault, not `index.json`, and unlocking rewrites a tampered index. Contacts, trust and settings are
  not covered. Keep your data folder private and check the short IDs of recipients you rely on.
- **Lock on screen-lock is not implemented.** The vault locks on idle, on app exit, and (within a few seconds) after resuming from suspend. It does not react to the OS lock screen itself. Lock AgeDesk manually when you leave.
- **Secret files on FAT/exFAT drives** (USB sticks) cannot be made owner-only; the operating system makes them readable by anyone who plugs the drive in, and AgeDesk does not yet warn about it. Export key backups
  (which are passphrase-protected) rather than plain key files to such drives.
- **Plugins** run with your full user rights. An approved plugin can show text in AgeDesk's own prompt dialogs, including something that looks like "enter your vault passphrase". The dialog names the plugin; only enter a PIN or touch the key when you expect to. There is a small window between the hash check and the plugin starting (a program swapped in that instant by something already running as you).
  On Windows a plugin may flash a console window (D-063).
- **Preview** hands decrypted PNG/JPEG/GIF/WebP images (never SVG or PDF) to the system web view's image decoders, when you ask for it per file.
- **Go standard library.** Release builds use Go 1.26.12 (`go.mod`). CI runs `govulncheck`; a reachable vulnerability fails the build.
- **Windows crash dumps** are not disabled by AgeDesk; use Windows Error Reporting settings if that matters to you.
- Not yet verified on a real Windows machine or with real hardware keys at the time of writing: see `docs/MANUAL-TESTS.md`.

## Plugin trust

`age-plugin-*` programs (YubiKey, TPM, Secure Enclave, …) are found on your PATH. AgeDesk shows the plugin name, path and SHA-256 and asks before first use; the approval is stored by path and hash, so a replaced
binary asks again. Plugins are never started by Inspect, and the command-line mode refuses plugin keys. Install plugins only from sources you trust, from your own account's folders.

## Reporting scope

In scope: the AgeDesk source in this repository and its release artefacts. Out of scope: vulnerabilities in `age`, Wails, WebKitGTK, WebView2 or the OS (please report those upstream; tell us too so we can bump the dependency).
