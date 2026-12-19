# M2 common rules (all M2 sub-agents)

- Repo: /home/cm/Documents/lab/agedesk. Read `docs/prompt.md`, `docs/DECISIONS.md` (binding,
  esp. D-018/D-019), `docs/FEATURE-MATRIX.md`, `docs/OPEN-QUESTIONS.md` (all recommendations ACCEPTED).
  age source is at /tmp/age-src (v1.4.0); re-clone if missing.
- Go module `github.com/rafidalhaque/agedesk`, toolchain go1.26. Only these deps unless truly
  needed: filippo.io/age (+ subpackages), golang.org/x/crypto, golang.org/x/sys. If you need
  another dep, run `go get` then `go mod tidy` and mention it in your summary.
- Another agent works IN PARALLEL on other `internal/` packages. Only create/edit files in the
  packages you own (plus go.mod/go.sum via go tooling). Never touch other agents' packages.
- No custom crypto. No logging of secrets/plaintext/passphrases. Best-effort zeroing of byte
  slices holding secrets. Errors are typed (sentinel/`errors.Is`-able) so the UI can map them
  to plain-language messages + "what to do next".
- Every exported function gets unit tests (`go test ./internal/<pkg>/...` must pass, also `go vet`).
  Tests that need the `age`/`age-keygen` CLI must `t.Skip` if not on PATH.
- Cross-platform: Linux + Windows must compile (`GOOS=windows go vet ./internal/...`).
- Commit your own paths only: `git add internal/<yourpkgs> go.mod go.sum && git commit -m "M2: ..."`.
  Commit at sensible checkpoints. If commit fails due to a concurrent commit, just retry.
- Append decisions to `docs/DECISIONS.md` as `## D-0xx (M2) …` (re-read file first; append only).
- Finish with a ≤15-line summary: packages, API surface, test status, open issues.

## Shared API contract: `internal/secure` (owned by agent M2-A; implement it FIRST and commit)
```go
package secure
// WriteFileAtomic writes data via temp file in the same dir + fsync + rename.
// secret=true → 0600 on Unix, protected owner+SYSTEM DACL on Windows (D: OQ-07).
// Fails with ErrExists if path exists and overwrite==false.
func WriteFileAtomic(path string, data []byte, secret, overwrite bool) error
// CreateAtomic returns a writer to a temp file; Commit() renames (no-clobber unless overwrite),
// Abort() removes the temp file. Used for streaming outputs.
func CreateAtomic(path string, secret, overwrite bool) (*AtomicFile, error)
func (f *AtomicFile) Write(p []byte) (int, error)
func (f *AtomicFile) Commit() error
func (f *AtomicFile) Abort() error
func RestrictPerms(path string) error   // apply owner-only perms to existing file
func Zero(b []byte)                     // best-effort wipe
var ErrExists error
```
