package recipients

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStore(t *testing.T) {
	dir := t.TempDir()
	path := StorePath(filepath.Join(dir, "AgeDesk"))
	s, err := LoadStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Contacts()) != 0 || len(s.Groups()) != 0 {
		t.Fatal("not empty")
	}
	pq1, pq2, cl := pqKey(t), pqKey(t), x25519Key(t)
	alice, err := s.AddContact("Alice", " "+pq1+"\r\n", "")
	if err != nil {
		t.Fatal(err)
	}
	if alice.Kind != KindPQ || alice.Recipient != pq1 {
		t.Errorf("alice: %+v", alice)
	}
	if _, err := s.AddContact("Again", pq1, ""); !errors.Is(err, ErrDuplicateContact) {
		t.Errorf("dup: %v", err)
	}
	if _, err := s.AddContact("  ", pq2, ""); !errors.Is(err, ErrEmptyName) {
		t.Errorf("empty name: %v", err)
	}
	if _, err := s.AddContact("Bad", "nonsense", ""); !errors.Is(err, ErrUnknownType) {
		t.Errorf("bad key: %v", err)
	}
	bob, _ := s.AddContact("bob", pq2, "note")
	carol, _ := s.AddContact("Carol", cl, "")

	if c, ok := s.FindByRecipient(strings.ToUpper(pq2)); !ok || c.ID != bob.ID {
		t.Error("FindByRecipient")
	}
	if _, ok := s.FindByRecipient("junk"); ok {
		t.Error("found junk")
	}
	if c, err := s.Contact(bob.ID); err != nil || c.Note != "note" {
		t.Error("Contact")
	}
	if _, err := s.Contact("nope"); !errors.Is(err, ErrContactNotFound) {
		t.Error("Contact missing")
	}
	if r, err := alice.Parsed(); err != nil || r.Kind != KindPQ {
		t.Error("Parsed")
	}
	names := []string{}
	for _, c := range s.Contacts() {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "Alice,bob,Carol" {
		t.Errorf("sorted: %v", names)
	}
	if err := s.UpdateContact(bob.ID, "Bob", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateContact("nope", "x", ""); !errors.Is(err, ErrContactNotFound) {
		t.Error(err)
	}
	if err := s.UpdateContact(bob.ID, "", ""); !errors.Is(err, ErrEmptyName) {
		t.Error(err)
	}

	// Groups.
	if _, err := s.AddGroup("Mixed", []string{alice.ID, carol.ID}); !errors.Is(err, ErrMixedPQClassic) {
		t.Errorf("mixed group: %v", err)
	}
	g, err := s.AddGroup("Team", []string{alice.ID, bob.ID, alice.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Members) != 2 {
		t.Errorf("members: %v", g.Members)
	}
	if _, err := s.AddGroup("team", nil); !errors.Is(err, ErrDuplicateGroup) {
		t.Errorf("dup group: %v", err)
	}
	if _, err := s.AddGroup("X", []string{"nope"}); !errors.Is(err, ErrContactNotFound) {
		t.Errorf("missing member: %v", err)
	}
	if err := s.CanAddToGroup(g.ID, carol.ID); !errors.Is(err, ErrMixedPQClassic) {
		t.Errorf("CanAddToGroup: %v", err)
	}
	if err := s.CanAddToGroup("nope", carol.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Error(err)
	}
	if err := s.UpdateGroup(g.ID, "Team", []string{alice.ID, carol.ID}); !errors.Is(err, ErrMixedPQClassic) {
		t.Errorf("update mixed: %v", err)
	}
	empty, _ := s.AddGroup("Empty", nil)
	if err := s.UpdateGroup(empty.ID, "Team", nil); !errors.Is(err, ErrDuplicateGroup) {
		t.Errorf("rename to dup: %v", err)
	}
	if err := s.UpdateGroup(empty.ID, "Classic", []string{carol.ID}); err != nil {
		t.Fatal(err)
	}
	items, err := s.GroupRecipients(g.ID)
	if err != nil || len(items) != 2 || items[0].Label != "Alice" {
		t.Fatalf("GroupRecipients: %v %+v", err, items)
	}
	exp, err := s.ExportGroup(g.ID)
	if err != nil || !strings.Contains(string(exp), "# Recipients for group: Team\n") || !strings.Contains(string(exp), "# Bob\n"+pq2+"\n") {
		t.Errorf("export: %v\n%s", err, exp)
	}
	if _, err := s.ExportGroup("nope"); !errors.Is(err, ErrGroupNotFound) {
		t.Error(err)
	}

	// Removing a contact drops it from groups.
	if err := s.RemoveContact(bob.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveContact(bob.ID); !errors.Is(err, ErrContactNotFound) {
		t.Error(err)
	}
	for _, gg := range s.Groups() {
		for _, m := range gg.Members {
			if m == bob.ID {
				t.Error("bob still in group")
			}
		}
	}

	// Import.
	res, _ := ParseFile([]byte("# Dave\n" + pqKey(t) + "\n" + pq1 + "\n" + pqKey(t) + "\n"))
	added, dups, err := s.ImportFile(res, "Imported")
	if err != nil || len(added) != 2 || len(dups) != 1 || added[0].Name != "Dave" || added[1].Name != "Imported 4" {
		t.Errorf("import: %v %+v %+v", err, added, dups)
	}

	// Persistence.
	s2, err := LoadStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Contacts()) != 4 || len(s2.Groups()) != 2 {
		t.Errorf("reload: %d contacts %d groups", len(s2.Contacts()), len(s2.Groups()))
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(path)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("perm %v", fi.Mode())
		}
	}
	if err := s2.RemoveGroup(g.ID); err != nil {
		t.Fatal(err)
	}
	if err := s2.RemoveGroup(g.ID); !errors.Is(err, ErrGroupNotFound) {
		t.Error(err)
	}

	// Corrupt files.
	os.WriteFile(path, []byte("{"), 0o600)
	if _, err := LoadStore(path); !errors.Is(err, ErrStoreCorrupt) {
		t.Errorf("corrupt: %v", err)
	}
	os.WriteFile(path, []byte(`{"version":1,"contacts":[{"id":"a","name":"x","recipient":"junk"}]}`), 0o600)
	if _, err := LoadStore(path); !errors.Is(err, ErrStoreCorrupt) {
		t.Errorf("bad key: %v", err)
	}
	os.WriteFile(path, []byte(`{"version":7}`), 0o600)
	if _, err := LoadStore(path); !errors.Is(err, ErrStoreCorrupt) {
		t.Errorf("version: %v", err)
	}
}
