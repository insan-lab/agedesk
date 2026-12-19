// Package vault is AgeDesk's app-managed key store (OQ-01 option A + public
// index, accepted in D-018).
//
// On disk, in the data dir (os.UserConfigDir()/AgeDesk):
//
//   - vault.age: an age file with a single scrypt stanza whose plaintext is an
//     identity list. Each key line is preceded by a "# agedesk-key: {json}"
//     comment carrying its metadata; vault settings and the recent-activity
//     history (OQ-11) are also "# agedesk-…" comment lines. Because age
//     ignores comments, `age -d -i vault.age FILE` works for native and plugin
//     keys.
//   - ssh-<id>-<epoch>.age: one scrypt file per SSH key holding the original
//     PEM (an identity list can't hold SSH keys), under the same passphrase.
//     The epoch changes with the passphrase so a passphrase change is
//     crash-safe (vault.age is the commit point).
//   - vault.age.bak: the previous vault.age (one generation).
//   - index.json: public keys + short IDs only (no labels), so Encrypt,
//     Inspect and "Include myself" work while the vault is locked.
//
// Every file is written atomically with owner-only permissions.
package vault

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"filippo.io/age"
	"filippo.io/age/plugin"

	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// File names inside the data dir.
const (
	FileName   = "vault.age"
	BackupName = "vault.age.bak"
	IndexName  = "index.json"
	AppDirName = "AgeDesk"
)

// Defaults (OQ-02).
const (
	DefaultAutoLock   = 10 * time.Minute
	DefaultWorkFactor = 18
	MaxWorkFactor     = 22
	// MaxHistory bounds the recent-activity list.
	MaxHistory = 500
)

// minWorkFactor is the lowest accepted vault work factor (lowered in tests).
var minWorkFactor = 15

// Errors.
var (
	ErrLocked          = errors.New("vault: the vault is locked")
	ErrNoVault         = errors.New("vault: no vault has been created yet")
	ErrVaultExists     = errors.New("vault: a vault already exists")
	ErrWrongPassphrase = errors.New("vault: wrong passphrase")
	ErrCorrupt         = errors.New("vault: the vault file is damaged")
	ErrKeyNotFound     = errors.New("vault: key not found")
	ErrDuplicateKey    = errors.New("vault: this key is already in the vault")
	ErrPassphraseEmpty = errors.New("vault: passphrase can't be empty")
	ErrWorkFactor      = errors.New("vault: work factor out of range")
	ErrKeyUnavailable  = errors.New("vault: this key's file is missing or damaged")
)

// DefaultDir returns os.UserConfigDir()/AgeDesk (Windows: %AppData%\AgeDesk,
// Linux: ~/.config/AgeDesk).
func DefaultDir() (string, error) {
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, AppDirName), nil
}

// KeyInfo is the non-secret view of a vault key.
type KeyInfo struct {
	ID       string     `json:"id"`
	Label    string     `json:"label"`
	Created  time.Time  `json:"created"`
	Type     keys.Type  `json:"type"`
	Public   string     `json:"public"`
	Badge    keys.Badge `json:"badge"`
	BackedUp bool       `json:"backedUp"`
	// Backup describes the last recorded backup (nil if none, OQ-49).
	Backup         *BackupInfo `json:"backup,omitempty"`
	SSHEncrypted   bool        `json:"sshEncrypted"`
	SSHFingerprint string      `json:"sshFingerprint,omitempty"`
	Plugin         string      `json:"plugin,omitempty"`
	// Unavailable is set when an SSH key file couldn't be read at unlock.
	Unavailable string `json:"unavailable,omitempty"`
}

// Backup kinds recorded by RecordBackup.
const (
	BackupFile      = "file"      // passphrase-encrypted backup file
	BackupPaper     = "paper"     // printed paper backup
	BackupRestored  = "restored"  // the key was imported from a backup
	BackupConfirmed = "confirmed" // the user said they backed it up elsewhere
)

// BackupInfo is the backup status of a key (OQ-49): when and how it was
// last backed up, and when a backup was last tested successfully.
type BackupInfo struct {
	Time     time.Time `json:"time"`
	Kind     string    `json:"kind"`
	TestedAt time.Time `json:"tested_at,omitzero"`
}

