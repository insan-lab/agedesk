# Sub-agent M2-C: CLI interop, CCTV vectors, negative + large-file tests
Read `docs/tasks/M2-common.md` first. Backend packages in `internal/` are done (M2-A, M2-B);
read their APIs. You own `test/` (package `interop_test` etc.) and may fix bugs you find in
`internal/*` (small, well-tested fixes; note each in your summary + DECISIONS.md).

1. Interop vs the official CLI (`age`, `age-keygen` on PATH; build `age-inspect` and
   `age-plugin-*` from /tmp/age-src into a temp dir if useful). Both directions
   (AgeDesk→CLI and CLI→AgeDesk) for: PQ, X25519, ssh-ed25519, ssh-rsa, passphrase (scrypt),
   armor on/off, multiple recipients, recipients files, identity files with several keys,
   passphrase-encrypted identity files, tag/tagpq if testable, folder pack (tar) then
   `age -d | tar -t`, inspect JSON vs `age-inspect --json`. Table-driven.
2. C2SP CCTV age vectors (https://github.com/C2SP/CCTV/tree/main/age): vendor them into
   `test/testdata/cctv/` (check licence; record it) and run every vector through our decrypt
   path, asserting expected success/failure + payload hash.
3. Negative tests: wrong key, wrong passphrase, truncated file, tampered header/payload,
   mixed PQ/classic recipients (blocked up front with our typed error), passphrase+recipient,
   work factor > 22, not-an-age-file, missing plugin; each must map to the right `crypt.Classify` kind.
4. Large-file: streaming 10 GiB test gated by `AGEDESK_LARGE=1` (default skip), sparse/zero
   source generated on the fly, assert bounded RSS (runtime.MemStats + /proc/self/status VmHWM
   on Linux), progress monotonic, cancel removes partial output. Run it once with 2 GiB locally
   and report numbers.
5. Add `Makefile` targets: `test`, `test-interop`, `test-large`, `vet` (incl. GOOS=windows).
Commit with `git add test Makefile internal ...`.
