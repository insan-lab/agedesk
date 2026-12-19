package app

import (
	"archive/tar"
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/pack"
)

// lockForMe locks path for my keys and returns the .age file.
func lockForMe(t *testing.T, a *App, rt *fakeRuntime, path string) string {
	t.Helper()
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{path}, Recipients: RecipientSel{IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	d, e := waitJob(t, rt, id)
	if e != nil || d.OK != 1 {
		t.Fatalf("lock: %+v %+v", d, e)
	}
	return d.Results[0].Output
}

// lockWithPass makes a passphrase file with the library directly.
func lockWithPass(t *testing.T, dir, name, content, pass string) string {
	t.Helper()
	in := write(t, dir, name, content)
	out, err := crypt.EncryptFile(nil, in, "", nil, crypt.FileOptions{Options: crypt.Options{Passphrase: pass, WorkFactor: 15}})
	os.Remove(in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// runDecrypt runs a decrypt job to its end.
func runDecrypt(t *testing.T, a *App, rt *fakeRuntime, req DecryptRequest) (*JobDone, *JobError) {
	t.Helper()
	id, err := a.Crypto.StartDecrypt(req)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return waitJob(t, rt, id)
}

// firstError is the error of the only result (or the job error).
func firstError(t *testing.T, d *JobDone, e *JobError) *Error {
	t.Helper()
	switch {
	case e != nil && e.Error != nil:
		return e.Error
	case d != nil && len(d.Results) > 0 && d.Results[0].Error != nil:
		return d.Results[0].Error
	}
	t.Fatalf("expected an error: %+v %+v", d, e)
	return nil
}

func TestPlanDecrypt(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "report.pdf", "x")
	enc := lockForMe(t, a, rt, f)
	os.Remove(f)
	pass := lockWithPass(t, dir, "wifi.txt", "x", "p")
	plain := write(t, dir, "notes.txt", "not locked")
	tarAge := write(t, dir, "docs.tar.age", mustRead(t, enc))
	other := write(t, dir, "weird", mustRead(t, enc))

	items, err := a.Crypto.PlanDecrypt([]string{enc, pass, plain, tarAge, other, filepath.Join(dir, "nope.age")}, "", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if it := items[0]; it.Error != nil || it.OutName != "report.pdf" || it.Passphrase || it.CanExtract || it.Armor {
		t.Fatalf("file: %+v", it)
	}
	if it := items[1]; !it.Passphrase || it.WorkFactor != 15 || it.OutName != "wifi.txt" {
		t.Fatalf("pass: %+v", it)
	}
	if it := items[2]; it.Error == nil || it.Error.Kind != "not-age-file" {
		t.Fatalf("plain: %+v", it.Error)
	}
	if it := items[3]; !it.CanExtract || !it.Extract || it.OutName != "docs" {
		t.Fatalf("packed: %+v", it)
	}
	if it := items[4]; it.OutName != "weird.decrypted" || it.Extract {
		t.Fatalf("no .age: %+v", it)
	}
	if it := items[5]; it.Error == nil || it.Error.Kind != "not-found" {
		t.Fatalf("missing: %+v", it.Error)
	}
	// Extract off: the archive is kept as a file; a taken name gets (2).
	write(t, dir, "docs", "taken")
	items, _ = a.Crypto.PlanDecrypt([]string{tarAge}, "", false, false)
	if items[0].Extract || items[0].OutName != "docs.tar" {
		t.Fatalf("keep tar: %+v", items[0])
	}
	items, _ = a.Crypto.PlanDecrypt([]string{tarAge}, "", true, false)
	if !items[0].Renamed || items[0].OutName != "docs (2)" {
		t.Fatalf("taken: %+v", items[0])
	}
	if _, err := a.Crypto.PlanDecrypt([]string{enc}, filepath.Join(dir, "missing"), false, false); kindOf(err) != "output-not-folder" {
		t.Fatalf("outdir: %v", err)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPlanDecryptWorkFactor(t *testing.T) {
	a, _ := newUnlocked(t)
	dir := t.TempDir()
	// A header that asks for 2^23 work: only the header is read to refuse it (OQ-22).
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, 16))
	body := base64.RawStdEncoding.EncodeToString(make([]byte, 32))
	mac := base64.RawStdEncoding.EncodeToString(make([]byte, 32))
	p := write(t, dir, "big.age", "age-encryption.org/v1\n-> scrypt "+salt+" 23\n"+body+"\n--- "+mac+"\n"+strings.Repeat("x", 64))
	items, _ := a.Crypto.PlanDecrypt([]string{p}, "", false, false)
	e := items[0].Error
	if e == nil || e.Kind != "work-factor-too-high" || e.Params["workFactor"] != 23 {
		t.Fatalf("%+v", e)
	}
}

func TestDecryptFileRoundTrip(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "report.pdf", "hello report")
	enc := lockForMe(t, a, rt, f)
	os.Remove(f)

	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	if e != nil || d.OK != 1 {
		t.Fatalf("%+v %+v", d, e)
	}
	r := d.Results[0]
	if r.Output != f || r.Kind != "file" || r.OpenedWith != "Work key" || r.OpenedClass != "yes" || r.Bytes != 12 {
		t.Fatalf("%+v", r)
	}
	if got := mustRead(t, f); got != "hello report" {
		t.Fatal(got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(f); fi.Mode().Perm() != 0o600 {
			t.Fatalf("perm %v (D-039)", fi.Mode().Perm())
		}
	}
	if ps := rt.progress(d.ID); len(ps) == 0 || ps[len(ps)-1].Item != 1 {
		t.Fatalf("progress %+v", ps)
	}
	h, _ := a.Vault.History()
	if len(h) == 0 || h[0].Action != "decrypt" || h[0].Name != "report.pdf.age" || h[0].Protection != "pq" {
		t.Fatalf("history %+v", h)
	}
	// Run again: the output exists, so the copy is named (2) and nothing is replaced.
	d, _ = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	if d.Results[0].Output != filepath.Join(dir, "report (2).pdf") {
		t.Fatalf("%+v", d.Results[0])
	}
	// Overwrite is Advanced only.
	if _, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{enc}, Overwrite: true}); kindOf(err) != "advanced-only" {
		t.Fatalf("overwrite: %v", err)
	}
	// An output folder.
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)
	d, _ = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, OutDir: out})
	if d.Results[0].Output != filepath.Join(out, "report.pdf") {
		t.Fatalf("%+v", d.Results[0])
	}
}

