# Sub-agent M2-A: secure, crypt, pack, inspect, passgen
Read `docs/tasks/M2-common.md` first (rules + `internal/secure` contract). You own:
`internal/secure`, `internal/crypt`, `internal/pack`, `internal/inspect`, `internal/passgen`.

1. `internal/secure` exactly per contract (Windows ACL via x/sys/windows in a `_windows.go` file). Commit it first.
2. `internal/crypt`: streaming encrypt/decrypt over io.Reader/io.Writer taking `[]age.Recipient`
   / `[]age.Identity` (callers build those). Options: armor, passphrase (scrypt, workfactor
   default 18, cap 22 on decrypt), progress callback (bytes, total), `context.Context` cancel.
   File helpers: EncryptFile/DecryptFile using secure.CreateAtomic → partial output removed on
   cancel/error; output naming `name.ext.age`, no-clobber with suggested alternative names (OQ-20).
   Auto-detect armor on decrypt. Text helpers for in-memory encrypt/decrypt.
   Enforce mixing rule up front: `CheckRecipients([]age.Recipient)` returning typed errors
   (ErrMixedPQClassic, ErrPassphraseNotAlone, …) before age would fail.
   Human error classification: `Classify(err) Kind` covering no matching identity, wrong
   passphrase, truncated/corrupted, tampered header, needs plugin X, work factor too high,
   not an age file, etc. (verify the actual age error strings/types in /tmp/age-src).
   Also expose seekable decryption (`age.DecryptReaderAt`) for preview of binary files.
3. `internal/pack`: stream a folder into tar (default) or zip (Advanced) directly into the
   encrypt writer — never a temp plaintext file. Safe extraction (OQ-19: no path traversal,
   no absolute paths, no symlink escapes, no device files, size/entry limits, no clobber).
   Detect "is this a tar/zip" from decrypted stream prefix.
4. `internal/inspect`: rebuild age-inspect from public APIs (D-006): version, armored, stanza
   types + counts, PQ yes/no, passphrase yes/no, size breakdown header/overhead/payload,
   match "which of my keys can open this" per OQ-06 given a list of my recipients/tags
   (never run plugins). JSON output compatible with `age-inspect --json` field names where possible.
   Test against real `age-inspect` output if you can build it from /tmp/age-src.
5. `internal/passgen`: word-based passphrase generator (crypto/rand; use age's own wordlist if
   exported, else embed a public-domain list e.g. EFF large — note licence), N words param,
   strength estimate (entropy-based; zxcvbn-style score 0-4; dependency allowed if pure Go and
   BSD/MIT compatible, else implement simple estimator and document).
Large-file test: 1 GiB streaming test gated by env `AGEDESK_LARGE=1`, check memory stays bounded.
