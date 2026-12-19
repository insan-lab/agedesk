package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/plugins"
)

func pqPub(t *testing.T) string {
	t.Helper()
	k, err := keys.GeneratePQ("")
	if err != nil {
		t.Fatal(err)
	}
	return k.Public
}

func x25519Pub(t *testing.T) string {
	t.Helper()
	k, err := keys.GenerateX25519("")
	if err != nil {
		t.Fatal(err)
	}
	return k.Public
}

func TestContacts(t *testing.T) {
	a, _ := newUnlocked(t)
	me, _ := a.Keys.Generate("Work key", "pq")
	pa, pb, cl := pqPub(t), pqPub(t), x25519Pub(t)

	v := a.Contacts.Validate("  " + strings.ToUpper(pa) + "\r\n")
	if !v.Valid || v.Recipient.Text != pa || !v.Recipient.PQ || v.Recipient.Length != len(pa) || v.Mine {
		t.Fatalf("validate %+v", v)
	}
	if v := a.Contacts.Validate(me.Public); !v.Mine {
		t.Fatal("own key not recognised")
	}
	sk, _ := keys.GeneratePQ("")
	v = a.Contacts.Validate(string(sk.Secret))
	if v.Valid || v.Error.Kind != "secret-not-public" || strings.Contains(v.Error.Technical, "AGE-SECRET") {
		t.Fatalf("secret key %+v", v.Error)
	}
	if v := a.Contacts.Validate("hello"); v.Valid || v.Error == nil {
		t.Fatal("garbage valid")
	}

	ca, err := a.Contacts.Add("Alice", pa, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Contacts.Add("Alice again", pa, ""); kindOf(err) != "duplicate-contact" {
		t.Fatal(err)
	}
	if _, err := a.Contacts.Add(" ", pb, ""); kindOf(err) != KindInvalidLabel {
		t.Fatal(err)
	}
	if v := a.Contacts.Validate(pa); v.ExistingName != "Alice" {
		t.Fatal("existing contact not reported")
	}
	cb, _ := a.Contacts.Add("Bob", pb, "")
	cc, _ := a.Contacts.Add("Carol", cl, "old key")
	if cc.Recipient.Class != "classic" || cc.Recipient.PQ {
		t.Fatalf("classic %+v", cc.Recipient)
	}

	g, err := a.Contacts.AddGroup("IT team", []string{ca.ID, cb.ID})
	if err != nil || g.Keys != 2 || g.Class != "pq" {
		t.Fatalf("group %+v %v", g, err)
	}
	if _, err := a.Contacts.AddGroup("Mixed", []string{ca.ID, cc.ID}); kindOf(err) != "mixed-pq-classic" {
		t.Fatal("mixed group allowed", err)
	}
	if err := a.Contacts.CanAddToGroup(g.ID, cc.ID); kindOf(err) != "mixed-pq-classic" {
		t.Fatal(err)
	}
	if err := a.Contacts.UpdateGroup(g.ID, "IT", []string{ca.ID}); err != nil {
		t.Fatal(err)
	}
	if err := a.Contacts.Update(cb.ID, "Robert", "n"); err != nil {
		t.Fatal(err)
	}
	ab := a.Contacts.List()
	if len(ab.Contacts) != 3 || len(ab.Groups) != 1 || ab.Groups[0].Name != "IT" || ab.Groups[0].Keys != 1 {
		t.Fatalf("list %+v", ab)
	}
	if cl, err := a.Contacts.GroupCommaList(g.ID); err != nil || cl != pa {
		t.Fatal(cl, err)
	}
	p := filepath.Join(t.TempDir(), "team.txt")
	if err := a.Contacts.ExportGroup(g.ID, p, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), pa+"\n") || strings.HasPrefix(string(b), "\ufeff") {
		t.Fatalf("export %q", b)
	}
	if err := a.Contacts.Remove(ca.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.Contacts.RemoveGroup(g.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.Contacts.RemoveGroup(g.ID); kindOf(err) != "group-not-found" {
		t.Fatal(err)
	}

	mine, err := a.Contacts.Me()
	if err != nil || len(mine) != 1 || mine[0].Text != me.Public {
		t.Fatal(mine, err)
	}
	a.Vault.Lock()
	if mine, err := a.Contacts.Me(); err != nil || len(mine) != 1 {
		t.Fatal("Me while locked", err)
	}

	m := a.Contacts.CheckMix([]string{pa, cl})
	if m.Error == nil || m.Error.Kind != "mixed-pq-classic" || len(m.PQ) != 1 || len(m.Classic) != 1 {
		t.Fatalf("mix %+v", m)
	}
	if m := a.Contacts.CheckMix([]string{pa, pb}); m.Error != nil || m.Class != "pq" {
		t.Fatalf("mix ok %+v", m)
	}
	if m := a.Contacts.CheckMix([]string{"junk"}); m.Error == nil {
		t.Fatal("junk mix")
	}
}

func TestContactsImportFile(t *testing.T) {
	a, _ := newUnlocked(t)
	pa, pb := pqPub(t), pqPub(t)
	existing, _ := a.Contacts.Add("Alice", pa, "")
	dir := t.TempDir()
	p := filepath.Join(dir, "team.txt")
	content := "\ufeff# Team list\r\n# Bob\r\n" + pb + "\r\n" + pa + "\r\nnot a key\r\n" +
		"ssh-dss AAAAB3NzaC1kc3MAAACBAP comment\r\n" + pb + "\r\n"
	os.WriteFile(p, []byte(content), 0o600)
	r, err := a.Contacts.ImportFile(p, "Team key", "IT team")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Added) != 1 || r.Added[0].Name != "Bob" || len(r.Duplicates) != 1 || r.Duplicates[0] != existing.Name {
		t.Fatalf("import %+v", r)
	}
	if len(r.Skipped) != 3 {
		t.Fatalf("skipped %+v", r.Skipped)
	}
	kinds := map[string]bool{}
	for _, s := range r.Skipped {
		kinds[s.Kind] = true
	}
	if !kinds["duplicate"] {
		t.Fatalf("skipped kinds %v", kinds)
	}
	if r.Group == nil || r.Group.Keys != 2 || r.GroupError != nil {
		t.Fatalf("group %+v %+v", r.Group, r.GroupError)
	}

	// A file with a secret key is refused as a whole (line number only).
	sk, _ := keys.GeneratePQ("")
	os.WriteFile(p, []byte(pb+"\n"+string(sk.Secret)+"\n"), 0o600)
	if _, err := a.Contacts.ImportFile(p, "x", ""); kindOf(err) != "secret-not-public" ||
		strings.Contains(err.Error(), "AGE-SECRET") || ToError(err).Params["line"] != 2 {
		t.Fatalf("secret file: %v", err)
	}
	// Nothing usable.
	os.WriteFile(p, []byte("# nothing\nnope\n"), 0o600)
	r, err = a.Contacts.ImportFile(p, "x", "")
	if kindOf(err) != "no-recipients-found" || len(r.Skipped) != 1 {
		t.Fatalf("empty: %+v %v", r, err)
	}
}

func TestPlugins(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script plugin")
	}
	a, rt := newApp(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "age-plugin-fake")
	os.WriteFile(bin, []byte("#!/bin/sh\nexit 1\n"), 0o755)
	t.Setenv("PATH", dir)
	ps, err := a.Plugins.List()
	if err != nil || len(ps) != 1 || ps[0].Name != "fake" || ps[0].Trust != "unknown" || len(ps[0].SHA256) != 64 {
		t.Fatalf("list %+v %v", ps, err)
	}
	if err := a.Plugins.Approve("fake", strings.Repeat("0", 64)); kindOf(err) != KindPluginChanged {
		t.Fatal("approved a different hash", err)
	}
	if err := a.Plugins.Approve("fake", ps[0].SHA256); err != nil {
		t.Fatal(err)
	}
	ps, _ = a.Plugins.List()
	if ps[0].Trust != "approved" || ps[0].ApprovedMs == 0 {
		t.Fatalf("approved %+v", ps[0])
	}
	os.WriteFile(bin, []byte("#!/bin/sh\nexit 2\n"), 0o755)
	if ps, _ = a.Plugins.List(); ps[0].Trust != "changed" {
		t.Fatalf("changed %+v", ps[0])
	}
	if err := a.Plugins.Revoke("fake"); err != nil {
		t.Fatal(err)
	}
	if err := a.Plugins.Approve("missing", "x"); kindOf(err) != KindPluginNotFound {
		t.Fatal(err)
	}

	// Prompt plumbing: a ClientUI callback emits plugin:prompt and waits
	// for Respond.
	ui := a.Bridge().ClientUI()
	got := make(chan string, 1)
	go func() {
		v, err := ui.RequestValue("fake", "Enter PIN", true)
		if err != nil {
			got <- "err:" + err.Error()
			return
		}
		got <- v
	}()
	var pr plugins.Prompt
	for i := 0; i < 500 && pr.ID == 0; i++ {
		rt.mu.Lock()
		if d, ok := rt.data[EventPluginPrompt]; ok {
			pr = d[0].(plugins.Prompt)
		}
		rt.mu.Unlock()
		if pr.ID == 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	if pr.Kind != plugins.KindSecret || pr.Plugin != "fake" || pr.Text != "Enter PIN" {
		t.Fatalf("prompt %+v", pr)
	}
	if err := a.Plugins.Respond(pr.ID+100, PromptAnswer{Value: "1"}); kindOf(err) != "plugin-prompt-gone" {
		t.Fatal(err)
	}
	if err := a.Plugins.Respond(pr.ID, PromptAnswer{Value: "123456"}); err != nil {
		t.Fatal(err)
	}
	if v := <-got; v != "123456" {
		t.Fatalf("answer %q", v)
	}
	// Locking cancels pending prompts.
	go func() {
		_, err := ui.RequestValue("fake", "PIN again", true)
		if err != nil {
			got <- "cancelled"
		} else {
			got <- "answered"
		}
	}()
	for a.Bridge().Pending() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	a.onLock()
	if v := <-got; v != "cancelled" {
		t.Fatal(v)
	}
}
