# AgeDesk — age Feature Matrix (M1 Discovery)

Status: **M1 deliverable, for owner review.** No application code has been written.

## 0. Source of truth

| Item | Value |
|---|---|
| Upstream | `https://github.com/FiloSottile/age`, cloned to `/tmp/age-src` |
| Release tag | **v1.4.0** (latest tag; newer than v1.3.2, v1.3.1, v1.3.0, v1.2.1, v1.2.0) |
| Commit | `27282b6f4feedd127d810e21e119d1ca61fcbadb` (2026-12-01 "all: protect cmd/age test scripts from autocrlf") |
| `go.mod` | `go 1.25.0`, `toolchain go1.27.0`. Deps: `filippo.io/edwards25519 v1.2.0`, `filippo.io/hpke v0.4.0`, `filippo.io/nistec v0.0.4`, `golang.org/x/crypto v0.55.0`, `golang.org/x/sys v0.47.0`, `golang.org/x/term v0.45.0`. Test-only: `c2sp.org/CCTV/age` (the official test vectors). |
| Local Go | 1.24.4. **It cannot build age v1.4.0 with `GOTOOLCHAIN=local`.** Verified: `go: go.mod requires go >= 1.25.0 (running go 1.24.4; GOTOOLCHAIN=local)`. With the default `GOTOOLCHAIN=auto`, Go downloads a newer toolchain automatically. See D-005. |
| Installed CLI | `/usr/local/bin/{age,age-keygen,age-inspect,age-plugin-batchpass,age-plugin-pq,age-plugin-tag,age-plugin-tagpq}`, all report `v1.4.0` |
| Rebuilt from source | `/tmp/age-bin/` (`go build ./cmd/... ./extra/...`), plus a test-only `age-plugin-uitest` used to exercise `plugin.ClientUI` |
| Scratch evidence | `/tmp/m1/` (CLI experiments), `/tmp/m1/probe/` (Go API probes, `replace filippo.io/age => /tmp/age-src`) |

Legend for **GUI placement**:
- **Simple**: visible in the default Simple mode.
- **Advanced**: visible only when the Advanced toggle is on.
- **CLI-mode only**: only in the `agedesk` command-line mode.
- **Omitted**: not exposed anywhere. A reason is always given.
- "internal": used by the backend but not shown to the user as a control.

How things were checked:
- **V** = verified against the v1.4.0 CLI or library in `/tmp/m1`.
- **S** = read from the source only.
- **UNVERIFIED** = could not be tested here.

---

## 1. What's new since v1.2 (summary)

| Version | Change | AgeDesk impact |
|---|---|---|
| v1.2.0 | `plugin` package gains a plugin **client** (`plugin.Recipient`/`plugin.Identity`), and the `RecipientWithLabels` interface is added | Hardware/plugin keys can be driven from Go. Labels are how the mixing rule is enforced. |
| v1.2.1 | Security fix GHSA-32gq-x56h-299c: plugin names are now restricted to `[A-Za-z0-9+-._]` | Plugin names must be validated before display/exec (the library already does this). |
| v1.3.0 | Native **PQ hybrid** keys (`age1pq1…` / `AGE-SECRET-KEY-PQ-1…`, stanza `mlkem768x25519`). New APIs `DecryptReaderAt` (seekable), `EncryptReader`, `ExtractHeader`/`DecryptHeader`/`NewInjectedFileKeyIdentity`. New `age-inspect` (incl. `--json`). Native `age1tag1…`/`age1tagpq1…` (`tag` pkg). `age-plugin-batchpass`. Plugin framework plus `NewTerminalUI`. Native identities are tried first. Decrypting binary output to a terminal is refused. Armor allows leading whitespace and rejects empty lines. | Core of the PQ-default design. Inspect screen. Hardware recipients without a plugin. |
| v1.3.1 | Version injection fix only | none |
| v1.3.2 | Hardening: header > 2 MiB or > 1024 stanzas is rejected. Malformed SSH keys in recipients files are rejected. Non-UTF-8 output to a TTY is refused. Release archives include `age-plugin-pq/tag/tagpq`. Output file is created only after payload authentication. Caller identity order is not mutated. | Limits for validation and error messages |
| **v1.4.0** | **`age-keygen` defaults to PQ** (`-pq=false` for classic). **`age` warns on any non-PQ use** (`AGE_PQC_REQUIRED`, `AGE_PQC_WARNINGS`). Tag recipients now emit **`p256tagv2` / `mlkem768p256tagv2`** stanzas, **so old hardware plugins can't decrypt them**. `ScryptRecipient` returns the `postquantum` label. `agessh` recipients get `String()`. `ParsePostQuantumRecipients`, `tag.ParseHybridRecipient`, `tag.Recipient.TagV2` are new. Classic APIs are deprecated. `age-inspect` recognises more plugin stanza types and ignores `*-grease`. Armor line length is bounded. `Encrypt` refuses > 1024 recipients. Plugin message control characters are sanitised. | PQ-by-default UX, classic-key warnings and a policy setting, a warning about hardware-plugin versions |

---

