package secure

import (
	"os"
	"path/filepath"
	"testing"
)

// F-03: a temp file left by a dead process is swept; a live one's and a committed one's are not.
func TestSweepRemovesLeftovers(t *testing.T) {
	dir := t.TempDir()
	SetJournal(filepath.Join(dir, "j.json"))
	defer SetJournal("")

	// A run that "crashed": temp file exists, journal entry belongs to a dead pid.
	af, err := CreateAtomic(filepath.Join(dir, "out.txt"), false, false)
	if err != nil {
		t.Fatal(err)
	}
	af.Write([]byte("partial plaintext"))
	tmp := af.TempPath()
	es := readJournal()
	if len(es) != 1 || es[0].Path != tmp {
		t.Fatalf("not journaled: %+v", es)
	}
	if n := Sweep(); n != 0 || !fileExists(tmp) { // our own pid is alive
		t.Fatalf("swept a live temp file (%d)", n)
	}
	af.f.Close() // Windows can't delete an open file; a crashed process holds none
	es[0].Pid = 1 << 30
	writeJournal(es)
	if n := Sweep(); n != 1 || fileExists(tmp) {
		t.Fatalf("leftover not removed (%d)", n)
	}
	if _, err := os.Stat(filepath.Join(dir, "j.json")); err == nil {
		t.Fatal("journal not emptied")
	}

	// Commit forgets the entry; Sweep never deletes names without our prefix.
	af2, _ := CreateAtomic(filepath.Join(dir, "ok.txt"), false, false)
	af2.Commit()
	if len(readJournal()) != 0 {
		t.Fatal("committed file still journaled")
	}
	other := filepath.Join(dir, "precious.txt")
	os.WriteFile(other, []byte("x"), 0o600)
	writeJournal([]journalEntry{{Pid: 1 << 30, Path: other}})
	Sweep()
	if !fileExists(other) {
		t.Fatal("swept a file without the temp prefix")
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
