# AgeDesk security review (M6-A)

Review-only audit against "Security requirements" in `docs/prompt.md` and `docs/DECISIONS.md`.
Source at commit `df0d88a` (main), reviewed 2026-12-19, Linux x64, Go 1.26.0. **No source was changed in M6-A**; the
only additions were fuzz tests (+ small seeds) and this report. Fixes followed in M6-B: see section 8 for each finding's status.

Not verified (no Windows host, no GitHub runner here): ACL code on Windows, `agedesk-cli.exe` console behaviour,
NSIS installer, and an actual run of the CI/release workflows. Windows items below are from reading code only.

## 1. Summary

| ID | Sev | Finding |
|----|-----|---------|
| F-01 | Medium | Toolchain is Go 1.26.0 (no `toolchain` line): 14 reachable stdlib CVEs ship, incl. `archive/tar` sparse DoS and `os.Root` escapes in the extractor |
| F-02 | Medium | Wails logs the full raw IPC message (all call arguments: passphrases, text) at ERROR level to stdout on any panic or argument-parse error |
| F-03 | Medium | No startup sweep; `kill`/crash/power loss leaves hidden `.agedesk-tmp-*` files holding partial **plaintext** (and `.agedesk-extract-*` trees) forever. SIGTERM/SIGHUP skip cleanup too |
| F-04 | Medium | Lock on screen lock / suspend (OQ-02, D-031, D-042 "M5") was never implemented; on Linux the idle timer does not even run during suspend |
| F-05 | Medium | Extraction has no decompression-bomb or disk-space guard: a 1 MiB zip expands to 1 GiB; cap is 1 TiB |
| F-06 | Medium | `index.json` (and `contacts.json`, `plugin-trust.json`, `settings.json`) are unsigned and silently trusted: "Include myself" can be redirected to an attacker key |
| F-07 | Medium | "Delete original" for folders deletes entries that were skipped (symlinks, devices) and never reported them |
| F-08 | Medium | Release workflow exposes the signing certificate and password to every step of the Windows job (incl. `npm ci` lifecycle scripts) |
| F-09 | Low | Secret files written to FAT/exFAT are silently world-readable; `SupportsOwnerOnly` is never called, UI never warns (OQ-07) |
| F-10 | Low | No scrub-on-panic handler; no `recover` in job/timer goroutines; CLI crash exits 2 = "usage error"; stack traces to stderr |
| F-11 | Low | Zeroing gaps: immutable `string` copies of secrets (Reveal, PaperBackup, CLI prompts, plugin identities, JS-sent text) and no core-dump/ptrace hardening |
| F-12 | Low | Release workflow hardening: no test gate before publishing, checkout keeps the token, `npm ci` runs scripts, unpinned apt packages, 0644 key file |
| F-13 | Low | Clipboard: secret hash is unsalted SHA-256 held in memory; clipboard-manager history is out of reach (document) |
| F-14 | Info | Plugin trust has a documented TOCTOU (OQ-13); plugin prompts are free text from an approved plugin |
| F-15 | Info | `PQPolicy` default `allow-insecure`; Preview hands decrypted images to the webview image decoders |

No High findings. Everything the brief listed as "must be zero" holds: no network code, no remote URLs, no eval,
no secret key text reaches JS as a string (section 3). Full detail per finding follows.

## 2. Findings

### F-01 (Medium): stale Go toolchain, 14 reachable stdlib vulnerabilities
- Where: `go.mod:3` (`go 1.26.0`, no `toolchain` directive); `.github/workflows/ci.yml:21,57`, `release.yml:21,50`
  (`go-version-file: go.mod` installs exactly 1.26.0); `build/bin/agedesk` embeds `go1.26.0`. D-005 promised a
  pinned current patch toolchain.
- Evidence: `govulncheck -tags webkit2_41 ./...` → "affected by 14 vulnerabilities from the Go standard library"
  (fixed in 1.26.1 … 1.26.12). Relevant ones:
  - GO-2026-4869 `archive/tar` unbounded allocation for old GNU sparse (trace: `pack.ListTar`/`extractor.tar` → `tar.Reader.Next`,
    `internal/pack/extract.go:341,483`). Failing case: anyone can encrypt a crafted `.tar.age` to your public key; opening
    it with "Extract folder" exhausts memory (DoS of the app, after authentication).
  - GO-2026-4970 / 4864 / 6604 `os.Root` escapes (symlink + trailing slash, `Root.Chmod` TOCTOU, Windows junction
    `Root.MkdirAll`); the extractor relies on `os.Root` as its escape barrier (`extract.go:186-190,233,250,259,297`). Not
    exploitable today because the extractor never creates links, but the barrier is not the one the design assumes.
  - GO-2026-5972 `encoding/asn1` recursion (SSH key import, `keys/parse.go:353`), GO-2026-5037 x/509 (error path).
  - The `net/http` entries (6603, 6611, …) are call-graph noise via `io.LimitedReader`; the app has no HTTP client or listener.
