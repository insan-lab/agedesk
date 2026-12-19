# Sub-agent M2-B: keys, vault, recipients, plugins
Read `docs/tasks/M2-common.md` first. You own: `internal/keys`, `internal/vault`,
`internal/recipients`, `internal/plugins`. You may import `internal/secure` (agent M2-A writes it
in parallel; if not yet committed, code against the contract and poll/wait — do not write it yourself).

1. `internal/keys`: generate PQ hybrid (default) and X25519 identities; parse identities from
   text / keys.txt (multi, comments), passphrase-encrypted identity files, SSH private keys
   (ed25519 / RSA, incl. passphrase-protected; PEM needs .pub per OQ-03), plugin identities.
   Key metadata: label, created, type badge (PQ/X25519/SSH/Plugin/Tag), short ID per OQ-12
   (plus OpenSSH SHA256 fingerprint for SSH). Public key derivation. Export: recipient string,
   passphrase-encrypted backup (age scrypt), plain keys.txt formatting, SOPS path resolution +
   append-only write per OQ-08 (honour SOPS_AGE_KEY_FILE; Windows %AppData%\sops\age\keys.txt).
   Backup check: decrypt a test blob with a backup file + passphrase.
2. `internal/vault`: per OQ-01 recommendation (read it carefully): one app-managed, always
   passphrase-encrypted store holding all identities + metadata, plus public index (public keys
   + short IDs only). Unlock/Lock, auto-lock timer (default 10 min idle, Touch() to reset),
   zero secrets on lock. Atomic save with one `.bak`. Change passphrase. Backed-up flag per key.
   Data dir: os.UserConfigDir()/AgeDesk. Recent-activity history per OQ-11 (stored inside the
   encrypted vault, clearable, can be disabled).
3. `internal/recipients`: parse/validate recipients (age1pq1, age1, ssh-ed25519, ssh-rsa,
   age1tag1/age1tagpq1, plugin age1<name>1…), recipients-file import (comments; note CLI quirks:
   BOM, uppercase — accept leniently but export strictly), Contacts + Groups store (non-secret
   but saved atomically in data dir), group export as standard recipients file, mixing-rule
   classification per recipient (PQ / classic / passphrase / unknown-plugin) and group
   validation (block mixed groups, OQ-09). "Include myself" helper.
4. `internal/plugins`: discover `age-plugin-*` on PATH (Windows .exe), list with full path +
   SHA-256, trust store (first-use confirmation, re-prompt on hash change, OQ-14). A
   `plugin.ClientUI` bridge: interface the GUI implements (DisplayMessage, RequestValue
   secret/public, Confirm, WaitTimer) with channels/callbacks so Wails can answer later.
   Ensure AGEDEBUG is unset at process start (D-010) — provide `plugins.SanitizeEnv()`.
   Test with a fake plugin binary built in the test (see how M1 tested in docs/DECISIONS.md).
