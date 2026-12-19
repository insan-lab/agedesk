package secure

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Temp-file journal (F-03). Temp files (and extraction staging folders) live in
// the user's chosen destination folder, which AgeDesk can't find again after a
// crash. Each one is recorded in a small owner-only file in the data dir while
// it exists; Sweep deletes the leftovers of dead processes at the next start.
//
// shortcut: read-modify-write without a cross-process lock; a rare race between
// the GUI and the CLI can lose an entry (the file then stays, as before).

type journalEntry struct {
	Pid  int    `json:"pid"`
	Path string `json:"path"`
}

var (
	jmu         sync.Mutex
	journalPath string
)

// SetJournal sets the journal file ("" disables tracking).
func SetJournal(path string) {
	jmu.Lock()
	journalPath = path
	jmu.Unlock()
}

func readJournal() []journalEntry {
	var es []journalEntry
	if b, err := os.ReadFile(journalPath); err == nil {
		json.Unmarshal(b, &es)
	}
	return es
}

func writeJournal(es []journalEntry) {
	if len(es) == 0 {
		os.Remove(journalPath)
		return
	}
	b, _ := json.Marshal(es)
	os.WriteFile(journalPath, b, 0o600) // best effort: a lost journal only means no sweep
}

// Track records a temp path; Untrack forgets it (after Commit/Abort).
func Track(path string) {
	update(func(es []journalEntry) []journalEntry { return append(es, journalEntry{os.Getpid(), path}) })
}

func Untrack(path string) {
	update(func(es []journalEntry) []journalEntry {
		out := es[:0]
		for _, e := range es {
			if e.Path != path || e.Pid != os.Getpid() {
				out = append(out, e)
			}
		}
		return out
	})
}

func update(f func([]journalEntry) []journalEntry) {
	jmu.Lock()
	defer jmu.Unlock()
	if journalPath != "" {
		writeJournal(f(readJournal()))
	}
}

// Sweep removes the temp files and staging folders recorded by processes that
// are no longer running and returns how many it removed. Only paths whose name
// carries an AgeDesk temp prefix are ever deleted.
func Sweep() int {
	jmu.Lock()
	defer jmu.Unlock()
	if journalPath == "" {
		return 0
	}
	var keep []journalEntry
	n := 0
	for _, e := range readJournal() {
		if pidAlive(e.Pid) {
			keep = append(keep, e)
			continue
		}
		base := filepath.Base(e.Path)
		if strings.HasPrefix(base, tempPrefix) || strings.HasPrefix(base, ".agedesk-extract-") {
			if os.RemoveAll(e.Path) == nil {
				n++
			}
		}
	}
	writeJournal(keep)
	return n
}