- Third-party modules: govulncheck reports nothing for age, x/crypto, x/image, Wails or other modules.
- Fix: add `toolchain go1.26.12` (or newer) to `go.mod`, set `GOTOOLCHAIN=local` + `go-version: 1.26.12` in CI, update
  `docs/REPRODUCIBLE.md`, rebuild; add a CI step `govulncheck ./...` that fails on stdlib/module hits.

### F-02 (Medium): Wails logs every call's arguments on panic or bad arguments
- Where: `main.go:43-85` sets no `Logger`/`LogLevelProduction` (Wails default: stdout, level ERROR).
  `wails/v2@v2.17.3/internal/frontend/dispatcher/dispatcher.go:46`: `d.log.Error("process message error: %s -> %s", message, err)`;
  `message` is the raw IPC JSON, `C{"name":"app.VaultService.Unlock","args":["<passphrase>"],…}`. It runs when a bound method
  panics (recovered at `:38`) or when argument parsing fails (`calls.go`, "error parsing arguments").
- Failing case: any bug that makes a secret-carrying method panic or receive a mistyped argument
  (e.g. `Vault.Unlock`, `Keys.ExportBackup`, `Crypto.EncryptText`, `Crypto.DecryptText`) prints the passphrase or plaintext to
  stdout, which ends up in a terminal scrollback, `~/.xsession-errors` or the systemd journal. A fuzz-style probe of every bound
  method with empty/odd strings found **no** panic today, so this is latent, but the cost of one future bug is a leaked passphrase.
- Fix: in `main.go` set `Logger:` to a no-op (or scrubbing) implementation of Wails' `logger.Logger`; a higher `LogLevelProduction` alone
  does not help, because this line is at ERROR, the default. Add a test that a failing call writes nothing to stdout/stderr. The same applies to `wails dev`.

### F-03 (Medium): temp files with partial plaintext are never swept
- Where: `internal/secure/secure.go:38,78` (`.agedesk-tmp-<name>-*`, created in the **destination** folder, 0644 for non-secret
  output because `publicFile` chmods 0644, `secure_unix.go:48`); `internal/pack/extract.go:186` (`.agedesk-extract-*`).
  Only `Abort()`/`abort()` remove them; there is no startup sweep anywhere (`grep -rn "agedesk-tmp\|Sweep"` shows only the prefixes).
  `ROADMAP` M6-A required one.
- Failing case: decrypt a 5 GiB `.age` file, `kill -9` (or SIGTERM, power loss, crash) at 50 %: `~/Documents/.agedesk-tmp-secret.pdf-123456`
  stays, hidden, readable by group/other when `PrivateOutput` is off (Windows default), holding half of the authenticated
  plaintext. For folders, `.agedesk-extract-*` keeps the extracted files. Nothing ever removes them or tells the user.
  GUI: `Shutdown` only runs on a normal Wails close. CLI: `signal.NotifyContext(..., os.Interrupt)` (`cli.go:101`) handles only
  Ctrl-C; SIGTERM/SIGHUP kill the process without running `defer out.Abort()`.
- Fix: (1) at app start (and CLI start), scan the data-dir journal described next and delete leftover temp paths; (2) have
  `CreateAtomic`/`newExtractor` record the temp path in a small `pending-tmp.json` (0600) in the data dir and drop it on
  Commit/Abort, so the sweep knows which arbitrary folders to look in; (3) handle SIGTERM/SIGHUP (and Windows console close) in
  CLI and GUI by cancelling the job context; (4) create decrypt temp files 0600 regardless of `PrivateOutput`, and chmod to the final mode at Commit.

### F-04 (Medium): no lock on suspend / screen lock; idle timer pauses during suspend
- Where: grep for `suspend|screen lock` in Go and Svelte finds nothing. D-031 says it is "the GUI's job", D-042 says "M5"; M5-A/B
  did not do it. Idle lock is only `time.AfterFunc` in `internal/vault/lock.go:82-105`, and the only activity source is the
  frontend's `Vault.Touch` ping.
- Failing case: auto-lock 10 min; user works, closes the lid 1 minute after the last click, opens it the next morning. Go timers use
  the monotonic clock, which on Linux (`CLOCK_MONOTONIC`) does not advance while suspended, so about 9 more minutes remain: the vault
  (all keys, vault passphrase in `Vault.pass`) is unlocked on resume, and so is any open Reveal/Preview.
  OQ-02's accepted answer was "lock on screen lock and suspend where the OS reports it".
