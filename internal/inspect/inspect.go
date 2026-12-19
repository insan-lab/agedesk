// Package inspect is AgeDesk's age-inspect equivalent, rebuilt from public
// APIs (D-006): format version, armor, recipient stanza types and counts,
// post-quantum status, passphrase detection, the size breakdown, and "which of
// my keys can open this?" (OQ-06). It never decrypts the payload and never
// runs plugins. Nothing it reports is authenticated (OQ-17).
package inspect

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/tag"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"golang.org/x/crypto/ssh"
)

// Sizes is the size breakdown, identical to age-inspect's "sizes" object.
// The parts add up to the file size.
type Sizes struct {
	Header     int64 `json:"header"`
	Armor      int64 `json:"armor"`
	Overhead   int64 `json:"overhead"`
	MinPayload int64 `json:"min_payload"`
	MaxPayload int64 `json:"max_payload"`
	MinPadding int64 `json:"min_padding"`
	MaxPadding int64 `json:"max_padding"`
}

// Metadata has exactly the fields (and JSON names) of `age-inspect --json`.
type Metadata struct {
	Version     string   `json:"version"`
	Postquantum string   `json:"postquantum"` // "yes", "no" or "unknown"
	Armor       bool     `json:"armor"`
	StanzaTypes []string `json:"stanza_types"`
	Sizes       Sizes    `json:"sizes"`
}

// TypeCount is a stanza type with the number of stanzas of that type.
type TypeCount struct {
	Type string `json:"type"`
	// Count of stanzas of this type.
	Count int `json:"count"`
	// PQ is "yes", "no", "unknown" or "ignored" (grease).
	PQ string `json:"postquantum"`
	// Algorithm is the classic algorithm ("ECC", "RSA", …) if not PQ.
	Algorithm string `json:"algorithm,omitempty"`
	// Linkable is true for stanzas that carry a key tag (ssh-*, *tag*), so
	// the file can be linked to the recipient's public key.
	Linkable bool `json:"linkable"`
}

// Report is the full inspection result. Marshalled to JSON it is a superset
// of age-inspect's output (extra fields only); CompatJSON gives the exact
// age-inspect shape.
type Report struct {
	Metadata
	// Types lists each distinct stanza type in order of first appearance.
	Types []TypeCount `json:"agedesk_types"`
	// Passphrase is true for passphrase-encrypted (scrypt-only) files.
	Passphrase bool `json:"agedesk_passphrase"`
	// WorkFactor is the scrypt log2(N) for passphrase files.
	WorkFactor int `json:"agedesk_work_factor,omitempty"`
	// WorkFactorTooHigh is true if AgeDesk (and age -d) would refuse it (> 22).
	WorkFactorTooHigh bool `json:"agedesk_work_factor_too_high,omitempty"`
	// Recipients is the number of stanzas (grease excluded) — keys, not people.
	Recipients int `json:"agedesk_recipients"`
	// HeaderTampered is set by MatchKeys if a key unwrapped the file key but
	// the header MAC didn't verify.
	HeaderTampered bool `json:"agedesk_header_tampered,omitempty"`

	header *crypt.Header
}

// CompatJSON returns the report in exactly the `age-inspect --json` format
// (4-space indent, trailing newline).
func (r *Report) CompatJSON() ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "    ")
	if err := enc.Encode(r.Metadata); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Header returns the parsed header (for D-009 decryption planning).
func (r *Report) Header() *crypt.Header { return r.header }

