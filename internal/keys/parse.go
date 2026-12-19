package keys

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"filippo.io/age"
	"filippo.io/age/armor"
	"filippo.io/age/plugin"
	"golang.org/x/crypto/ssh"

	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// Size limits copied from cmd/age/parse.go (D-014).
const (
	IdentityFileLimit = 1 << 24 // 16 MiB
	SSHKeyLimit       = 1 << 14 // 16 KiB
	// MaxWorkFactor is the highest scrypt logN accepted on decrypt (D-011).
	MaxWorkFactor = 22
	// DefaultWorkFactor is used for backups (D-011).
	DefaultWorkFactor = 18
)

// LineError ties an error to a line number without echoing the line.
type LineError struct {
	Line int
	Err  error
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }
func (e *LineError) Unwrap() error { return e.Err }

// normalizeIdentityLine strips whitespace inside a pasted key (paper backups
// may be grouped, E-11) and uppercases an all-lowercase Bech32 identity.
func normalizeIdentityLine(line []byte) []byte {
	out := make([]byte, 0, len(line))
	for _, c := range line {
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			continue
		}
		out = append(out, c)
	}
	if bytes.HasPrefix(out, []byte("age-")) && bytes.Equal(out, bytes.ToLower(out)) {
		up := bytes.ToUpper(out)
		secure.Zero(out)
		out = up
	}
	return out
}

// ParseIdentity parses one identity line (native or plugin).
func ParseIdentity(s string) (*Key, error) {
	return ParseIdentityLine([]byte(s))
}

// ParseIdentityLine is ParseIdentity for a byte slice; b is not retained
// (the caller may zero it afterwards).
func ParseIdentityLine(b []byte) (*Key, error) {
	line := normalizeIdentityLine(b)
	k, err := parseIdentityLine(line, "")
	if err != nil {
		secure.Zero(line)
		return nil, err
	}
	return k, nil
}

// parseIdentityLine takes ownership of line on success.
func parseIdentityLine(line []byte, publicHint string) (*Key, error) {
	s := string(line)
	switch {
	case strings.HasPrefix(s, "AGE-SECRET-KEY-PQ-1"):
		id, err := age.ParseHybridIdentity(s)
		if err != nil {
			return nil, ErrMalformedIdentity
		}
		return &Key{Type: TypePQ, Public: id.Recipient().String(), Secret: line}, nil
	case strings.HasPrefix(s, "AGE-SECRET-KEY-1"):
		id, err := age.ParseX25519Identity(s)
		if err != nil {
			return nil, ErrMalformedIdentity
		}
		return &Key{Type: TypeX25519, Public: id.Recipient().String(), Secret: line}, nil
	case strings.HasPrefix(s, "AGE-PLUGIN-"):
		name, _, err := plugin.ParseIdentity(s)
		if err != nil {
			return nil, ErrMalformedIdentity
		}
		k := &Key{Type: TypePlugin, Plugin: name, Secret: line}
		if publicHint != "" {
			if r, err := recipients.ParseLenient(publicHint); err == nil && r.Kind != recipients.KindSSHEd25519 && r.Kind != recipients.KindSSHRSA {
				k.Public = r.Text
			}
		}
		return k, nil
	case strings.HasPrefix(s, "age1") || strings.HasPrefix(s, "ssh-"):
		return nil, ErrRecipientNotIdentity
	}
	return nil, ErrUnknownIdentity
}

// ParsePluginIdentity parses a plugin identity and records its public key
// (e.g. the "Recipient:" line printed by age-plugin-yubikey).
func ParsePluginIdentity(identity, public string) (*Key, error) {
	line := normalizeIdentityLine([]byte(identity))
	if !bytes.HasPrefix(line, []byte("AGE-PLUGIN-")) {
		secure.Zero(line)
		return nil, ErrUnknownIdentity
	}
	k, err := parseIdentityLine(line, "")
	if err != nil {
		secure.Zero(line)
		return nil, err
	}
	if public != "" {
		r, err := recipients.ParseLenient(public)
		if err != nil || r.Kind == recipients.KindSSHEd25519 || r.Kind == recipients.KindSSHRSA {
			k.Wipe()
			return nil, ErrPluginPublicMismatch
		}
		k.Public = r.Text
	}
	return k, nil
}