func TestDecryptOverwriteAdvanced(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	if _, err := a.Settings.SetMode("advanced"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f := write(t, dir, "a.txt", "new")
	enc := lockForMe(t, a, rt, f)
	os.WriteFile(f, []byte("old"), 0o644)
	items, _ := a.Crypto.PlanDecrypt([]string{enc}, "", false, true)
	if !items[0].Replaces || items[0].Renamed {
		t.Fatalf("%+v", items[0])
	}
	d, _ := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Overwrite: true})
	if d.OK != 1 || mustRead(t, f) != "new" {
		t.Fatalf("%+v", d)
	}
}

func TestDecryptPassphraseFiles(t *testing.T) {
	a, rt := newUnlocked(t) // no keys at all: a passphrase file doesn't need one
	dir := t.TempDir()
	enc := lockWithPass(t, dir, "wifi.txt", "wifi secret", "abandon ability able")

	if _, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{enc}}); kindOf(err) != "passphrase-required" {
		t.Fatalf("no passphrase: %v", err)
	}
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Passphrase: "wrong one"})
	if k := firstError(t, d, e); k.Kind != "wrong-passphrase" {
		t.Fatalf("wrong: %+v", k)
	}
	if _, err := os.Stat(filepath.Join(dir, "wifi.txt")); err == nil {
		t.Fatal("output left after a wrong passphrase")
	}
	d, e = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Passphrase: "abandon ability able"})
	if e != nil || d.Results[0].OpenedClass != "passphrase" || d.Results[0].OpenedWith != "" {
		t.Fatalf("%+v %+v", d, e)
	}
	if mustRead(t, filepath.Join(dir, "wifi.txt")) != "wifi secret" {
		t.Fatal("content")
	}
	// Works with the vault locked.
	a.Vault.Lock()
	os.Remove(filepath.Join(dir, "wifi.txt"))
	d, e = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Passphrase: "abandon ability able"})
	if e != nil || d.OK != 1 {
		t.Fatalf("locked vault: %+v %+v", d, e)
	}
}

