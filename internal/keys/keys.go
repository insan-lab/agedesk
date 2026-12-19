// Package keys generates, parses, describes and exports age identities
// (secret keys): PQ hybrid, X25519, SSH ed25519/RSA (incl. passphrase
// protected) and plugin identities.
//
// Secret material is kept in []byte and wiped by Key.Wipe on a best-effort
// basis. The age library itself takes strings, so copies made inside the
// library can't be zeroed (documented limitation).
package keys

import (
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/plugin"
	"golang.org/x/crypto/ssh"

	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// Type is the identity type.
type Type string

const (
	TypePQ         Type = "pq"          // AGE-SECRET-KEY-PQ-1…
	TypeX25519     Type = "x25519"      // AGE-SECRET-KEY-1…
	TypeSSHEd25519 Type = "ssh-ed25519" // SSH private key (PEM)
	TypeSSHRSA     Type = "ssh-rsa"     // SSH private key (PEM)
	TypePlugin     Type = "plugin"      // AGE-PLUGIN-NAME-1…
)

// IsSSH reports whether t is an SSH key type.
func (t Type) IsSSH() bool { return t == TypeSSHEd25519 || t == TypeSSHRSA }

// Errors. All are errors.Is-able; messages never contain key material.
var (
	ErrUnknownIdentity       = errors.New("keys: unknown identity type")
	ErrMalformedIdentity     = errors.New("keys: malformed secret key")
	ErrRecipientNotIdentity  = errors.New("keys: this is a public key, not a secret key")
	ErrNoIdentities          = errors.New("keys: no keys found")
	ErrTooLarge              = errors.New("keys: key file is too large")
	ErrNotUTF8               = errors.New("keys: key file is not valid UTF-8")
	ErrWrongPassphrase       = errors.New("keys: wrong passphrase")
	ErrNotPassphraseFile     = errors.New("keys: file is encrypted with age but not with a passphrase")
	ErrWorkFactorTooLarge    = errors.New("keys: file needs too much computing power to open (scrypt work factor above 22)")
	ErrCorruptFile           = errors.New("keys: encrypted key file is damaged")
	ErrSSHUnsupported        = errors.New("keys: unsupported SSH key type (only ed25519 and RSA ≥ 2048 bits)")
	ErrSSHMalformed          = errors.New("keys: malformed SSH private key")
	ErrSSHNeedsPublicKey     = errors.New("keys: passphrase-protected SSH key needs its .pub file (or its passphrase)")
	ErrSSHPublicKeyMismatch  = errors.New("keys: the .pub file doesn't belong to this SSH key")
	ErrSSHPassphraseRequired = errors.New("keys: this SSH key needs its passphrase")
	ErrPassphraseEmpty       = errors.New("keys: passphrase can't be empty")
	ErrBackupMixedSSH        = errors.New("keys: an SSH key must be backed up on its own")
	ErrSOPSUnsupported       = errors.New("keys: only post-quantum and classic age keys can be used with SOPS")
	ErrPluginPublicMismatch  = errors.New("keys: the public key doesn't match this plugin key")
	ErrBackupMismatch        = errors.New("keys: the backup doesn't contain this key")
	ErrNoPublicKey           = errors.New("keys: the public key of this plugin key is unknown")
	ErrSOPSChanged           = errors.New("keys: the SOPS keys file changed while writing; try again")
)

// Key is one identity with its metadata.
type Key struct {
	Label   string
	Created time.Time
	Type    Type
	// Public is the recipient encoding. For SSH it's the authorized_keys line
	// without comment. It may be empty for plugin identities whose recipient
	// isn't known.
	Public string
	// Secret is the identity encoding (native and plugin keys) or the
	// original PEM bytes (SSH keys, OQ-03: stored unchanged, still
	// passphrase-protected if it was).
	Secret []byte
	// SSHEncrypted is true when Secret is a passphrase-protected SSH key.
	SSHEncrypted bool
	// Plugin is the plugin name for TypePlugin.
	Plugin string
}

// Clone returns a deep copy (including a copy of Secret).
func (k *Key) Clone() *Key {
	c := *k
	c.Secret = append([]byte(nil), k.Secret...)
	return &c
}

// Wipe zeroes the secret (best effort) and drops it.
func (k *Key) Wipe() {
	secure.Zero(k.Secret)
	k.Secret = nil
}

// ShortID returns the fingerprint-style short ID of a recipient string
// (OQ-12): base32(SHA-256(recipient))[:16], grouped XXXX-XXXX-XXXX-XXXX
// (80 bits). It is a display aid, never a substitute for the full key.
func ShortID(recipient string) string {
	h := sha256.Sum256([]byte(recipient))
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(h[:])[:16]
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16]
}

// ID returns the key's short ID. For plugin keys without a known public key
// it is derived from a domain-separated hash of the identity string.
func (k *Key) ID() string {
	if k.Public != "" {
		return ShortID(k.Public)
	}
	return ShortID("agedesk-plugin-identity:" + string(k.Secret))
}

// SSHFingerprint returns the OpenSSH "SHA256:…" fingerprint for SSH keys,
// or "" for other types.
func (k *Key) SSHFingerprint() string {
	if !k.Type.IsSSH() || k.Public == "" {
		return ""
	}
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.Public))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(pk)
}

// PQStatus is "yes", "no" or "unknown".
type PQStatus string

