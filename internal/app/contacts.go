package app

import (
	"errors"
	"unicode/utf8"

	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// ContactsService manages the address book (Contacts & groups). Everything
// here is public-key data.
type ContactsService struct{ a *App }

// RecipientDTO describes a validated public key.
type RecipientDTO struct {
	Text        string `json:"text"`
	Kind        string `json:"kind"`  // recipients.Kind
	Class       string `json:"class"` // "pq", "classic", "unknown-plugin"
	PQ          bool   `json:"pq"`
	Plugin      string `json:"plugin,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"` // SSH SHA256:…
	Bits        int    `json:"bits,omitempty"`
	Comment     string `json:"comment,omitempty"`
	// Length is the full key length, for "N more characters" (D-026).
	Length int `json:"length"`
}

func recipientDTO(r *recipients.Recipient) RecipientDTO {
	return RecipientDTO{
		Text: r.Text, Kind: string(r.Kind), Class: string(r.Class()), PQ: r.IsPQ(),
		Plugin: r.Plugin, Fingerprint: r.Fingerprint, Bits: r.Bits, Comment: r.Comment,
		Length: utf8.RuneCountInString(r.Text),
	}
}

// ContactDTO is one address-book entry.
type ContactDTO struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Note      string       `json:"note,omitempty"`
	AddedMs   int64        `json:"addedMs"`
	Recipient RecipientDTO `json:"recipient"`
	// Mine is set when the key is one of the user's own keys ("Me").
	Mine bool `json:"mine"`
}

func (s *ContactsService) mine() map[string]bool {
	m := map[string]bool{}
	if rs, err := s.a.vault.MyRecipients(); err == nil {
		for _, r := range rs {
			m[r.Text] = true
		}
	}
	return m
}

func (s *ContactsService) contactDTO(c recipients.Contact, mine map[string]bool) ContactDTO {
	d := contactDTO(c)
	d.Mine = mine[d.Recipient.Text]
	return d
}

func contactDTO(c recipients.Contact) ContactDTO {
	d := ContactDTO{ID: c.ID, Name: c.Name, Note: c.Note, AddedMs: c.Added.UnixMilli()}
	if r, err := c.Parsed(); err == nil {
		d.Recipient = recipientDTO(r)
	} else {
		d.Recipient = RecipientDTO{Text: c.Recipient, Kind: string(c.Kind), Length: len(c.Recipient)}
	}
	return d
}

// GroupDTO is a named recipient list.
type GroupDTO struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []string `json:"members"`
	// Keys is the number of unique keys (D-026: keys, not people).
	Keys int `json:"keys"`
	// Class is "pq", "classic", "unknown-plugin" or "" for an empty group.
	Class string `json:"class"`
}

// AddressBook is the full contacts + groups list.
type AddressBook struct {
	Contacts []ContactDTO `json:"contacts"`
	Groups   []GroupDTO   `json:"groups"`
}

func (s *ContactsService) groupDTO(g recipients.Group) GroupDTO {
	d := GroupDTO{ID: g.ID, Name: g.Name, Members: append([]string{}, g.Members...)}
	if items, err := s.a.contacts.GroupRecipients(g.ID); err == nil {
		rs := make([]*recipients.Recipient, len(items))
		for i, it := range items {
			rs[i] = it.Recipient
		}
		rs = recipients.Dedupe(rs)
		d.Keys = len(rs)
		if len(rs) > 0 {
			d.Class = string(recipients.CheckMix(rs).Class)
		}
	}
	return d
}

// List returns all contacts and groups (sorted by name).
func (s *ContactsService) List() AddressBook {
	cs := s.a.contacts.Contacts()
	gs := s.a.contacts.Groups()
	ab := AddressBook{Contacts: make([]ContactDTO, len(cs)), Groups: make([]GroupDTO, len(gs))}
	mine := s.mine()
	for i, c := range cs {
		ab.Contacts[i] = s.contactDTO(c, mine)
	}
	for i, g := range gs {
		ab.Groups[i] = s.groupDTO(g)
	}
	return ab
}

// RecipientCheck is the live validation result for a pasted key.
type RecipientCheck struct {
	Valid     bool          `json:"valid"`
	Recipient *RecipientDTO `json:"recipient,omitempty"`
	// ExistingName is set if a contact already has this key.
	ExistingName string `json:"existingName,omitempty"`
	// Mine is set if it's one of the user's own keys.
	Mine  bool   `json:"mine"`
	Error *Error `json:"error,omitempty"`
}