func TestDecryptErrorKinds(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "doc.txt", strings.Repeat("some contents ", 5000))
	good := lockForMe(t, a, rt, f)
	goodBytes := []byte(mustRead(t, good))
	os.Remove(f)

	// Someone else's file: no key of mine opens it.
	other, _ := age.GenerateHybridIdentity()
	var buf bytes.Buffer
	w, _ := age.Encrypt(&buf, other.Recipient())
	w.Write([]byte("for someone else"))
	w.Close()
	elsewhere := write(t, dir, "elsewhere.age", buf.String())

	mutate := func(name string, f func([]byte) []byte) string {
		return write(t, dir, name, string(f(append([]byte(nil), goodBytes...))))
	}
	lastLine := bytes.LastIndex(goodBytes[:bytes.Index(goodBytes, []byte("\n--- "))+5], []byte("--- "))
	macAt := bytes.Index(goodBytes, []byte("\n--- ")) + 6
	_ = lastLine

	cases := []struct {
		name string
		path string
		kind string
	}{
		{"no key matches", elsewhere, "no-match"},
		{"cut short", mutate("short.age", func(b []byte) []byte { return b[:len(b)-30] }), "corrupted"},
		{"cut in the header", mutate("hdr.age", func(b []byte) []byte { return b[:40] }), "truncated"},
		{"payload changed", mutate("flip.age", func(b []byte) []byte { b[len(b)-20] ^= 1; return b }), "corrupted"},
		{"header changed", mutate("mac.age", func(b []byte) []byte {
			if b[macAt] == 'A' {
				b[macAt] = 'B'
			} else {
				b[macAt] = 'A'
			}
			return b
		}), "tampered-header"},
		{"not an age file", write(t, dir, "plain.age", "just text\n"), "not-age-file"},
		{"empty", write(t, dir, "empty.age", ""), "not-age-file"},
		{"newer format", write(t, dir, "v2.age", "age-encryption.org/v2\n-> X25519 abc\n"), "unsupported-version"},
		{"powershell", write(t, dir, "ps.age", "age-encryption.org/v1\r\n-> X25519 abc\r\n"), "powershell-mangled"},
		{"armor damaged", write(t, dir, "arm.age", "-----BEGIN AGE ENCRYPTED FILE-----\n!!!notbase64!!!\n-----END AGE ENCRYPTED FILE-----\n"), "invalid-armor"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			outs := before(t, dir)
			id, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{c.path}})
			var k *Error
			if err != nil {
				k = ToError(err)
			} else {
				d, e := waitJob(t, rt, id)
				k = firstError(t, d, e)
			}
			if k.Kind != c.kind {
				t.Fatalf("kind %q, want %q (%s)", k.Kind, c.kind, k.Technical)
			}
			if k.Message != "errors."+c.kind+".message" || k.Next != "errors."+c.kind+".next" {
				t.Fatalf("keys %+v", k)
			}
			if after := before(t, dir); after != outs {
				t.Fatalf("files left behind:\n%s\n---\n%s", outs, after)
			}
		})
	}

	// The no-match screen gets its numbers: 1 key tried, 1 recipient, post-quantum.
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{elsewhere}})
	k := firstError(t, d, e)
	if k.Params["keys"] != 1 || k.Params["recipients"] != 1 || k.Params["pq"] != "yes" {
		t.Fatalf("params %+v", k.Params)
	}
}

// before lists the files in dir (a snapshot to prove nothing was left behind).
func before(t *testing.T, dir string) string {
	t.Helper()
	var names []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		names = append(names, p)
		return nil
	})
	return strings.Join(names, "\n")
}