// ParseIdentities parses a plain identity list (keys.txt): one key per line,
// "#" comments and blank lines ignored, CRLF and a BOM tolerated. Comment
// lines written by age-keygen / AgeDesk are used as metadata:
// "# created: <RFC3339>", "# label: <text>", "# public key: <recipient>",
// "#    Recipient: <recipient>" (plugin identity files).
func ParseIdentities(data []byte) ([]*Key, error) {
	if len(data) > IdentityFileLimit {
		return nil, ErrTooLarge
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, ErrNotUTF8
	}
	var out []*Key
	fail := func(err error) ([]*Key, error) {
		for _, k := range out {
			k.Wipe()
		}
		return nil, err
	}
	var label, hint string
	var created time.Time
	seen := map[[32]byte]bool{}
	for i, raw := range bytes.Split(data, []byte("\n")) {
		n := i + 1
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 {
			continue
		}
		if trimmed[0] == '#' {
			c := strings.TrimSpace(string(trimmed[1:]))
			lc := strings.ToLower(c)
			switch {
			case strings.HasPrefix(lc, "created:"):
				if t, err := time.Parse(time.RFC3339, strings.TrimSpace(c[len("created:"):])); err == nil {
					created = t.UTC()
				}
			case strings.HasPrefix(lc, "label:"):
				label = strings.TrimSpace(c[len("label:"):])
			case strings.HasPrefix(lc, "public key:"):
				hint = strings.TrimSpace(c[len("public key:"):])
			case strings.HasPrefix(lc, "recipient:"):
				hint = strings.TrimSpace(c[len("recipient:"):])
			}
			continue
		}
		line := normalizeIdentityLine(trimmed)
		k, err := parseIdentityLine(line, hint)
		if err != nil {
			secure.Zero(line)
			return fail(&LineError{Line: n, Err: err})
		}
		k.Label, k.Created = label, created
		label, hint, created = "", "", time.Time{}
		h := sha256.Sum256(k.Secret)
		if seen[h] {
			k.Wipe()
			continue
		}
		seen[h] = true
		out = append(out, k)
	}
	if len(out) == 0 {
		return nil, ErrNoIdentities
	}
	return out, nil
}

// IsAgeEncrypted reports whether data looks like an age file (binary or
// armored), using the same check as cmd/age (D-012).
func IsAgeEncrypted(data []byte) bool {
	p := data
	if len(p) > 1024+len(armor.Header) {
		p = p[:1024+len(armor.Header)]
	}
	return bytes.HasPrefix(p, []byte("age-encryption.org/")) ||
		bytes.HasPrefix(bytes.TrimSpace(p), []byte(armor.Header))
}

// DecryptPassphraseFile decrypts a passphrase-encrypted age file (binary or
// armored) and returns the plaintext. The caller must zero the result.
func DecryptPassphraseFile(data, passphrase []byte) ([]byte, error) {
	if len(passphrase) == 0 {
		return nil, ErrPassphraseEmpty
	}
	var r io.Reader = bytes.NewReader(data)
	if bytes.HasPrefix(bytes.TrimSpace(data[:min(len(data), 1024+len(armor.Header))]), []byte(armor.Header)) {
		r = armor.NewReader(r)
	}
	id, err := age.NewScryptIdentity(string(passphrase))
	if err != nil {
		return nil, err
	}
	id.SetMaxWorkFactor(MaxWorkFactor)
	d, err := age.Decrypt(r, id)
	if err != nil {
		var nm *age.NoIdentityMatchError
		if errors.As(err, &nm) {
			if len(nm.StanzaTypes) == 1 && nm.StanzaTypes[0] == "scrypt" {
				if strings.Contains(err.Error(), "work factor too large") {
					return nil, ErrWorkFactorTooLarge
				}
				return nil, ErrWrongPassphrase
			}
			return nil, ErrNotPassphraseFile
		}
		if strings.Contains(err.Error(), "work factor too large") {
			return nil, ErrWorkFactorTooLarge
		}
		if strings.Contains(err.Error(), "scrypt recipient must be the only one") {
			return nil, ErrNotPassphraseFile
		}
		return nil, fmt.Errorf("%w: %v", ErrCorruptFile, err)
	}
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(d, IdentityFileLimit+1))
	plain := buf.Bytes()
	if err != nil {
		secure.Zero(plain)
		return nil, fmt.Errorf("%w: %v", ErrCorruptFile, err)
	}
	if n > IdentityFileLimit {
		secure.Zero(plain)
		return nil, ErrTooLarge
	}
	return plain, nil
}

// ImportOptions supplies the interactive inputs ParseIdentityFile may need.
type ImportOptions struct {
	// FilePassphrase is asked for a passphrase-encrypted identity file.
	FilePassphrase func() ([]byte, error)
	// SSHPublicKey is the content of the matching .pub file (optional).
	SSHPublicKey []byte
	// SSHPassphrase is asked only if a passphrase-protected SSH key has no
	// embedded public key and no .pub was given (OQ-03); the passphrase is
	// used once to derive the public key and is not stored.
	SSHPassphrase func() ([]byte, error)
}

