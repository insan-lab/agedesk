// Package crypt implements AgeDesk's streaming encryption and decryption on top
// of filippo.io/age: armor, passphrases, progress, cancellation, the mixing
// rule pre-check, D-009 style identity trial, atomic file outputs, and human
// error classification. It contains no cryptography of its own.
package crypt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// Scrypt work-factor bounds (D-011).
const (
	DefaultWorkFactor = 18
	MinWorkFactor     = 15
	MaxWorkFactor     = 22 // also the maximum accepted on decryption
)

// Errors returned by this package (in addition to the mixing-rule errors).
var (
	ErrNotAgeFile         = errors.New("not an age-encrypted file")
	ErrPowerShellMangled  = errors.New("invalid header intro: the file looks damaged by PowerShell redirection")
	ErrPassphraseRequired = errors.New("the file is passphrase-encrypted and needs a passphrase")
	ErrNotPassphraseFile  = errors.New("the file is not passphrase-encrypted")
	ErrNoIdentities       = errors.New("no keys available to decrypt this file")
	ErrWorkFactorRange    = fmt.Errorf("work factor must be between %d and %d", MinWorkFactor, MaxWorkFactor)
	ErrEmptyPassphrase    = errors.New("passphrase can't be empty")
	ErrArmoredNotSeekable = errors.New("armored files can't be opened for random access")
	ErrTooLarge           = errors.New("input is too large")
	ErrHeaderMAC          = errors.New("bad header MAC")
	// ErrMalformedStanza: a native key (X25519, post-quantum, passphrase)
	// found a recipient stanza of its own type that is invalid. Like
	// age.Decrypt, this fails the whole file instead of trying other keys.
	ErrMalformedStanza = errors.New("the file's header contains a damaged recipient entry")
)

// ProgressFunc receives the number of bytes processed so far and the total
// (or -1 if unknown). For encryption the count is plaintext bytes read; for
// decryption it is (possibly armored) ciphertext bytes read. It's called at
// most every ProgressInterval, plus once at the end.
type ProgressFunc func(done, total int64)

// ProgressInterval throttles ProgressFunc calls.
const defaultProgressInterval = 50 * time.Millisecond

// ProgressInterval throttles ProgressFunc calls (variable for tests).
var ProgressInterval = defaultProgressInterval

// Options configure encryption.
type Options struct {
	// Armor produces ASCII-armored (PEM-like) output.
	Armor bool
	// Passphrase selects passphrase (scrypt) mode. It is exclusive with
	// recipients.
	Passphrase string
	// WorkFactor is the scrypt log2(N) (0 → DefaultWorkFactor); valid range
	// MinWorkFactor..MaxWorkFactor.
	WorkFactor int
	// Total is the expected input size for progress reporting (≤0: unknown).
	Total int64
	// Progress is called during the operation (optional).
	Progress ProgressFunc
}

// DecryptOptions configure decryption.
type DecryptOptions struct {
	// Passphrase is used if the file is passphrase-encrypted.
	Passphrase string
	// Total is the input size for progress reporting (≤0: unknown).
	Total int64
	// Progress is called during the operation (optional).
	Progress ProgressFunc
}

// PassphraseRecipient builds a scrypt recipient with the given work factor
// (0 → default), enforcing D-011 bounds.
func PassphraseRecipient(passphrase string, workFactor int) (*age.ScryptRecipient, error) {
	if passphrase == "" {
		return nil, ErrEmptyPassphrase
	}
	if workFactor == 0 {
		workFactor = DefaultWorkFactor
	}
	if workFactor < MinWorkFactor || workFactor > MaxWorkFactor {
		return nil, ErrWorkFactorRange
	}
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	r.SetWorkFactor(workFactor)
	return r, nil
}

// PassphraseIdentity builds a scrypt identity that refuses work factors above
// MaxWorkFactor (22, CLI parity).
func PassphraseIdentity(passphrase string) (*age.ScryptIdentity, error) {
	if passphrase == "" {
		return nil, ErrEmptyPassphrase
	}
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	id.SetMaxWorkFactor(MaxWorkFactor)
	return id, nil
}

func resolveRecipients(recipients []age.Recipient, opts Options) ([]age.Recipient, error) {
	if opts.Passphrase != "" {
		if len(recipients) > 0 {
			return nil, &MixError{Err: ErrPassphraseNotAlone}
		}
		r, err := PassphraseRecipient(opts.Passphrase, opts.WorkFactor)
		if err != nil {
			return nil, err
		}
		return []age.Recipient{r}, nil
	}
	if err := CheckRecipients(recipients); err != nil {
		return nil, err
	}
	return recipients, nil
}

// encryptWriter chains the age writer and (optionally) the armor writer.
type encryptWriter struct {
	w      io.WriteCloser
	armor  io.WriteCloser
	closed bool
}

func (e *encryptWriter) Write(p []byte) (int, error) { return e.w.Write(p) }