// countingReader counts bytes read from the raw input.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// Inspect reads an age file's header (armored or binary) without decrypting.
// fileSize is the input size if known (a regular file), or -1. Like
// age-inspect, the whole input is read only if it's armored or of unknown size.
func Inspect(r io.Reader, fileSize int64) (*Report, error) {
	cr := &countingReader{r: r}
	h, stream, err := crypt.ReadHeader(cr)
	if err != nil {
		return nil, err
	}
	rep := &Report{header: h}
	rep.Version = "age-encryption.org/v1"
	rep.Armor = h.Armored
	rep.StanzaTypes = h.Types()
	rep.Postquantum = Postquantum(rep.StanzaTypes)
	rep.Sizes.Header = int64(len(h.Raw))

	if fileSize < 0 || h.Armored {
		n, err := io.Copy(io.Discard, stream)
		if err != nil {
			return nil, fmt.Errorf("failed to read rest of file: %w", err)
		}
		// Drain anything the armor reader didn't consume (it errors on
		// trailing data, so this is normally nothing).
		io.Copy(io.Discard, cr)
		fileSize = n
		rep.Sizes.Armor = cr.n - fileSize
	}
	rep.Sizes.Overhead, err = streamOverhead(fileSize - rep.Sizes.Header)
	if err != nil {
		return nil, fmt.Errorf("failed to compute stream overhead: %w", err)
	}
	rep.Sizes.MinPayload = fileSize - rep.Sizes.Header - rep.Sizes.Overhead
	rep.Sizes.MaxPayload = rep.Sizes.MinPayload

	idx := map[string]int{}
	for _, t := range rep.StanzaTypes {
		i, ok := idx[t]
		if !ok {
			i = len(rep.Types)
			idx[t] = i
			rep.Types = append(rep.Types, TypeCount{
				Type: t, PQ: StanzaPQ(t), Algorithm: ClassicAlgorithm(t), Linkable: linkable(t),
			})
		}
		rep.Types[i].Count++
		if !strings.HasSuffix(t, "-grease") {
			rep.Recipients++
		}
	}
	rep.Passphrase = h.IsPassphrase()
	if rep.Passphrase {
		rep.WorkFactor = h.WorkFactor()
		rep.WorkFactorTooHigh = rep.WorkFactor > crypt.MaxWorkFactor
	}
	return rep, nil
}

// InspectFile inspects the file at path.
func InspectFile(path string) (*Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var size int64 = -1
	if fi, err := f.Stat(); err == nil && fi.Mode().IsRegular() {
		size = fi.Size()
	}
	return Inspect(f, size)
}

func linkable(t string) bool {
	switch t {
	case "ssh-ed25519", "ssh-rsa", "p256tag", "p256tagv2", "mlkem768p256tag", "mlkem768p256tagv2", "piv-p256":
		return true
	}
	return false
}

// STREAM constants (age internal/stream): 64 KiB chunks, 16-byte tags,
// 16-byte nonce before the payload.
const (
	chunkSize    = 64 * 1024
	tagSize      = 16
	encChunkSize = chunkSize + tagSize
	nonceSize    = 16
)

// ErrPayloadSize means the payload length is impossible for an age file
// (e.g. truncated mid-chunk boundary in a way that can't be valid).
var ErrPayloadSize = errors.New("invalid encrypted payload size")

func streamOverhead(payloadSize int64) (int64, error) {
	if payloadSize < nonceSize {
		return 0, fmt.Errorf("encrypted size too small: %d", payloadSize)
	}
	enc := payloadSize - nonceSize
	chunks := (enc + encChunkSize - 1) / encChunkSize
	pt := enc - chunks*tagSize
	exp := (pt + chunkSize - 1) / chunkSize
	if pt == 0 {
		exp = 1
	}
	if exp != chunks || pt < 0 {
		return 0, fmt.Errorf("%w: %d", ErrPayloadSize, enc)
	}
	return payloadSize - pt, nil
}

// Confidence of a key match.
type Confidence string

const (
	// CanOpen: the key unwrapped the file key and the header MAC verified.
	CanOpen Confidence = "can-open"
	// Probably: a public 4-byte tag in an ssh-*/tag stanza matches the key
	// (collisions are possible).
	Probably Confidence = "probably"
)