func TestDecryptLockedVaultAndMissingFile(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "a.txt", "hi")
	enc := lockForMe(t, a, rt, f)
	os.Remove(f)
	a.Vault.Lock()
	if _, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{enc}}); kindOf(err) != "vault-locked" {
		t.Fatalf("locked: %v", err)
	}
	if _, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{filepath.Join(dir, "gone.age")}}); kindOf(err) != "not-found" {
		t.Fatalf("missing: %v", err)
	}
	if _, err := a.Crypto.StartDecrypt(DecryptRequest{}); kindOf(err) != "not-found" {
		t.Fatalf("no paths: %v", err)
	}
	// A passphrase on a file made for keys: it still needs the vault.
	if _, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{enc}, Passphrase: "x"}); kindOf(err) != "vault-locked" {
		t.Fatalf("pass on key file: %v", err)
	}
}

func TestDecryptBatchMixed(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "one.txt", "1")
	enc := lockForMe(t, a, rt, f)
	os.Remove(f)
	pass := lockWithPass(t, dir, "two.txt", "2", "same words here")
	bad := write(t, dir, "three.age", "nope")
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc, pass, bad}, Passphrase: "same words here"})
	if e != nil || d.OK != 2 || d.Failed != 1 || d.Results[2].Error.Kind != "not-age-file" {
		t.Fatalf("%+v %+v", d, e)
	}
}

func TestDecryptCancel(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "big.bin", strings.Repeat("0123456789abcdef", 1<<20)) // 16 MiB
	enc := lockForMe(t, a, rt, f)
	os.Remove(f)
	crypt.ProgressInterval = 0
	t.Cleanup(func() { crypt.ProgressInterval = 50e6 })
	id, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{enc}})
	if err != nil {
		t.Fatal(err)
	}
	a.Crypto.Cancel(id)
	d, e := waitJob(t, rt, id)
	if e == nil || e.Error.Kind != "canceled" {
		t.Fatalf("%+v %+v", d, e)
	}
	if _, err := os.Stat(f); err == nil {
		t.Fatal("partial output left")
	}
	if left := before(t, dir); strings.Contains(left, ".tmp") {
		t.Fatalf("temp file left: %s", left)
	}
}

// ---- folders ------------------------------------------------------------

func TestDecryptExtractFolder(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	src := filepath.Join(dir, "contracts")
	write(t, src, "a.txt", "alpha")
	write(t, src, "sub/b.txt", "beta")
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{src}, Recipients: RecipientSel{IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := waitJob(t, rt, id)
	enc := d.Results[0].Output
	if filepath.Base(enc) != "contracts.tar.age" {
		t.Fatal(enc)
	}
	os.RemoveAll(src)

	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Extract: true})
	if e != nil {
		t.Fatalf("%+v", e)
	}
	r := d.Results[0]
	if r.Kind != "folder" || r.Output != src || r.Files != 2 || r.OpenedWith != "Work key" {
		t.Fatalf("%+v", r)
	}
	if mustRead(t, filepath.Join(src, "sub", "b.txt")) != "beta" {
		t.Fatal("content")
	}
	if left := before(t, dir); strings.Contains(left, ".agedesk-extract") {
		t.Fatalf("staging left: %s", left)
	}
	// Again: a new folder "contracts (2)", the first is untouched.
	d, _ = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Extract: true})
	if d.Results[0].Output != filepath.Join(dir, "contracts (2)") {
		t.Fatalf("%+v", d.Results[0])
	}
	// Keep as .tar: one file, and it's a real tar.
	d, _ = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Extract: false})
	r = d.Results[0]
	if r.Kind != "file" || filepath.Base(r.Output) != "contracts.tar" {
		t.Fatalf("%+v", r)
	}
	f, _ := os.Open(r.Output)
	defer f.Close()
	if h, err := tar.NewReader(f).Next(); err != nil || h.Name == "" {
		t.Fatalf("not a tar: %v", err)
	}
}

