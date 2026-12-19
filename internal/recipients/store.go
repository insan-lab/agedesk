package recipients

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rafidalhaque/agedesk/internal/secure"
)

// StoreFileName is the contacts/groups file inside the AgeDesk data dir.
const StoreFileName = "contacts.json"

// Store errors.
var (
	ErrDuplicateContact = errors.New("recipients: a contact with this key already exists")
	ErrContactNotFound  = errors.New("recipients: contact not found")
	ErrGroupNotFound    = errors.New("recipients: group not found")
	ErrDuplicateGroup   = errors.New("recipients: a group with this name already exists")
	ErrEmptyName        = errors.New("recipients: name can't be empty")
	ErrStoreCorrupt     = errors.New("recipients: contacts file is damaged")
)

// Contact is a named public key in the address book.
type Contact struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Recipient string    `json:"recipient"`
	Kind      Kind      `json:"kind"`
	Added     time.Time `json:"added"`
	Note      string    `json:"note,omitempty"`
}

// Parsed returns the validated recipient of c.
func (c Contact) Parsed() (*Recipient, error) { return Parse(c.Recipient) }

// Group is a named list of contacts.
type Group struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"` // contact IDs
}

type storeFile struct {
	Version  int       `json:"version"`
	Contacts []Contact `json:"contacts"`
	Groups   []Group   `json:"groups"`
}

// Store is the Contacts + Groups address book. Public keys are not secret,
// but the file reveals who the user exchanges files with, so it is written
// atomically with owner-only permissions (D-0xx M2). Store is safe for
// concurrent use.
type Store struct {
	mu   sync.Mutex
	path string
	data storeFile
	now  func() time.Time
}

// StorePath returns the default store path inside dataDir.
func StorePath(dataDir string) string { return filepath.Join(dataDir, StoreFileName) }

