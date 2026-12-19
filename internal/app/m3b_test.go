package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age/plugin"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/skip2/go-qrcode"
)

func TestBackupDetails(t *testing.T) {
	a, _ := newUnlocked(t)
	k, _ := a.Keys.Generate("Work key", "pq")
	if k.Backup != nil {
		t.Fatal("new key has backup details")
	}
	p := filepath.Join(t.TempDir(), "backup.age")
	if err := a.Keys.ExportBackup([]string{k.ID}, backPass, backPass, p, false); err != nil {
		t.Fatal(err)
	}
	ls, _ := a.Keys.List()
	if ls[0].Backup == nil || ls[0].Backup.Kind != "file" || ls[0].Backup.TimeMs == 0 || ls[0].Backup.TestedMs != 0 {
		t.Fatalf("after export %+v", ls[0].Backup)
	}
	if err := a.Keys.CheckBackup(k.ID, p, backPass); err != nil {
		t.Fatal(err)
	}
	ls, _ = a.Keys.List()
	if ls[0].Backup.TestedMs == 0 {
		t.Fatal("test not recorded")
	}
	if err := a.Keys.ConfirmPaperBackup(k.ID); err != nil {
		t.Fatal(err)
	}
	ls, _ = a.Keys.List()
	if ls[0].Backup.Kind != "paper" || !ls[0].BackedUp {
		t.Fatalf("paper %+v", ls[0].Backup)
	}
	if err := a.Keys.ConfirmPaperBackup("NOPE"); kindOf(err) != KindKeyNotFound {
		t.Fatal(err)
	}
}

func TestSavePublicQR(t *testing.T) {
	a, _ := newUnlocked(t)
	k, _ := a.Keys.Generate("Work key", "pq")
	p := filepath.Join(t.TempDir(), "key.png")
	if err := a.Keys.SavePublicQR(k.ID, p, false); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(p)
	img, err := png.Decode(f)
	f.Close()
	if err != nil || img.Bounds().Dx() < 165*6 {
		t.Fatalf("png %v %v", img.Bounds(), err)
	}
	// It decodes back to the public key (the same decoder as ImportQRImage).
	txt, err := decodeQRFile(p)
	if err != nil || string(txt) != k.Public {
		t.Fatalf("decode: %v (len %d)", err, len(txt))
	}
	if err := a.Keys.SavePublicQR(k.ID, p, false); kindOf(err) != "exists" {
		t.Fatal("overwrote", err)
	}
	if err := a.Keys.SavePublicQR("NOPE", p+"2", false); kindOf(err) != KindKeyNotFound {
		t.Fatal(err)
	}
}

func TestReveal(t *testing.T) {
	a, _ := newUnlocked(t)
	k, _ := a.Keys.Generate("Work key", "pq")
	if _, err := a.Keys.Reveal(k.ID, vaultPass); kindOf(err) != KindAdvancedOnly {
		t.Fatal("reveal in simple mode", err)
	}
	a.Settings.SetMode("advanced")
	if _, err := a.Keys.Reveal(k.ID, "wrong"); kindOf(err) != KindWrongVaultPass {
		t.Fatal(err)
	}
	r, err := a.Keys.Reveal(k.ID, vaultPass)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(r.KeyImage, "data:image/png;base64,") || r.Seconds != 30 || r.Length != len(secretOf(t, a, k.ID)) || r.CaptureBlocked {
		t.Fatalf("reveal %+v", r.Seconds)
	}
	js, _ := json.Marshal(r)
	if strings.Contains(string(js), "AGE-SECRET-KEY") {
		t.Fatal("secret as text")
	}
}

func writeQR(t *testing.T, text string) string {
	t.Helper()
	img, _, err := qrImage(text, qrcode.Medium, 6)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "qr.png")
	var buf bytes.Buffer
	png.Encode(&buf, img)
	os.WriteFile(p, buf.Bytes(), 0o600)
	return p
}