// Validate checks a pasted public key (lenient parsing, D-033) without
// saving it. A secret key is reported as "secret-not-public" and never
// echoed back.
func (s *ContactsService) Validate(text string) RecipientCheck {
	r, err := recipients.ParseLenient(text)
	if err != nil {
		return RecipientCheck{Error: ToError(err)}
	}
	d := recipientDTO(r)
	rc := RecipientCheck{Valid: true, Recipient: &d}
	if c, ok := s.a.contacts.FindByRecipient(r.Text); ok {
		rc.ExistingName = c.Name
	}
	if mine, err := s.a.vault.MyRecipients(); err == nil {
		for _, m := range mine {
			if m.Text == r.Text {
				rc.Mine = true
			}
		}
	}
	return rc
}

var (
	errSeveralKeys = errors.New("the file holds more than one public key")
	errNotMine     = errors.New("that public key isn't one of your keys")
)

// ValidateFile reads a public key from a file (e.g. a colleague's .txt or
// id_ed25519.pub) for the Add contact dialog. A file with several keys is
// refused with "several-keys" (params.count): it's a recipients list, which
// Import recipients.txt handles.
func (s *ContactsService) ValidateFile(path string) RecipientCheck {
	data, err := readLimited(path, recipients.FileSizeLimit)
	if err != nil {
		return RecipientCheck{Error: ToError(err)}
	}
	res, err := recipients.ParseFile(data)
	if err != nil {
		if res != nil && len(res.Skipped) > 0 {
			return RecipientCheck{Error: ToError(res.Skipped[0].Reason)}
		}
		return RecipientCheck{Error: ToError(err)}
	}
	if n := len(res.Entries); n > 1 {
		e := ToError(errSeveralKeys)
		e.param("count", n)
		return RecipientCheck{Error: e}
	}
	return s.Validate(res.Entries[0].Recipient.Text)
}

// EnsureMe returns the contact holding one of the user's own public keys,
// creating it as name (e.g. "Me (Work key)") if needed, so "Me" can be a
// group member (include myself). public must be one of the user's keys.
func (s *ContactsService) EnsureMe(public, name string) (ContactDTO, error) {
	r, err := recipients.ParseLenient(public)
	if err != nil {
		return ContactDTO{}, wrap(err)
	}
	mine := s.mine()
	if !mine[r.Text] {
		return ContactDTO{}, wrap(errNotMine)
	}
	if c, ok := s.a.contacts.FindByRecipient(r.Text); ok {
		return s.contactDTO(c, mine), nil
	}
	n, err := cleanLabel(name)
	if err != nil {
		return ContactDTO{}, wrap(err)
	}
	c, err := s.a.contacts.AddContact(n, r.Text, "")
	if err != nil {
		return ContactDTO{}, wrap(err)
	}
	return s.contactDTO(c, mine), nil
}

// Add saves a new contact.
func (s *ContactsService) Add(name, key, note string) (ContactDTO, error) {
	n, err := cleanLabel(name)
	if err != nil {
		return ContactDTO{}, wrap(err)
	}
	c, err := s.a.contacts.AddContact(n, key, note)
	if err != nil {
		return ContactDTO{}, wrap(err)
	}
	return s.contactDTO(c, s.mine()), nil
}

// Update renames a contact / changes its note.
func (s *ContactsService) Update(id, name, note string) error {
	n, err := cleanLabel(name)
	if err != nil {
		return wrap(err)
	}
	return wrap(s.a.contacts.UpdateContact(id, n, note))
}

// Remove deletes a contact (and removes it from every group).
func (s *ContactsService) Remove(id string) error { return wrap(s.a.contacts.RemoveContact(id)) }

// SkippedDTO is a recipients-file line that wasn't imported.
type SkippedDTO struct {
	Line int    `json:"line"`
	Kind string `json:"kind"` // error kind, e.g. "ssh-unsupported", "duplicate"
	Type string `json:"type,omitempty"`
}

// FileImport is the per-line result of a recipients.txt import.
type FileImport struct {
	Added      []ContactDTO `json:"added"`
	Duplicates []string     `json:"duplicates"` // names of existing contacts
	Skipped    []SkippedDTO `json:"skipped"`
	Group      *GroupDTO    `json:"group,omitempty"`
	GroupError *Error       `json:"groupError,omitempty"`
}