func TestDecryptExtractZip(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	a.Settings.SetMode("advanced")
	dir := t.TempDir()
	src := filepath.Join(dir, "pics")
	write(t, src, "x.txt", "zip content")
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{src}, Pack: "zip", Recipients: RecipientSel{IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	d, _ := waitJob(t, rt, id)
	os.RemoveAll(src)
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{d.Results[0].Output}, Extract: true})
	if e != nil || d.Results[0].Files != 1 || mustRead(t, filepath.Join(src, "x.txt")) != "zip content" {
		t.Fatalf("%+v %+v", d, e)
	}
}

// A hostile archive made on purpose: entries that climb out, absolute
// paths, links and devices must never be written (OQ-19).
func TestDecryptExtractIsSafe(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	work := t.TempDir()
	dir := filepath.Join(work, "in")
	os.Mkdir(dir, 0o755)
	var tb bytes.Buffer
	tw := tar.NewWriter(&tb)
	add := func(h tar.Header, body string) {
		h.Size = int64(len(body))
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(body))
	}
	add(tar.Header{Name: "ok/fine.txt", Typeflag: tar.TypeReg}, "fine")
	add(tar.Header{Name: "../escaped.txt", Typeflag: tar.TypeReg}, "bad")
	add(tar.Header{Name: "/abs/escaped2.txt", Typeflag: tar.TypeReg}, "bad")
	add(tar.Header{Name: "ok/link", Typeflag: tar.TypeSymlink, Linkname: "../../etc/passwd"}, "")
	add(tar.Header{Name: "ok/hard", Typeflag: tar.TypeLink, Linkname: "ok/fine.txt"}, "")
	add(tar.Header{Name: "ok/dev", Typeflag: tar.TypeChar}, "")
	tw.Close()
	tarPath := write(t, dir, "evil.tar", tb.String())
	enc, err := crypt.EncryptFile(nil, tarPath, "", nil, crypt.FileOptions{Options: crypt.Options{Passphrase: "evil archive words", WorkFactor: 15}})
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(tarPath)
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Extract: true, Passphrase: "evil archive words"})
	if e != nil {
		t.Fatalf("%+v", e.Error)
	}
	r := d.Results[0]
	if r.Files != 1 || r.Skipped < 4 {
		t.Fatalf("%+v", r)
	}
	if mustRead(t, filepath.Join(dir, "evil", "fine.txt")) != "fine" {
		t.Fatal("good entry missing")
	}
	for _, p := range []string{filepath.Join(dir, "escaped.txt"), filepath.Join(work, "escaped.txt"), filepath.Join(dir, "evil", "link"),
		filepath.Join(dir, "evil", "hard"), filepath.Join(dir, "evil", "dev"), "/abs/escaped2.txt"} {
		if _, err := os.Lstat(p); err == nil {
			t.Fatalf("%s was created", p)
		}
	}
}

func TestDecryptExtractNotAnArchive(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "docs.tar", "this is not a tar file at all")
	enc := lockForMe(t, a, rt, f)
	os.Remove(f)
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Extract: true})
	if k := firstError(t, d, e); k.Kind != "not-archive" {
		t.Fatalf("%+v", k)
	}
	if left := before(t, dir); strings.Contains(left, "docs\n") || strings.Contains(left, ".agedesk-extract") {
		t.Fatalf("left behind: %s", left)
	}
	// The same file with "keep as file" works.
	d, _ = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}, Extract: false})
	if d.OK != 1 {
		t.Fatalf("%+v", d)
	}
}

func TestDecryptExtractLimits(t *testing.T) {
	// ErrTooManyEntries etc. have strings, so the UI never shows "unknown".
	for _, e := range []error{pack.ErrNotArchive, pack.ErrZipArmored, pack.ErrTooManyEntries, pack.ErrTooLarge, pack.ErrUnsafePath, pack.ErrUnsupportedType} {
		if k := ToError(fmt.Errorf("x: %w", e)).Kind; k == "unknown" {
			t.Errorf("%v has no kind", e)
		}
	}
}

// ---- preview ------------------------------------------------------------