// Close finishes the age stream and then the armor (order matters).
func (e *encryptWriter) Close() error {
	if e.closed {
		return nil
	}
	e.closed = true
	if err := e.w.Close(); err != nil {
		return err
	}
	if e.armor != nil {
		return e.armor.Close()
	}
	return nil
}

// NewEncryptWriter returns a writer that encrypts to dst. The mixing rule is
// checked first. Close must be called to flush the final chunk (and armor);
// it does not close dst. Progress/Total/cancellation are not handled here
// (see Encrypt and EncryptToFile).
func NewEncryptWriter(dst io.Writer, recipients []age.Recipient, opts Options) (io.WriteCloser, error) {
	rs, err := resolveRecipients(recipients, opts)
	if err != nil {
		return nil, err
	}
	ew := &encryptWriter{}
	out := dst
	if opts.Armor {
		ew.armor = armor.NewWriter(dst)
		out = ew.armor
	}
	w, err := age.Encrypt(out, rs...)
	if err != nil {
		return nil, err
	}
	ew.w = w
	return ew, nil
}

// Encrypt streams src to dst encrypted to recipients (or opts.Passphrase).
// It returns the number of plaintext bytes read. On cancellation it returns
// ctx.Err() and dst holds partial output that the caller must discard.
func Encrypt(ctx context.Context, dst io.Writer, src io.Reader, recipients []age.Recipient, opts Options) (int64, error) {
	w, err := NewEncryptWriter(dst, recipients, opts)
	if err != nil {
		return 0, err
	}
	pr := newProgressReader(ctx, src, opts.Total, opts.Progress)
	n, err := io.Copy(w, pr)
	if err != nil {
		return n, err
	}
	if err := w.Close(); err != nil {
		return n, err
	}
	pr.finish()
	return n, nil
}

// DecryptResult describes a successful (or started) decryption.
type DecryptResult struct {
	Header *Header
	// Matched is the index in the identities slice of the identity that
	// unwrapped the file key, or -1 for the passphrase from DecryptOptions.
	Matched int
	// Written is the number of plaintext bytes produced (set by Decrypt and
	// the file helpers).
	Written int64
}

// IdentityError records a hard (non "wrong key") failure of one identity,
// e.g. a missing plugin or a cancelled PIN prompt. Other identities are still
// tried (D-009).
type IdentityError struct {
	Index int
	Err   error
}

func (e *IdentityError) Error() string { return fmt.Sprintf("key #%d: %v", e.Index, e.Err) }
func (e *IdentityError) Unwrap() error { return e.Err }

// NoMatchError is returned when no identity could unwrap the file key.
type NoMatchError struct {
	StanzaTypes []string
	// Tried is the number of identities tried.
	Tried int
	// Failures are identities that failed with something other than "wrong
	// key" (e.g. *plugin.NotFoundError).
	Failures []*IdentityError
	// Last is the last age.NoIdentityMatchError seen, if any.
	Last error
}

func (e *NoMatchError) Error() string {
	msg := "no identity matched any of the recipients"
	if len(e.Failures) > 0 {
		msg += fmt.Sprintf(" (%d key(s) failed: %v)", len(e.Failures), e.Failures[0].Err)
	}
	return msg
}

func (e *NoMatchError) Unwrap() []error {
	errs := make([]error, 0, len(e.Failures)+1)
	for _, f := range e.Failures {
		errs = append(errs, f)
	}
	if e.Last != nil {
		errs = append(errs, e.Last)
	}
	return errs
}

func isNative(id age.Identity) bool {
	switch id.(type) {
	case *age.X25519Identity, *age.HybridIdentity, *age.ScryptIdentity:
		return true
	}
	return false
}

// FindFileKey tries identities one at a time (native first, stable order)
// against a header (D-009). Unlike age.Decrypt, a hard failure of one
// identity (missing plugin, cancelled prompt) doesn't stop the others. It
// returns the file key, which the caller must zero after use, and the index
// of the matching identity. A bad header MAC after a successful unwrap is
// returned immediately (wrapping ErrHeaderMAC), and so is an invalid stanza
// reported by a native identity (wrapping ErrMalformedStanza), except for
// an scrypt work factor above the limit, which keeps age's own error.
func FindFileKey(ctx context.Context, h *Header, identities []age.Identity) ([]byte, int, error) {
	if len(identities) == 0 {
		return nil, -1, ErrNoIdentities
	}
	order := make([]int, 0, len(identities))
	for i, id := range identities {
		if isNative(id) {
			order = append(order, i)
		}
	}
	for i, id := range identities {
		if !isNative(id) {
			order = append(order, i)
		}
	}
	nm := &NoMatchError{StanzaTypes: h.Types()}
	for _, i := range order {
		if err := ctx.Err(); err != nil {
			return nil, -1, err
		}
		id := identities[i]
		if id == nil {
			continue
		}
		nm.Tried++
		key, err := age.DecryptHeader(h.Raw, id)
		if err == nil {
			return key, i, nil
		}
		var nim *age.NoIdentityMatchError
		switch {
		case errors.As(err, &nim):
			nm.Last = err
		case err.Error() == "bad header MAC":
			return nil, i, fmt.Errorf("%w: the file's header was changed or damaged", ErrHeaderMAC)
		case isNative(id) && !reWorkFactor.MatchString(err.Error()):
			return nil, i, fmt.Errorf("%w: %v", ErrMalformedStanza, err)
		default:
			nm.Failures = append(nm.Failures, &IdentityError{Index: i, Err: err})
		}
	}
	return nil, -1, nm
}