## 2. `age` CLI flags (`cmd/age/age.go` L125-143)

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Encrypt mode | Encrypts INPUT to OUTPUT. This is the default mode. | `-e`, `--encrypt` | `age.Encrypt(dst, recipients...)` | **Simple** (Encrypt / "Lock a file") | `-e` must be given explicitly when `-i`/`-j` are used for encryption (L204-207). V |
| Decrypt mode | Decrypts INPUT. Armor and passphrase files are detected automatically. | `-d`, `--decrypt` | `age.Decrypt(src, identities...)` | **Simple** (Decrypt / "Unlock a file") | In `-d` mode, `-a`, `-p`, `-r`, `-R`, `-e` are rejected with hints (L182-202). V |
| Output path | Writes to a file instead of stdout | `-o`, `--output PATH` | caller-managed `io.Writer` | **Simple** ("Save next to originals" or a chosen folder) | CLI **overwrites** an existing OUTPUT. AgeDesk deliberately never overwrites silently (D-013). CLI refuses OUTPUT == any input/identity/recipients file, including symlinks/hardlinks (L267-284). CLI creates OUTPUT lazily on first write (L588-613), and since v1.3.2 only after the first chunk authenticates. V |
| Armor | Writes PEM-like ASCII output | `-a`, `--armor` | `armor.NewWriter(dst)` wrapping the destination, then `age.Encrypt` | **Simple** toggle "Text-safe output (armor)". Default ON for Text, OFF for files. | Encrypt-only. Decrypt auto-detects armor. CLI refuses binary output to a TTY without `-a` (L311-317). V |
| Passphrase | Encrypts with scrypt. An empty entry auto-generates a passphrase. | `-p`, `--passphrase` | `age.NewScryptRecipient(pass)` | **Simple** (Encrypt → "Passphrase" tab, with generator and strength meter) | Can't be combined with `-r`/`-R`/`-i`/`-j` (L212-220). The CLI generator uses **10 BIP39 words** joined with `-`, uniform over 2048 words, about 110 bits (L338-364, `wordlist.go` L15-26). It asks for confirmation when the passphrase is typed by hand. V |
| Recipient | Encrypts to a public key. Can be repeated. | `-r`, `--recipient RECIPIENT` | `age.ParseHybridRecipient`, `tag.ParseRecipient`, `plugin.NewRecipient`, `age.ParseX25519Recipient`, `agessh.ParseRecipient` | **Simple** (contacts/groups picker plus "paste a key") | Dispatch order matters (`parse.go` L36-57): `age1tag1`/`age1tagpq1` → `age1pq1` → `age1<name>1…` (plugin, more than one `1`) → `age1` (X25519) → `ssh-` → `github:` (error). Prefixes are case-sensitive (uppercase `AGE1PQ1…` is rejected by the CLI and the API, V). |
| Recipients file | Reads recipients from a file, one per line. `#` comments and blank lines are skipped. | `-R`, `--recipients-file PATH` (`-` = stdin) | no exported equivalent that handles every type. `age.ParsePostQuantumRecipients` / `ParseRecipients` only handle native keys | **Simple** (Contacts → "Import recipients.txt"). **Advanced**: "use a recipients file once" | Limits: 16 MiB per file, 8 KiB per line. UTF-8 is required. Valid but unsupported SSH keys (ECDSA, `sk-*`, RSA < 2048) are **skipped with a warning**. If nothing remains, the error is "no recipients found". An `AGE-…` line gives "apparent identity found in recipients file". Other errors hide the line content (L59-120). CRLF works. **A UTF-8 BOM is rejected**, and so are leading spaces and trailing comments on a key line (V, see D-014). |
| Identity (decrypt) | Loads an identity file. Can be repeated. Order is kept, but native identities are tried first. | `-i`, `--identity PATH` (`-` = stdin) | `age.ParseIdentities`, `agessh.ParseIdentity`, `agessh.NewEncryptedSSHIdentity`, `plugin.NewIdentity` | **Simple**: automatic, all unlocked vault keys are used. **Advanced**: "Use an identity file once (don't import)" | File kinds are auto-detected (`parse.go` L168-240): (a) an age-encrypted file (binary or armored) → passphrase-encrypted identity file, (b) `-----BEGIN` → SSH private key, (c) a plain identity list. If the input is passphrase-encrypted and `-i` is given, the CLI errors: "file is passphrase-encrypted but identities were specified with -i/--identity or -j" (L460-469). V |
| Identity (encrypt, "symmetric") | Encrypts to the recipients that match an identity file | `-e -i PATH` | `X25519Identity.Recipient()`, `HybridIdentity.Recipient()`, `plugin.Identity.Recipient()`, SSH `.Recipient()` | **Advanced** ("Encrypt to an identity / key file"). Simple uses "Include myself", which gives the same result for native keys. | This is the same as `age-keygen -y` followed by `-R`. For **plugin identities** it sends `add-identity` to the plugin (`plugin/client.go` L86-89). Some plugins (symmetric ones such as fido2prf) *only* work this way, so Advanced keeps it. An encrypted identity file prompts for its passphrase. V |
| Data-less plugin | Uses a plugin identity with no data (`AGE-PLUGIN-NAME-1` with an empty payload) | `-j NAME` (encrypt needs `-e`) | `plugin.NewIdentityWithoutData(name, ui)` | **Advanced** ("Use plugin without a key…") | Examples: `-j batchpass`, `-j fido2prf`. A missing plugin gives the hint "you might want to install the "NAME" plugin" (L438-441, L528-531). V |
| Version | Prints the version | `--version` | `debug.ReadBuildInfo()` for the `filippo.io/age` module | **Simple** (sidebar badge "age v1.4.0 · offline", and About) | The badge must show the **linked library** version, read at runtime from build info. |
| Single INPUT | Only one positional input is allowed | `age [flags] [INPUT]` | n/a | GUI supports many files (batch) by looping | When too many args are given, the CLI hints at the right argument order (L153-180). V |
| stdin/stdout | Default I/O | `-`, `-o -` | n/a | **CLI-mode only** | Buffers armored TTY input until the END line (L256-265). |
| `github:` recipients | Removed from the design | `-r github:user` → error | n/a | Omitted from the CLI path, replaced by the opt-in "Fetch from GitHub" (Advanced) | Error: `"github:" recipients were removed from the design`, with a hint to download `https://github.com/USER.keys` and use `-R` (V). |