- Fix: on resume compare wall-clock `time.Now()` with a stored `lastTouch` (cheap: a 5 s ticker in `countdownLoop` that locks when
  `time.Since(lastTouchWall) > autoLock`, which also catches suspend); add platform hooks: Windows `WM_POWERBROADCAST`/`WTS_SESSION_LOCK`,
  Linux logind `PrepareForSleep` and `Session.Lock` over D-Bus (`org.freedesktop.login1`); call `Vault.Lock()`. Add a manual test to `MANUAL-TESTS.md`.

### F-05 (Medium): extraction has no decompression-bomb / free-space guard
- Where: `internal/pack/extract.go:24-29,50-57` (defaults 100 000 entries, **1 TiB**); the app passes no limits
  (`internal/app/decrypt.go:348`: `pack.ExtractOptions{Private, StripRoot, Progress}`). The ROADMAP/`extract.go` comment says "callers may tighten".
- Failing case (measured): a zip with one 1 GiB all-zero deflated entry is 1,043,746 bytes; `ExtractZip` with default options
  extracted 1,073,741,824 bytes (ratio 1028:1). A 1 GB `.zip.age` sent by anyone with your public key therefore fills a 1 TiB cap
  (more than any user's disk), leaving a full disk, a failed vault save and a dead app. Zip is selected by content (`pack.Detect`), so the
  sender picks deflate. Tar has no compression, so only the zip path amplifies; both can exhaust disk by size alone.
- Fix: set `MaxTotalSize = min(free space of destDir − safety margin, 64 GiB default)` in `decryptOne`; refuse zip entries whose
  `CompressedSize64/UncompressedSize64` ratio exceeds e.g. 200:1 unless the user opts in (Advanced); show the unpacked size in the plan
  (`ListZip` already knows it); keep the staging-folder cleanup on `ErrTooLarge`.

### F-06 (Medium): unsigned public index and stores are trusted as authoritative
- Where: `internal/vault/vault.go:565-600` (`PublicIndex`/`MyRecipients` read `index.json`; the only check is
  `ShortID(public)==id`, which an attacker computes for their own key); used by `internal/app/contacts.go:362` (`Me`),
  `internal/app/crypto.go:141` ("Include myself"), `internal/cli/commands.go:153` (`encrypt --vault`). `contacts.json`
  (`recipients/store.go`), `plugin-trust.json` (`plugins/trust.go:80`), `settings.json` are likewise plain JSON files. The earlier
  ad-hoc audit already noted this; the threat model must say it explicitly.
- Failing case: someone who can write the data directory once (synced folder, shared machine, evil maid on a "lost laptop"
  scenario the threat model claims to cover) appends an `age1pq1…` key of their own to `index.json`, or edits one contact's key.
  Every later "Include myself" / contact encryption silently also locks to the attacker; nothing is displayed. `plugin-trust.json`
  edits pre-approve a malicious binary on PATH; `settings.json` can flip `pqPolicy`.
- Fix: while unlocked, derive "me" from the vault entries (authoritative) and ignore `index.json`; when locked, show the short ID
  of each "me" key on the Encrypt screen and warn when `index.json` has entries the vault lacks (check at unlock, rewrite the index
  from the vault). Optionally store an HMAC of `index.json`/`contacts.json`/trust under a key kept inside the vault so the unlocked app
  detects edits. Document in `SECURITY.md`: these files are integrity-protected only by OS permissions.

### F-07 (Medium): "Delete original" removes entries that were not encrypted
- Where: `internal/pack/pack.go:208-211` skips symlinks and special files ("not followed", reported in `Report.Skipped`);
  `internal/app/crypto.go:672` discards the report (`_, _, err = pack.EncryptDir(...)`); `crypto.go:726-731`
  `removeOriginal` runs `os.RemoveAll(it.Path)` after `verify` succeeded.
- Failing case: folder `project/` contains `current -> releases/2026-12` (a symlink) and a socket or FIFO. Lock it with "securely delete
  original after verifying". The archive has no `current` entry, verification passes, `RemoveAll` deletes the symlink and the special
  file, the user is told the original was deleted ("Deleted: true"). Files changed after packing (new files created while the job
  ran) are deleted too. Off by default, but irreversible.
- Fix: if `Report.Skipped` is non-empty or the folder's current file list differs from the packed one, do not delete: set
  `DeleteError` ("N items were not included") and keep the folder; or delete only the entries that were packed.
  Report `Skipped` to the UI in `JobResult` either way (also for plain encrypts).

### F-08 (Medium): signing secrets are visible to every step of the Windows release job
- Where: `.github/workflows/release.yml:42-46` sets `WIN_SIGN_PFX_B64`, `WIN_SIGN_PASSWORD`, `WIN_SIGN_TIMESTAMP` in the job-level `env`.
  Steps before and after the signing step (`apt-get`, `go install wails`, `make frontend-build` at line 55, which runs `npm ci`
  and the package lifecycle scripts, `actions/*`) all inherit them.
- Failing case: a compromised npm dependency (or a typo-squatted transitive one) with an `install`/`postinstall` script reads
  `process.env.WIN_SIGN_PFX_B64` and `WIN_SIGN_PASSWORD` during `npm ci`, exfiltrates the Authenticode certificate and signs malware
  as the project. (The workflow only runs on `v*` tags, but that is exactly when the secrets exist.)
- Fix: move the secrets to `env:` of the single "Build, package, sign" step (or a separate `sign` job fed by the unsigned artefact);
  run `npm ci --ignore-scripts` (and `npm rebuild` only for needed packages); `umask 077` before writing the `.pfx`; consider
  `environment: release` with required reviewers for the secrets.

### F-09 (Low): secret files on FAT/exFAT are written world-readable without telling the user
- Where: `internal/secure/secure.go:84`: `restrictFile` errors that wrap `ErrPermsUnsupported` are **ignored** for secret files.
  `SupportsOwnerOnly` (`secure.go:187`) has no caller; the frontend has no `perms-unsupported` handling (grep). OQ-07 required a warning.
- Failing case: Export key backup / keys.txt / paper data to a USB stick formatted exFAT: the file is created with whatever the mount's fixed mode is (typically world-readable), and
  the UI reports plain success.
- Fix: return a typed warning (`WriteResult{PermsRestricted bool}`) or call `SupportsOwnerOnly(dir)` in the app before secret exports
  and show the "anyone with the drive can read this" dialog; encrypted backups are already passphrase-protected, so keys.txt export is the one to block or confirm.

### F-10 (Low): no panic scrubbing or recovery
- Where: no `recover()` in the repo (`grep`), jobs run as bare goroutines (`internal/app/crypto.go:587`, `decrypt.go:320`), timers
  (`clipboard.go:55`, `vault/lock.go:98`); `main.go` has no top-level handler. `cli.Run` does not recover.
- Failing case: a panic in a job goroutine kills the whole process with a Go stack trace on stderr; `Shutdown` never runs, so the
  vault history is not flushed and a pending clipboard secret is not cleared. In CLI mode Go's panic exit status is 2, the same as
  `ExitUsage`, so scripts misread a crash as a usage error. Wails recovers only dispatcher panics (see F-02).
- Fix: `defer func(){ if r := recover(); r != nil { log generic "internal error" (no value), vault.Lock(), clip.clearNow() } }()` in
  each goroutine and in `main`/`cli.Run` (exit 1), `debug.SetTraceback("none")` in release builds.

### F-11 (Low): best-effort zeroing gaps
- Immutable string copies of secret key text: `keys_more.go:83` (`string(k.Secret)` for Reveal), `keys.go:334` (PaperBackup), `keys/keys.go:205,243`
  (`plugin.NewIdentity(string(k.Secret), …)`); passphrases as strings through `crypt.Options.Passphrase` (age API takes strings),
  `cli/commands.go:61` (`secret()` converts the zeroed buffer to a string), `app/crypto.go:753-760` (`req.Text` stays a string after `[]byte` is zeroed),
  `DecryptedText.Text`, `Preview.Text`. The unlocked vault keeps the passphrase in `Vault.pass` (needed for saves) and age identities in running jobs
  after `Lock()`.
- Not mitigated at process level: no `RLIMIT_CORE=0` / `PR_SET_DUMPABLE=0` on Linux (a crash dump or same-user `ptrace`/`/proc/PID/mem` read
  contains unlocked keys), no `VirtualLock`/`mlock`.
- Fix: accept and document (SECURITY.md already lists swap/hibernation as out of scope); cheap hardening: `prctl(PR_SET_DUMPABLE,0)` +
  `setrlimit(RLIMIT_CORE,0)` at start on Linux, `SetErrorMode`/WER exclusion on Windows; render Reveal/PaperBackup from `[]byte`.

### F-12 (Low): release/CI hardening gaps
- `release.yml` publishes on any `v*` tag without running `make test vet` or requiring the CI check on that commit; `actions/checkout`
  without `persist-credentials: false` leaves the (read-only) token in `.git/config` during `npm ci`; `apt-get install nsis zip osslsigncode` is unpinned;
  `go install …@vX` relies on the module proxy/sumdb only; `echo "$WIN_SIGN_PFX_B64" | base64 -d > "$RUNNER_TEMP/sign.pfx"` (line 59) uses the default umask;
  `ci.yml` runs on every push, which is fine (read-only token, no secrets). `permissions:` are minimal and only the `publish` job has `contents: write`.
- Fix: add `needs`/a `verify` job running `make test vet frontend-check` (and `govulncheck`) in `release.yml`; `persist-credentials: false`;
  generate `SHA256SUMS` plus build provenance (`actions/attest-build-provenance`) later.

### F-13 (Low): clipboard
- `internal/app/clipboard.go:42-60`: clears only if the clipboard still equals our value (SHA-256 compare, good; `ClipboardSet("")` only on match, good),
  default 45 s inside the required 30-60 s (`settings.go:65`, validated 30-60), cleared on lock and shutdown. Gaps: the digest is unsalted SHA-256 of
  the secret kept in memory for up to 60 s (a weak passphrase can be brute-forced from a memory dump: use `hmac` with a random per-copy key);
  clipboard-history tools (KDE Klipper, Windows Win+V) keep a copy beyond our reach, and a crash or SIGTERM skips `clearNow` (see F-03/F-10). Document it.

### F-14 (Info): plugin trust residuals
- `plugins.TrustStore.Require` checks path + SHA-256 before first use and after a change (`trust.go:185`; `keysFor`/`prepare` call it; `Inspect` never builds a
  running plugin identity: `inspect.MatchKeys` only unwraps X25519/PQ/SSH-ed25519/RSA). The library re-resolves PATH when it starts the binary
  (TOCTOU, accepted OQ-13). An approved plugin runs with the user's full privileges and can show arbitrary text in the app's own prompt dialogs
  (e.g. "Enter your vault passphrase"); the dialog shows the plugin name, but state this in SECURITY.md.

### F-15 (Info)
- `DefaultSettings().PQPolicy = "allow-insecure"` (`settings.go:67`): classic X25519/SSH recipients are allowed (Simple mode asks for
  confirmation); key generation still defaults to PQ. Make sure README/SECURITY.md say so.
- Preview hands decrypted PNG/JPEG/GIF/WebP (≤ 10 MiB, magic-checked with `http.DetectContentType`, no SVG/PDF) to the webview's image decoders;
  opt-in per file. Decoder bugs in WebKit/WebView2 are the remaining exposure.
- A second launch (`SingleInstanceLock`) lets any same-user process push file paths and `--decrypt` into the running instance; same-user is outside the threat model.

## 3. Checklist results (what was checked and found correct)

**Secrets reaching JS.** All 9 bound services (`System, Vault, Keys, Contacts, Settings, Plugins, Pass, Clipboard, Crypto`; 88 exported methods,
listed from `internal/app/*.go`) were read. Returned DTOs carry public data only (`KeyDTO` has `Public`, no `Secret`). Methods that return secret-derived data, all by design
and each gated: `Keys.Reveal` / `Keys.PaperBackup` (PNG *images*, advanced-only / vault passphrase re-entered, never text), `Pass.Generate` (a fresh passphrase), `Crypto.DecryptText`
and `Crypto.Preview` (plaintext the user asked to see; Preview ≤1 MiB text, ≤10 MiB image), `Keys.ExportPlain/ExportBackup/AddToSOPS` write to disk and return nothing. Plugin prompts (`plugins.Prompt`) carry no secrets;
a PIN only flows inbound through `Plugins.Respond`. Errors reach JS as `Error{Kind, Technical, Params}`; `Technical` is the library text (key-parse errors verified not to echo input, section 5), `Params` hold plugin
name/path/hash and file paths only. Frontend: no `console.*`, no `innerHTML`/`{@html}`, no `localStorage`/`sessionStorage`, no `window.open`; mock/dev switches are compiled out of production (`mock` count 0 in `frontend/dist`).
Destructive/secret methods re-check in Go, not just in the UI: `Keys.Delete` needs the typed label (`keys.go:157`); `Reveal`, `PaperBackup`, `ExportPlain` and `AddToSOPS` re-verify the vault passphrase (`verifyVault`); `ExportBackup` needs a separate strong passphrase that differs from the vault's.

**Logs, panics, prints.** No `log.*`/`fmt.Print*` in library code; `fmt.Fprint(os.Stderr)` only in `main.go:39,85` (static strings/error) and the CLI. See F-02 (Wails logger) and F-10 (no recovery).

**Zeroing.** `secure.Zero` is used on all passphrase byte slices, vault plaintext, key copies (`withKeys` wipes in a `defer`), file keys and the decrypted vault buffer; `Vault.wipeLocked` zeroes keys, passphrase and history on lock. Gaps: F-11.

**Clipboard.** F-13; only our own value is cleared (verified in `clearMatching`), never auto-copies secrets (`CopySecret` is called by the UI after an explicit click).

**File writes.** Every file write in `internal/` goes through `secure` (`CreateAtomic`/`WriteFileAtomic`) except: directory creation (`MkdirAll 0700`), `os.Rename` of the vault aside folder (`vault/aside.go`), and the extractor's `os.Root.OpenFile` (below).
Vault, `.bak`, SSH key files, index, contacts, settings, trust, keys.txt, SOPS, backups are `secret=true` (0600, tested by re-stat); ciphertext and public exports are 0644. Decrypted output: 0600 by default on Unix (`DefaultPrivateOutput`), inherited ACL on Windows (D-039);
CLI decrypt `-o` is always private. No-clobber is `link(2)` / `MoveFileEx` without replace (`link(2)` also refuses a dangling-symlink destination with EEXIST). Gaps: F-03 (temp sweep), F-09 (FAT), F-07.
Windows: the secret temp file is created with the folder's inherited ACL and restricted right after (`secure_windows.go:62-72`, `applyACL`/`restrictFile`), so a brief window exists before the DACL applies (Low, unverified on Windows).

**CSP.** Prod: `default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; media-src/object-src/frame-src/worker-src 'none'; base-uri/form-action 'none'; frame-ancestors 'none'`
via asset-server middleware on every response plus the same `<meta>`, with `nosniff`, `no-referrer`, COOP and a restrictive Permissions-Policy. Dev (`-tags dev`): adds `style-src 'unsafe-inline'` and
`connect-src ws: http://localhost:*` (acceptable for `wails dev`; the shipped `build/bin/agedesk` contains only the prod policy: `strings` finds no `ws:`; release build commands pass only `webkit2_41`). The `<meta>` in `vite.config.ts` omits `frame-ancestors` (meta ignores it anyway).
Bundle: `grep https?://` in `frontend/dist` finds only `w3.org` XML namespaces and `svelte.dev/e/*` strings inside error messages (never fetched); no `eval(`, `new Function(`, string `setTimeout`; no inline `<script>`/`style=`; fonts and CSS are local files.
`EnableFraudulentWebsiteDetection:false`, drag-drop to webview disabled, no devtools flag in release commands.

**Network.** `go list -deps ./...` pulls `net`, `net/http`, `crypto/tls` only via Wails' asset server/`httpguts` and `golang.org/x/crypto/ssh`; the only first-party importer is `internal/app` (for `http.Handler` and `DetectContentType`).
No `http.Get/Client`, `net.Dial/Listen`, `url.Parse`, `websocket` in any first-party package. No GitHub fetch code exists. `govulncheck`: F-01. `npm audit --omit=dev` (2 runtime packages, fontsource): **0 vulnerabilities**.

**Plugins.** `AGEDEBUG` is unset at start in both entry points (`main.go:30`, `cmd/agedesk-cli/main.go`) and age reads it at call time (`plugin/client.go:455`), so it is effective. Trust prompt on first use and on hash/path change (`TrustStore.Status`); `Approve` re-hashes and compares the hash the user saw (`app/plugins.go:70`).
Inspect never runs a plugin. `Resolve` uses `exec.LookPath`, which since Go 1.19 refuses current-directory hits (`ErrDot` → treated as not found), and `DiscoverIn` ignores relative PATH entries: cwd is not searched on Windows. Names are validated (`ValidName`). CLI mode refuses plugin keys. Residuals: F-14.

**Extraction safety.** Reviewed `SafePath`, `extractor`, `ExtractTar/Zip`; fuzzed (section 5). Unsafe names (`..`, absolute, drive, UNC, NUL, Windows reserved/ADS) are skipped and reported; symlinks, hard links, devices skipped; writes go through `os.Root` with `O_EXCL`; staging folder + drain-to-EOF + no-clobber rename; modes masked `(m&0755)|0600`; entry/size caps. Gaps: F-01 (Go `os.Root`/tar CVEs), F-05 (bomb), F-03 (staging left on crash).
Preview limits (1 MiB text / 10 MiB image, `LimitReader(limit+1)`) work. Text preview rejects NUL/invalid UTF-8; images are sniffed.

**Auto-lock.** Idle timer, manual lock, lock on app exit, clipboard clear and plugin-prompt cancel on lock all work (`Vault.lock`, `App.onLock`); activity is whatever the frontend reports through `Vault.Touch`; running jobs touch the vault while decrypting. Gap: F-04.

**CLI mode.** No secret in argv or env (`-p`, vault, SSH and identity-file passphrases come only from `/dev/tty`/`CONIN$` via `term.ReadPassword`; no stdin/env fallback, `errNoTTY` otherwise); `-r/-R/-i` take public keys or paths; refuses binary to a terminal; `-o` is atomic, no-clobber unless `--force`, private on decrypt;
decrypt to stdout streams unauthenticated tail data (same as age; documented, exit 4 at the end); vault is locked via `defer v.Lock()`. Exit codes follow `docs/CLI.md` (0,1,2,3,4,5,6,130). `agedesk-cli` and `agedesk` share the code. Gaps: F-03 (SIGTERM), F-10 (panic = exit 2), F-11 (`secret()` returns a string),
unbounded `os.ReadFile` of `-i/-R` files (a path to `/dev/zero` exhausts memory; user-supplied path, ignore or add `io.LimitReader`).

**Workflows.** `permissions: contents: read` at top level in both; only `publish` has `contents: write`. All five action SHAs verified against the action repositories (`git ls-remote … refs/tags/<tag>`, 2026-12-19):
`actions/checkout` v7.0.1 = `3d3c42e5…`, `actions/setup-go` v7.1.0 = `d8cbb804…`, `actions/setup-node` v7.2.0 = `8fccf151…`, `actions/upload-artifact` v7.0.2 = `cf430e03…`, `actions/download-artifact` v8.0.2 = `9000827c…`: **all match**. Downloaded tools are checksum-verified (`age` v1.4.0 SHA-256, `appimagetool`).
Findings: F-08, F-12, F-01 (go-version-file pins an old toolchain).

## 4. Large-file run (`make test-large`, 10 GiB)

Run on this machine (8 cores, 15 GiB RAM, ext4 on NVMe `/dev/nvme0n1p2`, not tmpfs; temp dir `.large-tmp` inside the repo, removed afterwards), `AGEDESK_LARGE_SIZE=10GiB`, 2026-12-19. **All pass**, exit 0, 76 s wall for the whole target.

| Test | Result |
|------|--------|
| `TestLargeFile` (10 GiB encrypt) | 22.77 s, 450 MiB/s, peak HeapInuse 4.3 MiB, **peak VmRSS 16.2 MiB** (VmHWM 16.2 MiB), 442 progress calls |
| `TestLargeFile` (10 GiB decrypt, authenticate to EOF) | 29.0 s, 353 MiB/s, peak HeapInuse 4.1 MiB, **peak VmRSS 16.6 MiB**, 580 progress calls |
| `TestLargeFileStreaming` (1 GiB round trip, crypt) | 13.8 s, max HeapInuse 1.4 MiB |
| `TestLargeFolderStreaming` (pack) | 13.1 s, max HeapInuse 5.2 MiB |

Memory stays flat (~16 MiB RSS) independent of size: streaming is confirmed.

## 5. Fuzzing

New fuzz tests (committed; seeds in `internal/*/testdata/fuzz/<Target>/` plus `f.Add` seeds). Each target ran 45 s on 8 workers (plus 25-30 s re-runs); **no crash, no invariant violation** in any target.
(One failure during the first run was a bug in my own test, an empty-string `Contains` check, fixed and re-run clean.)

| Target | File | Invariants checked | Execs (45 s) |
|--------|------|--------------------|--------------|
| `FuzzParseRecipient` | `internal/recipients/fuzz_test.go` | no panic; a secret key never parses as a recipient; error never echoes long input | 1.20 M |
| `FuzzParseRecipientsFile` | same | no panic; identities rejected; no key text in errors | 121 k (+1.17 M re-run) |
| `FuzzParseIdentity` | `internal/keys/fuzz_test.go` | no panic; errors don't echo the key text | 676 k (re-run) |
| `FuzzParseIdentityFile` | same | no panic (age/PEM/plain, passphrase callbacks fail fast); no key text in errors | 666 k |
| `FuzzInspectHeader` | `internal/inspect/fuzz_test.go` | no panic/hang on armored+binary headers; sizes consistent | 1.44 M |
| `FuzzSafePath` | `internal/pack/fuzz_test.go` | result is relative, no `..`/`.`/empty/backslash/NUL component (linux + windows rules) | 1.73 M |
| `FuzzExtractTar` | same | nothing outside dest, no symlink/special file, no staging dir left, failed run leaves no final dir | 306 k (25 s re-run) |
| `FuzzExtractZip` | same | same | 3.7 k (slow minimisation phase) |

Note: execs appear to stall at "0/sec" for the recipients-file and archive targets; this is the Go fuzzer's input-minimisation phase (re-runs with `-fuzzminimizetime=0` show 27-41 k and 12 k execs/s, and direct timing of `ParseFile` on 1-6 MB adversarial files shows < 0.3 s). Reproduce a short run with
`go test ./internal/pack -run '^$' -fuzz '^FuzzExtractTar$' -fuzztime 30s -fuzzminimizetime 0`. Longer runs (hours) before the release are advisable, especially for the extractors.

## 6. Tools and commands used

`govulncheck` v1.11.0 (installed to a scratch dir; DB fetched 2026-12-19) `-tags webkit2_41 ./...`; `go list -deps ./...`; `npm audit --omit=dev` (frontend); `git ls-remote` for the action SHAs; `strings` on `build/bin/agedesk`; temporary probe tests (since removed) that called every bound method with empty/odd arguments (no panic) and measured the zip ratio (F-05); Wails 2.17.3 source read for the dispatcher (F-02).
`go test ./...` still passes with the new fuzz tests (seeds only).

## 7. Suggested M6-B order
1. F-01 (toolchain + govulncheck in CI), F-02 (silence Wails logger), F-08 (scope signing secrets): small, mechanical.
2. F-05, F-07, F-03, F-04, F-06: behaviour changes with tests (extract limits; delete-original guard; temp journal + sweep + signal handling; suspend lock; vault-derived "me").
3. Low items F-09..F-13, then SECURITY.md text for F-06, F-11, F-13, F-14, F-15.


## 8. Status after M6-B

All Medium findings are fixed or mitigated with the residual risk written down; no High or Medium is open without a documented reason.

| ID | Status | What was done |
|----|--------|---------------|
| F-01 | Fixed | `toolchain go1.26.12` in `go.mod` (setup-go reads it), `make vulncheck` in CI and release, test `test/toolchain`. `govulncheck` itself could not be re-run offline here: run `make vulncheck` once with network. |
| F-02 | Fixed | `app.QuietLogger` passed as Wails `Logger` (`main.go`); `TestQuietLoggerWritesNothing`. |
| F-03 | Fixed (item 4 not done) | `secure` journal (`pending-tmp.json`, pid-tagged) + `Sweep` at GUI/CLI start, extraction staging tracked too, SIGTERM/SIGHUP cancel jobs (CLI context, GUI handler in `main.go`); `TestSweepRemovesLeftovers`. Not done: decrypt temp files stay 0644 when 'private output' is off (a final chmod would also change the final file's rights); they are swept at next start, and the default on Unix is private. |
| F-04 | Fixed for suspend; screen-lock hook accepted | `Vault.LockIfExpired` (wall clock) polled every 5 s by the countdown loop; `TestLockIfExpiredAfterSuspend`. Windows `WM_POWERBROADCAST`/session-lock and logind D-Bus hooks are NOT implemented (need those OSes to test): OQ-87, SECURITY.md. |
| F-05 | Fixed | `MaxRatio` (default 200:1, `ErrCompressionBomb`) in `ExtractZip`; `extractLimit` = min(64 GiB, free space − 1 GiB) in `decryptOne`; `TestExtractZipRefusesCompressionBomb`, `TestExtractLimitBounded`. No 'Advanced' opt-in and no unpacked-size line in the plan yet (OQ-88). |
| F-06 | Mitigated, residual accepted | Unlocked `MyRecipients` comes from the vault; `Unlock` rewrites a tampered `index.json`; `TestIndexTamperingIgnoredAndHealed`. While locked, and for `contacts.json`, `plugin-trust.json`, `settings.json`, the files are still trusted: documented in `SECURITY.md` (full protection against an attacker who can write the data dir is impossible without a key outside it). No UI warning about a repaired index (OQ-89). |
| F-07 | Fixed | `packedAll` refuses to delete a folder with skipped entries or whose files/dirs differ from what was packed (`errNotAllPacked`, kind `not-all-packed`, i18n en); `JobResult.Skipped` now filled for encrypts; `TestDeleteOriginalKeepsFolderWithSkippedEntries`. |
| F-08 | Fixed | Signing secrets only in the env of 'Prepare signing' / 'Build, package, sign'; `umask 077`; `npm ci --ignore-scripts` (verified offline that the frontend still builds). |
| F-09 | Accepted Low | Needs a new warning dialog and strings in the UI (and a FAT drive to test). Documented in `SECURITY.md`; OQ-90. |
| F-10 | Fixed | `recover` in `runItems` (generic `unknown` error, no value) and `cli.Run` (exit 1); `debug.SetTraceback("none")` in both entry points; `TestJobPanicIsContained`, `TestRunPanicExitsOne`. Clipboard timer goroutine and vault timer not wrapped (they call only our own code). |
| F-11 | Partly fixed, rest accepted | `RLIMIT_CORE=0` on Unix at start. Not done: `PR_SET_DUMPABLE` (could break portals/helpers, untestable here), mlock, string copies of secrets (the age API takes strings), Windows WER. Documented in `SECURITY.md`. |
| F-12 | Fixed except pinning | `verify` job gates both build jobs (`make frontend-check vet test vulncheck`), `persist-credentials: false` on all checkouts, `umask 077`. Accepted: unpinned apt packages and `go install …@version` (proxy/sumdb integrity), no provenance attestation yet. |
| F-13 | Fixed (history tools accepted) | Per-copy random key + HMAC-SHA-256 instead of SHA-256. Clipboard-manager history is documented in `SECURITY.md`. |
| F-14 | Accepted (Info) | Documented in `SECURITY.md` (plugin trust). |
| F-15 | Accepted (Info) | Documented in `README.md`/`SECURITY.md`. |

Tests added: one per fix (names above); they fail without the fix. The full gate (`make test vet frontend-check test-interop`, vitest, `-race`) is in `docs/STATUS.md`.
