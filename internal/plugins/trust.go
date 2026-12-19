package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/rafidalhaque/agedesk/internal/secure"
)

// TrustFileName is the trust store file inside the AgeDesk data dir.
const TrustFileName = "plugin-trust.json"

// TrustStatus is the result of checking a plugin against the trust store.
type TrustStatus string

const (
	// TrustUnknown: never approved; ask the user before first use.
	TrustUnknown TrustStatus = "unknown"
	// TrustApproved: path and SHA-256 match the approval.
	TrustApproved TrustStatus = "approved"
	// TrustChanged: approved before, but the binary (hash or path) changed;
	// ask again.
	TrustChanged TrustStatus = "changed"
)

// Trust errors returned by Require.
var (
	ErrNotTrusted   = errors.New("plugins: this plugin hasn't been approved yet")
	ErrTrustChanged = errors.New("plugins: this plugin changed since you approved it")
	ErrTrustCorrupt = errors.New("plugins: plugin trust file is damaged")
)

// TrustEntry is one approved plugin binary.
type TrustEntry struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	SHA256     string    `json:"sha256"`
	ApprovedAt time.Time `json:"approved_at"`
}

type trustFile struct {
	Version int                   `json:"version"`
	Plugins map[string]TrustEntry `json:"plugins"`
}

// TrustStore records which plugin binaries the user approved (OQ-14).
type TrustStore struct {
	mu   sync.Mutex
	path string
	data trustFile
}

// TrustPath returns the default trust store path in dataDir.
func TrustPath(dataDir string) string { return filepath.Join(dataDir, TrustFileName) }

// LoadTrust opens the trust store; a missing file gives an empty store.
func LoadTrust(path string) (*TrustStore, error) {
	t := &TrustStore{path: path, data: trustFile{Version: 1, Plugins: map[string]TrustEntry{}}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &t.data); err != nil || t.data.Version != 1 {
		return nil, ErrTrustCorrupt
	}
	if t.data.Plugins == nil {
		t.data.Plugins = map[string]TrustEntry{}
	}
	return t, nil
}

func (t *TrustStore) save() error {
	if err := os.MkdirAll(filepath.Dir(t.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(&t.data, "", "  ")
	if err != nil {
		return err
	}
	return secure.WriteFileAtomic(t.path, append(b, '\n'), true, true)
}

// Status compares p with the stored approval.
func (t *TrustStore) Status(p Plugin) TrustStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.data.Plugins[p.Name]
	switch {
	case !ok:
		return TrustUnknown
	case e.SHA256 == p.SHA256 && e.Path == p.Path:
		return TrustApproved
	default:
		return TrustChanged
	}
}

// Entry returns the stored approval for name.
func (t *TrustStore) Entry(name string) (TrustEntry, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.data.Plugins[name]
	return e, ok
}

// Entries returns all approvals.
func (t *TrustStore) Entries() []TrustEntry {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]TrustEntry, 0, len(t.data.Plugins))
	for _, e := range t.data.Plugins {
		out = append(out, e)
	}
	return out
}

// Approve records the user's approval of p (path + hash) and saves.
func (t *TrustStore) Approve(p Plugin) error {
	if !ValidName(p.Name) || p.SHA256 == "" || p.Path == "" {
		return ErrInvalidName
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	old, had := t.data.Plugins[p.Name]
	t.data.Plugins[p.Name] = TrustEntry{Name: p.Name, Path: p.Path, SHA256: p.SHA256, ApprovedAt: time.Now().UTC().Truncate(time.Second)}
	if err := t.save(); err != nil {
		if had {
			t.data.Plugins[p.Name] = old
		} else {
			delete(t.data.Plugins, p.Name)
		}
		return err
	}
	return nil
}

// Revoke removes the approval for name.
func (t *TrustStore) Revoke(name string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	old, had := t.data.Plugins[name]
	if !had {
		return nil
	}
	delete(t.data.Plugins, name)
	if err := t.save(); err != nil {
		t.data.Plugins[name] = old
		return err
	}
	return nil
}

// PluginTrustError carries the resolved plugin so the UI can show its path
// and hash in the confirmation dialog.
type PluginTrustError struct {
	Plugin Plugin
	Status TrustStatus
}

func (e *PluginTrustError) Error() string {
	return fmt.Sprintf("plugins: %q (%s) is %s", e.Plugin.Name, e.Plugin.Path, e.Status)
}

func (e *PluginTrustError) Is(target error) bool {
	return (target == ErrNotTrusted && e.Status == TrustUnknown) ||
		(target == ErrTrustChanged && e.Status == TrustChanged)
}

// Require resolves name on PATH and checks it against the store. Call it
// before constructing any plugin.Identity / plugin.Recipient that will run.
// It returns ErrNotFound, or a *PluginTrustError (errors.Is ErrNotTrusted /
// ErrTrustChanged) when the user must confirm first.
//
// Note: the library resolves the binary again when it starts it, so a
// binary swapped in between is not detected (accepted residual risk, OQ-13).
func (t *TrustStore) Require(name string) (Plugin, error) {
	p, err := Resolve(name)
	if err != nil {
		return Plugin{}, err
	}
	switch s := t.Status(p); s {
	case TrustApproved:
		return p, nil
	default:
		return p, &PluginTrustError{Plugin: p, Status: s}
	}
}