## 3. `age` CLI behaviours (not flags)

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Armor auto-detect | Peeks up to 1024 + len(header) bytes, trims whitespace, and checks for `-----BEGIN AGE ENCRYPTED FILE-----` | automatic in `-d` | `armor.Header`, `armor.NewReader` | internal (Decrypt and Inspect) | `cmd/age/age.go` L512-518. Leading blank lines and CRLF line endings are accepted (V). `DecryptReaderAt` **does not** accept armor (V: "unexpected intro"). AgeDesk detects by content, never by file extension (D-012). |
| Passphrase auto-detect | If no `-i`/`-j` is given, the file is assumed to be scrypt and the passphrase is requested lazily | `age -d file` | `age.NewScryptIdentity(pass)` | **Simple**: AgeDesk checks the header first. If the only stanza is `scrypt`, it asks for the passphrase. | If no identities are given and the file isn't scrypt: "the file is not passphrase-encrypted, identities are required" (L532-535, V). A wrong passphrase in the CLI gives "incorrect passphrase" (`encrypted_keys.go` L24-51). Through the API, a wrong passphrase is a `NoIdentityMatchError` wrapping "incorrect passphrase" (V). |
| PowerShell mangling detection | Detects `age-encryption.org/v1\r` or a UTF-16LE BOM intro | automatic | **not in the library**, CLI-only (L454-458, L505-510) | internal (Decrypt error mapping) | AgeDesk copies this check to show "this file was damaged by PowerShell redirection" (V: "invalid header intro" plus a hint). |
| Refuse binary to terminal | Won't print binary to a TTY | n/a | n/a | Omitted (the GUI has no terminal). In CLI-mode, copy the CLI behaviour. | v1.3.0/v1.3.2 |
| Duplicate warnings | Warns about repeated `-r`/`-R`/`-i` | n/a | n/a | **Simple**: duplicates are silently de-duplicated in the picker. Contacts can't hold duplicate keys. | L622-632. V ("duplicate recipients file") |
| Partial output on error | "partial output might still be generated, but only if it was possible to securely authenticate it" (age.1 EXIT STATUS) | n/a | `Decrypt` reader returns authenticated chunks, then an error | internal | AgeDesk writes to a temp file in the same folder, and renames only after EOF with no error. On error or cancel it deletes the temp file (D-013). V: a truncated file gives "failed to decrypt and authenticate payload chunk, file may be corrupted or tampered with". |
| Native identities first | Native identities are tried before plugins, SSH keys and encrypted identity files | n/a | `decryptHdr` stable sort, `age.go` L321-344 | internal | V: `-i pq.key.age -i x.txt` on an X25519 file decrypts **without** asking for the pq.key.age passphrase. Native = `*X25519Identity`, `*HybridIdentity`, `*ScryptIdentity`. |
| First fatal error aborts | Any `Unwrap` error that isn't `ErrIncorrectIdentity` stops decryption | n/a | `decryptHdr` L353-365 | internal (affects design) | V: a missing `age-plugin-yubikey` identity with no native match makes the whole decrypt fail with `plugin.NotFoundError`. **AgeDesk must try plugin identities one by one** and catch their errors (D-009). |
| Exit status | 0 only if the whole input was processed | n/a | n/a | CLI-mode only | |

## 4. Environment variables

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| PQ policy | `ALLOW_INSECURE` (current default), `ALLOW_ONLY_DECRYPT` (future default: refuse to encrypt to non-PQ), `YES` (also refuse to decrypt non-PQ) | `AGE_PQC_REQUIRED=…` | **CLI-only** (`cmd/age/pqc.go` L24-43). The library has no such switch. | **Advanced** setting "Post-quantum policy" (3 values). **CLI-mode** honours the env var for parity. | Errors (V): encrypt → "refusing to encrypt to recipients that are not post-quantum". Decrypt with `YES` → "refusing to decrypt a file that is not encrypted to post-quantum recipients". An invalid value is an error. The default for Simple mode is an open question (OQ-09). |
| PQ warnings | `VERBOSE` lists each non-PQ recipient, with its algorithm (ECC/RSA) and SSH fingerprint. `SILENCE_I_KNOW_ITS_NOT_SAFE` turns warnings off. | `AGE_PQC_WARNINGS=…` | CLI-only (`pqc.go` L206-232) | **Simple**: the GUI always shows a "Not quantum-safe" badge with the verbose details. The silence option is **Omitted** (reason: the GUI uses non-blocking badges, not nags). | Warning text (V): "the encrypted file could be decrypted by a future quantum computer, see https://age-encryption.org/pq-warning". Fires on both encrypt and decrypt of classic files. |
| Plugin protocol debug | Copies **the whole plugin protocol (file keys, PINs)** to stderr | `AGEDEBUG=plugin` | read by the **library** (`plugin/client.go` L455-459) | **Omitted.** AgeDesk unsets it at startup (D-010). | A security hazard if inherited from the user's environment. |
| batchpass vars | `AGE_PASSPHRASE`, `AGE_PASSPHRASE_FD`, `AGE_PASSPHRASE_WORK_FACTOR` (1-30, default 18), `AGE_PASSPHRASE_MAX_WORK_FACTOR` (1-30, default 22) | `age -e/-d -j batchpass` | plugin-side | Omitted (see §7) | |

## 5. `age-keygen` (`cmd/age-keygen/keygen.go`)

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Generate PQ key (default) | ML-KEM-768 + X25519 hybrid | `age-keygen [-o OUT]` | `age.GenerateHybridIdentity()` → `.String()` (`AGE-SECRET-KEY-PQ-1…`, 77 chars), `.Recipient().String()` (`age1pq1…`, **1959 chars**) | **Simple** (default "New key", first-run wizard) | Output format (V): `# created: <RFC3339>` / `# public key: <recipient>` / secret line. Prints `Public key: …` to stderr when stdout isn't a TTY. |
| Generate classic key | X25519 | `age-keygen -pq=false` | `age.GenerateX25519Identity()` (**Deprecated** in v1.4.0) | **Advanced**, with a "PQ is recommended" note | 62-char `age1…`, `AGE-SECRET-KEY-1…`. Since v1.4.0, `-pq` defaults to true. The v1.3 docs used `-pq` to opt in. |
| Output file | Writes the identity to a file, **never overwrites**, mode 0600 | `-o, --output` | n/a (app writes files itself) | Simple: keys go to the vault. **Advanced**: "Export plain keys.txt" (danger flow) | `O_WRONLY|O_CREATE|O_EXCL, 0600` (L112). Warns "writing secret key to a world-readable file" if the mode has `o+r` (L127-129). V: an existing file gives "file exists". |
| Identity → recipient | Prints the recipients for an identity file | `age-keygen -y [-o OUT] [INPUT]` | `.Recipient().String()` on each parsed identity | **Simple**: implicit, because every key shows its public key. **Advanced** tool: "Get public key from a key file / pasted key". | Uses `age.ParseIdentities` (L168-189), so it handles **only native** keys. V: a plugin identity file gives "unknown identity type". SSH keys are not supported either. The AgeDesk tool can do more: SSH → `ssh-…`, plugin → `<identity-based>`. `-pq` together with `-y` is an error. |
| Version | | `--version` | | About | |

