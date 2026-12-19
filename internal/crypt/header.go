package crypt

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"strconv"
	"strings"

	"filippo.io/age"
	"filippo.io/age/armor"
)

// Header is a parsed age header, obtained without any secret material.
type Header struct {
	// Raw is the canonical serialized header (as returned by age.ExtractHeader),
	// suitable for age.DecryptHeader.
	Raw []byte
	// Stanzas are the recipient stanzas in header order.
	Stanzas []*age.Stanza
	// Armored reports whether the input was ASCII-armored.
	Armored bool
}

// Types returns the stanza types in header order (repeats included).
func (h *Header) Types() []string {
	t := make([]string, len(h.Stanzas))
	for i, s := range h.Stanzas {
		t[i] = s.Type
	}
	return t
}

// IsPassphrase reports whether the file is passphrase-encrypted, i.e. it has
// exactly one stanza and that stanza is "scrypt".
func (h *Header) IsPassphrase() bool {
	return len(h.Stanzas) == 1 && h.Stanzas[0].Type == "scrypt"
}

// HasScrypt reports whether any stanza is "scrypt".
func (h *Header) HasScrypt() bool {
	for _, s := range h.Stanzas {
		if s.Type == "scrypt" {
			return true
		}
	}
	return false
}

// WorkFactor returns the scrypt log2(N) of a passphrase-encrypted file, or 0
// if the file isn't passphrase-encrypted or the argument is malformed.
func (h *Header) WorkFactor() int {
	for _, s := range h.Stanzas {
		if s.Type == "scrypt" && len(s.Args) == 2 {
			n, err := strconv.Atoi(s.Args[1])
			if err == nil {
				return n
			}
		}
	}
	return 0
}

// ParseHeaderBytes splits a canonical header (from age.ExtractHeader) into its
// recipient stanzas. It does not validate the MAC.
func ParseHeaderBytes(raw []byte) (*Header, error) {
	h := &Header{Raw: raw}
	lines := strings.Split(string(raw), "\n")
	if len(lines) == 0 || lines[0] != "age-encryption.org/v1" {
		return nil, ErrNotAgeFile
	}
	var cur *age.Stanza
	var body strings.Builder
	flush := func() error {
		if cur == nil {
			return nil
		}
		b, err := base64.RawStdEncoding.Strict().DecodeString(body.String())
		if err != nil {
			return errors.New("malformed stanza body")
		}
		cur.Body = b
		h.Stanzas = append(h.Stanzas, cur)
		cur = nil
		body.Reset()
		return nil
	}
	for _, l := range lines[1:] {
		switch {
		case strings.HasPrefix(l, "-> "):
			if err := flush(); err != nil {
				return nil, err
			}
			f := strings.Split(l[3:], " ")
			cur = &age.Stanza{Type: f[0], Args: f[1:]}
		case strings.HasPrefix(l, "---"):
			if err := flush(); err != nil {
				return nil, err
			}
			return h, nil
		default:
			if cur == nil {
				return nil, errors.New("malformed header")
			}
			body.WriteString(l)
		}
	}
	return nil, errors.New("malformed header: missing MAC line")
}

// PowerShell redirection mangling of the intro line (copied from cmd/age,
// D-012).
const (
	crlfMangledIntro  = "age-encryption.org/v1" + "\r"
	utf16MangledIntro = "\xff\xfe" + "a\x00g\x00e\x00-\x00e\x00n\x00c\x00r\x00y\x00p\x00"
)

const maxArmorWhitespace = 1024

// unwrapArmor peeks at r, rejects PowerShell-mangled files, and returns a
// reader of the binary age stream (de-armored if needed).
func unwrapArmor(r io.Reader) (io.Reader, bool, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	if intro, _ := br.Peek(len(crlfMangledIntro)); string(intro) == crlfMangledIntro ||
		string(intro) == utf16MangledIntro {
		return nil, false, ErrPowerShellMangled
	}
	if IsArmored(peek(br, maxArmorWhitespace+len(armor.Header))) {
		return armor.NewReader(br), true, nil
	}
	return br, false, nil
}

func peek(br *bufio.Reader, n int) []byte {
	b, _ := br.Peek(n)
	return b
}

// IsArmored reports whether prefix (the first ~1 KiB of a file) looks like an
// ASCII-armored age file, using the same check as cmd/age.
func IsArmored(prefix []byte) bool {
	return strings.HasPrefix(string(bytes.TrimSpace(prefix)), armor.Header)
}

// LooksLikeAge reports whether prefix starts like a binary or armored age
// file. It's a cheap content check (D-012), not a validation.
func LooksLikeAge(prefix []byte) bool {
	return bytes.HasPrefix(prefix, []byte("age-encryption.org/")) || IsArmored(prefix)
}

// ReadHeader parses the age header from r (armored or binary, auto-detected)
// and returns it together with a reader that replays the complete binary age
// stream from the start, so it can be passed to age.Decrypt.
func ReadHeader(r io.Reader) (*Header, io.Reader, error) {
	in, armored, err := unwrapArmor(r)
	if err != nil {
		return nil, nil, err
	}
	parsed := &bytes.Buffer{}
	raw, err := age.ExtractHeader(io.TeeReader(in, parsed))
	if err != nil {
		return nil, nil, err
	}
	h, err := ParseHeaderBytes(raw)
	if err != nil {
		return nil, nil, err
	}
	h.Armored = armored
	return h, io.MultiReader(parsed, in), nil
}
