package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/keys"
)

func secretOf(t *testing.T, a *App, id string) string {
	t.Helper()
	k, err := a.vault.Key(id)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Wipe()
	return string(k.Secret)
}

func checkOwnerOnly(t *testing.T, p string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("%s: mode %v %v", p, fi.Mode(), err)
	}
}

func TestKeysBasics(t *testing.T) {
	a, rt := newUnlocked(t)
	k, err := a.Keys.Generate("  Work key ", "")
	if err != nil {
		t.Fatal(err)
	}
	if k.Label != "Work key" || k.Type != "pq" || !strings.HasPrefix(k.Public, "age1pq1") || k.Badge.PQ != "yes" || k.BackedUp {
		t.Fatalf("pq key %+v", k)
	}
	if time.Since(time.UnixMilli(k.CreatedMs)) > time.Minute {
		t.Fatal("created")
	}
	if _, err := a.Keys.Generate("Old", "x25519"); kindOf(err) != KindAdvancedOnly {
		t.Fatal("x25519 in simple mode", err)
	}
	a.Settings.SetMode("advanced")
	x, err := a.Keys.Generate("Old", "x25519")
	if err != nil || x.Badge.PQ != "no" {
		t.Fatal(x, err)
	}
	for _, bad := range []string{"", "   ", "a\nb", strings.Repeat("x", MaxLabel+1)} {
		if _, err := a.Keys.Generate(bad, "pq"); kindOf(err) != KindInvalidLabel {
			t.Errorf("label %q: %v", bad, err)
		}
	}
	if _, err := a.Keys.Generate("x", "rsa"); kindOf(err) != KindInvalidSetting {
		t.Fatal(err)
	}

	ls, err := a.Keys.List()
	if err != nil || len(ls) != 2 {
		t.Fatal(ls, err)
	}
	// No DTO ever carries secret key material.
	b, _ := json.Marshal(ls)
	if strings.Contains(string(b), "AGE-SECRET-KEY") || strings.Contains(strings.ToUpper(string(b)), secretOf(t, a, k.ID)) {
		t.Fatal("secret in DTO")
	}

	if err := a.Keys.Rename(k.ID, "Laptop key"); err != nil {
		t.Fatal(err)
	}
	if err := a.Keys.Rename(k.ID, ""); kindOf(err) != KindInvalidLabel {
		t.Fatal(err)
	}
	if err := a.Keys.SetBackedUp(k.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := a.Keys.Delete(x.ID, "old"); kindOf(err) != KindConfirmMismatch {
		t.Fatal("delete without exact label", err)
	}
	if err := a.Keys.Delete(x.ID, " Old "); err != nil {
		t.Fatal(err)
	}
	if err := a.Keys.Delete("nope", "x"); kindOf(err) != KindKeyNotFound {
		t.Fatal(err)
	}
	ls, _ = a.Keys.List()
	if len(ls) != 1 || ls[0].Label != "Laptop key" || !ls[0].BackedUp {
		t.Fatalf("after %+v", ls)
	}

	// Public key: copy (no auto-clear), save, QR.
	if err := a.Keys.CopyPublic(k.ID); err != nil || rt.clipboard() != k.Public {
		t.Fatal("copy public", err)
	}
	if !a.Settings.Get().Setup.PublicShared {
		t.Fatal("setup item")
	}
	p := filepath.Join(t.TempDir(), "my-key.txt")
	if err := a.Keys.SavePublic(k.ID, p, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "# Laptop key\n"+k.Public+"\n" {
		t.Fatalf("saved %q", b)
	}
	if err := a.Keys.SavePublic(k.ID, p, false); kindOf(err) != "exists" {
		t.Fatal("overwrote", err)
	}
	q, err := a.Keys.PublicQR(k.ID)
	if err != nil || !strings.HasPrefix(q.DataURL, "data:image/png;base64,") || q.Level != "M" || q.Version < 30 || !q.Dense {
		t.Fatalf("qr %+v %v", q.Version, err)
	}
	if q.Modules != 17+4*q.Version {
		t.Fatalf("modules %d version %d", q.Modules, q.Version)
	}
}

func TestBackupAndPaper(t *testing.T) {
	a, _ := newUnlocked(t)
	k, _ := a.Keys.Generate("Work key", "pq")
	dir := t.TempDir()
	p := filepath.Join(dir, "backup.age")
	if err := a.Keys.ExportBackup([]string{k.ID}, weakPass, weakPass, p, false); kindOf(err) != KindWeakPassphrase {
		t.Fatal(err)
	}
	if err := a.Keys.ExportBackup([]string{k.ID}, backPass, backPass+"x", p, false); kindOf(err) != KindConfirmMismatch {
		t.Fatal(err)
	}
	if err := a.Keys.ExportBackup([]string{k.ID}, vaultPass, vaultPass, p, false); kindOf(err) != KindSamePassphrase {
		t.Fatal("vault passphrase reused", err)
	}
	if err := a.Keys.ExportBackup([]string{k.ID}, backPass, backPass, p, true); err != nil {
		t.Fatal(err)
	}
	checkOwnerOnly(t, p)
	if err := a.Keys.ExportBackup([]string{k.ID}, backPass, backPass, p, false); kindOf(err) != "exists" {
		t.Fatal("overwrote backup", err)
	}
	if ls, _ := a.Keys.List(); !ls[0].BackedUp {
		t.Fatal("not marked backed up")
	}
	a.Keys.SetBackedUp(k.ID, false)
	if err := a.Keys.CheckBackup(k.ID, p, "wrong"); kindOf(err) != "wrong-passphrase" {
		t.Fatal(err)
	}
	if err := a.Keys.CheckBackup(k.ID, p, backPass); err != nil {
		t.Fatal(err)
	}
	if ls, _ := a.Keys.List(); !ls[0].BackedUp {
		t.Fatal("check didn't mark backed up")
	}
	// The backup is a normal age identity file under scrypt.
	data, _ := os.ReadFile(p)
	plain, err := keys.DecryptPassphraseFile(data, []byte(backPass))
	if err != nil || !strings.Contains(string(plain), secretOf(t, a, k.ID)) {
		t.Fatal("backup content", err)
	}

	// Paper backup: vault passphrase required, secret only inside images.
	if _, err := a.Keys.PaperBackup(k.ID, "nope"); kindOf(err) != KindWrongVaultPass {
		t.Fatal(err)
	}
	pb, err := a.Keys.PaperBackup(k.ID, vaultPass)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(pb.KeyImage, "data:image/png;base64,") || pb.QR.Level != "M" || pb.QR.Dense || pb.Label != "Work key" {
		t.Fatalf("paper %+v", pb.QR)
	}
	js, _ := json.Marshal(pb)
	if strings.Contains(string(js), "AGE-SECRET-KEY") {
		t.Fatal("secret as text in paper backup DTO")
	}
	if g := groups("AGE-SECRET-KEY-PQ-1ABCDEFGHIJ", 4); g[0] != "AGE-SECRET-KEY-PQ-1 ABCD EFGH" || g[1] != "IJ" {
		t.Fatalf("groups %v", g)
	}
}

func TestExportPlainAndSOPS(t *testing.T) {
	a, _ := newUnlocked(t)
	k, _ := a.Keys.Generate("Work key", "pq")
	p := filepath.Join(t.TempDir(), "keys.txt")
	if err := a.Keys.ExportPlain([]string{k.ID}, "bad", p); kindOf(err) != KindWrongVaultPass {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Fatal("written without passphrase")
	}
	if err := a.Keys.ExportPlain([]string{k.ID}, vaultPass, p); err != nil {
		t.Fatal(err)
	}
	checkOwnerOnly(t, p)
	b, _ := os.ReadFile(p)
	ids, err := age.ParseIdentities(strings.NewReader(string(b)))
	if err != nil || len(ids) != 1 {
		t.Fatal("keys.txt not usable by age", err)
	}
	if err := a.Keys.ExportPlain([]string{k.ID}, vaultPass, p); kindOf(err) != "exists" {
		t.Fatal(err)
	}
	if err := a.Keys.ExportPlain(nil, vaultPass, p+"2"); kindOf(err) != "no-keys-found" {
		t.Fatal(err)
	}

	sp := filepath.Join(t.TempDir(), "sops", "keys.txt")
	t.Setenv("SOPS_AGE_KEY_FILE", sp)
	info, err := a.Keys.SOPSPath()
	if err != nil || info.Path != sp || !info.FromEnv || info.Exists {
		t.Fatalf("sops path %+v %v", info, err)
	}
	if _, err := a.Keys.AddToSOPS([]string{k.ID}, "bad"); kindOf(err) != KindWrongVaultPass {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(sp), 0o700)
	os.WriteFile(sp, []byte("# existing\n"), 0o600)
	r, err := a.Keys.AddToSOPS([]string{k.ID}, vaultPass)
	if err != nil || len(r.Added) != 1 || len(r.Skipped) != 0 {
		t.Fatalf("sops %+v %v", r, err)
	}
	r, _ = a.Keys.AddToSOPS([]string{k.ID}, vaultPass)
	if len(r.Added) != 0 || len(r.Skipped) != 1 {
		t.Fatalf("sops twice %+v", r)
	}
	if b, _ := os.ReadFile(sp); !strings.HasPrefix(string(b), "# existing\n") {
		t.Fatal("SOPS file not append-only")
	}
}

func TestImport(t *testing.T) {
	a, _ := newUnlocked(t)
	src, _ := keys.GeneratePQ("")
	line := string(src.Secret)

	// Paper key typed with spaces, lowercase (E-11).
	typed := strings.ToLower(line[:20] + " " + line[20:])
	r, err := a.Keys.ImportText(typed, ImportOptions{DefaultLabel: "Imported key"})
	if err != nil || len(r.Added) != 1 || r.Added[0].Public != src.Public || r.Added[0].Label != "Imported key" {
		t.Fatalf("import %+v %v", r, err)
	}
	r, err = a.Keys.ImportText(line, ImportOptions{})
	if err != nil || r.Duplicates != 1 || len(r.Added) != 0 {
		t.Fatalf("dup %+v %v", r, err)
	}
	if _, err := a.Keys.ImportText(src.Public, ImportOptions{}); err == nil {
		t.Fatal("public key accepted as identity")
	}

	// Passphrase-protected backup file from another vault.
	other, _ := keys.GeneratePQ("From backup")
	bk, err := keys.ExportBackup([]*keys.Key{other}, []byte(backPass), false)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "b.age")
	os.WriteFile(p, bk, 0o600)
	if _, err := a.Keys.ImportFile(p, ImportOptions{}); err == nil {
		t.Fatal("no passphrase given")
	}
	if _, err := a.Keys.ImportFile(p, ImportOptions{FilePassphrase: "wrong"}); kindOf(err) != "wrong-passphrase" {
		t.Fatal(err)
	}
	r, err = a.Keys.ImportFile(p, ImportOptions{FilePassphrase: backPass})
	if err != nil || len(r.Added) != 1 || r.Added[0].Label != "From backup" {
		t.Fatalf("backup import %+v %v", r, err)
	}
	if _, err := a.Keys.ImportFile(filepath.Join(t.TempDir(), "missing"), ImportOptions{}); kindOf(err) != "not-found" {
		t.Fatal(err)
	}
	a.Vault.Lock()
	if _, err := a.Keys.ImportText(line, ImportOptions{}); kindOf(err) != KindVaultLocked {
		t.Fatal(err)
	}
}

func TestClipboard(t *testing.T) {
	rt := newFake()
	var fire func()
	c := newClipboard(func() Runtime { return rt }, func() time.Duration { return 45 * time.Second })
	c.after = func(d time.Duration, f func()) stopper {
		if d != 45*time.Second {
			t.Fatalf("delay %v", d)
		}
		fire = f
		return time.NewTimer(time.Hour)
	}
	if _, err := c.copySecret("s3cret"); err != nil || rt.clipboard() != "s3cret" {
		t.Fatal(err)
	}
	fire()
	if rt.clipboard() != "" || rt.count(EventClipboardClear) != 1 {
		t.Fatal("not cleared")
	}
	// The user copied something else meanwhile: left alone.
	c.copySecret("s3cret")
	rt.ClipboardSet("my own text")
	fire()
	if rt.clipboard() != "my own text" {
		t.Fatal("cleared someone else's clipboard")
	}
	// A newer copy supersedes the old timer.
	c.copySecret("one")
	old := fire
	c.copySecret("two")
	old()
	if rt.clipboard() != "two" {
		t.Fatal("stale timer cleared the newer secret")
	}
	fire()
	if rt.clipboard() != "" {
		t.Fatal("newer not cleared")
	}
	// clearNow (lock / exit).
	c.copySecret("three")
	c.clearNow()
	if rt.clipboard() != "" {
		t.Fatal("clearNow")
	}
	// Public copies are never cleared.
	c.copyPublic("age1pq1…")
	c.clearNow()
	if rt.clipboard() != "age1pq1…" {
		t.Fatal("public cleared")
	}
	// The service reports the delay.
	a, _ := newApp(t)
	r, err := a.Clipboard.CopySecret("x")
	if err != nil || r.ClearsInSeconds != 45 {
		t.Fatal(r, err)
	}
	if r, _ := a.Clipboard.CopyPublic("y"); r.ClearsInSeconds != 0 {
		t.Fatal(r)
	}
}
