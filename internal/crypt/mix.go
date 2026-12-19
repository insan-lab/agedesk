package crypt

import (
	"errors"
	"fmt"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/plugin"
	"filippo.io/age/tag"
)

// MaxRecipients is the maximum number of recipient stanzas age accepts.
const MaxRecipients = 1024

// Class is the mixing-rule class of a recipient (D-008).
type Class int

const (
	// ClassUnknown: the labels are only known when the recipient wraps
	// (plugin recipients). age.Encrypt stays the final authority.
	ClassUnknown Class = iota
	// ClassPQ: post-quantum (label "postquantum").
	ClassPQ
	// ClassClassic: not post-quantum (empty label set).
	ClassClassic
	// ClassPassphrase: scrypt, must be the only recipient.
	ClassPassphrase
)

func (c Class) String() string {
	switch c {
	case ClassPQ:
		return "postquantum"
	case ClassClassic:
		return "classic"
	case ClassPassphrase:
		return "passphrase"
	default:
		return "unknown"
	}
}

// Mixing-rule errors, returned by CheckRecipients before age would fail.
var (
	ErrNoRecipients       = errors.New("no recipients selected")
	ErrNilRecipient       = errors.New("invalid (nil) recipient")
	ErrMixedPQClassic     = errors.New("post-quantum and classic keys can't be mixed in one file")
	ErrPassphraseNotAlone = errors.New("a passphrase can't be combined with other recipients or passphrases")
	ErrTooManyRecipients  = fmt.Errorf("a file can be encrypted to at most %d recipients", MaxRecipients)
)

// MixError explains a mixing-rule violation. It wraps one of the sentinel
// errors above, and lists offending recipient indices so the UI can highlight
// them.
type MixError struct {
	Err        error
	PQ         []int // indices of post-quantum recipients
	Classic    []int // indices of classic recipients
	Passphrase []int // indices of passphrase recipients
}

func (e *MixError) Error() string { return e.Err.Error() }
func (e *MixError) Unwrap() error { return e.Err }

// RecipientClass classifies a recipient without running it (plugins are never
// invoked).
func RecipientClass(r age.Recipient) Class {
	switch r := r.(type) {
	case *age.HybridRecipient:
		return ClassPQ
	case *age.X25519Recipient, *agessh.RSARecipient, *agessh.Ed25519Recipient:
		return ClassClassic
	case *tag.Recipient:
		if r.Hybrid() {
			return ClassPQ
		}
		return ClassClassic
	case *age.ScryptRecipient:
		return ClassPassphrase
	case *plugin.Recipient:
		return ClassUnknown
	case age.RecipientWithLabels:
		return ClassUnknown
	case nil:
		return ClassUnknown
	default:
		// A Recipient without WrapWithLabels has the empty label set.
		return ClassClassic
	}
}

// CheckRecipients enforces age's mixing rule up front, with typed errors:
// at least one recipient, at most MaxRecipients, a passphrase must be alone,
// and post-quantum and classic recipients can't be mixed. Recipients of
// unknown class (plugins) pass; age.Encrypt remains the final check.
func CheckRecipients(rs []age.Recipient) error {
	classes := make([]Class, len(rs))
	for i, r := range rs {
		if r == nil {
			return fmt.Errorf("recipient #%d: %w", i, ErrNilRecipient)
		}
		classes[i] = RecipientClass(r)
	}
	return CheckClasses(classes)
}

// CheckClasses applies the mixing rule to precomputed classes (e.g. from the
// recipients package, which knows PQ-labelled plugins by their string).
func CheckClasses(classes []Class) error {
	if len(classes) == 0 {
		return ErrNoRecipients
	}
	if len(classes) > MaxRecipients {
		return ErrTooManyRecipients
	}
	me := &MixError{}
	for i, c := range classes {
		switch c {
		case ClassPQ:
			me.PQ = append(me.PQ, i)
		case ClassClassic:
			me.Classic = append(me.Classic, i)
		case ClassPassphrase:
			me.Passphrase = append(me.Passphrase, i)
		}
	}
	if len(me.Passphrase) > 0 && len(classes) > 1 {
		me.Err = ErrPassphraseNotAlone
		return me
	}
	if len(me.PQ) > 0 && len(me.Classic) > 0 {
		me.Err = ErrMixedPQClassic
		return me
	}
	return nil
}
