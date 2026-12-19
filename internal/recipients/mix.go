package recipients

// MixReport describes how a set of recipients relates to the mixing rule.
type MixReport struct {
	// Class is the overall class: ClassPQ or ClassClassic when all known
	// recipients agree, ClassPassphrase for a lone passphrase, or
	// ClassUnknownPlugin when only unknown plugins are present.
	Class Class
	// PQ, Classic, Passphrase and Unknown hold indexes into the input.
	PQ, Classic, Passphrase, Unknown []int
	// Err is nil, ErrMixedPQClassic, ErrPassphraseNotAlone,
	// ErrTooManyRecipients or ErrNoRecipients.
	Err error
}

// CheckMix classifies rs and reports whether age would accept them together
// (D-008). Unknown plugins never cause an error here because only the plugin
// knows its labels; age.Encrypt stays the final authority. The UI should warn
// about them (Unknown is non-empty).
func CheckMix(rs []*Recipient) MixReport {
	var m MixReport
	for i, r := range rs {
		switch r.Class() {
		case ClassPQ:
			m.PQ = append(m.PQ, i)
		case ClassClassic:
			m.Classic = append(m.Classic, i)
		case ClassPassphrase:
			m.Passphrase = append(m.Passphrase, i)
		default:
			m.Unknown = append(m.Unknown, i)
		}
	}
	switch {
	case len(rs) == 0:
		m.Err = ErrNoRecipients
	case len(m.Passphrase) > 0:
		m.Class = ClassPassphrase
		if len(rs) > 1 {
			m.Err = ErrPassphraseNotAlone
		}
	case len(m.PQ) > 0 && len(m.Classic) > 0:
		m.Err = ErrMixedPQClassic
	case len(m.PQ) > 0:
		m.Class = ClassPQ
	case len(m.Classic) > 0:
		m.Class = ClassClassic
	default:
		m.Class = ClassUnknownPlugin
	}
	if m.Err == nil && len(Dedupe(rs)) > MaxRecipients {
		m.Err = ErrTooManyRecipients
	}
	return m
}

// ValidateGroup checks that a group's members may be saved together
// (OQ-09: block mixed PQ/classic groups). Passphrases can't be group members.
// An empty group is allowed.
func ValidateGroup(rs []*Recipient) error {
	if len(rs) == 0 {
		return nil
	}
	m := CheckMix(rs)
	if len(m.Passphrase) > 0 {
		return ErrPassphraseNotAlone
	}
	return m.Err
}

// IncludeMyself adds one of the user's own keys to selection so the user can
// decrypt the result. mine is in preference order (e.g. PQ first, retired keys
// excluded by the caller). It picks the first own key whose class is
// compatible with the selection; if mine already contains a key that is in
// the selection, nothing is added. It returns the new list and the key added
// (nil if none was needed).
func IncludeMyself(selection, mine []*Recipient) ([]*Recipient, *Recipient, error) {
	m := CheckMix(selection)
	if len(m.Passphrase) > 0 {
		return selection, nil, ErrPassphraseNotAlone
	}
	if m.Err != nil && m.Err != ErrNoRecipients {
		return selection, nil, m.Err
	}
	in := make(map[string]bool, len(selection))
	for _, r := range selection {
		in[r.Text] = true
	}
	for _, r := range mine {
		if in[r.Text] {
			return Dedupe(selection), nil, nil
		}
	}
	want := m.Class
	pick := func(c Class) *Recipient {
		for _, r := range mine {
			if r.Class() == c {
				return r
			}
		}
		return nil
	}
	var chosen *Recipient
	switch want {
	case ClassPQ, ClassClassic:
		chosen = pick(want)
	default: // empty selection or only unknown plugins: prefer PQ
		if chosen = pick(ClassPQ); chosen == nil {
			chosen = pick(ClassClassic)
		}
	}
	if chosen == nil {
		return selection, nil, ErrNoCompatibleOwnKey
	}
	out := append(append([]*Recipient(nil), selection...), chosen)
	return Dedupe(out), chosen, nil
}
