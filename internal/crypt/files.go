package crypt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// ErrSameFile is returned when the output path refers to the input file.
var ErrSameFile = errors.New("the output would overwrite the input file")

// ExistsError reports that the output exists (no silent overwrites, D-013).
// Suggestion is a free alternative name per OQ-20 ("name (2).ext.age").
type ExistsError struct {
	Path       string
	Suggestion string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("%q already exists", e.Path)
}

func (e *ExistsError) Unwrap() error { return secure.ErrExists }

// FileOptions configure EncryptFile / EncryptToFile.
type FileOptions struct {
	Options
	// Overwrite replaces an existing output (still via temp file + rename).
	Overwrite bool
}

// DecryptFileOptions configure DecryptFile / DecryptToFile.
type DecryptFileOptions struct {
	DecryptOptions
	// Overwrite replaces an existing output (still via temp file + rename).
	Overwrite bool
	// Private writes the plaintext with owner-only permissions. The GUI
	// default is DefaultPrivateOutput (D-039).
	Private bool
}

// EncryptedName is the default output name for encrypting path: "name.ext.age"
// for both binary and armored output (OQ-20).
func EncryptedName(path string) string { return path + ".age" }

// DecryptedName is the default output name for decrypting path: ".age" is
// stripped; other names get ".decrypted" appended (see OPEN-QUESTIONS).
func DecryptedName(path string) string {
	base := filepath.Base(path)
	if len(base) > 4 && strings.EqualFold(base[len(base)-4:], ".age") {
		return path[:len(path)-4]
	}
	return path + ".decrypted"
}

var compoundExts = []string{".tar.gz", ".tar.xz", ".tar.bz2", ".tar.zst"}

// splitName splits a base name into a stem and its extension(s), keeping a
// trailing ".age" with the extension: "report.pdf.age" → "report", ".pdf.age".
func splitName(base string) (stem, ext string) {
	rest, suffix := base, ""
	if len(rest) > 4 && strings.EqualFold(rest[len(rest)-4:], ".age") {
		rest, suffix = rest[:len(rest)-4], rest[len(rest)-4:]
	}
	lower := strings.ToLower(rest)
	for _, c := range compoundExts {
		if strings.HasSuffix(lower, c) && len(rest) > len(c) {
			return rest[:len(rest)-len(c)], rest[len(rest)-len(c):] + suffix
		}
	}
	e := filepath.Ext(rest)
	if e == rest || e == "" { // ".bashrc" or no extension
		return rest, suffix
	}
	return rest[:len(rest)-len(e)], e + suffix
}

// AlternativeName returns the n-th alternative for path (n ≥ 2):
// "dir/report.pdf.age" → "dir/report (2).pdf.age".
func AlternativeName(path string, n int) string {
	dir, base := filepath.Split(path)
	stem, ext := splitName(base)
	return dir + fmt.Sprintf("%s (%d)%s", stem, n, ext)
}

// AvailableName returns path if nothing exists there, otherwise the first free
// AlternativeName (the check is advisory; the atomic commit is no-clobber).
func AvailableName(path string) (string, error) {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return path, nil
	}
	for n := 2; n < 10000; n++ {
		p := AlternativeName(path, n)
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) {
			return p, nil
		}
	}
	return "", fmt.Errorf("no free name for %q", path)
}

func existsError(path string) error {
	s, _ := AvailableName(path)
	return &ExistsError{Path: path, Suggestion: s}
}

func createOutput(outPath string, secret, overwrite bool) (*secure.AtomicFile, error) {
	f, err := secure.CreateAtomic(outPath, secret, overwrite)
	if errors.Is(err, secure.ErrExists) {
		return nil, existsError(outPath)
	}
	return f, err
}

func commitOutput(f *secure.AtomicFile) error {
	err := f.Commit()
	if errors.Is(err, secure.ErrExists) {
		return existsError(f.Path())
	}
	return err
}

func checkNotSame(inPath, outPath string) error {
	in, err := os.Stat(inPath)
	if err != nil {
		return err
	}
	if out, err := os.Stat(outPath); err == nil && os.SameFile(in, out) {
		return ErrSameFile
	}
	if filepath.Clean(inPath) == filepath.Clean(outPath) {
		return ErrSameFile
	}
	return nil
}

