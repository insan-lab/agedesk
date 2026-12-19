# Manual test checklist (owner, before v0.1.0)

Nothing below could be run by the build agents (no Windows, no hardware). Tick, note date + OS build + result. Artefacts: the CI/release run's `windows` and `linux` downloads; verify `SHA256SUMS` first.

## A. Windows 10/11 (clean user account, **not** an administrator)
- [ ] `sha256sum -c SHA256SUMS` (or `Get-FileHash`) matches for the installer and zip.
- [ ] Run `…-setup.exe`: **no UAC prompt**; SmartScreen warns if unsigned (expected, docs/SIGNING.md); installs to `%LOCALAPPDATA%\Programs\AgeDesk`; Start menu entry exists; no desktop icon.
- [ ] If WebView2 is missing (fresh Windows 10 VM): the installer shows the WebView2 note; after installing the standalone runtime offline, AgeDesk starts.
- [ ] First run wizard completes; data appears in `%AppData%\AgeDesk`.
- [ ] Right-click a file → (Win 11: *Show more options*) **Encrypt with AgeDesk** opens the Encrypt page with the file queued. Same for a folder. Select 3 files → all 3 queued in one window.
- [ ] Right-click a `.age` file → **Decrypt with AgeDesk** opens Decrypt. Double-click a `.age` file opens Decrypt (association; Settings → Default apps shows AgeDesk). A file with another default app keeps it.
- [ ] A path with spaces, non-ASCII (e.g. `বাংলা`) and `&` characters works in every entry above. A path > 260 characters, and a file on a network share / USB stick.
- [ ] Owner-only files: `icacls "%AppData%\AgeDesk"` and the vault file, a `.bak`, a backup export and a decrypted output file: only the current user note the exact ACL (SYSTEM/Administrators entries are fine). Compare with Linux `0600`.
- [ ] `agedesk-cli.exe encrypt -p` / `decrypt` from `cmd.exe` and PowerShell: passphrase prompt works (`CONIN$`), `> out.age` and `| agedesk-cli.exe decrypt` pipes work, exit codes as in docs/CLI.md; PowerShell 5.1 redirection (UTF-16) is documented, not silently corrupting.
- [ ] Plugin consoles (OQ-13, docs/WINDOWS.md): with `age-plugin-yubikey` (or the test fake plugin) on PATH, encrypt + decrypt: note whether a console window flashes/stays; Cancel during the touch wait returns the UI to normal; no PIN appears in any console.
- [ ] Portable zip: unzip somewhere writable, run `agedesk.exe` without installing: works, shares `%AppData%\AgeDesk`.
- [ ] Uninstall (Settings → Apps, and `uninstall.exe /S`): files, Start menu entry, context menu entries and association are gone (`reg query HKCU\Software\Classes\.age`), **`%AppData%\AgeDesk` is still there** with keys intact, and the dialog offering to open it appears (not in `/S` mode). Reinstall: keys still work.
- [ ] Single instance: start AgeDesk twice, second window forwards to the first.
- [ ] High-DPI (150 %/200 %), dark mode, Narrator reads the main screens.

## B. Linux (Debian/Ubuntu + the AppImage)
- [ ] `.deb` installs; Encrypt/Decrypt entries in Nautilus (after `install-user.sh`) and Dolphin; `.age` opens AgeDesk; icon and MIME type correct.
- [ ] AppImage starts on a machine with `libwebkit2gtk-4.1` and shows AppRun's message on one without.

## C. YubiKey (OQ-44) with `age-plugin-yubikey`
- [ ] Add a YubiKey recipient by `age1yubikey1…`, encrypt a file, decrypt: PIN dialog appears in AgeDesk, touch prompt appears, wrong PIN / no touch / unplug mid-way give the documented error and don't hang the UI. First-use trust prompt for the plugin appears once and survives a restart; replacing the plugin binary re-prompts.
- [ ] Windows and Linux both.

## D. Phone QR scanning (public key QR, OQ-20-ish)
- [ ] Show a public-key QR from the app; scan with iOS Camera, Android Camera and one scanner app: the text decodes to exactly the `age1…` string (and for PQ keys, the long `age1pq1…` string still scans: note the minimum screen size / brightness needed).
- [ ] Scan a QR printed on paper (backup page) with the app's scan/import path if present.

## E. FAT / exFAT / network drives
- [ ] Write an encrypted file to FAT32 and exFAT USB sticks (no permissions, 4 GiB limit on FAT32, case-insensitive names): the app warns that owner-only protection isn't available, large files give a clear error instead of a corrupt partial file, and no temp file is left behind after a failure.
- [ ] Same on an SMB share and on a cloud-synced folder (OneDrive/Dropbox): atomic rename works or the error is clear.
- [ ] Vault on a FAT drive (`--vault-dir` / custom location): refuses or warns.

## G. Added in M6-B (security fixes)
- [ ] Suspend: unlock the vault, set auto-lock to 1 minute, wait 10 s, suspend the computer for > 2 minutes, resume: AgeDesk shows the Unlock screen within ~5 s (Windows and Linux). (F-04)
- [ ] Kill test: start decrypting a large `.age` file, `kill -9` AgeDesk (Task Manager → End task on Windows), look in the destination folder for a hidden `.agedesk-tmp-*` file, start AgeDesk again: it is gone. (F-03)
- [ ] `kill -TERM` (Linux) while a job runs: the process exits within ~1 s and leaves no `.agedesk-tmp-*` file. (F-03)
- [ ] Encrypt a folder that contains a symlink with "delete original": the copy is made, the folder stays, and the result shows "Some items … were not locked". (F-07)
- [ ] Decrypt a zip you made with a huge empty file (`head -c 300M /dev/zero > z; zip z.zip z`, lock it): refused with "unpacked folder would be larger than AgeDesk allows". (F-05)
- [ ] `make vulncheck` with network access reports no vulnerabilities. (F-01, OQ-91)