## 6. `age-inspect` (`cmd/age-inspect/inspect.go`, `internal/inspect/inspect.go`)

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Inspect header | Shows format version, armor, stanza types, PQ status and a size breakdown **without decrypting** | `age-inspect [INPUT]` | **`internal/inspect` is not importable.** It can be rebuilt from `age.ExtractHeader` + `armor.NewReader` plus the overhead maths (see D-006) | **Simple** ("Check a file") | Reads the whole file only when it's armored or has an unknown size. **It does not authenticate anything**: V, a truncated file "inspects" fine with a smaller payload. The UI must say so (OQ-17). Non-age input gives "failed to read header: parsing age header: unexpected intro". |
| JSON output | Machine-readable output | `age-inspect --json` | same | **Advanced** ("Copy as JSON", same schema) | Fields (V): `version` (string), `postquantum` (`"yes"`/`"no"`/`"unknown"`), `armor` (bool), `stanza_types` ([]string, header order, repeats included), `sizes.{header, armor, overhead, min_payload, max_payload, min_padding, max_padding}` (int64). The parts add up to the file size. min/max payload are equal and padding is 0 today. |
| PQ classification | `no` if any stanza type is classic. Otherwise `unknown` if any type is unrecognised (ignoring `*-grease`). Otherwise `yes`. | n/a | logic in `internal/inspect` L35-88 | internal (badge "Quantum-safe" / "Not quantum-safe" / "Unknown") | Classic: `X25519`, `ssh-ed25519`, `ssh-rsa`, `p256tag`, `p256tagv2`, `piv-p256` (YubiKey/SE), `tpm-ecc`, `tlock`, `ledger-k256`, `gpg-v1`, `resign-pkesk-v1`. PQ: `mlkem768x25519`, **`scrypt`**, `mlkem768p256tag`, `mlkem768p256tagv2`, `age-encryption.org/fido2prf`, `fido`, `sntrup761x25519`. |
| Sizes (measured, V) | Header size depends on the recipients | | | Inspect "Size breakdown" | Single-recipient headers: X25519 **168 B**, ssh-ed25519 180, ssh-rsa(3072) 609, scrypt 150, p256tagv2 222, mlkem768x25519 **1627**, mlkem768p256tagv2 1681. Each extra PQ stanza adds about **1557 B**. Stream overhead is a 16 B nonce plus 16 B per 64 KiB chunk (2.5 MB payload → 640 B). |

## 7. Plugins shipped in the v1.4.0 release

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| `age-plugin-batchpass` | Non-interactive scrypt encryption/decryption, with the passphrase taken from env/fd | `AGE_PASSPHRASE=… age -e -j batchpass` / `-d -j batchpass` | (plugin binary, built with `plugin.Plugin`) | **Omitted** | Reason: it exists only for scripting. The GUI asks for the passphrase interactively and writes **identical `scrypt` stanzas**, so files interoperate both ways (V: a batchpass file is a plain `-> scrypt <salt> 18` header). Its man page says most users should use native keys. Mixing it with `-R` gives `incompatible recipients: ["postquantum"] and ["<random>" "postquantum"] can't be mixed` (V). Work factors above 22 are refused by default (V). |
| `age-plugin-pq` (`extra/`) | Gives **older** age/rage clients PQ support. `-identity` converts `AGE-SECRET-KEY-PQ-1…` → `AGE-PLUGIN-PQ-1…` | `age-plugin-pq -identity [-o OUT] [IN]` | `plugin.EncodeIdentity("pq", rawKeyBytes)` | Using it as a plugin is **Omitted** (PQ is native in the library). The conversion is **Advanced** ("Export for older age versions"), low priority. | Getting raw key bytes needs Bech32 decoding. `internal/bech32` isn't importable, so a small BIP-173 decoder would be needed (encoding, not crypto). V: decrypting through the plugin identity works, and `-e -i pqplug.txt` gives a `mlkem768x25519` file that mixes correctly (the plugin passes the `postquantum` label). |
| `age-plugin-tag` / `age-plugin-tagpq` (`extra/`) | Lets older clients encrypt to `age1tag1…` / `age1tagpq1…` | (recipient-only plugins) | `tag.NewClassicRecipient` / `tag.NewHybridRecipient` | **Omitted** | Reason: the `tag` package handles these recipients natively. Decryption always needs a hardware plugin (yubikey/se/tpm). |
| Third-party plugins (age-plugin-yubikey, -tpm, -se, -fido2prf, -tlock, -ledger, …) | Hardware or special identities | `age -d -i <plugin-identity-file>`, `age -r age1<name>1…` | `plugin.NewIdentity`, `plugin.NewRecipient`, `plugin.NewIdentityWithoutData` | **Simple**: using imported hardware keys, with PIN/touch dialogs. **Advanced**: detecting and importing plugins, and running plugin keygen (a terminal command). | Plugins are looked up on PATH as `age-plugin-<name>` (`.exe` on Windows via `execabs`), run with `--age-plugin=recipient-v1|identity-v1`, and `cmd.Dir = os.TempDir()` (`plugin/client.go` L427-473). The age CLI never loads a plugin just because a file contains its stanza type. Third-party plugins were not tested (**UNVERIFIED**). |