func testPNG(t *testing.T) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestPreview(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	lock := func(name, content string) string {
		f := write(t, dir, name, content)
		enc := lockForMe(t, a, rt, f)
		os.Remove(f)
		return enc
	}
	p, err := a.Crypto.Preview(lock("note.txt", "hello préview"), "")
	if err != nil || p.Kind != "text" || p.Text != "hello préview" || p.Name != "note.txt" {
		t.Fatalf("text: %+v %v", p, err)
	}
	p, err = a.Crypto.Preview(lock("pic.png", testPNG(t)), "")
	if err != nil || p.Kind != "image" || p.Mime != "image/png" || !strings.HasPrefix(p.DataURL, "data:image/png;base64,") {
		t.Fatalf("image: %+v %v", p, err)
	}
	// Limits: 1 MiB of text, 10 MiB of image; one byte more is refused.
	if p, err = a.Crypto.Preview(lock("edge.txt", strings.Repeat("a", PreviewTextMax)), ""); err != nil || len(p.Text) != PreviewTextMax {
		t.Fatalf("at the limit: %v", err)
	}
	if _, err = a.Crypto.Preview(lock("big.txt", strings.Repeat("a", PreviewTextMax+1)), ""); kindOf(err) != "too-large" {
		t.Fatalf("text over: %v", err)
	}
	big := testPNG(t) + strings.Repeat("\x00", PreviewImageMax)
	if _, err = a.Crypto.Preview(lock("big.png", big), ""); kindOf(err) != "too-large" {
		t.Fatalf("image over: %v", err)
	}
	// Not what the name says, binary data, and kinds that are never previewed.
	if _, err = a.Crypto.Preview(lock("fake.png", "<svg onload=alert(1)/>"), ""); kindOf(err) != "no-preview" {
		t.Fatalf("fake png: %v", err)
	}
	if _, err = a.Crypto.Preview(lock("data.bin", "ab\x00cd"), ""); kindOf(err) != "no-preview" {
		t.Fatalf("binary: %v", err)
	}
	if _, err = a.Crypto.Preview(lock("doc.pdf", "%PDF-1.4\x00\x01"), ""); kindOf(err) != "no-preview" {
		t.Fatalf("pdf: %v", err)
	}
	// Nothing was written next to the originals by a preview.
	if left := before(t, dir); strings.Contains(left, "note.txt\n") || strings.HasSuffix(left, "note.txt") {
		t.Fatalf("preview wrote a file: %s", left)
	}
	// A passphrase file, a wrong passphrase, and the locked vault.
	pf := lockWithPass(t, dir, "pw.txt", "secret words", "preview pass phrase")
	if _, err = a.Crypto.Preview(pf, ""); kindOf(err) != "passphrase-required" {
		t.Fatalf("pass req: %v", err)
	}
	if _, err = a.Crypto.Preview(pf, "nope"); kindOf(err) != "wrong-passphrase" {
		t.Fatalf("wrong: %v", err)
	}
	if p, err = a.Crypto.Preview(pf, "preview pass phrase"); err != nil || p.Text != "secret words" {
		t.Fatalf("pass: %+v %v", p, err)
	}
	enc := lock("again.txt", "x")
	a.Vault.Lock()
	if _, err = a.Crypto.Preview(enc, ""); kindOf(err) != "vault-locked" {
		t.Fatalf("locked: %v", err)
	}
	// A damaged file is reported, not previewed (the whole stream is authenticated).
	bad := write(t, dir, "bad.age", mustRead(t, pf)[:60])
	if _, err = a.Crypto.Preview(bad, "preview pass phrase"); err == nil {
		t.Fatal("damaged file previewed")
	}
}

// ---- text ---------------------------------------------------------------