// ImportFile imports a recipients file (age -R format). namePrefix names
// unlabeled keys ("<prefix> <line>"); if groupName isn't empty, a group
// with every key of the file (new and existing contacts) is created.
func (s *ContactsService) ImportFile(path, namePrefix, groupName string) (FileImport, error) {
	data, err := readLimited(path, recipients.FileSizeLimit)
	if err != nil {
		return FileImport{}, wrap(err)
	}
	res, err := recipients.ParseFile(data)
	if err != nil && !(errors.Is(err, recipients.ErrNoRecipients) && res != nil) {
		return FileImport{}, wrap(err)
	}
	out := FileImport{Added: []ContactDTO{}, Duplicates: []string{}, Skipped: []SkippedDTO{}}
	for _, sk := range res.Skipped {
		kind := ToError(sk.Reason).Kind
		if errors.Is(sk.Reason, recipients.ErrDuplicate) {
			kind = "duplicate"
		}
		out.Skipped = append(out.Skipped, SkippedDTO{Line: sk.Line, Kind: kind, Type: sk.Type})
	}
	if err != nil { // nothing usable
		return out, wrap(err)
	}
	added, dups, err := s.a.contacts.ImportFile(res, namePrefix)
	if err != nil {
		return out, wrap(err)
	}
	var members []string
	for _, c := range added {
		out.Added = append(out.Added, contactDTO(c))
		members = append(members, c.ID)
	}
	for _, e := range dups {
		if c, ok := s.a.contacts.FindByRecipient(e.Recipient.Text); ok {
			out.Duplicates = append(out.Duplicates, c.Name)
			members = append(members, c.ID)
		}
	}
	if groupName != "" {
		g, gerr := s.addGroup(groupName, members)
		if gerr != nil {
			out.GroupError = ToError(gerr)
		} else {
			out.Group = &g
		}
	}
	return out, nil
}

func (s *ContactsService) addGroup(name string, members []string) (GroupDTO, error) {
	n, err := cleanLabel(name)
	if err != nil {
		return GroupDTO{}, err
	}
	g, err := s.a.contacts.AddGroup(n, members)
	if err != nil {
		return GroupDTO{}, err
	}
	return s.groupDTO(g), nil
}

// AddGroup creates a group (mixed PQ/classic membership is refused, OQ-09).
func (s *ContactsService) AddGroup(name string, members []string) (GroupDTO, error) {
	g, err := s.addGroup(name, members)
	return g, wrap(err)
}

// UpdateGroup renames a group and replaces its members.
func (s *ContactsService) UpdateGroup(id, name string, members []string) error {
	n, err := cleanLabel(name)
	if err != nil {
		return wrap(err)
	}
	return wrap(s.a.contacts.UpdateGroup(id, n, members))
}

// RemoveGroup deletes a group (its contacts stay).
func (s *ContactsService) RemoveGroup(id string) error { return wrap(s.a.contacts.RemoveGroup(id)) }

// CanAddToGroup returns nil if the contact may join the group, else the
// mixing-rule error (for disabling picker items with an explanation).
func (s *ContactsService) CanAddToGroup(groupID, contactID string) error {
	return wrap(s.a.contacts.CanAddToGroup(groupID, contactID))
}

// ExportGroup writes the group as a standard recipients file (age -R).
func (s *ContactsService) ExportGroup(id, path string, overwrite bool) error {
	data, err := s.a.contacts.ExportGroup(id)
	if err != nil {
		return wrap(err)
	}
	return wrap(secure.WriteFileAtomic(path, data, false, overwrite))
}

// GroupCommaList returns the group's keys as a comma-separated list for
// SOPS (--age, .sops.yaml; E-16, OQ-35).
func (s *ContactsService) GroupCommaList(id string) (string, error) {
	items, err := s.a.contacts.GroupRecipients(id)
	if err != nil {
		return "", wrap(err)
	}
	rs := make([]*recipients.Recipient, len(items))
	for i, it := range items {
		rs[i] = it.Recipient
	}
	return recipients.CommaList(rs), nil
}

// Me returns the user's own public keys ("Me" pseudo-contact / include
// myself). Works while the vault is locked (public index).
func (s *ContactsService) Me() ([]RecipientDTO, error) {
	rs, err := s.a.vault.MyRecipients()
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]RecipientDTO, len(rs))
	for i, r := range rs {
		out[i] = recipientDTO(r)
	}
	return out, nil
}

// MixDTO explains how a set of keys relates to the mixing rule.
type MixDTO struct {
	Class string `json:"class"`
	// PQ / Classic / Unknown are indexes into the input.
	PQ      []int  `json:"pq"`
	Classic []int  `json:"classic"`
	Unknown []int  `json:"unknown"`
	Error   *Error `json:"error,omitempty"`
}

// CheckMix applies the mixing rule to public keys (D-008), for blocking a
// selection up front with a plain explanation.
func (s *ContactsService) CheckMix(keys []string) MixDTO {
	rs := make([]*recipients.Recipient, 0, len(keys))
	for _, k := range keys {
		r, err := recipients.ParseLenient(k)
		if err != nil {
			return MixDTO{Error: ToError(err), PQ: []int{}, Classic: []int{}, Unknown: []int{}}
		}
		rs = append(rs, r)
	}
	m := recipients.CheckMix(rs)
	d := MixDTO{Class: string(m.Class), PQ: ints(m.PQ), Classic: ints(m.Classic), Unknown: ints(m.Unknown)}
	if m.Err != nil {
		d.Error = ToError(m.Err)
	}
	return d
}

func ints(s []int) []int {
	if s == nil {
		return []int{}
	}
	return s
}