// HistoryEntry is one recent-activity item (OQ-11).
type HistoryEntry struct {
	Time       time.Time `json:"time"`
	Action     string    `json:"action"`     // e.g. "encrypt", "decrypt"
	Name       string    `json:"name"`       // file name shown on Home
	Protection string    `json:"protection"` // e.g. "pq", "classic", "passphrase"
}

// IndexEntry is one public-index item.
type IndexEntry struct {
	ID     string `json:"id"`
	Public string `json:"public"`
}

type indexFile struct {
	Version int          `json:"version"`
	Keys    []IndexEntry `json:"keys"`
}

// Options configure Create.
type Options struct {
	// WorkFactor is the scrypt logN (0 = DefaultWorkFactor, range 15-22).
	WorkFactor int
	// DisableHistory turns recent activity off from the start.
	DisableHistory bool
}

// on-disk metadata.
type vaultMeta struct {
	Version        int  `json:"v"`
	WorkFactor     int  `json:"wf"`
	Epoch          int  `json:"epoch"`
	HistoryEnabled bool `json:"history"`
}

type keyMeta struct {
	ID           string      `json:"id"`
	Label        string      `json:"label"`
	Created      time.Time   `json:"created"`
	Type         keys.Type   `json:"type"`
	Public       string      `json:"public,omitempty"`
	BackedUp     bool        `json:"backed_up"`
	Backup       *BackupInfo `json:"backup,omitempty"`
	SSHEncrypted bool        `json:"ssh_encrypted,omitempty"`
	SSHFile      string      `json:"ssh_file,omitempty"`
	Plugin       string      `json:"plugin,omitempty"`
}

type entry struct {
	key      *keys.Key
	backedUp bool
	backup   *BackupInfo
	sshFile  string
	problem  string
}

const (
	prefixVault   = "# agedesk-vault: "
	prefixKey     = "# agedesk-key: "
	prefixHistory = "# agedesk-history: "
	headerComment = "# AgeDesk vault. Do not edit. Native and plugin keys also work with: age -d -i vault.age FILE\n"
)

// Vault is safe for concurrent use.
type Vault struct {
	dir string
	now func() time.Time

	mu             sync.Mutex
	unlocked       bool
	pass           []byte
	wf             int
	epoch          int
	historyEnabled bool
	entries        []*entry
	history        []HistoryEntry
	historyDirty   bool
	savedSSH       map[string]bool // ssh files referenced by vault.age on disk

	autoLock time.Duration
	timer    *time.Timer
	deadline time.Time
	onLock   []func()
}

// Open returns a (locked) handle on the vault in dir. It doesn't touch disk.
func Open(dir string) *Vault {
	return &Vault{dir: dir, now: time.Now, autoLock: DefaultAutoLock}
}

// Dir returns the data dir.
func (v *Vault) Dir() string { return v.dir }

func (v *Vault) path(name string) string { return filepath.Join(v.dir, name) }

// Exists reports whether vault.age exists.
func (v *Vault) Exists() bool {
	_, err := os.Stat(v.path(FileName))
	return err == nil
}

// IsUnlocked reports whether the vault is unlocked.
func (v *Vault) IsUnlocked() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.unlocked
}

func checkWF(wf int) (int, error) {
	if wf == 0 {
		wf = DefaultWorkFactor
	}
	if wf < minWorkFactor || wf > MaxWorkFactor {
		return 0, ErrWorkFactor
	}
	return wf, nil
}

// Create makes a new empty vault protected by passphrase and leaves it
// unlocked. The passphrase strength policy (OQ-02) is enforced by the
// caller; only emptiness is checked here. passphrase is copied.
func (v *Vault) Create(passphrase []byte, opt Options) error {
	if len(passphrase) == 0 {
		return ErrPassphraseEmpty
	}
	wf, err := checkWF(opt.WorkFactor)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(v.dir, 0o700); err != nil {
		return err
	}
	v.mu.Lock()
	if v.Exists() {
		v.mu.Unlock()
		return ErrVaultExists
	}
	v.wipeLocked()
	v.pass = append([]byte(nil), passphrase...)
	v.wf, v.epoch, v.historyEnabled = wf, 1, !opt.DisableHistory
	v.savedSSH = map[string]bool{}
	if err := v.saveLocked(false); err != nil {
		v.wipeLocked()
		v.mu.Unlock()
		return err
	}
	v.unlocked = true
	v.mu.Unlock()
	v.Touch()
	return nil
}

