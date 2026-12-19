package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/insan-lab/agedesk/internal/crypt"
	"github.com/insan-lab/agedesk/internal/pack"
	"github.com/insan-lab/agedesk/internal/recipients"
	"github.com/insan-lab/agedesk/internal/vault"
)

// waitJob blocks until job id ends and returns its done or error payload.
func waitJob(t *testing.T, rt *fakeRuntime, id string) (*JobDone, *JobError) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		rt.mu.Lock()
		for _, e := range rt.log {
			if len(e.data) == 0 {
				continue
			}
			switch d := e.data[0].(type) {
			case JobDone:
				if d.ID == id {
					rt.mu.Unlock()
					return &d, nil
				}
			case JobError:
				if d.ID == id {
					rt.mu.Unlock()
					return nil, &d
				}
			}
		}
		rt.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s didn't finish", id)
	return nil, nil
}

func (f *fakeRuntime) progress(id string) []JobProgress {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []JobProgress
	for _, e := range f.log {
		if len(e.data) == 0 {
			continue
		}
		if p, ok := e.data[0].(JobProgress); ok && p.ID == id {
			out = append(out, p)
		}
	}
	return out
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// myKey makes a PQ key in the unlocked vault.
func myKey(t *testing.T, a *App) KeyDTO {
	t.Helper()
	k, err := a.Keys.Generate("Work key", "pq")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func addContact(t *testing.T, a *App, name, pub string) string {
	t.Helper()
	c, err := a.Contacts.Add(name, pub, "")
	if err != nil {
		t.Fatal(err)
	}
	return c.ID
}

// decryptWithVault opens a file with all of the vault's keys.
func decryptWithVault(t *testing.T, a *App, path string) []byte {
	t.Helper()
	ids, err := a.vault.Identities(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var use []age.Identity
	for _, i := range ids {
		use = append(use, i.Identity)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var buf bytes.Buffer
	if _, err := crypt.Decrypt(context.Background(), &buf, f, use, crypt.DecryptOptions{}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRateAndETA(t *testing.T) {
	var r rateMeter
	t0 := time.Unix(1000, 0)
	if r.add(t0, 0) != 0 {
		t.Fatal("first")
	}
	if r.add(t0.Add(100*time.Millisecond), 1000) != 0 {
		t.Fatal("too soon returns the old speed")
	}
	if sp := r.add(t0.Add(time.Second), 1000); sp != 1000 {
		t.Fatalf("speed %v", sp)
	}
	if got := eta(11000, 1000, 1000); got != 10 {
		t.Fatalf("eta %d", got)
	}
	if eta(-1, 0, 1000) != -1 || eta(100, 0, 0) != -1 {
		t.Fatal("unknown eta")
	}
}

func TestCheckRecipients(t *testing.T) {
	a, _ := newUnlocked(t)
	me := myKey(t, a)
	pq := pqPub(t)
	classic := x25519Pub(t)
	idPQ := addContact(t, a, "Farhana", pq)
	idClassic := addContact(t, a, "Nadia", classic)
	_, err := a.Contacts.AddGroup("Team", []string{idPQ})
	if err != nil {
		t.Fatal(err)
	}
	g := a.Contacts.List().Groups[0]

	c := a.Crypto.CheckRecipients(RecipientSel{})
	if c.Error == nil || c.Error.Kind != "no-recipients" {
		t.Fatalf("empty: %+v", c.Error)
	}
	// "Me" only, while locked too (public index).
	c = a.Crypto.CheckRecipients(RecipientSel{IncludeMyself: true})
	if c.Error != nil || c.Keys != 1 || c.Class != "pq" || len(c.Items) != 1 || c.Items[0].Kind != "me" {
		t.Fatalf("me: %+v", c)
	}
	// A group plus its member plus a pasted copy of the same key is one key (E-05).
	c = a.Crypto.CheckRecipients(RecipientSel{Groups: []string{g.ID}, Contacts: []string{idPQ}, Keys: []string{pq}, IncludeMyself: true})
	if c.Error != nil || c.Keys != 2 || c.Class != "pq" || c.NeedsClassicConfirm {
		t.Fatalf("dedupe: %+v", c)
	}
	_ = me
	// Mixed: Nadia is the offender.
	c = a.Crypto.CheckRecipients(RecipientSel{Groups: []string{g.ID}, Contacts: []string{idClassic}, IncludeMyself: true})
	if c.Error == nil || c.Error.Kind != "mixed-pq-classic" || len(c.Offenders) != 1 || c.Offenders[0] != "c:"+idClassic {
		t.Fatalf("mixed: %+v", c)
	}
	// Classic only: Simple mode asks for a confirmation; "me" can't join.
	c = a.Crypto.CheckRecipients(RecipientSel{Contacts: []string{idClassic}})
	if c.Error != nil || c.Class != "classic" || !c.NeedsClassicConfirm {
		t.Fatalf("classic: %+v", c)
	}
	c = a.Crypto.CheckRecipients(RecipientSel{Contacts: []string{idClassic}, IncludeMyself: true})
	if c.Error == nil || c.Error.Kind != "no-compatible-own-key" {
		t.Fatalf("classic+me: %+v", c.Error)
	}
	// Bad input is reported, not thrown.
	if c = a.Crypto.CheckRecipients(RecipientSel{Keys: []string{"nonsense"}}); c.Error == nil {
		t.Fatal("bad key")
	}
	if c = a.Crypto.CheckRecipients(RecipientSel{Contacts: []string{"nope"}}); c.Error == nil || c.Error.Kind != "contact-not-found" {
		t.Fatalf("unknown contact %+v", c.Error)
	}
}

func TestEncryptFilesAndNaming(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "report.pdf", "hello report")
	idPQ := addContact(t, a, "Farhana", pqPub(t))
	req := EncryptRequest{Paths: []string{f}, Recipients: RecipientSel{Contacts: []string{idPQ}, IncludeMyself: true}}

	id, err := a.Crypto.StartEncrypt(req)
	if err != nil {
		t.Fatal(err)
	}
	done, fail := waitJob(t, rt, id)
	if fail != nil || done.OK != 1 || done.Results[0].Output != f+".age" {
		t.Fatalf("%+v %+v", done, fail)
	}
	if got := decryptWithVault(t, a, f+".age"); string(got) != "hello report" {
		t.Fatalf("round trip %q", got)
	}
	if ps := rt.progress(id); len(ps) == 0 || ps[len(ps)-1].Bytes != int64(len("hello report")) || ps[len(ps)-1].Total != int64(len("hello report")) {
		t.Fatalf("progress %+v", ps)
	}
	if _, err := os.Stat(f); err != nil {
		t.Fatal("original must stay by default")
	}
	// Second run: the name is taken, so it becomes "report (2).pdf.age" (never a silent overwrite).
	items, err := a.Crypto.Plan([]string{f}, "", "", false)
	if err != nil || items[0].OutName != "report (2).pdf.age" || !items[0].Renamed {
		t.Fatalf("plan %+v %v", items, err)
	}
	id, _ = a.Crypto.StartEncrypt(req)
	if done, _ := waitJob(t, rt, id); done == nil || done.Results[0].Output != filepath.Join(dir, "report (2).pdf.age") {
		t.Fatalf("second %+v", done)
	}
	// History: name + protection, no content.
	hs, _ := a.Vault.History()
	if len(hs) == 0 || hs[0].Action != "encrypt" || hs[0].Name != "report.pdf" || hs[0].Protection != "pq" {
		t.Fatalf("history %+v", hs)
	}
	// An output folder, armor.
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)
	req.OutDir, req.Armor = out, true
	id, _ = a.Crypto.StartEncrypt(req)
	if done, _ := waitJob(t, rt, id); done == nil {
		t.Fatal("outdir")
	}
	b, _ := os.ReadFile(filepath.Join(out, "report.pdf.age"))
	if !strings.HasPrefix(string(b), "-----BEGIN AGE ENCRYPTED FILE-----") {
		t.Fatalf("armor: %.40q", b)
	}
	req.OutDir = filepath.Join(dir, "missing")
	if _, err := a.Crypto.StartEncrypt(req); kindOf(err) != "output-not-folder" {
		t.Fatal(err)
	}
}

func TestEncryptRejectsBadSelections(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "a.txt", "x")
	pq, classic := addContact(t, a, "P", pqPub(t)), addContact(t, a, "C", x25519Pub(t))
	start := func(r EncryptRequest) error {
		r.Paths = []string{f}
		_, err := a.Crypto.StartEncrypt(r)
		return err
	}
	// Mixing: rejected before any job or file exists.
	if err := start(EncryptRequest{Recipients: RecipientSel{Contacts: []string{pq, classic}}}); kindOf(err) != "mixed-pq-classic" {
		t.Fatalf("mixed: %v", err)
	}
	if err := start(EncryptRequest{}); kindOf(err) != "no-recipients" {
		t.Fatalf("none: %v", err)
	}
	if _, err := os.Stat(f + ".age"); err == nil {
		t.Fatal("output created")
	}
	if rt.count(EventJobProgress)+rt.count(EventJobDone)+rt.count(EventJobError) != 0 {
		t.Fatal("job events for a rejected request")
	}
	// Passphrase is exclusive.
	if err := start(EncryptRequest{Passphrase: "x", Recipients: RecipientSel{IncludeMyself: true}}); kindOf(err) != "passphrase-not-alone" {
		t.Fatalf("exclusive: %v", err)
	}
	// Simple mode: classic needs the confirmation (OQ-09); the policy can forbid it.
	classicReq := EncryptRequest{Recipients: RecipientSel{Contacts: []string{classic}}}
	if err := start(classicReq); kindOf(err) != "classic-confirm" {
		t.Fatalf("classic: %v", err)
	}
	classicReq.AcceptClassic = true
	id, err := a.Crypto.StartEncrypt(Paths(classicReq, f))
	if err != nil {
		t.Fatal(err)
	}
	if done, _ := waitJob(t, rt, id); done == nil || done.OK != 1 {
		t.Fatal("classic with confirmation")
	}
	s := a.Settings.Get()
	s.PQPolicy = "allow-only-decrypt"
	a.Settings.Save(s)
	if err := start(classicReq); kindOf(err) != "classic-blocked" {
		t.Fatalf("policy: %v", err)
	}
	// Advanced-only options.
	for _, r := range []EncryptRequest{{Pack: "zip"}, {Overwrite: true}, {WorkFactor: 16}} {
		r.Passphrase = "correct-horse-battery-staple-orbit-lantern"
		if err := start(r); kindOf(err) != KindAdvancedOnly {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	// A weak passphrase is refused in Simple mode.
	if err := start(EncryptRequest{Passphrase: "password1"}); kindOf(err) != KindWeakPassphrase {
		t.Fatalf("weak: %v", err)
	}
}

func Paths(r EncryptRequest, p ...string) EncryptRequest { r.Paths = p; return r }

func TestEncryptPassphrase(t *testing.T) {
	a, rt := newApp(t) // no vault at all: passphrase mode needs nothing else
	dir := t.TempDir()
	f := write(t, dir, "secret.txt", "top secret")
	pw, err := a.Pass.Generate(10)
	if err != nil {
		t.Fatal(err)
	}
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{f}, Passphrase: pw})
	if err != nil {
		t.Fatal(err)
	}
	if done, fail := waitJob(t, rt, id); fail != nil || done.OK != 1 {
		t.Fatalf("%+v", fail)
	}
	ident, _ := crypt.PassphraseIdentity(pw)
	in, _ := os.Open(f + ".age")
	var buf bytes.Buffer
	if _, err := crypt.Decrypt(context.Background(), &buf, in, []age.Identity{ident}, crypt.DecryptOptions{}); err != nil || buf.String() != "top secret" {
		t.Fatalf("%v %q", err, buf.String())
	}
	in.Close() // Windows can't replace an open file
	// Advanced: a custom work factor is applied.
	a.Settings.SetMode("advanced")
	id, err = a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{f}, Passphrase: pw, WorkFactor: 16, Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	if done, _ := waitJob(t, rt, id); done == nil || done.OK != 1 {
		t.Fatal("overwrite in advanced")
	}
	if _, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{f}, Passphrase: pw, WorkFactor: 99}); err == nil {
		t.Fatal("work factor 99")
	}
}

func TestEncryptCancelMidStream(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	big := filepath.Join(dir, "big.bin")
	fh, _ := os.Create(big)
	fh.Truncate(512 << 20) // sparse
	fh.Close()
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{big}, Recipients: RecipientSel{IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for len(rt.progress(id)) < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	a.Crypto.Cancel(id)
	done, fail := waitJob(t, rt, id)
	if done != nil || fail == nil || fail.Error.Kind != "canceled" {
		t.Fatalf("done=%+v fail=%+v", done, fail)
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Fatalf("partial output left behind: %v", ents)
	}
	// Cancel of an unknown or finished job is harmless.
	a.Crypto.Cancel(id)
	a.Crypto.Cancel("job-999")
}

func TestEncryptBatchAndFolders(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f1 := write(t, dir, "one.txt", "1111")
	f2 := write(t, dir, "sub/one.txt", "22222")
	folder := write(t, dir, "contracts/a.txt", "aaa")
	write(t, dir, "contracts/b/c.txt", "ccc")
	missing := filepath.Join(dir, "gone.txt")
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)
	req := EncryptRequest{Paths: []string{f1, f2, filepath.Dir(folder), missing}, OutDir: out,
		Recipients: RecipientSel{IncludeMyself: true}}
	items, err := a.Crypto.Plan(req.Paths, out, "", false)
	if err != nil {
		t.Fatal(err)
	}
	// Two "one.txt" into one folder must not collide.
	if items[0].OutName != "one.txt.age" || items[1].OutName != "one (2).txt.age" || items[2].OutName != "contracts.tar.age" ||
		!items[2].IsDir || items[2].Files != 2 || items[2].Size != 6 || items[3].Error == nil {
		t.Fatalf("plan %+v", items)
	}
	id, err := a.Crypto.StartEncrypt(req)
	if err != nil {
		t.Fatal(err)
	}
	done, fail := waitJob(t, rt, id)
	if fail != nil || done.OK != 3 || done.Failed != 1 || done.Results[3].Error == nil {
		t.Fatalf("%+v %+v", done, fail)
	}
	last := rt.progress(id)
	if p := last[len(last)-1]; p.Items != 4 || p.Total != 4+5+6 || p.Bytes != p.Total {
		t.Fatalf("aggregate progress %+v", p)
	}
	tarBytes := decryptWithVault(t, a, filepath.Join(out, "contracts.tar.age"))
	if pack.Detect(tarBytes) != pack.FormatTar {
		t.Fatal("folder isn't a tar")
	}
	// Every file failing = job:error, not job:done.
	id, _ = a.Crypto.StartEncrypt(Paths(req, f1, missing))
	if d, _ := waitJob(t, rt, id); d == nil || d.OK != 1 {
		t.Fatal("partial batch")
	}
	if _, err := a.Crypto.StartEncrypt(Paths(req, missing)); kindOf(err) != "not-found" {
		t.Fatalf("all missing: %v", err)
	}
	// Zip folders (Advanced).
	a.Settings.SetMode("advanced")
	req.Pack = "zip"
	id, err = a.Crypto.StartEncrypt(Paths(req, filepath.Dir(folder)))
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := waitJob(t, rt, id); d == nil || !strings.HasSuffix(d.Results[0].Output, "contracts.zip.age") {
		t.Fatalf("zip %+v", d)
	}
}

func TestDeleteOriginal(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	f := write(t, dir, "plain.txt", "keep me safe")
	folder := write(t, dir, "docs/x.txt", "x")
	pq := addContact(t, a, "Farhana", pqPub(t))
	req := EncryptRequest{Paths: []string{f}, DeleteOriginal: true}

	// Not without "include myself" (OQ-16), and never with a passphrase.
	req.Recipients = RecipientSel{Contacts: []string{pq}}
	if _, err := a.Crypto.StartEncrypt(req); kindOf(err) != "delete-needs-myself" {
		t.Fatalf("no me: %v", err)
	}
	req.Passphrase = "correct-horse-battery-staple-orbit-lantern"
	req.Recipients = RecipientSel{}
	if _, err := a.Crypto.StartEncrypt(req); kindOf(err) != "delete-needs-myself" {
		t.Fatalf("passphrase: %v", err)
	}
	if _, err := os.Stat(f); err != nil || exists(f+".age") {
		t.Fatal("rejected request touched files")
	}
	// A locked vault can't verify.
	req.Passphrase = ""
	req.Recipients = RecipientSel{Contacts: []string{pq}, IncludeMyself: true}
	a.Vault.Lock()
	if _, err := a.Crypto.StartEncrypt(req); kindOf(err) != KindVaultLocked {
		t.Fatalf("locked: %v", err)
	}
	if _, err := a.Vault.Unlock(vaultPass); err != nil {
		t.Fatal(err)
	}
	req.Paths = []string{f, filepath.Dir(folder)}
	id, err := a.Crypto.StartEncrypt(req)
	if err != nil {
		t.Fatal(err)
	}
	done, fail := waitJob(t, rt, id)
	if fail != nil || done.OK != 2 || !done.Results[0].Deleted || !done.Results[1].Deleted {
		t.Fatalf("%+v %+v", done, fail)
	}
	if exists(f) || exists(filepath.Dir(folder)) {
		t.Fatal("originals still there")
	}
	if string(decryptWithVault(t, a, f+".age")) != "keep me safe" {
		t.Fatal("copy unreadable")
	}
}

func TestVerifyKeepsOriginalWhenCopyIsBad(t *testing.T) {
	a, _ := newUnlocked(t)
	k := myKey(t, a)
	dir := t.TempDir()
	bad := write(t, dir, "bad.age", "not an age file")
	if err := a.Crypto.verify(context.Background(), bad, map[string]bool{k.Public: true}); kindOf(wrap(err)) != "verify-failed" {
		t.Fatalf("garbage: %v", err)
	}
	// A file locked for someone else only: none of my listed keys opens it.
	other := write(t, dir, "o.txt", "x")
	pq := pqPub(t)
	pr, _ := recipients.Parse(pq)
	r, _ := pr.AgeRecipient(nil)
	if _, err := crypt.EncryptFile(context.Background(), other, other+".age", []age.Recipient{r}, crypt.FileOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := a.Crypto.verify(context.Background(), other+".age", map[string]bool{k.Public: true}); err == nil {
		t.Fatal("verified a file that isn't mine")
	}
	if err := a.Crypto.verify(context.Background(), other+".age", map[string]bool{}); err == nil {
		t.Fatal("no keys")
	}
	// The job reports the failed delete and leaves the original in place.
	src := write(t, dir, "orig.txt", "data")
	it := PlanItem{Path: src, Name: "orig.txt", Output: src + ".age", Size: 4}
	a.vault.Lock()
	res := a.Crypto.encryptOne(context.Background(), &prepared{recips: []age.Recipient{r}, del: true,
		keyTexts: map[string]bool{k.Public: true}}, it, nil)
	if res.Error != nil || res.Deleted || res.DeleteError == nil || !exists(src) {
		t.Fatalf("%+v", res)
	}
}

func TestEncryptText(t *testing.T) {
	a, _ := newUnlocked(t)
	myKey(t, a)
	if _, err := a.Crypto.EncryptText(TextRequest{Recipients: RecipientSel{IncludeMyself: true}}); kindOf(err) != "empty-text" {
		t.Fatal(err)
	}
	res, err := a.Crypto.EncryptText(TextRequest{Text: "meet at 9", Recipients: RecipientSel{IncludeMyself: true}})
	if err != nil || !strings.HasPrefix(res.Armored, "-----BEGIN AGE ENCRYPTED FILE-----") || res.Keys != 1 || res.Chars != len([]rune(res.Armored)) {
		t.Fatalf("%v %+v", err, res)
	}
	ids, _ := a.vault.Identities(nil, nil)
	var use []age.Identity
	for _, i := range ids {
		use = append(use, i.Identity)
	}
	pt, _, err := crypt.DecryptText([]byte(res.Armored), use, crypt.DecryptOptions{})
	if err != nil || string(pt) != "meet at 9" {
		t.Fatalf("%v %q", err, pt)
	}
	// Passphrase mode, and the same rules as files.
	if _, err := a.Crypto.EncryptText(TextRequest{Text: "x", Passphrase: "short"}); kindOf(err) != KindWeakPassphrase {
		t.Fatal(err)
	}
	pw, _ := a.Pass.Generate(10)
	if r, err := a.Crypto.EncryptText(TextRequest{Text: "x", Passphrase: pw}); err != nil || r.Keys != 1 {
		t.Fatal(err)
	}
	// Saving never replaces a file silently, and only saves locked text.
	p := filepath.Join(t.TempDir(), "msg.age")
	if err := a.Crypto.SaveText("hello", p, false); kindOf(err) != "not-locked-text" {
		t.Fatal(err)
	}
	if err := a.Crypto.SaveText(res.Armored, p, false); err != nil {
		t.Fatal(err)
	}
	if err := a.Crypto.SaveText(res.Armored, p, false); kindOf(err) != "exists" {
		t.Fatal("overwrote", err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != res.Armored {
		t.Fatal("content")
	}
}

func TestReadRecipientsFile(t *testing.T) {
	a, _ := newApp(t)
	pq, classic := pqPub(t), x25519Pub(t)
	p := write(t, t.TempDir(), "team.txt", "# team\n"+pq+"\n\n"+classic+" \nnot a key\n"+pq+"\n")
	r, err := a.Crypto.ReadRecipientsFile(p)
	if err != nil || len(r.Keys) != 2 || r.Skipped != 2 || r.Keys[0] != pq {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := a.Crypto.ReadRecipientsFile(write(t, t.TempDir(), "empty.txt", "# nothing\n")); err == nil {
		t.Fatal("empty file")
	}
}

func TestEncryptWorksWhileLocked(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	idPQ := addContact(t, a, "Farhana", pqPub(t))
	a.Vault.Lock()
	f := write(t, t.TempDir(), "a.txt", "x")
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{f}, Recipients: RecipientSel{Contacts: []string{idPQ}, IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := waitJob(t, rt, id); d == nil || d.OK != 1 {
		t.Fatal("locked encrypt")
	}
	if _, err := a.vault.History(); err != vault.ErrLocked {
		t.Fatal(err)
	}
}

func TestEncryptSameFileAndOverwrite(t *testing.T) {
	a, rt := newUnlocked(t)
	myKey(t, a)
	a.Settings.SetMode("advanced")
	dir := t.TempDir()
	f := write(t, dir, "a.txt", "x")
	// Overwrite replaces an old .age but a batch can't clobber one of its own inputs.
	write(t, dir, "a.txt.age", "old")
	in2 := write(t, dir, "b.txt", "y")
	req := EncryptRequest{Paths: []string{f}, Overwrite: true, Recipients: RecipientSel{IncludeMyself: true}}
	id, _ := a.Crypto.StartEncrypt(req)
	if d, _ := waitJob(t, rt, id); d == nil || d.OK != 1 {
		t.Fatal("overwrite")
	}
	if b, _ := os.ReadFile(f + ".age"); string(b) == "old" {
		t.Fatal("not replaced")
	}
	items, _ := a.Crypto.Plan([]string{f, f + ".age", in2}, "", "", true)
	if items[0].Error == nil || items[0].Output != f+".age" {
		t.Fatalf("input also an output: %+v", items[0])
	}
	if items[2].Replaces {
		t.Fatalf("nothing to replace: %+v", items[2])
	}
	one, _ := a.Crypto.Plan([]string{f}, "", "", true)
	if !one[0].Replaces {
		t.Fatalf("f.age exists: %+v", one[0])
	}
}

// F-07: a folder holding a symlink must survive "delete original" untouched.
func TestDeleteOriginalKeepsFolderWithSkippedEntries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	a, rt := newUnlocked(t)
	myKey(t, a)
	dir := t.TempDir()
	folder := filepath.Dir(write(t, dir, "project/x.txt", "x"))
	if err := os.Symlink("x.txt", filepath.Join(folder, "current")); err != nil {
		t.Fatal(err)
	}
	pq := addContact(t, a, "Farhana", pqPub(t))
	id, err := a.Crypto.StartEncrypt(EncryptRequest{Paths: []string{folder}, DeleteOriginal: true,
		Recipients: RecipientSel{Contacts: []string{pq}, IncludeMyself: true}})
	if err != nil {
		t.Fatal(err)
	}
	done, _ := waitJob(t, rt, id)
	if done == nil || done.OK != 1 {
		t.Fatalf("%+v", done)
	}
	r := done.Results[0]
	if r.Deleted || r.DeleteError == nil || r.DeleteError.Kind != "not-all-packed" || r.Skipped != 1 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Lstat(filepath.Join(folder, "current")); err != nil {
		t.Fatal("symlink was deleted")
	}
}

// F-10: a panic inside a job is contained and reported as a generic failure.
func TestJobPanicIsContained(t *testing.T) {
	a, rt := newUnlocked(t)
	a.Crypto.runItems(context.Background(), "j1", []jobItem{{Path: "x"}}, false,
		func(int, crypt.ProgressFunc) JobResult { panic("secret-passphrase-123") })
	_, fail := waitJob(t, rt, "j1")
	if fail == nil || fail.Error.Kind != "unknown" || fail.Error.Technical != "" {
		t.Fatalf("%+v", fail)
	}
}
