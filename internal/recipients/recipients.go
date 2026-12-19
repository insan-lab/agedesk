// Package recipients parses, validates and classifies age recipients (public
// keys), reads and writes recipients files, enforces the PQ/classic mixing
// rule up front (D-008, OQ-09) and stores Contacts and Groups.
//
// Parsing follows cmd/age/parse.go @ v1.4.0 (BSD-3-Clause, The age Authors)
// as required by D-014. Error messages never echo key material.
package recipients

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/plugin"
	"filippo.io/age/tag"
	"golang.org/x/crypto/cryptobyte"
	"golang.org/x/crypto/ssh"
)

// Kind is the concrete recipient type.
type Kind string

const (
	KindPQ         Kind = "pq"          // age1pq1… (ML-KEM-768 + X25519)
	KindX25519     Kind = "x25519"      // age1… (classic)
	KindSSHEd25519 Kind = "ssh-ed25519" // ssh-ed25519 AAAA…
	KindSSHRSA     Kind = "ssh-rsa"     // ssh-rsa AAAA… (≥ 2048 bits)
	KindTag        Kind = "tag"         // age1tag1… (P-256, hardware, classic)
	KindTagPQ      Kind = "tagpq"       // age1tagpq1… (ML-KEM-768 + P-256, hardware, PQ)
	KindPlugin     Kind = "plugin"      // age1<name>1…
	KindPassphrase Kind = "passphrase"  // pseudo-recipient for scrypt
)

// Class is the mixing-rule class of a recipient (D-008).
type Class string

const (
	ClassPQ            Class = "pq"
	ClassClassic       Class = "classic"
	ClassPassphrase    Class = "passphrase"
	ClassUnknownPlugin Class = "unknown-plugin"
)

// Sentinel errors. Wrapped errors keep these reachable via errors.Is.
var (
	ErrEmpty                = errors.New("recipients: empty recipient")
	ErrUnknownType          = errors.New("recipients: unknown recipient type")
	ErrMalformed            = errors.New("recipients: malformed recipient")
	ErrUnsupportedSSHKey    = errors.New("recipients: unsupported SSH key type")
	ErrIdentityNotRecipient = errors.New("recipients: this is a secret key, not a public key")
	ErrGitHubRemoved        = errors.New(`recipients: "github:" recipients were removed from the design`)
	ErrFileTooLarge         = errors.New("recipients: recipients file is too long")
	ErrLineTooLong          = errors.New("recipients: line is too long")
	ErrNotUTF8              = errors.New("recipients: recipients file is not valid UTF-8")
	ErrNoRecipients         = errors.New("recipients: no recipients found")
	ErrMixedPQClassic       = errors.New("recipients: can't mix post-quantum and classic recipients")
	ErrPassphraseNotAlone   = errors.New("recipients: a passphrase can't be combined with other recipients")
	ErrTooManyRecipients    = errors.New("recipients: a file can be locked for at most 1024 keys")
	ErrNoCompatibleOwnKey   = errors.New("recipients: none of your keys can be mixed with these recipients")
)

// UnsupportedSSHKeyError reports a well-formed SSH public key that age can't
// use (ECDSA, sk-*, RSA < 2048 bits).
type UnsupportedSSHKeyError struct{ Type string }

func (e *UnsupportedSSHKeyError) Error() string {
	return fmt.Sprintf("recipients: unsupported SSH key type %q", e.Type)
}
func (e *UnsupportedSSHKeyError) Is(target error) bool { return target == ErrUnsupportedSSHKey }

// MaxRecipients is age's stanza limit (v1.4.0).
const MaxRecipients = 1024

// Recipient is a validated public key.
type Recipient struct {
	// Text is the canonical encoding (what age -r accepts). For SSH keys it
	// is the authorized_keys line without the comment.
	Text string
	Kind Kind
	// Plugin is the plugin name for KindPlugin.
	Plugin string
	// Comment is the SSH key comment, if any (useful as a suggested label).
	Comment string
	// Fingerprint is the OpenSSH SHA256 fingerprint for SSH keys.
	Fingerprint string
	// Bits is the RSA modulus size for ssh-rsa.
	Bits int
}