func TestImportQRImage(t *testing.T) {
	a, _ := newUnlocked(t)
	src, _ := keys.GeneratePQ("")
	p := writeQR(t, string(src.Secret))
	r, err := a.Keys.ImportQRImage(p, ImportOptions{DefaultLabel: "Paper key", FromBackup: true})
	if err != nil || len(r.Added) != 1 || r.Added[0].Public != src.Public {
		t.Fatalf("qr import %+v %v", r, err)
	}
	if !r.Added[0].BackedUp || r.Added[0].Backup == nil || r.Added[0].Backup.Kind != "restored" {
		t.Fatalf("restored key not marked backed up: %+v", r.Added[0])
	}
	// Not an image / no QR code.
	txt := filepath.Join(t.TempDir(), "x.txt")
	os.WriteFile(txt, []byte("hello"), 0o600)
	if _, err := a.Keys.ImportQRImage(txt, ImportOptions{}); kindOf(err) != "not-image" {
		t.Fatal(err)
	}
	blank := filepath.Join(t.TempDir(), "blank.png")
	var buf bytes.Buffer
	png.Encode(&buf, image.NewGray(image.Rect(0, 0, 200, 200)))
	os.WriteFile(blank, buf.Bytes(), 0o600)
	if _, err := a.Keys.ImportQRImage(blank, ImportOptions{}); kindOf(err) != "qr-unreadable" {
		t.Fatal(err)
	}
	// A public key QR isn't a secret key.
	if _, err := a.Keys.ImportQRImage(writeQR(t, src.Public), ImportOptions{}); err == nil {
		t.Fatal("public key imported as identity")
	}
}

func TestImportPluginNeedsApproval(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script plugin")
	}
	a, _ := newUnlocked(t)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "age-plugin-fake"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	t.Setenv("PATH", dir)
	id := plugin.EncodeIdentity("fake", []byte("slot1"))
	rec := plugin.EncodeRecipient("fake", []byte("pub1"))
	r, err := a.Keys.ImportText("#    Recipient: "+rec+"\n"+id+"\n", ImportOptions{DefaultLabel: "YubiKey"})
	if err != nil || len(r.Added) != 1 || r.Added[0].Type != "plugin" || r.Added[0].Public != rec {
		t.Fatalf("plugin import %+v %v", r, err)
	}
	if len(r.Plugins) != 1 || r.Plugins[0].Name != "fake" || r.Plugins[0].Trust != "unknown" || len(r.Plugins[0].SHA256) != 64 {
		t.Fatalf("plugins %+v", r.Plugins)
	}
	if err := a.Plugins.Approve("fake", r.Plugins[0].SHA256); err != nil {
		t.Fatal(err)
	}
	id2 := plugin.EncodeIdentity("fake", []byte("slot2"))
	r, err = a.Keys.ImportText(id2, ImportOptions{})
	if err != nil || len(r.Plugins) != 0 {
		t.Fatalf("approved plugin still listed %+v %v", r.Plugins, err)
	}
	id3 := plugin.EncodeIdentity("absent", []byte("x"))
	r, err = a.Keys.ImportText(id3, ImportOptions{})
	if err != nil || len(r.Plugins) != 1 || r.Plugins[0].Trust != TrustMissing {
		t.Fatalf("missing plugin %+v %v", r.Plugins, err)
	}
}