## 8. Identity (private key) types

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| PQ hybrid identity | `AGE-SECRET-KEY-PQ-1…` (77 chars, uppercase Bech32) | `-i keys.txt` | `age.ParseHybridIdentity`, `age.GenerateHybridIdentity`, `*HybridIdentity` | **Simple** (default, badge **PQ**) | Lowercase is rejected by the API ("unknown type"), V. Stanza `mlkem768x25519`. Anonymous. |
| X25519 identity | `AGE-SECRET-KEY-1…` | `-i` | `age.ParseX25519Identity`, `*X25519Identity` | Import: **Simple** (badge **Classic**, with a "Retire it" nudge). Generate: **Advanced**. | Decrypt warns that the file is not PQ. |
| SSH Ed25519 private key | OpenSSH / PKCS#8 PEM file | `-i ~/.ssh/id_ed25519` | `agessh.ParseIdentity(pem)` → `*agessh.Ed25519Identity` | **Simple** import (badge **SSH**) | Not PQ. Only a **file** works (ssh-agent and hardware SSH keys are not supported). |
| SSH RSA private key | PKCS#1 / PKCS#8 / OpenSSH | `-i ~/.ssh/id_rsa` | `*agessh.RSAIdentity` | **Simple** import | RSA must be ≥ 2048 bits. |
| Passphrase-protected SSH key | The passphrase is asked for **only if the file's stanza matches** the key's 4-byte tag | `-i id_ed25519` (encrypted) | `agessh.NewEncryptedSSHIdentity(pubKey, pem, passphraseFn)` | **Simple** import | Needs the public key. OpenSSH format embeds it (`ssh.PassphraseMissingError.PublicKey`). **PEM/PKCS#1 encrypted keys need `<file>.pub`**, otherwise: "failed to obtain public key … Ensure "x.pub" exists, or convert … with "ssh-keygen -p -m RFC4716"" (V). V: no prompt when the stanza doesn't match. Storage choice: OQ-03. |
| Plugin identity | `AGE-PLUGIN-<NAME>-1…` | `-i yubikey-identity.txt` | `plugin.NewIdentity(s, ui)` | **Simple** use (badge **Hardware**). **Advanced** import. | Runs a subprocess. Not "native", so it's tried after native keys. V: `AGE-PLUGIN-PQ-1…` works through age-plugin-pq. |
| Data-less plugin identity | `-j name` | `-j fido2prf` | `plugin.NewIdentityWithoutData` | **Advanced** | |
| Passphrase-encrypted identity file | An age file whose **only** stanza is `scrypt` and whose plaintext is an identity list | `-i key.age` (binary or armored) | Not in the library. `cmd/age/encrypted_keys.go` `EncryptedIdentity` (L53-104) is rebuilt from `age.Decrypt` + `ScryptIdentity` + parsing | **Simple** import ("Import encrypted key file"). It is also the **vault format** (see OQ-01). | Rules (V): the passphrase is asked lazily, only once an identity is needed and after native keys have been tried. A wrong passphrase gives "failed to decrypt identity file: incorrect passphrase". A file encrypted to non-scrypt recipients gives "identity file is encrypted with age but not with a passphrase". No match gives "encrypted identity file %q didn't match file's recipients". Plain contents may contain native and plugin identities, **but not SSH PEM**. Size limit 16 MiB. |
| `-i` with a passphrase-protected identity, for encryption | `-e -i key.age` → asks for the passphrase, then encrypts to the recipients it contains | | | **Advanced** | V |
| Scrypt "identity" | Passphrase-based decrypt | (`-d` with no `-i`) | `age.NewScryptIdentity`, `SetMaxWorkFactor` | **Simple** | See §11 |
| Identity files: format | One key per line. `#` comments and blank lines are ignored. CRLF is OK. Must be UTF-8. 16 MiB limit. A recipient line gives "apparent recipient found in identities file". | | `age.ParseIdentities` (native only) | internal | V: a CRLF key file decrypts. Errors never echo key material (`parse.go` L57-67). |

## 9. Recipient (public key) types

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| PQ hybrid | `age1pq1…` (**1959 chars**) | `-r`, `-R` | `age.ParseHybridRecipient`, `ParsePostQuantumRecipients` | **Simple** (default, **PQ** badge) | Stanza `mlkem768x25519`. Label `postquantum`. Anonymous. Header about 1.6 KB per recipient. |
| X25519 | `age1…` (62 chars) | `-r`, `-R` | `age.ParseX25519Recipient` (Deprecated) | **Simple** contacts (Classic badge, warning). See OQ-09 for encrypting. | Can't be mixed with PQ. Anonymous. |
| SSH ed25519 | `ssh-ed25519 AAAA… [comment]` | `-r`, `-R` | `agessh.ParseRecipient` (Deprecated) | **Simple** contacts (SSH badge, warning) | **Not anonymous**: the stanza carries a 4-byte SHA-256 tag of the key (V: `-> ssh-ed25519 kJdZ0w …` matches `SHA256:kJdZ07o…`). |
| SSH RSA | `ssh-rsa AAAA…` | `-r`, `-R` | `agessh.ParseRecipient` | **Simple** contacts | ≥ 2048 bits. V: 1024-bit with `-r` gives "RSA key size is too small". With `-R` it's skipped with a warning. Not anonymous. |
| Unsupported SSH (ecdsa, sk-ssh-ed25519, sk-ecdsa, RSA < 2048) | Skipped in recipients files | `-R` | n/a | **Simple**: shown in import results as "Skipped: unsupported key type X" | `-r` gives "unknown recipient type" (V). |
| Tagged P-256 | `age1tag1…` (67 chars) | `-r`, `-R` | `tag.ParseRecipient` (Deprecated) / `tag.NewClassicRecipient(compressedPoint)` | **Simple** contacts (badge **Hardware · classic**) | Since v1.4.0 the stanza is `p256tagv2` (V). Not PQ. Tag-linkable to the recipient. **Older hardware plugins can't decrypt v2 stanzas** (OQ-21). |
| Tagged ML-KEM-768 + P-256 | `age1tagpq1…` (**2015 chars**) | `-r`, `-R` | `tag.ParseHybridRecipient`, `tag.NewHybridRecipient` | **Simple** contacts (badge **Hardware · PQ**) | Stanza `mlkem768p256tagv2`. Label `postquantum`. **Mixes with `age1pq1`** (V). |
| Plugin recipient | `age1<name>1…` | `-r`, `-R` | `plugin.NewRecipient(s, ui)` | **Simple** use (if the plugin is installed). **Advanced** add. | Encrypting may run the plugin, which can prompt. A missing plugin gives `plugin.NotFoundError` (V: `"yubikey" plugin not found…`). PQ-ness comes from the labels the plugin returns. |
| Identity-as-recipient | Encrypting to your own identity | `-e -i` | `(*Identity).Recipient()` | Simple ("Include myself") / Advanced | For plugins, `String()` returns `<identity-based recipient>`. |
| Scrypt | Passphrase | `-p` | `age.NewScryptRecipient` | **Simple** | Must be the **only** recipient (random label). Since v1.4.0 it also returns `postquantum`. |
| Limits | at most 1024 stanzas, header at most 2 MiB | | `internal/format/format.go` L236-237 | internal validation | V: 1025 recipients give "too many recipient stanzas: maximum is 1024". About 1300 PQ recipients would also exceed 2 MiB. |