// Passphrase returns the pseudo-recipient representing scrypt encryption.
// It is only used for classification/mixing checks.
func Passphrase() *Recipient { return &Recipient{Kind: KindPassphrase} }

// knownClassicPlugins lists plugins whose recipients are known to carry no
// "postquantum" label (OQ-26: piv-p256 / tpm-ecc based). Anything else is
// classified ClassUnknownPlugin; age.Encrypt remains the final authority.
var knownClassicPlugins = map[string]bool{
	"yubikey": true,
	"se":      true,
	"tpm":     true,
}

// Class returns the mixing-rule class (D-008).
func (r *Recipient) Class() Class {
	switch r.Kind {
	case KindPQ, KindTagPQ:
		return ClassPQ
	case KindX25519, KindSSHEd25519, KindSSHRSA, KindTag:
		return ClassClassic
	case KindPassphrase:
		return ClassPassphrase
	case KindPlugin:
		if knownClassicPlugins[r.Plugin] {
			return ClassClassic
		}
		return ClassUnknownPlugin
	}
	return ClassUnknownPlugin
}

// IsPQ reports whether the recipient is known to be post-quantum.
func (r *Recipient) IsPQ() bool { return r.Class() == ClassPQ }

// Parse parses a recipient strictly, with the cmd/age dispatch order
// (D-014): age1tag1/age1tagpq1 → age1pq1 → plugin age1<name>1… → age1 → ssh-.
func Parse(s string) (*Recipient, error) {
	if s == "" {
		return nil, ErrEmpty
	}
	switch {
	case strings.HasPrefix(s, "age1tag1") || strings.HasPrefix(s, "age1tagpq1"):
		//lint:ignore SA1019 intentional, parses both kinds
		t, err := tag.ParseRecipient(s)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid hardware (tag) key", ErrMalformed)
		}
		k := KindTag
		if t.Hybrid() {
			k = KindTagPQ
		}
		return &Recipient{Text: t.String(), Kind: k}, nil
	case strings.HasPrefix(s, "age1pq1"):
		r, err := age.ParseHybridRecipient(s)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid post-quantum key", ErrMalformed)
		}
		return &Recipient{Text: r.String(), Kind: KindPQ}, nil
	case strings.HasPrefix(s, "age1") && strings.Count(s, "1") > 1:
		name, _, err := plugin.ParseRecipient(s)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid plugin key", ErrMalformed)
		}
		return &Recipient{Text: s, Kind: KindPlugin, Plugin: name}, nil
	case strings.HasPrefix(s, "age1"):
		//lint:ignore SA1019 intentional
		r, err := age.ParseX25519Recipient(s)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid age key", ErrMalformed)
		}
		return &Recipient{Text: r.String(), Kind: KindX25519}, nil
	case strings.HasPrefix(s, "ssh-") || strings.HasPrefix(s, "ecdsa-") || strings.HasPrefix(s, "sk-"):
		return parseSSH(s)
	case strings.HasPrefix(s, "github:"):
		return nil, ErrGitHubRemoved
	case strings.HasPrefix(strings.ToUpper(s), "AGE-"):
		return nil, ErrIdentityNotRecipient
	}
	return nil, ErrUnknownType
}

func parseSSH(s string) (*Recipient, error) {
	if t, unsupported := unsupportedSSHKey(s); unsupported {
		return nil, &UnsupportedSSHKeyError{Type: t}
	}
	//lint:ignore SA1019 intentional
	ar, err := agessh.ParseRecipient(s)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid SSH public key", ErrMalformed)
	}
	pk, comment, _, _, err := ssh.ParseAuthorizedKey([]byte(s))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid SSH public key", ErrMalformed)
	}
	r := &Recipient{Comment: comment, Fingerprint: ssh.FingerprintSHA256(pk)}
	switch v := ar.(type) {
	case *agessh.Ed25519Recipient:
		r.Kind, r.Text = KindSSHEd25519, v.String()
	case *agessh.RSARecipient:
		r.Kind, r.Text = KindSSHRSA, v.String()
		if ck, ok := pk.(ssh.CryptoPublicKey); ok {
			if rk, ok := ck.CryptoPublicKey().(*rsa.PublicKey); ok {
				r.Bits = rk.N.BitLen()
			}
		}
	default:
		return nil, &UnsupportedSSHKeyError{Type: pk.Type()}
	}
	return r, nil
}