func sameKeys(idx []IndexEntry, entries []*entry) bool {
	want := map[string]bool{}
	for _, e := range entries {
		if e.key.Public != "" {
			want[e.key.Public] = true
		}
	}
	if len(idx) != len(want) {
		return false
	}
	for _, e := range idx {
		if !want[e.Public] {
			return false
		}
	}
	return true
}

// Unlock decrypts the vault with passphrase (copied). If some SSH key files
// can't be read, Unlock still succeeds and those keys report Unavailable.
func (v *Vault) Unlock(passphrase []byte) error {
	if len(passphrase) == 0 {
		return ErrPassphraseEmpty
	}
	data, err := os.ReadFile(v.path(FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNoVault
	}
	if err != nil {
		return err
	}
	plain, err := keys.DecryptPassphraseFile(data, passphrase)
	if err != nil {
		if errors.Is(err, keys.ErrWrongPassphrase) {
			return ErrWrongPassphrase
		}
		return fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	defer secure.Zero(plain)

	meta, entries, history, err := parsePlain(plain)
	if err != nil {
		return err
	}
	saved := map[string]bool{}
	for _, e := range entries {
		if e.sshFile == "" {
			continue
		}
		saved[e.sshFile] = true
		if err := loadSSH(v.path(e.sshFile), passphrase, e); err != nil {
			e.problem = err.Error()
		}
	}

	v.Lock()
	v.mu.Lock()
	v.pass = append([]byte(nil), passphrase...)
	v.wf, v.epoch, v.historyEnabled = meta.WorkFactor, meta.Epoch, meta.HistoryEnabled
	v.entries, v.history, v.savedSSH = entries, history, saved
	v.unlocked = true
	// F-06: heal a tampered or stale index from the authoritative entries.
	if idx, err := v.PublicIndex(); err != nil || !sameKeys(idx, entries) {
		_ = v.writeIndexLocked()
	}
	v.mu.Unlock()
	v.Touch()
	return nil
}

func validSSHFileName(name string) bool {
	return strings.HasPrefix(name, "ssh-") && strings.HasSuffix(name, ".age") &&
		!strings.ContainsAny(name, `/\:`) && name == filepath.Base(name)
}

func loadSSH(path string, pass []byte, e *entry) error {
	if !validSSHFileName(filepath.Base(path)) {
		return ErrKeyUnavailable
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKeyUnavailable, err)
	}
	pemBytes, err := keys.DecryptPassphraseFile(data, pass)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKeyUnavailable, err)
	}
	k, err := keys.ParseSSHPrivateKey(pemBytes, []byte(e.key.Public), nil)
	secure.Zero(pemBytes)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrKeyUnavailable, err)
	}
	if k.Public != e.key.Public {
		k.Wipe()
		return fmt.Errorf("%w: key doesn't match", ErrKeyUnavailable)
	}
	e.key.Secret = k.Secret
	return nil
}