## 10. Mixing rule (labels): exact behaviour

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Label equality | `Encrypt` gets labels from each recipient (`RecipientWithLabels`, or none), sorts them, and **requires all sets to be equal** | n/a | `age.go` L119-147 `encryptHdr`, L212-219 `incompatibleLabelsError` | **Simple**: the UI blocks the mix first, and the library enforces it as the final check (D-008) | Exact errors (V, CLI and API): **PQ vs classic**: `incompatible recipients: can't mix post-quantum and classic recipients, or the file would be vulnerable to quantum computers`. **Other label mismatches** (scrypt with anything, scrypt + scrypt): `incompatible recipients: ["<32 hex random>" "postquantum"] and ["postquantum"] can't be mixed`. Wrapped by the CLI as `age: error: …`. Nothing is written (V: no output file is created). |
| Who is PQ | Label `postquantum` | | `HybridRecipient`, `tag` hybrid, `ScryptRecipient` (+ random), plugin recipients that send `labels postquantum` | internal | X25519, SSH, `age1tag1`, and plugins without labels all have the **empty** label set, so they mix freely with each other. |
| Allowed (V) | PQ+PQ, PQ+tagpq, pq-plugin-identity+PQ, X25519+SSH+tag (classic set) | | | | |
| Refused (V) | PQ+X25519, PQ+SSH, tagpq+X25519, pq-plugin+X25519, scrypt+anything, scrypt+scrypt | | | | The UI explanation is in the Encrypt mockup ("Nadia's key can't be mixed…"). |
| Bypass | Wrap a recipient in a type without `WrapWithLabels` | | documented in `HybridRecipient.WrapWithLabels` | **Omitted** | AgeDesk must never wrap recipients in a way that hides labels (D-008). |

## 11. Passphrase / scrypt

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Encrypt work factor | log2(N), **default 18** (r=8, p=1) | not settable in the CLI. batchpass: `AGE_PASSPHRASE_WORK_FACTOR` | `ScryptRecipient.SetWorkFactor(logN)` (1-30, panics outside that range) | **Advanced** (range 15-22, default 18, D-011) | `scrypt.go` L39-62. Stanza `-> scrypt <b64 salt16> <logN>`. |
| Decrypt max work factor | **default 22**. Higher gives `scrypt work factor too large: N` | not settable in the CLI | `ScryptIdentity.SetMaxWorkFactor` | internal: fixed at 22 for CLI parity | Measured on this machine (8 cores): logN 18 ≈ 0.6 s, 20 ≈ 3.1 s, 22 ≈ 14.1 s. Memory is 128·r·N, so **256 MiB at 18 and 4 GiB at 22**. The plugin `WaitTimer` fires after 5 s. |
| Passphrase rules | Empty is rejected (`passphrase can't be empty`). No other policy. | | `NewScryptRecipient` | **Simple**: strength meter and generator. AgeDesk sets its own minimum (OQ-02/OQ-10). | The CLI auto-generates 10 BIP39 words. |
| Mixed stanza rule | `scrypt` must be the only stanza, else `an scrypt recipient must be the only one` | | `ScryptIdentity.Unwrap` | internal error mapping | |

## 12. Armor (`armor` package)

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Writer | Strict PEM, `-----BEGIN AGE ENCRYPTED FILE-----`, 64 columns, no headers, LF | `-a` | `armor.NewWriter(dst)` (must `Close()` **after** the age writer closes) | **Simple** toggle | Output naming: CLI convention is none. AgeDesk uses `name.ext.age` for both (OQ: `.age` vs `.age.asc`? Recommended: `.age` for both, since detection is by content). |
| Reader | Strict base64. Up to 1024 B of leading/trailing whitespace. CRLF OK. Empty lines, extra data and over-long lines are rejected | auto | `armor.NewReader(r)`, `*armor.Error` ("invalid armor: …") | internal | V errors: truncated → `failed to read nonce: invalid armor: unexpected EOF`. Corrupt → `failed to read header: … invalid armor: illegal base64 data at input byte 0`. |
| Overhead | about 35 % plus newlines | | | Inspect | V: 6-byte payload → 658 B armor overhead. |

## 13. SSH key support summary

