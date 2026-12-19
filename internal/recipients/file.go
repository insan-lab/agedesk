package recipients

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits copied from cmd/age/parse.go (D-014).
const (
	FileSizeLimit   = 16 << 20 // 16 MiB
	LineLengthLimit = 8 << 10  // 8 KiB
)

// Entry is one recipient read from a recipients file.
type Entry struct {
	Line      int
	Recipient *Recipient
	// Label is taken from a "# label" comment line directly above the key,
	// or from the SSH key comment.
	Label string
}

// Skipped is a line that was not imported.
type Skipped struct {
	Line   int
	Reason error // ErrUnsupportedSSHKey (as *UnsupportedSSHKeyError), ErrMalformed, ErrUnknownType, ErrLineTooLong, duplicate
	// Type is the SSH key type for unsupported SSH keys.
	Type string
}

// ErrDuplicate marks a line that repeats an earlier recipient.
var ErrDuplicate = errors.New("recipients: duplicate recipient")

// LineError is a fatal error tied to a line number. It never contains the
// line content.
type LineError struct {
	Line int
	Err  error
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %v", e.Line, e.Err) }
func (e *LineError) Unwrap() error { return e.Err }

// FileResult is the outcome of ParseFile.
type FileResult struct {
	Entries []Entry
	Skipped []Skipped
}

// Recipients returns the parsed recipients in file order.
func (f *FileResult) Recipients() []*Recipient {
	out := make([]*Recipient, len(f.Entries))
	for i, e := range f.Entries {
		out[i] = e.Recipient
	}
	return out
}

// ParseFile reads a recipients file leniently (D-014): a leading BOM is
// stripped, CRLF is normalised, uppercase keys and trailing comments are
// accepted, and bad lines are reported in Skipped instead of aborting.
//
// Fatal errors (returned with a nil result): ErrFileTooLarge, ErrNotUTF8,
// and a *LineError wrapping ErrIdentityNotRecipient when a secret key is
// found (so it isn't silently held or displayed). ErrNoRecipients is returned
// together with the (possibly non-empty Skipped) result when nothing usable
// was found.
func ParseFile(data []byte) (*FileResult, error) {
	if len(data) > FileSizeLimit {
		return nil, ErrFileTooLarge
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, ErrNotUTF8
	}
	res := &FileResult{}
	seen := map[string]bool{}
	pendingLabel := ""
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		n := i + 1
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			pendingLabel = ""
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			pendingLabel = strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			continue
		}
		label := pendingLabel
		pendingLabel = ""
		if len(line) > LineLengthLimit {
			res.Skipped = append(res.Skipped, Skipped{Line: n, Reason: ErrLineTooLong})
			continue
		}
		if strings.HasPrefix(strings.ToUpper(trimmed), "AGE-") {
			return nil, &LineError{Line: n, Err: ErrIdentityNotRecipient}
		}
		r, err := ParseLenient(trimmed)
		if err != nil {
			s := Skipped{Line: n, Reason: err}
			var u *UnsupportedSSHKeyError
			if errors.As(err, &u) {
				s.Type = u.Type
			}
			res.Skipped = append(res.Skipped, s)
			continue
		}
		if seen[r.Text] {
			res.Skipped = append(res.Skipped, Skipped{Line: n, Reason: ErrDuplicate})
			continue
		}
		seen[r.Text] = true
		if label == "" {
			label = r.Comment
		}
		res.Entries = append(res.Entries, Entry{Line: n, Recipient: r, Label: label})
	}
	if len(res.Entries) == 0 {
		return res, ErrNoRecipients
	}
	return res, nil
}

// Labeled pairs a recipient with an optional label for export.
type Labeled struct {
	Label     string
	Recipient *Recipient
}

// FormatFile writes a standard recipients file strictly (D-014): UTF-8
// without BOM, LF line endings, one canonical key per line, each preceded by
// a "# label" comment when a label is set. The output is accepted by
// `age -R`. Duplicates and passphrase pseudo-recipients are dropped.
func FormatFile(header string, items []Labeled) []byte {
	var b strings.Builder
	for _, l := range strings.Split(header, "\n") {
		if l = sanitizeComment(l); l != "" {
			b.WriteString("# " + l + "\n")
		}
	}
	seen := map[string]bool{}
	for _, it := range items {
		if it.Recipient == nil || it.Recipient.Kind == KindPassphrase || seen[it.Recipient.Text] {
			continue
		}
		seen[it.Recipient.Text] = true
		if l := sanitizeComment(it.Label); l != "" {
			b.WriteString("# " + l + "\n")
		}
		b.WriteString(it.Recipient.Text + "\n")
	}
	return []byte(b.String())
}

// sanitizeComment makes s safe to put on a single comment line.
func sanitizeComment(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' || r == '\uFEFF' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// CommaList renders recipients as a comma-separated list, the form SOPS
// accepts (--age, SOPS_AGE_RECIPIENTS) (E-16). SSH keys are included in their
// canonical "type base64" form (no comment): sops 3.13.3 accepts them there
// and in .sops.yaml, verified in M3 (OQ-35). Passphrases are dropped.
func CommaList(rs []*Recipient) string {
	var parts []string
	for _, r := range Dedupe(rs) {
		if r.Kind == KindPassphrase {
			continue
		}
		parts = append(parts, r.Text)
	}
	return strings.Join(parts, ",")
}