func parsePlain(plain []byte) (vaultMeta, []*entry, []HistoryEntry, error) {
	meta := vaultMeta{Version: 1, WorkFactor: DefaultWorkFactor, Epoch: 1, HistoryEnabled: true}
	var entries []*entry
	var history []HistoryEntry
	var pending *keyMeta
	fail := func(line int, why string) (vaultMeta, []*entry, []HistoryEntry, error) {
		for _, e := range entries {
			e.key.Wipe()
		}
		return meta, nil, nil, fmt.Errorf("%w: line %d: %s", ErrCorrupt, line, why)
	}
	for i, raw := range bytes.Split(plain, []byte("\n")) {
		n := i + 1
		line := bytes.TrimRight(raw, "\r")
		switch {
		case len(bytes.TrimSpace(line)) == 0:
			continue
		case bytes.HasPrefix(line, []byte(prefixVault)):
			if err := json.Unmarshal(line[len(prefixVault):], &meta); err != nil {
				return fail(n, "bad vault settings")
			}
			if meta.Version != 1 {
				return fail(n, "unsupported vault version")
			}
			if meta.WorkFactor < 1 || meta.WorkFactor > MaxWorkFactor {
				meta.WorkFactor = DefaultWorkFactor
			}
		case bytes.HasPrefix(line, []byte(prefixKey)):
			var m keyMeta
			if err := json.Unmarshal(line[len(prefixKey):], &m); err != nil {
				return fail(n, "bad key metadata")
			}
			if m.SSHFile != "" {
				if !m.Type.IsSSH() || !validSSHFileName(m.SSHFile) {
					return fail(n, "bad SSH key metadata")
				}
				k := &keys.Key{Label: m.Label, Created: m.Created, Type: m.Type, Public: m.Public, SSHEncrypted: m.SSHEncrypted}
				if _, err := k.RecipientInfo(); err != nil {
					return fail(n, "bad SSH public key")
				}
				entries = append(entries, &entry{key: k, backedUp: m.BackedUp, backup: m.Backup, sshFile: m.SSHFile})
				pending = nil
				continue
			}
			pending = &m
		case bytes.HasPrefix(line, []byte(prefixHistory)):
			var h HistoryEntry
			if err := json.Unmarshal(line[len(prefixHistory):], &h); err == nil {
				history = append(history, h)
			}
		case line[0] == '#':
			continue
		default:
			k, err := keys.ParseIdentityLine(line)
			if err != nil {
				return fail(n, "bad key")
			}
			e := &entry{key: k}
			if pending != nil {
				k.Label, k.Created, e.backedUp, e.backup = pending.Label, pending.Created, pending.BackedUp, pending.Backup
				if k.Type == keys.TypePlugin && pending.Public != "" {
					if r, err := recipients.Parse(pending.Public); err == nil {
						k.Public = r.Text
					}
				}
			}
			pending = nil
			entries = append(entries, e)
		}
	}
	if len(history) > MaxHistory {
		history = history[len(history)-MaxHistory:]
	}
	return meta, entries, history, nil
}

func sshFileName(id string, epoch int) string {
	return "ssh-" + strings.ToLower(strings.ReplaceAll(id, "-", "")) + "-" + strconv.Itoa(epoch) + ".age"
}

// buildPlain renders the vault plaintext. The caller must zero it.
func (v *Vault) buildPlainLocked() ([]byte, error) {
	size := len(headerComment) + 128
	for _, e := range v.entries {
		size += 2*len(e.key.Public) + len(e.key.Secret) + len(e.key.Label) + 512
	}
	size += len(v.history) * 256
	buf := bytes.NewBuffer(make([]byte, 0, size))
	buf.WriteString(headerComment)
	mb, _ := json.Marshal(vaultMeta{Version: 1, WorkFactor: v.wf, Epoch: v.epoch, HistoryEnabled: v.historyEnabled})
	buf.WriteString(prefixVault)
	buf.Write(mb)
	buf.WriteByte('\n')
	for _, e := range v.entries {
		k := e.key
		m := keyMeta{ID: k.ID(), Label: k.Label, Created: k.Created, Type: k.Type, Public: k.Public,
			BackedUp: e.backedUp, Backup: e.backup, SSHEncrypted: k.SSHEncrypted, SSHFile: e.sshFile, Plugin: k.Plugin}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		buf.WriteString(prefixKey)
		buf.Write(b)
		buf.WriteByte('\n')
		if !k.Type.IsSSH() {
			buf.Write(k.Secret)
			buf.WriteByte('\n')
		}
	}
	if v.historyEnabled {
		for _, h := range v.history {
			b, _ := json.Marshal(h)
			buf.WriteString(prefixHistory)
			buf.Write(b)
			buf.WriteByte('\n')
		}
	}
	return buf.Bytes(), nil
}