const (
	PQYes     PQStatus = "yes"
	PQNo      PQStatus = "no"
	PQUnknown PQStatus = "unknown"
)

// Badge describes how a key is shown in the UI (D-016).
type Badge struct {
	// Short is one of "PQ", "X25519", "SSH", "Plugin", "Tag".
	Short string
	// Detail is a longer description, e.g. "SSH ed25519", "Hardware · PQ".
	Detail string
	PQ     PQStatus
}

// Badge returns the type badge.
func (k *Key) Badge() Badge {
	switch k.Type {
	case TypePQ:
		return Badge{"PQ", "Post-quantum", PQYes}
	case TypeX25519:
		return Badge{"X25519", "Classic X25519", PQNo}
	case TypeSSHEd25519:
		return Badge{"SSH", "SSH ed25519", PQNo}
	case TypeSSHRSA:
		return Badge{"SSH", "SSH RSA", PQNo}
	case TypePlugin:
		switch {
		case strings.HasPrefix(k.Public, "age1tagpq1"):
			return Badge{"Tag", "Hardware · PQ", PQYes}
		case strings.HasPrefix(k.Public, "age1tag1"):
			return Badge{"Tag", "Hardware · classic", PQNo}
		}
		if k.Public != "" {
			if r, err := recipients.Parse(k.Public); err == nil {
				switch r.Class() {
				case recipients.ClassPQ:
					return Badge{"Plugin", "Plugin (" + k.Plugin + ") · PQ", PQYes}
				case recipients.ClassClassic:
					return Badge{"Plugin", "Plugin (" + k.Plugin + ") · classic", PQNo}
				}
			}
		}
		return Badge{"Plugin", "Plugin (" + k.Plugin + ")", PQUnknown}
	}
	return Badge{"?", "Unknown", PQUnknown}
}

// RecipientInfo parses the public key, or returns ErrNoPublicKey.
func (k *Key) RecipientInfo() (*recipients.Recipient, error) {
	if k.Public == "" {
		return nil, ErrNoPublicKey
	}
	return recipients.Parse(k.Public)
}

// Identity builds the age.Identity. ui is used by plugin identities (may be
// nil otherwise); sshPassphrase is called lazily by passphrase-protected SSH
// keys only when a file's stanza matches (may be nil otherwise).
func (k *Key) Identity(ui *plugin.ClientUI, sshPassphrase func() ([]byte, error)) (age.Identity, error) {
	if len(k.Secret) == 0 {
		return nil, ErrMalformedIdentity
	}
	switch k.Type {
	case TypePQ:
		return age.ParseHybridIdentity(string(k.Secret))
	case TypeX25519:
		return age.ParseX25519Identity(string(k.Secret))
	case TypePlugin:
		if ui == nil {
			ui = &plugin.ClientUI{}
		}
		return plugin.NewIdentity(string(k.Secret), ui)
	case TypeSSHEd25519, TypeSSHRSA:
		if !k.SSHEncrypted {
			id, err := agessh.ParseIdentity(k.Secret)
			if err != nil {
				return nil, fmt.Errorf("%w: %v", ErrSSHMalformed, err)
			}
			return id, nil
		}
		pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.Public))
		if err != nil {
			return nil, fmt.Errorf("%w: bad public key", ErrSSHMalformed)
		}
		if sshPassphrase == nil {
			sshPassphrase = func() ([]byte, error) { return nil, ErrSSHPassphraseRequired }
		}
		return agessh.NewEncryptedSSHIdentity(pk, k.Secret, sshPassphrase)
	}
	return nil, ErrUnknownIdentity
}

// Recipient returns the age.Recipient for encrypting to this key ("Include
// myself"). Plugin keys without a known public key use the identity-based
// recipient (the plugin must support it).
func (k *Key) Recipient(ui *plugin.ClientUI) (age.Recipient, error) {
	if k.Public != "" {
		r, err := recipients.Parse(k.Public)
		if err != nil {
			return nil, err
		}
		return r.AgeRecipient(ui)
	}
	if k.Type != TypePlugin {
		return nil, ErrNoPublicKey
	}
	if ui == nil {
		ui = &plugin.ClientUI{}
	}
	id, err := plugin.NewIdentity(string(k.Secret), ui)
	if err != nil {
		return nil, err
	}
	return id.Recipient(), nil
}

// GeneratePQ creates a new post-quantum hybrid key (the default).
func GeneratePQ(label string) (*Key, error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return nil, err
	}
	return &Key{Label: label, Created: now(), Type: TypePQ,
		Public: id.Recipient().String(), Secret: []byte(id.String())}, nil
}

// GenerateX25519 creates a classic X25519 key (Advanced mode only).
func GenerateX25519(label string) (*Key, error) {
	//lint:ignore SA1019 classic keys are an explicit Advanced feature
	id, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, err
	}
	return &Key{Label: label, Created: now(), Type: TypeX25519,
		Public: id.Recipient().String(), Secret: []byte(id.String())}, nil
}

var now = func() time.Time { return time.Now().UTC().Truncate(time.Second) }

// PublicKey derives the recipient string from a single native identity
// line (AGE-SECRET-KEY-PQ-1… / AGE-SECRET-KEY-1…), like `age-keygen -y`.
func PublicKey(identity string) (string, error) {
	k, err := ParseIdentity(identity)
	if err != nil {
		return "", err
	}
	defer k.Wipe()
	if k.Public == "" {
		return "", ErrNoPublicKey
	}
	return k.Public, nil
}
