# AgeDesk command-line mode

The same program, no window: `agedesk <command>` (Linux, macOS-style builds) or `agedesk-cli.exe <command>` (Windows, D-059).
On Windows the installer puts `agedesk-cli.exe` next to `agedesk.exe` but does not change PATH; see `docs/WINDOWS.md` for the one-line command (D-062).
Files are compatible with the official `age` v1.4.0 in both directions (tested for post-quantum, X25519, SSH, passphrase and armor).

```
agedesk encrypt [-r KEY]... [-R FILE]... [-i IDFILE]... [--vault] [-p] [-a] [-o OUT] [--force] [INPUT]
agedesk decrypt [-i IDFILE]... [--vault] [-o OUT] [--force] [INPUT]
agedesk inspect [--json] [INPUT]
agedesk keygen  [--pq=false] [-o FILE] [--force]
agedesk keygen  -y IDFILE            # print the public key(s) of an identity file
agedesk --help | --version
```

| Flag | Meaning |
|---|---|
| `-r KEY` | encrypt to a public key (`age1pq1…`, `age1…`, `ssh-ed25519 …`, `ssh-rsa …`, hardware `age1tag…`); repeatable |
| `-R FILE` | recipients file (one key per line, `#` comments); unusable lines are reported and skipped |
| `-i IDFILE` | identity file: `keys.txt`, an SSH private key, or a passphrase-protected identity file. `encrypt` uses its public key, `decrypt` its secret |
| `--vault` | `encrypt`: also to the public keys of your AgeDesk vault (no passphrase needed). `decrypt`: asks the **vault passphrase** on the terminal, uses the vault's keys, locks again |
| `--vault-dir DIR` | vault folder (default `~/.config/AgeDesk`, or `$AGEDESK_DATA_DIR`) |
| `-p` | passphrase encryption (asked twice); can't be combined with keys |
| `-a` | ASCII armor |
| `-o OUT` | write atomically; refuses to replace a file unless `--force`. Decrypted output is owner-only (0600) |
| `--json` | `inspect`: exactly the `age-inspect --json` output |
| `--pq=false` | `keygen`: classic X25519 instead of post-quantum |

Behaviour worth knowing
- No `INPUT` or `-` = stdin; no `-o` = stdout. Writing binary ciphertext to a terminal is refused (use `-a` or `-o`).
- **Passphrases are asked on the terminal only** (`/dev/tty`, `CONIN$`), with no echo. They are never taken from arguments, stdin or environment variables. With no terminal
  (cron, a CI job) the command fails with exit code 1 and says so. To script, use key files.
- Mixing rule as in the app: post-quantum and classic keys can't share a file (exit 2). Plugin keys aren't supported here (use the app).
- Decrypting to stdout streams like `age`: damage is only found at the end (exit 4), so the plaintext already printed isn't trustworthy. `-o` writes nothing unless the whole file verified.
- Folders aren't packed: `tar -c dir | agedesk encrypt -r KEY -o dir.tar.age`, or use the app.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | success |
| 1 | other failure (I/O, no terminal for a passphrase, plugin, unknown) |
| 2 | usage: unknown flag or command, bad key, no recipients, passphrase mismatch, the mixing rule |
| 3 | no matching key, wrong passphrase, passphrase needed, or no key given (`-i` / `--vault`) |
| 4 | not an age file, damaged, truncated, header changed, unsupported version |
| 5 | output already exists (add `--force`) or would overwrite the input |
| 6 | vault missing, locked, or wrong vault passphrase |
| 130 | interrupted (Ctrl-C) |

## Open the app on a page

`agedesk --encrypt <paths…>` and `agedesk --decrypt <paths…>` start the window (or forward to a running one) on the Encrypt / Decrypt page with the files queued.
`agedesk file.age` opens Decrypt, other files open Encrypt. The Linux file-manager entries (`build/linux/`) are built on these.