// EncryptToFile creates outPath atomically and lets produce stream plaintext
// into the encrypting writer (used for files and for streamed folders). On
// error or cancellation the partial output is removed. Progress counts
// plaintext bytes written by produce.
func EncryptToFile(ctx context.Context, outPath string, recipients []age.Recipient, opts FileOptions, produce func(w io.Writer) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	// Validate recipients before touching the disk.
	if _, err := resolveRecipients(recipients, opts.Options); err != nil {
		return err
	}
	out, err := createOutput(outPath, false, opts.Overwrite)
	if err != nil {
		return err
	}
	defer out.Abort()
	ew, err := NewEncryptWriter(out, recipients, opts.Options)
	if err != nil {
		return err
	}
	pw := &progressWriter{ctx: ctx, w: ew, total: opts.Total, fn: opts.Progress}
	if pw.total <= 0 {
		pw.total = -1
	}
	if err := produce(pw); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ew.Close(); err != nil {
		return err
	}
	pw.finish()
	return commitOutput(out)
}

// EncryptFile encrypts inPath to outPath ("" → EncryptedName(inPath)) and
// returns the output path. It never overwrites the input, and never an
// existing file unless opts.Overwrite (then still atomically).
func EncryptFile(ctx context.Context, inPath, outPath string, recipients []age.Recipient, opts FileOptions) (string, error) {
	if outPath == "" {
		outPath = EncryptedName(inPath)
	}
	if err := checkNotSame(inPath, outPath); err != nil {
		return "", err
	}
	in, err := os.Open(inPath)
	if err != nil {
		return "", err
	}
	defer in.Close()
	if fi, err := in.Stat(); err == nil {
		if fi.IsDir() {
			return "", fmt.Errorf("%q is a folder: %w", inPath, fs.ErrInvalid)
		}
		if opts.Total <= 0 && fi.Mode().IsRegular() {
			opts.Total = fi.Size()
		}
	}
	err = EncryptToFile(ctx, outPath, recipients, opts, func(w io.Writer) error {
		_, err := io.Copy(w, in)
		return err
	})
	if err != nil {
		return "", err
	}
	return outPath, nil
}

// DecryptToFile decrypts src into outPath. The output is renamed into place
// only after the whole stream authenticated to EOF (D-013); on any error or
// cancellation the partial output is removed.
func DecryptToFile(ctx context.Context, src io.Reader, outPath string, identities []age.Identity, opts DecryptFileOptions) (*DecryptResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	r, res, err := NewDecryptReader(ctx, src, identities, opts.DecryptOptions)
	if err != nil {
		return res, err
	}
	out, err := createOutput(outPath, opts.Private, opts.Overwrite)
	if err != nil {
		return res, err
	}
	defer out.Abort()
	n, err := io.Copy(out, r)
	res.Written = n
	if err != nil {
		return res, err
	}
	return res, commitOutput(out)
}

// DecryptFile decrypts inPath to outPath ("" → DecryptedName(inPath)) and
// returns the output path.
func DecryptFile(ctx context.Context, inPath, outPath string, identities []age.Identity, opts DecryptFileOptions) (string, *DecryptResult, error) {
	if outPath == "" {
		outPath = DecryptedName(inPath)
	}
	if err := checkNotSame(inPath, outPath); err != nil {
		return "", nil, err
	}
	if !opts.Overwrite {
		// Fail before asking for (and spending scrypt time on) keys.
		if _, err := os.Lstat(outPath); err == nil {
			return "", nil, existsError(outPath)
		}
	}
	in, err := os.Open(inPath)
	if err != nil {
		return "", nil, err
	}
	defer in.Close()
	if fi, err := in.Stat(); err == nil && opts.Total <= 0 && fi.Mode().IsRegular() {
		opts.Total = fi.Size()
	}
	res, err := DecryptToFile(ctx, in, outPath, identities, opts)
	if err != nil {
		return "", res, err
	}
	return outPath, res, nil
}

// progressWriter adds cancellation and throttled progress to a writer.
type progressWriter struct {
	ctx      context.Context
	w        io.Writer
	total    int64
	fn       ProgressFunc
	mu       sync.Mutex
	n        int64
	last     time.Time
	finished bool
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.w.Write(b)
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

func (p *progressWriter) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fn != nil && !p.finished {
		p.finished = true
		p.fn(p.n, p.total)
	}
}

// DefaultPrivateOutput is the default for DecryptFileOptions.Private (and
// pack.ExtractOptions.Private) in the GUI (D-039): decrypted output is
// owner-only (0600) on Linux/macOS; on Windows it keeps the folder's
// inherited ACL so sharing in Documents still works. An Advanced setting
// changes it.
const DefaultPrivateOutput = runtime.GOOS != "windows"