// unsupportedSSHKey is copied from cmd/age/parse.go @ v1.4.0 (BSD-3-Clause).
func unsupportedSSHKey(s string) (string, bool) {
	fields := strings.Split(s, " ")
	if len(fields) < 2 {
		return "", false
	}
	key, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return "", false
	}
	k := cryptobyte.String(key)
	var typeLen uint32
	var typeBytes []byte
	if !k.ReadUint32(&typeLen) || !k.ReadBytes(&typeBytes, int(typeLen)) {
		return "", false
	}
	if t := fields[0]; t == string(typeBytes) {
		switch t {
		case "ssh-ed25519":
			return "", false
		case "ssh-rsa":
			out, _, _, _, err := ssh.ParseAuthorizedKey([]byte(s))
			if err != nil {
				return "", false
			}
			cryptoKey, ok := out.(ssh.CryptoPublicKey)
			if !ok {
				return "", false
			}
			rsaKey, ok := cryptoKey.CryptoPublicKey().(*rsa.PublicKey)
			if !ok {
				return "", false
			}
			return t, rsaKey.N.BitLen() < 2048
		default:
			return t, true
		}
	}
	return "", false
}

// ParseLenient accepts the quirks people paste in (D-014): a leading UTF-8
// BOM, surrounding whitespace / CRLF, an all-uppercase Bech32 key, and a
// trailing "# comment" after an age key. The returned Text is canonical.
func ParseLenient(s string) (*Recipient, error) {
	s = strings.TrimPrefix(s, "\uFEFF")
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "ssh-") && !strings.HasPrefix(s, "ecdsa-") && !strings.HasPrefix(s, "sk-") {
		if i := strings.IndexAny(s, " \t"); i >= 0 {
			rest := strings.TrimSpace(s[i:])
			if strings.HasPrefix(rest, "#") {
				s = s[:i]
			}
		}
		// Bech32 is case-insensitive by spec but age rejects uppercase.
		if strings.HasPrefix(s, "AGE1") && s == strings.ToUpper(s) {
			s = strings.ToLower(s)
		}
	} else {
		// Collapse runs of whitespace between authorized_keys fields.
		s = strings.Join(strings.Fields(s), " ")
	}
	return Parse(s)
}

// AgeRecipient returns the age.Recipient for encryption. ui is used by
// plugin recipients (must be non-nil for KindPlugin).
func (r *Recipient) AgeRecipient(ui *plugin.ClientUI) (age.Recipient, error) {
	switch r.Kind {
	case KindTag, KindTagPQ:
		//lint:ignore SA1019 intentional
		return tag.ParseRecipient(r.Text)
	case KindPQ:
		return age.ParseHybridRecipient(r.Text)
	case KindPlugin:
		if ui == nil {
			ui = &plugin.ClientUI{}
		}
		return plugin.NewRecipient(r.Text, ui)
	case KindX25519:
		//lint:ignore SA1019 intentional
		return age.ParseX25519Recipient(r.Text)
	case KindSSHEd25519, KindSSHRSA:
		//lint:ignore SA1019 intentional
		return agessh.ParseRecipient(r.Text)
	case KindPassphrase:
		return nil, fmt.Errorf("%w: use the passphrase flow", ErrUnknownType)
	}
	return nil, ErrUnknownType
}

// Dedupe removes recipients with the same canonical Text, keeping order.
func Dedupe(rs []*Recipient) []*Recipient {
	seen := make(map[string]bool, len(rs))
	out := make([]*Recipient, 0, len(rs))
	for _, r := range rs {
		key := string(r.Kind) + "\x00" + r.Text
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	return out
}