func TestDecryptText(t *testing.T) {
	a, _ := newUnlocked(t)
	myKey(t, a)
	enc, err := a.Crypto.EncryptText(TextRequest{Text: "door code 4711", Recipients: RecipientSel{IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	// Pasted with blank lines around it, as email clients do.
	got, err := a.Crypto.DecryptText(DecryptTextRequest{Text: "\n\n" + enc.Armored + "\n\n"})
	if err != nil || got.Text != "door code 4711" || got.OpenedWith != "Work key" || got.Passphrase || got.Chars != 14 {
		t.Fatalf("%+v %v", got, err)
	}
	pw, err := a.Crypto.EncryptText(TextRequest{Text: "wifi: hunter2", Passphrase: "abandon ability able about above"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Crypto.DecryptText(DecryptTextRequest{Text: pw.Armored}); kindOf(err) != "passphrase-required" {
		t.Fatalf("pass req: %v", err)
	}
	if _, err = a.Crypto.DecryptText(DecryptTextRequest{Text: pw.Armored, Passphrase: "wrong"}); kindOf(err) != "wrong-passphrase" {
		t.Fatalf("wrong: %v", err)
	}
	got, err = a.Crypto.DecryptText(DecryptTextRequest{Text: pw.Armored, Passphrase: "abandon ability able about above"})
	if err != nil || got.Text != "wifi: hunter2" || !got.Passphrase || got.OpenedClass != "passphrase" {
		t.Fatalf("%+v %v", got, err)
	}
	// Someone else's message, damaged text, empty text, not age at all.
	other, _ := age.GenerateHybridIdentity()
	var buf bytes.Buffer
	w, _ := age.Encrypt(&buf, other.Recipient())
	w.Write([]byte("x"))
	w.Close()
	if _, err = a.Crypto.DecryptText(DecryptTextRequest{Text: buf.String()}); kindOf(err) != "no-match" {
		t.Fatalf("no match: %v", err)
	}
	cut := enc.Armored[:len(enc.Armored)-80]
	if k := kindOf2(a.Crypto.DecryptText(DecryptTextRequest{Text: cut})); k != "truncated" && k != "invalid-armor" {
		t.Fatalf("cut: %s", k)
	}
	for _, in := range []string{"", "   ", "hello there"} {
		if _, err = a.Crypto.DecryptText(DecryptTextRequest{Text: in}); kindOf(err) != "not-age-file" {
			t.Fatalf("%q: %v", in, err)
		}
	}
	a.Vault.Lock()
	if _, err = a.Crypto.DecryptText(DecryptTextRequest{Text: enc.Armored}); kindOf(err) != "vault-locked" {
		t.Fatalf("locked: %v", err)
	}
	// ... but a passphrase message still opens.
	if got, err = a.Crypto.DecryptText(DecryptTextRequest{Text: pw.Armored, Passphrase: "abandon ability able about above"}); err != nil {
		t.Fatalf("locked + pass: %v", err)
	}
}

func kindOf2(_ DecryptedText, err error) string { return kindOf(err) }

func TestSavePlainText(t *testing.T) {
	a, _ := newUnlocked(t)
	p := filepath.Join(t.TempDir(), "m.txt")
	if err := a.Crypto.SavePlainText("hello", p, false); err != nil || mustRead(t, p) != "hello" {
		t.Fatal(err)
	}
	if err := a.Crypto.SavePlainText("again", p, false); kindOf(err) != "exists" {
		t.Fatalf("clobber: %v", err)
	}
}

// ---- inspect and tools --------------------------------------------------

func TestInspect(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "a.txt", "inspect me")
	enc := lockForMe(t, a, rt, f)
	r, err := a.Crypto.Inspect(enc)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "a.txt.age" || r.Recipients != 1 || r.Postquantum != "yes" || r.Armor || r.Passphrase || !r.Checked ||
		len(r.Types) != 1 || r.Types[0].Type != "mlkem768x25519" || r.Sizes.Header == 0 {
		t.Fatalf("%+v", r)
	}
	if len(r.Matches) != 1 || r.Matches[0].Label != "Work key" || r.Matches[0].Confidence != "can-open" {
		t.Fatalf("matches %+v", r.Matches)
	}
	if !strings.Contains(r.JSON, `"stanza_types": [`) || !strings.HasSuffix(r.JSON, "}\n") || strings.Contains(r.JSON, "agedesk") {
		t.Fatalf("json %q", r.JSON)
	}
	// Locked vault: still a report, but nobody can say "can open".
	a.Vault.Lock()
	r, err = a.Crypto.Inspect(enc)
	if err != nil || r.Checked || len(r.Matches) != 0 || r.Recipients != 1 {
		t.Fatalf("locked: %+v %v", r, err)
	}
	// Passphrase file; and errors.
	pf := lockWithPass(t, dir, "p.txt", "x", "inspect words here")
	if r, err = a.Crypto.Inspect(pf); err != nil || !r.Passphrase || r.WorkFactor != 15 {
		t.Fatalf("pass: %+v %v", r, err)
	}
	if _, err = a.Crypto.Inspect(write(t, dir, "x.age", "nothing")); kindOf(err) != "not-age-file" {
		t.Fatalf("plain: %v", err)
	}
	if _, err = a.Crypto.Inspect(filepath.Join(dir, "gone.age")); kindOf(err) != "not-found" {
		t.Fatalf("gone: %v", err)
	}
}

func TestConvertArmor(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "a.txt", "convert me")
	enc := lockForMe(t, a, rt, f)
	orig := mustRead(t, enc)
	asc := filepath.Join(dir, "a.armored.age")
	armored, err := a.Crypto.ConvertArmor(enc, asc, false)
	if err != nil || !armored || !strings.HasPrefix(mustRead(t, asc), "-----BEGIN AGE ENCRYPTED FILE-----") {
		t.Fatalf("to armor: %v %v", armored, err)
	}
	if string(decryptWithVault(t, a, asc)) != "convert me" {
		t.Fatal("armored copy doesn't open")
	}
	back := filepath.Join(dir, "back.age")
	armored, err = a.Crypto.ConvertArmor(asc, back, false)
	if err != nil || armored || mustRead(t, back) != orig {
		t.Fatalf("back: %v %v", armored, err)
	}
	if _, err = a.Crypto.ConvertArmor(enc, asc, false); kindOf(err) != "exists" {
		t.Fatalf("exists: %v", err)
	}
	if _, err = a.Crypto.ConvertArmor(enc, enc, true); kindOf(err) != "same-file" {
		t.Fatalf("same: %v", err)
	}
	if _, err = a.Crypto.ConvertArmor(f, filepath.Join(dir, "o.age"), false); kindOf(err) != "not-age-file" {
		t.Fatalf("plain: %v", err)
	}
	if left := before(t, dir); strings.Contains(left, ".tmp") || strings.Contains(left, "o.age") {
		t.Fatalf("left: %s", left)
	}
}

func TestCheckRecipientsFile(t *testing.T) {
	a, _ := newUnlocked(t)
	dir := t.TempDir()
	pq, classic := pqPub(t), x25519Pub(t)
	ok := write(t, dir, "ok.txt", "# Farhana\n"+pq+"\n\nnot a key\n"+pq+"\n")
	r, err := a.Crypto.CheckRecipientsFile(ok)
	if err != nil || r.Keys != 1 || r.Class != "pq" || r.Error != nil || len(r.Lines) != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	if r.Lines[0].Label != "Farhana" || r.Lines[0].Line != 2 || r.Lines[1].Error == nil || r.Lines[1].Line != 4 {
		t.Fatalf("lines %+v", r.Lines)
	}
	r, _ = a.Crypto.CheckRecipientsFile(write(t, dir, "mix.txt", pq+"\n"+classic+"\n"))
	if r.Keys != 2 || r.Error == nil || r.Error.Kind != "mixed-pq-classic" {
		t.Fatalf("mixed %+v", r)
	}
	r, _ = a.Crypto.CheckRecipientsFile(write(t, dir, "none.txt", "hello\n"))
	if r.Keys != 0 || r.Error == nil || r.Error.Kind != "no-recipients-found" {
		t.Fatalf("none %+v", r)
	}
	// A secret key in the file is refused and never echoed.
	id, _ := age.GenerateX25519Identity()
	_, err = a.Crypto.CheckRecipientsFile(write(t, dir, "secret.txt", id.String()+"\n"))
	if kindOf(err) != "secret-not-public" || strings.Contains(err.Error(), id.String()) {
		t.Fatalf("secret: %v", err)
	}
}