func TestStartOver(t *testing.T) {
	a, rt := newUnlocked(t)
	k, _ := a.Keys.Generate("Work key", "pq")
	a.Contacts.Add("Tanvir", pqPub(t), "")
	a.Settings.MarkPublicShared()
	p := filepath.Join(t.TempDir(), "backup.age")
	if err := a.Keys.ExportBackup([]string{k.ID}, backPass, backPass, p, false); err != nil {
		t.Fatal(err)
	}
	dest, err := a.Vault.StartOver()
	if err != nil || !strings.HasPrefix(filepath.Base(dest), "old-vault-") {
		t.Fatalf("start over %q %v", dest, err)
	}
	st := a.Vault.Status()
	if st.Exists || st.Unlocked {
		t.Fatalf("status %+v", st)
	}
	if rt.count(EventVaultLocked) == 0 {
		t.Fatal("no vault:locked")
	}
	if a.Settings.Get().Setup.PublicShared {
		t.Fatal("setup checklist not reset")
	}
	if len(a.Contacts.List().Contacts) != 1 {
		t.Fatal("contacts lost")
	}
	// The wizard can now create a vault and restore the key from the backup.
	if _, err := a.Vault.Create(vaultPass+" new", vaultPass+" new"); err != nil {
		t.Fatal(err)
	}
	r, err := a.Keys.ImportFile(p, ImportOptions{FilePassphrase: backPass, FromBackup: true})
	if err != nil || len(r.Added) != 1 || r.Added[0].Public != k.Public || !r.Added[0].BackedUp {
		t.Fatalf("restore %+v %v", r, err)
	}
	a.Vault.Lock()
	if _, err := os.Stat(filepath.Join(dest, "vault.age")); err != nil {
		t.Fatal("old vault not kept", err)
	}
}

func TestContactsMeAndFile(t *testing.T) {
	a, _ := newUnlocked(t)
	me, _ := a.Keys.Generate("Work key", "pq")
	other := pqPub(t)
	if _, err := a.Contacts.EnsureMe(other, "Me"); kindOf(err) != "not-my-key" {
		t.Fatal(err)
	}
	c, err := a.Contacts.EnsureMe(me.Public, "Me (Work key)")
	if err != nil || !c.Mine || c.Name != "Me (Work key)" {
		t.Fatalf("ensure me %+v %v", c, err)
	}
	c2, err := a.Contacts.EnsureMe(me.Public, "ignored")
	if err != nil || c2.ID != c.ID {
		t.Fatalf("second ensure %+v %v", c2, err)
	}
	ab := a.Contacts.List()
	if len(ab.Contacts) != 1 || !ab.Contacts[0].Mine {
		t.Fatalf("list %+v", ab.Contacts)
	}
	added, _ := a.Contacts.Add("Tanvir", other, "")
	if added.Mine {
		t.Fatal("contact marked mine")
	}

	dir := t.TempDir()
	one := filepath.Join(dir, "one.txt")
	os.WriteFile(one, []byte("# Mariam\n"+pqPub(t)+"\n"), 0o644)
	v := a.Contacts.ValidateFile(one)
	if !v.Valid || !v.Recipient.PQ {
		t.Fatalf("file %+v", v)
	}
	two := filepath.Join(dir, "two.txt")
	os.WriteFile(two, []byte(pqPub(t)+"\n"+pqPub(t)+"\n"), 0o644)
	v = a.Contacts.ValidateFile(two)
	if v.Valid || v.Error == nil || v.Error.Kind != "several-keys" || v.Error.Params["count"] != 2 {
		t.Fatalf("two %+v", v.Error)
	}
	dup := filepath.Join(dir, "dup.txt")
	os.WriteFile(dup, []byte(other+"\n"), 0o644)
	if v = a.Contacts.ValidateFile(dup); !v.Valid || v.ExistingName != "Tanvir" {
		t.Fatalf("dup %+v", v)
	}
	sec := filepath.Join(dir, "sec.txt")
	src, _ := keys.GeneratePQ("")
	os.WriteFile(sec, src.Secret, 0o600)
	if v = a.Contacts.ValidateFile(sec); v.Valid || v.Error == nil {
		t.Fatalf("secret file %+v", v)
	} else if js, _ := json.Marshal(v); strings.Contains(string(js), "AGE-SECRET") {
		t.Fatal("secret echoed")
	}
	if v = a.Contacts.ValidateFile(filepath.Join(dir, "missing")); v.Error == nil || v.Error.Kind != "not-found" {
		t.Fatalf("missing %+v", v.Error)
	}
}