// LoadStore opens the store at path; a missing file gives an empty store.
func LoadStore(path string) (*Store, error) {
	s := &Store{path: path, data: storeFile{Version: 1}, now: time.Now}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrStoreCorrupt, err)
	}
	if s.data.Version != 1 {
		return nil, fmt.Errorf("%w: unsupported version %d", ErrStoreCorrupt, s.data.Version)
	}
	for _, c := range s.data.Contacts {
		if _, err := Parse(c.Recipient); err != nil {
			return nil, fmt.Errorf("%w: contact %q has an invalid key", ErrStoreCorrupt, c.Name)
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(&s.data, "", "  ")
	if err != nil {
		return err
	}
	return secure.WriteFileAtomic(s.path, append(b, '\n'), true, true)
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// Contacts returns a copy of all contacts sorted by name.
func (s *Store) Contacts() []Contact {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Contact(nil), s.data.Contacts...)
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Contact returns the contact with the given ID.
func (s *Store) Contact(id string) (Contact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.contactIdx(id); i >= 0 {
		return s.data.Contacts[i], nil
	}
	return Contact{}, ErrContactNotFound
}

func (s *Store) contactIdx(id string) int {
	for i, c := range s.data.Contacts {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// FindByRecipient returns the contact whose key equals text (canonical form).
func (s *Store) FindByRecipient(text string) (Contact, bool) {
	r, err := ParseLenient(text)
	if err != nil {
		return Contact{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.data.Contacts {
		if c.Recipient == r.Text {
			return c, true
		}
	}
	return Contact{}, false
}

// AddContact validates key (leniently) and saves a new contact.
func (s *Store) AddContact(name, key, note string) (Contact, error) {
	name = sanitizeComment(name)
	if name == "" {
		return Contact{}, ErrEmptyName
	}
	r, err := ParseLenient(key)
	if err != nil {
		return Contact{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.data.Contacts {
		if c.Recipient == r.Text {
			return Contact{}, fmt.Errorf("%w (%s)", ErrDuplicateContact, c.Name)
		}
	}
	c := Contact{ID: newID(), Name: name, Recipient: r.Text, Kind: r.Kind, Added: s.now().UTC().Truncate(time.Second), Note: note}
	s.data.Contacts = append(s.data.Contacts, c)
	if err := s.saveLocked(); err != nil {
		s.data.Contacts = s.data.Contacts[:len(s.data.Contacts)-1]
		return Contact{}, err
	}
	return c, nil
}

// UpdateContact renames a contact and/or changes its note.
func (s *Store) UpdateContact(id, name, note string) error {
	name = sanitizeComment(name)
	if name == "" {
		return ErrEmptyName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.contactIdx(id)
	if i < 0 {
		return ErrContactNotFound
	}
	old := s.data.Contacts[i]
	s.data.Contacts[i].Name, s.data.Contacts[i].Note = name, note
	if err := s.saveLocked(); err != nil {
		s.data.Contacts[i] = old
		return err
	}
	return nil
}

// RemoveContact deletes a contact and removes it from every group.
func (s *Store) RemoveContact(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.contactIdx(id)
	if i < 0 {
		return ErrContactNotFound
	}
	backup := s.snapshot()
	s.data.Contacts = append(s.data.Contacts[:i:i], s.data.Contacts[i+1:]...)
	for gi := range s.data.Groups {
		s.data.Groups[gi].Members = removeString(s.data.Groups[gi].Members, id)
	}
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return err
	}
	return nil
}

// ImportFile adds every entry of a parsed recipients file as a contact.
// Entries whose key already exists are returned in dups. Names default to
// the label, else "<prefix> <line>".
func (s *Store) ImportFile(res *FileResult, prefix string) (added []Contact, dups []Entry, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	backup := s.snapshot()
	existing := map[string]bool{}
	for _, c := range s.data.Contacts {
		existing[c.Recipient] = true
	}
	for _, e := range res.Entries {
		if existing[e.Recipient.Text] {
			dups = append(dups, e)
			continue
		}
		existing[e.Recipient.Text] = true
		name := sanitizeComment(e.Label)
		if name == "" {
			name = fmt.Sprintf("%s %d", prefix, e.Line)
		}
		c := Contact{ID: newID(), Name: name, Recipient: e.Recipient.Text, Kind: e.Recipient.Kind, Added: s.now().UTC().Truncate(time.Second)}
		s.data.Contacts = append(s.data.Contacts, c)
		added = append(added, c)
	}
	if len(added) == 0 {
		return nil, dups, nil
	}
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return nil, nil, err
	}
	return added, dups, nil
}

func (s *Store) snapshot() storeFile {
	c := storeFile{Version: s.data.Version, Contacts: append([]Contact(nil), s.data.Contacts...)}
	for _, g := range s.data.Groups {
		g.Members = append([]string(nil), g.Members...)
		c.Groups = append(c.Groups, g)
	}
	return c
}

func removeString(xs []string, x string) []string {
	out := xs[:0:0]
	for _, v := range xs {
		if v != x {
			out = append(out, v)
		}
	}
	return out
}

// Groups returns a copy of all groups sorted by name.
func (s *Store) Groups() []Group {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.snapshot().Groups
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *Store) groupIdx(id string) int {
	for i, g := range s.data.Groups {
		if g.ID == id {
			return i
		}
	}
	return -1
}

// membersLocked resolves contact IDs to recipients (de-duplicated).
func (s *Store) membersLocked(ids []string) ([]string, []*Recipient, error) {
	var outIDs []string
	var rs []*Recipient
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		i := s.contactIdx(id)
		if i < 0 {
			return nil, nil, fmt.Errorf("%w: %s", ErrContactNotFound, id)
		}
		r, err := Parse(s.data.Contacts[i].Recipient)
		if err != nil {
			return nil, nil, err
		}
		outIDs = append(outIDs, id)
		rs = append(rs, r)
	}
	return outIDs, rs, nil
}

// AddGroup creates a group. Mixed PQ/classic membership is refused (OQ-09).
func (s *Store) AddGroup(name string, members []string) (Group, error) {
	name = sanitizeComment(name)
	if name == "" {
		return Group{}, ErrEmptyName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.data.Groups {
		if strings.EqualFold(g.Name, name) {
			return Group{}, ErrDuplicateGroup
		}
	}
	ids, rs, err := s.membersLocked(members)
	if err != nil {
		return Group{}, err
	}
	if err := ValidateGroup(rs); err != nil {
		return Group{}, err
	}
	g := Group{ID: newID(), Name: name, Members: ids}
	if g.Members == nil {
		g.Members = []string{}
	}
	s.data.Groups = append(s.data.Groups, g)
	if err := s.saveLocked(); err != nil {
		s.data.Groups = s.data.Groups[:len(s.data.Groups)-1]
		return Group{}, err
	}
	return g, nil
}

// UpdateGroup renames a group and replaces its members (validated).
func (s *Store) UpdateGroup(id, name string, members []string) error {
	name = sanitizeComment(name)
	if name == "" {
		return ErrEmptyName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	gi := s.groupIdx(id)
	if gi < 0 {
		return ErrGroupNotFound
	}
	for _, g := range s.data.Groups {
		if g.ID != id && strings.EqualFold(g.Name, name) {
			return ErrDuplicateGroup
		}
	}
	ids, rs, err := s.membersLocked(members)
	if err != nil {
		return err
	}
	if err := ValidateGroup(rs); err != nil {
		return err
	}
	backup := s.snapshot()
	s.data.Groups[gi].Name = name
	s.data.Groups[gi].Members = append([]string{}, ids...)
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return err
	}
	return nil
}

// CanAddToGroup reports whether contactID could join group id without
// breaking the mixing rule (for disabling items in a picker).
func (s *Store) CanAddToGroup(id, contactID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gi := s.groupIdx(id)
	if gi < 0 {
		return ErrGroupNotFound
	}
	_, rs, err := s.membersLocked(append(append([]string(nil), s.data.Groups[gi].Members...), contactID))
	if err != nil {
		return err
	}
	return ValidateGroup(rs)
}

// RemoveGroup deletes a group (its contacts are kept).
func (s *Store) RemoveGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gi := s.groupIdx(id)
	if gi < 0 {
		return ErrGroupNotFound
	}
	backup := s.snapshot()
	s.data.Groups = append(s.data.Groups[:gi:gi], s.data.Groups[gi+1:]...)
	if err := s.saveLocked(); err != nil {
		s.data = backup
		return err
	}
	return nil
}

// GroupRecipients returns the group's recipients with their contact names.
func (s *Store) GroupRecipients(id string) ([]Labeled, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, out, err := s.groupRecipientsLocked(id)
	return out, err
}

func (s *Store) groupRecipientsLocked(id string) (string, []Labeled, error) {
	gi := s.groupIdx(id)
	if gi < 0 {
		return "", nil, ErrGroupNotFound
	}
	var out []Labeled
	for _, cid := range s.data.Groups[gi].Members {
		i := s.contactIdx(cid)
		if i < 0 {
			continue
		}
		r, err := Parse(s.data.Contacts[i].Recipient)
		if err != nil {
			return "", nil, err
		}
		out = append(out, Labeled{Label: s.data.Contacts[i].Name, Recipient: r})
	}
	return s.data.Groups[gi].Name, out, nil
}

// ExportGroup renders the group as a standard recipients file (age -R).
func (s *Store) ExportGroup(id string) ([]byte, error) {
	s.mu.Lock()
	name, items, err := s.groupRecipientsLocked(id)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return FormatFile("Recipients for group: "+name+"\nUse with: age -R <this file>", items), nil
}