// saveLocked writes SSH files, the .bak, vault.age and index.json.
// If purge is true, the .bak is replaced by the new vault too and SSH files
// not referenced by it are deleted (used after key deletion, passphrase
// change and history clearing, so removed secrets don't linger).
func (v *Vault) saveLocked(purge bool) error {
	newSSH := map[string]bool{}
	for _, e := range v.entries {
		if !e.key.Type.IsSSH() {
			continue
		}
		want := sshFileName(e.key.ID(), v.epoch)
		if e.sshFile != want || !v.savedSSH[want] {
			if len(e.key.Secret) == 0 {
				return fmt.Errorf("%w: %s", ErrKeyUnavailable, e.key.Label)
			}
			ct, err := keys.EncryptWithPassphrase(e.key.Secret, v.pass, v.wf, false)
			if err != nil {
				return err
			}
			if err := secure.WriteFileAtomic(v.path(want), ct, true, true); err != nil {
				return err
			}
			e.sshFile = want
		}
		newSSH[want] = true
	}
	plain, err := v.buildPlainLocked()
	if err != nil {
		return err
	}
	ct, err := keys.EncryptWithPassphrase(plain, v.pass, v.wf, false)
	secure.Zero(plain)
	if err != nil {
		return err
	}
	if purge {
		// Write the .bak first: vault.age is the commit point, so a failure
		// before it leaves the old vault valid and the caller's rollback true.
		if err := secure.WriteFileAtomic(v.path(BackupName), ct, true, true); err != nil {
			return err
		}
	} else if old, err := os.ReadFile(v.path(FileName)); err == nil {
		if err := secure.WriteFileAtomic(v.path(BackupName), old, true, true); err != nil {
			return err
		}
	}
	if err := secure.WriteFileAtomic(v.path(FileName), ct, true, true); err != nil {
		return err
	}
	// Best effort: after the commit point an error here must not make the
	// caller roll back (disk would then need the new passphrase). The index is
	// rewritten on the next save.
	_ = v.writeIndexLocked()
	// Keep SSH files referenced by the new vault and (unless purging) by the
	// previous one, which is now the .bak.
	keep := map[string]bool{}
	for f := range newSSH {
		keep[f] = true
	}
	if !purge {
		for f := range v.savedSSH {
			keep[f] = true
		}
	}
	if matches, err := filepath.Glob(v.path("ssh-*.age")); err == nil {
		for _, m := range matches {
			if !keep[filepath.Base(m)] {
				os.Remove(m)
			}
		}
	}
	v.savedSSH = newSSH
	v.historyDirty = false
	return nil
}

func (v *Vault) writeIndexLocked() error {
	idx := indexFile{Version: 1, Keys: []IndexEntry{}}
	for _, e := range v.entries {
		if e.key.Public != "" {
			idx.Keys = append(idx.Keys, IndexEntry{ID: e.key.ID(), Public: e.key.Public})
		}
	}
	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	return secure.WriteFileAtomic(v.path(IndexName), append(b, '\n'), true, true)
}

// PublicIndex returns the public keys from index.json. It works while the
// vault is locked.
func (v *Vault) PublicIndex() ([]IndexEntry, error) {
	b, err := os.ReadFile(v.path(IndexName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoVault
	}
	if err != nil {
		return nil, err
	}
	var idx indexFile
	if err := json.Unmarshal(b, &idx); err != nil || idx.Version != 1 {
		return nil, fmt.Errorf("%w: index", ErrCorrupt)
	}
	out := idx.Keys[:0]
	for _, e := range idx.Keys {
		if r, err := recipients.Parse(e.Public); err == nil && keys.ShortID(r.Text) == e.ID {
			out = append(out, e)
		}
	}
	return out, nil
}

// MyRecipients returns the user's own public keys from the index (works
// while locked), for "Include myself" and Inspect matching.
func (v *Vault) MyRecipients() ([]*recipients.Recipient, error) {
	// F-06: index.json is plain JSON anyone with write access to the data dir can
	// edit; while unlocked the encrypted vault is the only source of truth.
	v.mu.Lock()
	if v.unlocked {
		var out []*recipients.Recipient
		for _, e := range v.entries {
			if r, err := recipients.Parse(e.key.Public); e.key.Public != "" && err == nil {
				out = append(out, r)
			}
		}
		v.mu.Unlock()
		return out, nil
	}
	v.mu.Unlock()
	idx, err := v.PublicIndex()
	if err != nil {
		return nil, err
	}
	var out []*recipients.Recipient
	for _, e := range idx {
		if r, err := recipients.Parse(e.Public); err == nil {
			out = append(out, r)
		}
	}
	return out, nil
}

func infoOf(e *entry) KeyInfo {
	k := e.key
	return KeyInfo{ID: k.ID(), Label: k.Label, Created: k.Created, Type: k.Type, Public: k.Public,
		Badge: k.Badge(), BackedUp: e.backedUp, Backup: copyBackup(e.backup), SSHEncrypted: k.SSHEncrypted,
		SSHFingerprint: k.SSHFingerprint(), Plugin: k.Plugin, Unavailable: e.problem}
}

// Keys lists the keys (no secrets).
func (v *Vault) Keys() ([]KeyInfo, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return nil, ErrLocked
	}
	out := make([]KeyInfo, len(v.entries))
	for i, e := range v.entries {
		out[i] = infoOf(e)
	}
	return out, nil
}