// ParseIdentityFile auto-detects the file kind like cmd/age (D-014):
// an age-encrypted file (passphrase-encrypted identity list or SSH backup),
// a PEM SSH private key, or a plain identity list.
func ParseIdentityFile(data []byte, opt ImportOptions) ([]*Key, error) {
	trimmed := bytes.TrimSpace(data[:min(len(data), 1024+len(armor.Header))])
	switch {
	case IsAgeEncrypted(data):
		if opt.FilePassphrase == nil {
			return nil, ErrWrongPassphrase
		}
		pass, err := opt.FilePassphrase()
		if err != nil {
			return nil, err
		}
		defer secure.Zero(pass)
		plain, err := DecryptPassphraseFile(data, pass)
		if err != nil {
			return nil, err
		}
		defer secure.Zero(plain)
		if bytes.HasPrefix(bytes.TrimSpace(plain), []byte("-----BEGIN")) {
			k, err := ParseSSHPrivateKey(plain, opt.SSHPublicKey, opt.SSHPassphrase)
			if err != nil {
				return nil, err
			}
			return []*Key{k}, nil
		}
		return ParseIdentities(plain)
	case bytes.HasPrefix(trimmed, []byte("-----BEGIN")):
		k, err := ParseSSHPrivateKey(data, opt.SSHPublicKey, opt.SSHPassphrase)
		if err != nil {
			return nil, err
		}
		return []*Key{k}, nil
	default:
		return ParseIdentities(data)
	}
}

// ParseSSHPrivateKey imports an ed25519 or RSA (≥ 2048) SSH private key in
// OpenSSH, PKCS#1 or PKCS#8 PEM format (D-017). The PEM is stored unchanged
// (OQ-03). For a passphrase-protected key the public key comes from the
// OpenSSH container, else from pub (.pub content), else by decrypting once
// with sshPassphrase.
func ParseSSHPrivateKey(pemBytes, pub []byte, sshPassphrase func() ([]byte, error)) (*Key, error) {
	if len(pemBytes) >= SSHKeyLimit {
		return nil, ErrTooLarge
	}
	var pk ssh.PublicKey
	encrypted := false
	signer, err := ssh.ParsePrivateKey(pemBytes)
	var pmErr *ssh.PassphraseMissingError
	switch {
	case err == nil:
		pk = signer.PublicKey()
	case errors.As(err, &pmErr):
		encrypted = true
		pk = pmErr.PublicKey
		if pub != nil {
			ppk, _, _, _, perr := ssh.ParseAuthorizedKey(pub)
			if perr != nil {
				return nil, fmt.Errorf("%w: can't read the .pub file", ErrSSHMalformed)
			}
			if pk != nil && !bytes.Equal(pk.Marshal(), ppk.Marshal()) {
				return nil, ErrSSHPublicKeyMismatch
			}
			pk = ppk
		}
		if pk == nil {
			if sshPassphrase == nil {
				return nil, ErrSSHNeedsPublicKey
			}
			pass, perr := sshPassphrase()
			if perr != nil {
				return nil, perr
			}
			raw, perr := ssh.ParseRawPrivateKeyWithPassphrase(pemBytes, pass)
			secure.Zero(pass)
			if perr != nil {
				if errors.Is(perr, x509.IncorrectPasswordError) || strings.Contains(perr.Error(), "decryption password incorrect") {
					return nil, ErrWrongPassphrase
				}
				return nil, fmt.Errorf("%w: %v", ErrSSHMalformed, perr)
			}
			s, serr := ssh.NewSignerFromKey(raw)
			if serr != nil {
				return nil, ErrSSHUnsupported
			}
			pk = s.PublicKey()
		}
	default:
		if strings.Contains(err.Error(), "unsupported key type") || strings.Contains(err.Error(), "unsupported") {
			return nil, ErrSSHUnsupported
		}
		return nil, fmt.Errorf("%w: %v", ErrSSHMalformed, err)
	}

	k := &Key{SSHEncrypted: encrypted, Created: now()}
	switch pk.Type() {
	case ssh.KeyAlgoED25519:
		k.Type = TypeSSHEd25519
		if ck, ok := pk.(ssh.CryptoPublicKey); ok {
			if _, ok := ck.CryptoPublicKey().(ed25519.PublicKey); !ok {
				return nil, ErrSSHUnsupported
			}
		}
	case ssh.KeyAlgoRSA:
		k.Type = TypeSSHRSA
		ck, ok := pk.(ssh.CryptoPublicKey)
		if !ok {
			return nil, ErrSSHUnsupported
		}
		rk, ok := ck.CryptoPublicKey().(*rsa.PublicKey)
		if !ok || rk.N.BitLen() < 2048 {
			return nil, ErrSSHUnsupported
		}
	default:
		return nil, ErrSSHUnsupported
	}
	r, err := recipients.Parse(strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk))))
	if err != nil {
		return nil, ErrSSHUnsupported
	}
	k.Public = r.Text
	k.Secret = append([]byte(nil), pemBytes...)
	if !encrypted {
		// Make sure age itself accepts the unencrypted key.
		if _, err := k.Identity(nil, nil); err != nil {
			k.Wipe()
			return nil, err
		}
	}
	return k, nil
}