// Candidate is one of "my keys" (or a contact's public key).
type Candidate struct {
	Label string
	// Recipient is the public key string. Used for tag matching of ssh-*,
	// age1tag1 and age1tagpq1 keys; no secrets needed.
	Recipient string
	// Identity is the unlocked secret key, optional. Only non-interactive
	// native identities (X25519, hybrid PQ, unencrypted SSH) are used; plugin,
	// passphrase and encrypted-SSH identities are never called (OQ-06).
	Identity age.Identity
}

// Match says that a candidate can (probably) open the file.
type Match struct {
	Index      int        `json:"index"`
	Label      string     `json:"label"`
	Confidence Confidence `json:"confidence"`
	// Stanza is the index of the (first) matching stanza for tag matches,
	// -1 for unwrap matches (age doesn't say which stanza).
	Stanza int `json:"stanza"`
}

// MatchKeys reports which candidates can open the file, per OQ-06 option B.
// Unwrapped file keys are zeroed immediately.
func (r *Report) MatchKeys(cands []Candidate) []Match {
	var out []Match
	if r.header == nil {
		return nil
	}
	for i, c := range cands {
		if c.Identity != nil && unwrappable(c.Identity) {
			key, err := age.DecryptHeader(r.header.Raw, c.Identity)
			if err == nil {
				secure.Zero(key)
				out = append(out, Match{Index: i, Label: c.Label, Confidence: CanOpen, Stanza: -1})
				continue
			}
			if err.Error() == "bad header MAC" {
				r.HeaderTampered = true
			}
		}
		if c.Recipient != "" {
			if s := r.tagMatch(c.Recipient); s >= 0 {
				out = append(out, Match{Index: i, Label: c.Label, Confidence: Probably, Stanza: s})
			}
		}
	}
	return out
}

func unwrappable(id age.Identity) bool {
	switch id.(type) {
	case *age.X25519Identity, *age.HybridIdentity, *agessh.Ed25519Identity, *agessh.RSAIdentity:
		return true
	}
	return false
}

// SSHTag returns the 4-byte stanza tag (base64) for an SSH public key in
// authorized_keys format, as used in ssh-ed25519 / ssh-rsa stanzas.
func SSHTag(authorizedKey string) (keyType, tag string, err error) {
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorizedKey))
	if err != nil {
		return "", "", err
	}
	h := sha256.Sum256(pk.Marshal())
	return pk.Type(), base64.RawStdEncoding.EncodeToString(h[:4]), nil
}

// tagMatch returns the index of the first stanza whose public tag matches the
// recipient string, or -1.
func (r *Report) tagMatch(recipient string) int {
	recipient = strings.TrimSpace(recipient)
	switch {
	case strings.HasPrefix(recipient, "ssh-"):
		kt, t, err := SSHTag(recipient)
		if err != nil {
			return -1
		}
		for i, s := range r.header.Stanzas {
			if s.Type == kt && len(s.Args) >= 1 && s.Args[0] == t {
				return i
			}
		}
	case strings.HasPrefix(recipient, "age1tag1"), strings.HasPrefix(recipient, "age1tagpq1"):
		tr, err := tag.ParseRecipient(recipient)
		if err != nil {
			return -1
		}
		for i, s := range r.header.Stanzas {
			if len(s.Args) != 2 {
				continue
			}
			var v2 bool
			switch s.Type {
			case "p256tagv2", "mlkem768p256tagv2":
				v2 = true
			case "p256tag", "mlkem768p256tag":
			default:
				continue
			}
			if (s.Type == "mlkem768p256tagv2" || s.Type == "mlkem768p256tag") != tr.Hybrid() {
				continue
			}
			enc, err := base64.RawStdEncoding.Strict().DecodeString(s.Args[1])
			if err != nil {
				continue
			}
			var want []byte
			if v2 {
				want, err = tr.TagV2(enc)
			} else {
				want, err = tr.Tag(enc)
			}
			if err == nil && base64.RawStdEncoding.EncodeToString(want) == s.Args[0] {
				return i
			}
		}
	}
	return -1
}