| Key type | Recipient | Identity | Encrypted identity | Notes |
|---|---|---|---|---|
| ssh-ed25519 | Yes (`ssh-ed25519 …`) | Yes (OpenSSH, PKCS#8) | Yes (pubkey from OpenSSH, or `.pub`) | V |
| ssh-rsa ≥ 2048 | Yes | Yes (PKCS#1, PKCS#8, OpenSSH) | Yes (PEM needs `.pub`) | V |
| ssh-rsa < 2048 | No (error with `-r`, skipped with `-R`) | No | — | V |
| ecdsa-sha2-*, sk-ssh-ed25519@openssh.com, sk-ecdsa-* | No (skipped in `-R` with a warning; "unknown recipient type" with `-r`) | No | — | V (ecdsa, sk-ed25519) |
| ssh-agent / hardware SSH (YubiKey PIV, FIDO sk-*) | — | No | — | Documented. **Omitted**: the library has no support. |

GUI: **Simple** import for ed25519/RSA. Every SSH-based key or file gets a "not quantum-safe" badge and the note "SSH-encrypted files reveal which SSH key they're for (4-byte tag)".

## 14. Plugin protocol and how a Go host drives it

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Client UI callbacks | `DisplayMessage(name,msg)`, `RequestValue(name,prompt,secret)` (PIN = `secret=true`), `Confirm(name,prompt,yes,no)` (`no` may be empty = acknowledge only), `WaitTimer(name)` (fires **once** after waiting 5 s for one plugin message, on a separate goroutine) | n/a | `plugin.ClientUI` struct (`plugin/client.go` L320-338) | **Simple**: modal dialogs. PIN field (masked when secret), Yes/No buttons, info toast, and a "Touch your security key…" spinner for WaitTimer. | **V with a test plugin** (`/tmp/m1/probe/uiplug` + `uihost`): the calls arrive in order RequestValue → Confirm → DisplayMessage → WaitTimer. A wrong PIN gives `uitest plugin: wrong PIN`. If a callback is nil or returns an error, the plugin gets `fail` and the error is dropped, so **AgeDesk shows errors before returning them**. Callbacks block the Unwrap goroutine, so the backend must bridge them to the frontend through events and channels. |
| Terminal UI | Prompts through `/dev/tty` or `CONIN$` | | `plugin.NewTerminalUI(printf, warningf)` | **CLI-mode only** | **Not usable in a GUI process** (there's no console on Windows GUI-subsystem apps, and no tty under a desktop launcher). D-007. |
| Recipient flow | `recipient-v1`: `add-recipient`/`add-identity`, `wrap-file-key`, `extension-labels`, `done`. Then the plugin replies `recipient-stanza`, `labels`, `msg`/`request-*`/`confirm`, `error`, `done`. | | `(*plugin.Recipient).WrapWithLabels` | internal | Labels flow through, so PQ plugins mix correctly (V with age-plugin-pq). |
| Identity flow | `identity-v1`: `add-identity`, `recipient-stanza 0 <type> …` for **every** header stanza, `done`. Then `file-key 0`, interaction, `done`. | | `(*plugin.Identity).Unwrap` | internal | The plugin is **started for every file**, even if no stanza is relevant. So before calling it, AgeDesk filters by stanza type, or by tag match for `p256tagv2`/`mlkem768p256tagv2` against the known hardware recipient via `tag.Recipient.TagV2` (D-009). |
| Not found | `*plugin.NotFoundError{Name, Err}` | | `errors.As` | **Simple** error: "This file needs the X plugin, which isn't installed" | V |
| Cancellation / timeout | **No context or cancel API**. The subprocess is killed only when Unwrap returns (`Close` sends SIGINT and waits). | | — | Cancel button stops waiting in the UI. **UNVERIFIED** whether the plugin process can be stopped from outside (OQ-13). | |
| Windows console window | Plugins are console executables run via `exec.Command` with no `SysProcAttr`. A GUI parent may flash a console window. | | not configurable | **UNVERIFIED** (Linux host). OQ-13. | |
| Plugin discovery | Not provided by the library | | scan PATH for `age-plugin-*` | **Advanced** Settings → Plugins (name, path, SHA-256) | Names restricted to `[A-Za-z0-9+-._]` (v1.2.1). The `os.PathSeparator` check is in `openClientConnection`. |
| Plugin framework (writing plugins) | Expose Go Recipient/Identity values as a plugin binary | | `plugin.New`, `Handle*`, `Main`, `RequestValue`, `Confirm`, `DisplayMessage` | **Omitted** | Reason: AgeDesk is a plugin *host*, not a plugin. Used only in tests (fake hardware plugin for prompt tests). |
| Encoding helpers | | | `plugin.EncodeIdentity/EncodeRecipient/ParseIdentity/ParseRecipient`, `EncodeHybridRecipient`, `EncodeX25519Recipient` (Deprecated) | internal (validate and parse plugin strings, get the plugin name) | |

## 15. Library capabilities (public Go API, v1.4.0)

### 15.1 `filippo.io/age`

| Feature | What it does | CLI syntax | Go API | GUI placement | Notes |
|---|---|---|---|---|---|
| Streaming encrypt | Writer-based encryption | `age -e` | `Encrypt(dst, rs...) (io.WriteCloser, error)` | **Simple** (files, folders streamed through tar/zip, text) | Must `Close()`. 64 KiB chunks. Constant memory. |
| Pull encrypt | Reader-based encryption | — | `EncryptReader(src, rs...) (io.Reader, error)` | internal (optional) | Useful for pipelines. Not exposed. |
| Streaming decrypt | | `age -d` | `Decrypt(src, ids...) (io.Reader, error)` | **Simple** | Returns after the header is verified. Payload errors come up while reading. |
| **Seekable decrypt** | Random-access plaintext. Authenticates the final chunk (and so the size) first. Safe for concurrent `ReadAt`. | — | `DecryptReaderAt(src io.ReaderAt, size, ids...) (io.ReaderAt, int64, error)` | **Simple** (internal): in-memory **preview** of the start of large files, and listing a packed **zip** without extracting. **Advanced**: "Extract one file from a packed folder". | **Binary only, not armored** (V). V: ReadAt(150000) on a 200 kB file works. A truncated file fails up front: "failed to decrypt and authenticate final chunk". Not a CLI feature. |
| Detached header | `ExtractHeader(src) ([]byte, error)`, `DecryptHeader(hdr, ids...) (fileKey, error)`, `NewInjectedFileKeyIdentity(fileKey)` | — | as named | internal: "Which of my keys can open this?" (Inspect and Decrypt) | V: `DecryptHeader` with each identity separately tells which key matches. It **does unwrap the file key**, so the key must be zeroed afterwards. `ExtractHeader` doesn't strip armor. Exposing it to users is **Omitted** (reason: low-level, easy to misuse). |
| Key parsing | `ParseIdentities` (native only), `ParseRecipients` (**Deprecated**), `ParsePostQuantumRecipients` (PQ only: "recipient is not post-quantum") | | | internal | AgeDesk copies the CLI's broader dispatch (D-014). |
| PQ keys | `GenerateHybridIdentity`, `ParseHybridIdentity`, `ParseHybridRecipient`, `(*HybridIdentity).Recipient/String/Unwrap`, `(*HybridRecipient).String/Wrap/WrapWithLabels` | | | Simple | |
| Classic keys | `GenerateX25519Identity` (Deprecated), `ParseX25519Identity`, `ParseX25519Recipient` (Deprecated) | | | Advanced generate / Simple import | |
| Scrypt | `NewScryptRecipient`, `SetWorkFactor`, `NewScryptIdentity`, `SetMaxWorkFactor` | | | Simple / Advanced | |
| Errors | `ErrIncorrectIdentity`. `*NoIdentityMatchError{Errors []error, StanzaTypes []string}` ("no identity matched any of the recipients", or "identity did not match any of the recipients: <err>" when there was exactly one identity). | | | internal (error mapping, §16) | `StanzaTypes` lets the UI say "locked for 3 post-quantum recipients". |
| Extensibility | `Recipient`, `Identity`, `RecipientWithLabels`, `Stanza` | | | internal (vault identity wrapper) | Custom `Recipient` types must forward labels. |

### 15.2 `filippo.io/age/armor`
`Header`, `Footer`, `NewReader`, `NewWriter`, `*Error`. See §12. Placement: **Simple** (toggle) and internal detection.

### 15.3 `filippo.io/age/agessh`
`ParseRecipient` (Deprecated), `ParseIdentity(pem)`, `NewEd25519Identity`, `NewRSAIdentity`, `NewEd25519Recipient`/`NewRSARecipient` (Deprecated), `NewEncryptedSSHIdentity(pub, pem, passFn)`, `(*EncryptedSSHIdentity).Recipient/Unwrap`, `(*RSARecipient|*Ed25519Recipient).String()` (new in v1.4.0, authorized_keys without comment). Placement: **Simple** import and contacts. The 4-byte tag is `base64(SHA-256(wire pubkey)[:4])` (`agessh.go` L36-39). AgeDesk can compute it from **public** keys alone, so Inspect can say "this file is for Laptop SSH (probably)" even while the vault is locked (OQ-06).

### 15.4 `filippo.io/age/plugin`
See §14. Placement: **Simple** (hardware keys), **Advanced** (management), **CLI-mode** (`NewTerminalUI`).

### 15.5 `filippo.io/age/tag`
`ParseRecipient` (Deprecated, both kinds), `ParseHybridRecipient`, `NewClassicRecipient(33-byte compressed P-256)`, `NewHybridRecipient(raw concatenated keys)`, `(*Recipient).Hybrid/Bytes/String/Wrap/WrapWithLabels/Tag/TagV2`. Placement: **Simple** contacts. `TagV2` is used internally to match stanzas to known hardware keys.

### 15.6 Internal (not importable) packages and their consequences

| Package | Needed for | Consequence |
|---|---|---|
| `internal/inspect` | Inspect metadata, PQ classification | Reimplemented in AgeDesk by copying the logic (BSD-3, with attribution), and tested against `age-inspect --json` (D-006) |
| `internal/format` | Parsing stanza types | `ExtractHeader` gives canonical header bytes. Stanza lines start with `-> `. Parse only the type and args. |
| `internal/stream` | Overhead maths (`ChunkSize = 64 KiB`, 16-byte tag) | Re-derive in about 10 lines (matches `streamOverhead`) |
| `internal/bech32` | Short IDs, plugin-pq conversion, QR uppercase | Use a small BIP-173 implementation without the 90-char limit, only if needed (Advanced). Not crypto. |
| `internal/term` | Terminal prompts | CLI-mode only, through `plugin.NewTerminalUI` and `x/term` |
| `cmd/age` helpers (`EncryptedIdentity`, `LazyScryptIdentity`, `parseRecipient`, `unsupportedSSHKey`, `pqc*`) | Identity file handling, PQ warnings | Copy the behaviour (BSD-3) into the AgeDesk backend and test against the CLI. |

## 16. Error mapping (library/CLI message → plain-language GUI message)

| Detected by | Library/CLI text (V) | GUI message (Simple) |
|---|---|---|
| `format.Parse` intro | `failed to read header: parsing age header: unexpected intro: …` | "This isn't an age-encrypted file." |
| PowerShell intro (copied CLI check) | `invalid header intro` | "This file was damaged by PowerShell redirection. Ask the sender to save it with AgeDesk or `age -o`." |
| `*armor.Error` | `invalid armor: …` | "The text is incomplete or was changed. Copy the whole block, from BEGIN to END." |
| `*NoIdentityMatchError` (not scrypt) | `no identity matched any of the recipients` | "Not locked for you. None of your N keys can open it." Then list the stanza types. |
| scrypt + wrong passphrase | `…: incorrect passphrase` | "Wrong passphrase." |
| scrypt logN > 22 | `scrypt work factor too large: N` | "This file needs too much computing power to open safely (work factor N)." |
| header MAC | `bad header MAC` | "The file's header was changed or damaged." |
| payload | `failed to decrypt and authenticate payload chunk, file may be corrupted or tampered with` | "The file is damaged or incomplete. Nothing was saved." |
| `*plugin.NotFoundError` | `"X" plugin not found` | "This needs the X plugin (e.g. YubiKey support). Install it, then try again." |
| plugin `error` stanza | `<name> plugin: <sanitised text>` | "Your <name> device reported: <text>" |
| label mismatch (PQ) | `incompatible recipients: can't mix post-quantum and classic recipients…` | Blocked before encrypting (Encrypt mockup copy) |
| label mismatch (scrypt) | `incompatible recipients: [...] can't mix` | Not reachable (passphrase mode is exclusive in the UI) |
| too many recipients | `too many recipient stanzas: maximum is 1024` | "A file can be locked for at most 1024 keys." |
| SSH enc key without pub | `failed to obtain public key for "x" SSH key…` | "Also select the matching .pub file." |
| encrypted identity, not scrypt | `identity file is encrypted with age but not with a passphrase` | "This key file is locked for someone else's key, not with a passphrase." |

## 17. Brief features vs age support (gap check)

| Brief item | age support | Decision |
|---|---|---|
| PQ default key | native | Simple |
| Classic key generation | native (deprecated) | Advanced |
| Import paste / file / encrypted file / SSH (incl. passphrase) | native or copied from cmd/age | Simple |
| Plugin/hardware keys | `plugin` pkg | Simple use / Advanced setup |
| Vault = age passphrase-encrypted identity file | format supported. SSH PEM can't live inside (§8) | OQ-01 |
| Public-key QR (~1959 chars) | n/a | OQ-05 |
| Mixing rule | labels | Simple (pre-check, then enforce) |
| Folder → tar/zip streaming | n/a (app-level) | OQ-04 |
| Large-file streaming | 64 KiB chunks, constant memory | Simple |
| Inspect incl. "which of my keys" | partial (internal pkg, detached header) | Simple. OQ-06 |
| Seekable decryption | `DecryptReaderAt` | Simple (internal preview) / Advanced (single-file extract) |
| batchpass, tag/tagpq/pq plugins | shipped | Omitted (reasons in §7). Advanced plugin-pq export. |
| v1.4.0 PQ policy / warnings | CLI env vars | Advanced setting plus always-on badges |
| Tag v2 stanzas | native | Simple, with an Advanced note about plugin versions (OQ-21) |
| CCTV test vectors | `c2sp.org/CCTV/age` test module | M2 test suite |