// NewDecryptReader parses the header of src, finds the file key (passphrase
// if the file is scrypt-only, otherwise the identities, D-009) and returns a
// reader of the plaintext. Plaintext returned by Read is authenticated chunk
// by chunk; only a nil error at io.EOF means the whole file is authentic, so
// file outputs must not be committed before that (D-013).
func NewDecryptReader(ctx context.Context, src io.Reader, identities []age.Identity, opts DecryptOptions) (io.Reader, *DecryptResult, error) {
	pr := newProgressReader(ctx, src, opts.Total, opts.Progress)
	h, stream, err := ReadHeader(pr)
	if err != nil {
		return nil, nil, err
	}
	res := &DecryptResult{Header: h, Matched: -1}
	key, idx, err := selectFileKey(ctx, h, identities, opts)
	if err != nil {
		return nil, res, err
	}
	res.Matched = idx
	r, err := age.Decrypt(stream, age.NewInjectedFileKeyIdentity(key))
	secure.Zero(key)
	if err != nil {
		return nil, res, err
	}
	return &finishingReader{r: r, pr: pr}, res, nil
}

// selectFileKey applies the D-009 order: a scrypt-only file uses the
// passphrase (or a caller-supplied ScryptIdentity); otherwise identities are
// tried one at a time. idx is -1 when the passphrase from opts matched.
func selectFileKey(ctx context.Context, h *Header, identities []age.Identity, opts DecryptOptions) ([]byte, int, error) {
	if h.IsPassphrase() && opts.Passphrase != "" {
		id, err := PassphraseIdentity(opts.Passphrase)
		if err != nil {
			return nil, -1, err
		}
		key, _, err := FindFileKey(ctx, h, []age.Identity{id})
		var nm *NoMatchError
		if errors.As(err, &nm) {
			// Surface age's own error ("incorrect passphrase", work factor).
			if len(nm.Failures) > 0 {
				return nil, -1, nm.Failures[0].Err
			}
			if nm.Last != nil {
				return nil, -1, nm.Last
			}
		}
		return key, -1, err
	}
	if h.IsPassphrase() && !hasScryptIdentity(identities) {
		return nil, -1, ErrPassphraseRequired
	}
	if !h.IsPassphrase() && opts.Passphrase != "" && len(identities) == 0 {
		return nil, -1, ErrNotPassphraseFile
	}
	return FindFileKey(ctx, h, identities)
}

func hasScryptIdentity(ids []age.Identity) bool {
	for _, id := range ids {
		if _, ok := id.(*age.ScryptIdentity); ok {
			return true
		}
	}
	return false
}

// finishingReader reports final progress at EOF.
type finishingReader struct {
	r  io.Reader
	pr *progressReader
}

func (f *finishingReader) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	if err == io.EOF {
		f.pr.finish()
	}
	return n, err
}

// Decrypt streams the plaintext of src into dst. On any error (including
// cancellation) dst may hold partial, unauthenticated-as-a-whole output that
// the caller must discard.
func Decrypt(ctx context.Context, dst io.Writer, src io.Reader, identities []age.Identity, opts DecryptOptions) (*DecryptResult, error) {
	r, res, err := NewDecryptReader(ctx, src, identities, opts)
	if err != nil {
		return res, err
	}
	n, err := io.Copy(dst, r)
	res.Written = n
	return res, err
}

// progressReader adds cancellation and throttled progress to a reader.
type progressReader struct {
	ctx      context.Context
	r        io.Reader
	total    int64
	fn       ProgressFunc
	mu       sync.Mutex
	n        int64
	last     time.Time
	finished bool
}

func newProgressReader(ctx context.Context, r io.Reader, total int64, fn ProgressFunc) *progressReader {
	if ctx == nil {
		ctx = context.Background()
	}
	if total <= 0 {
		total = -1
	}
	return &progressReader{ctx: ctx, r: r, total: total, fn: fn}
}

func (p *progressReader) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.r.Read(b)
	if n > 0 {
		p.mu.Lock()
		p.n += int64(n)
		if p.fn != nil && time.Since(p.last) >= ProgressInterval {
			p.last = time.Now()
			p.fn(p.n, p.total)
		}
		p.mu.Unlock()
	}
	return n, err
}

func (p *progressReader) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fn != nil && !p.finished {
		p.finished = true
		p.fn(p.n, p.total)
	}
}