func (v *Vault) findLocked(id string) (int, error) {
	if !v.unlocked {
		return -1, ErrLocked
	}
	for i, e := range v.entries {
		if e.key.ID() == id {
			return i, nil
		}
	}
	return -1, ErrKeyNotFound
}

// Key returns a copy of the key including its secret, for export. The
// caller must call Wipe on it when done.
func (v *Vault) Key(id string) (*keys.Key, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	i, err := v.findLocked(id)
	if err != nil {
		return nil, err
	}
	if v.entries[i].problem != "" {
		return nil, ErrKeyUnavailable
	}
	return v.entries[i].key.Clone(), nil
}

// AddKey stores a copy of k and saves. The caller keeps ownership of k.
func (v *Vault) AddKey(k *keys.Key) (KeyInfo, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return KeyInfo{}, ErrLocked
	}
	if len(k.Secret) == 0 {
		return KeyInfo{}, keys.ErrMalformedIdentity
	}
	for _, e := range v.entries {
		if (k.Public != "" && e.key.Public == k.Public) || bytes.Equal(e.key.Secret, k.Secret) {
			return KeyInfo{}, ErrDuplicateKey
		}
	}
	c := k.Clone()
	if c.Created.IsZero() {
		c.Created = v.now().UTC().Truncate(time.Second)
	}
	e := &entry{key: c}
	v.entries = append(v.entries, e)
	if err := v.saveLocked(false); err != nil {
		v.entries = v.entries[:len(v.entries)-1]
		c.Wipe()
		return KeyInfo{}, err
	}
	return infoOf(e), nil
}

// RemoveKey deletes a key and saves; the .bak is refreshed too so the
// deleted secret doesn't linger on disk.
func (v *Vault) RemoveKey(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	i, err := v.findLocked(id)
	if err != nil {
		return err
	}
	e := v.entries[i]
	v.entries = append(v.entries[:i:i], v.entries[i+1:]...)
	if err := v.saveLocked(true); err != nil {
		v.entries = append(v.entries[:i], append([]*entry{e}, v.entries[i:]...)...)
		return err
	}
	e.key.Wipe()
	return nil
}

func (v *Vault) updateLocked(id string, f func(*entry)) error {
	i, err := v.findLocked(id)
	if err != nil {
		return err
	}
	e := v.entries[i]
	oldLabel, oldBacked, oldBackup := e.key.Label, e.backedUp, e.backup
	f(e)
	if err := v.saveLocked(false); err != nil {
		e.key.Label, e.backedUp, e.backup = oldLabel, oldBacked, oldBackup
		return err
	}
	return nil
}

// SetLabel renames a key.
func (v *Vault) SetLabel(id, label string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.updateLocked(id, func(e *entry) { e.key.Label = label })
}

// SetBackedUp records whether the user confirmed a backup of the key.
func (v *Vault) SetBackedUp(id string, backedUp bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.updateLocked(id, func(e *entry) {
		e.backedUp = backedUp
		if !backedUp {
			e.backup = nil
		} else if e.backup == nil {
			e.backup = &BackupInfo{Time: v.now().UTC().Truncate(time.Second), Kind: BackupConfirmed}
		}
	})
}

// RecordBackup marks the key as backed up now, with kind (BackupFile,
// BackupPaper, BackupRestored or BackupConfirmed). tested records a
// successful backup test at the same time.
func (v *Vault) RecordBackup(id, kind string, tested bool) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now().UTC().Truncate(time.Second)
	return v.updateLocked(id, func(e *entry) {
		e.backedUp = true
		b := &BackupInfo{Time: now, Kind: kind}
		if tested {
			b.TestedAt = now
		}
		e.backup = b
	})
}

// RecordBackups is RecordBackup for several keys with a single save (each
// save costs an scrypt run). All keys are updated or none.
func (v *Vault) RecordBackups(ids []string, kind string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	now := v.now().UTC().Truncate(time.Second)
	var es []*entry
	for _, id := range ids {
		i, err := v.findLocked(id)
		if err != nil {
			return err
		}
		es = append(es, v.entries[i])
	}
	type old struct {
		backed bool
		backup *BackupInfo
	}
	prev := make([]old, len(es))
	for i, e := range es {
		prev[i] = old{e.backedUp, e.backup}
		e.backedUp, e.backup = true, &BackupInfo{Time: now, Kind: kind}
	}
	if err := v.saveLocked(false); err != nil {
		for i, e := range es {
			e.backedUp, e.backup = prev[i].backed, prev[i].backup
		}
		return err
	}
	return nil
}

// RecordBackupTest records a successful "Test a backup" for the key (and
// marks it as backed up if it wasn't).
func (v *Vault) RecordBackupTest(id string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	now := v.now().UTC().Truncate(time.Second)
	return v.updateLocked(id, func(e *entry) {
		e.backedUp = true
		if e.backup == nil {
			e.backup = &BackupInfo{Time: now, Kind: BackupFile}
		} else {
			b := *e.backup
			e.backup = &b
		}
		e.backup.TestedAt = now
	})
}

func copyBackup(b *BackupInfo) *BackupInfo {
	if b == nil {
		return nil
	}
	c := *b
	return &c
}

// ChangePassphrase re-encrypts everything under newPass. oldPass must match.
// The .bak is refreshed as well so the old passphrase no longer opens any
// file in the data dir.
func (v *Vault) ChangePassphrase(oldPass, newPass []byte) error {
	if len(newPass) == 0 {
		return ErrPassphraseEmpty
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	if subtle.ConstantTimeCompare(oldPass, v.pass) != 1 {
		return ErrWrongPassphrase
	}
	for _, e := range v.entries {
		if e.problem != "" {
			return fmt.Errorf("%w: %s", ErrKeyUnavailable, e.key.Label)
		}
	}
	prevPass, prevEpoch := v.pass, v.epoch
	v.pass = append([]byte(nil), newPass...)
	v.epoch++
	if err := v.saveLocked(true); err != nil {
		secure.Zero(v.pass)
		v.pass, v.epoch = prevPass, prevEpoch
		return err
	}
	secure.Zero(prevPass)
	return nil
}

// VerifyPassphrase checks pass against the unlocked vault's passphrase in
// constant time, without an scrypt run. Used to confirm secret exports
// (OQ-28) and to refuse a backup passphrase equal to the vault's (E-23).
func (v *Vault) VerifyPassphrase(pass []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return ErrLocked
	}
	if len(pass) == 0 || subtle.ConstantTimeCompare(pass, v.pass) != 1 {
		return ErrWrongPassphrase
	}
	return nil
}

// WorkFactor returns the vault's scrypt logN.
func (v *Vault) WorkFactor() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.wf
}

// Identities returns age identities for every usable key, for decryption.
// ui is used by plugin keys; sshPass returns the lazy passphrase callback for
// a passphrase-protected SSH key (may be nil). Callers must not retain the
// identities after the vault locks.
func (v *Vault) Identities(ui *plugin.ClientUI, sshPass func(KeyInfo) func() ([]byte, error)) ([]NamedIdentity, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.unlocked {
		return nil, ErrLocked
	}
	var out []NamedIdentity
	for _, e := range v.entries {
		if e.problem != "" {
			continue
		}
		info := infoOf(e)
		var pf func() ([]byte, error)
		if e.key.SSHEncrypted && sshPass != nil {
			pf = sshPass(info)
		}
		id, err := e.key.Identity(ui, pf)
		if err != nil {
			continue
		}
		out = append(out, NamedIdentity{Key: info, Identity: id})
	}
	return out, nil
}

// NamedIdentity pairs an identity with its key info.
type NamedIdentity struct {
	Key      KeyInfo
	Identity age.Identity
}
