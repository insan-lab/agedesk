// Package pack streams a folder into a tar (default) or zip archive directly
// into an encrypting writer — never via a temporary plaintext file (OQ-04) —
// and safely extracts such archives (OQ-19, D-023).
package pack

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
)

// Format is an archive format.
type Format int

const (
	FormatNone Format = iota // not an archive (Detect only)
	FormatTar                // uncompressed POSIX tar (default, OQ-04)
	FormatZip                // zip (Advanced)
)

func (f Format) String() string {
	switch f {
	case FormatTar:
		return "tar"
	case FormatZip:
		return "zip"
	}
	return "none"
}

// Ext returns the file extension for the format (".tar", ".zip").
func (f Format) Ext() string {
	switch f {
	case FormatTar:
		return ".tar"
	case FormatZip:
		return ".zip"
	}
	return ""
}

// Errors.
var (
	ErrNotDir          = errors.New("not a folder")
	ErrFileChanged     = errors.New("a file changed while it was being packed")
	ErrNotArchive      = errors.New("the decrypted data is not a tar or zip archive")
	ErrZipArmored      = errors.New("zip archives in armored files can't be extracted; decrypt to a file first")
	ErrTooManyEntries  = errors.New("the archive has too many entries")
	ErrTooLarge        = errors.New("the archive is larger than the allowed size")
	ErrCompressionBomb = errors.New("the archive unpacks to far more than its own size")
	ErrUnsafePath      = errors.New("unsafe path in archive")
	ErrUnsupportedType = errors.New("unsupported archive format")
)

// ProgressFunc receives bytes processed and the total (-1 if unknown).
type ProgressFunc func(done, total int64)

// Options configure packing.
type Options struct {
	// Format is FormatTar (zero value means tar) or FormatZip.
	Format Format
	// Compress uses deflate for zip entries (off by default: compression
	// leaks information through the output size, OQ-04). Ignored for tar.
	Compress bool
	// Progress reports file content bytes written (total from Scan).
	Progress ProgressFunc
}

// Skipped describes an entry that was not packed or not extracted.
type Skipped struct {
	Path   string
	Reason string
}

// Report summarises a pack operation.
type Report struct {
	Files   int
	Dirs    int
	Bytes   int64
	Skipped []Skipped
}

// Scan walks root like Write would, returning the number of regular files and
// their total size (for progress totals and confirmations). Symlinks are not
// followed.
func Scan(root string) (files int, total int64, err error) {
	if err := checkDir(root); err != nil {
		return 0, 0, err
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			files++
			total += fi.Size()
		}
		return nil
	})
	return files, total, err
}

func checkDir(root string) error {
	fi, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%q: %w", root, ErrNotDir)
	}
	return nil
}

// ArchiveName returns the archive file name for a folder: "contracts" →
// "contracts.tar". The encrypted output is crypt.EncryptedName of that.
func ArchiveName(root string, f Format) string {
	if f == FormatNone {
		f = FormatTar
	}
	return filepath.Clean(root) + f.Ext()
}

// Write streams the folder root as an archive into w. Entry names are
// "<base of root>/<relative path>" with forward slashes. Symlinks, devices,
// sockets and pipes are skipped and reported (never followed). Owner names and
// IDs are not recorded.
func Write(ctx context.Context, w io.Writer, root string, opts Options) (*Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := checkDir(root); err != nil {
		return nil, err
	}
	root = filepath.Clean(root)
	base := filepath.Base(root)
	if base == "." || base == string(filepath.Separator) || base == "" || strings.HasSuffix(base, ":") {
		base = "folder"
	}
	var total int64 = -1
	if opts.Progress != nil {
		if _, t, err := Scan(root); err == nil {
			total = t
		}
	}
	pw := &progress{fn: opts.Progress, total: total}
	rep := &Report{}

	var aw archiveWriter
	switch opts.Format {
	case FormatTar, FormatNone:
		aw = &tarWriter{tw: tar.NewWriter(w)}
	case FormatZip:
		aw = &zipWriter{zw: zip.NewWriter(w), compress: opts.Compress}
	default:
		return nil, ErrUnsupportedType
	}

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		name := base
		if rel != "." {
			name = base + "/" + filepath.ToSlash(rel)
		}
		switch {
		case d.IsDir():
			fi, err := d.Info()
			if err != nil {
				return err
			}
			rep.Dirs++
			return aw.dir(name, fi)
		case d.Type().IsRegular():
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if err := writeFile(ctx, aw, p, name, fi, pw); err != nil {
				return err
			}
			rep.Files++
			rep.Bytes += fi.Size()
			return nil
		case d.Type()&fs.ModeSymlink != 0:
			rep.Skipped = append(rep.Skipped, Skipped{name, "symbolic link (not followed)"})
		default:
			rep.Skipped = append(rep.Skipped, Skipped{name, "special file (device, socket or pipe)"})
		}
		return nil
	})
	if err != nil {
		return rep, err
	}
	if err := aw.close(); err != nil {
		return rep, err
	}
	pw.finish()
	return rep, nil
}

func writeFile(ctx context.Context, aw archiveWriter, path, name string, fi fs.FileInfo, pw *progress) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	// Re-stat the opened file so the size matches what we read.
	ofi, err := f.Stat()
	if err != nil {
		return err
	}
	if !ofi.Mode().IsRegular() {
		return fmt.Errorf("%q: %w", path, ErrFileChanged)
	}
	dst, err := aw.file(name, ofi)
	if err != nil {
		return err
	}
	n, err := io.CopyN(dst, &ctxReader{ctx: ctx, r: f, p: pw}, ofi.Size())
	if err != nil && err != io.EOF {
		return err
	}
	if n != ofi.Size() {
		return fmt.Errorf("%q shrank: %w", path, ErrFileChanged)
	}
	if m, _ := f.Read(make([]byte, 1)); m > 0 {
		return fmt.Errorf("%q grew: %w", path, ErrFileChanged)
	}
	return nil
}

type archiveWriter interface {
	dir(name string, fi fs.FileInfo) error
	file(name string, fi fs.FileInfo) (io.Writer, error)
	close() error
}

type tarWriter struct{ tw *tar.Writer }

func (t *tarWriter) header(name string, fi fs.FileInfo) (*tar.Header, error) {
	h, err := tar.FileInfoHeader(fi, "")
	if err != nil {
		return nil, err
	}
	h.Name = name
	// Privacy: don't record local user/group names or IDs.
	h.Uid, h.Gid, h.Uname, h.Gname = 0, 0, "", ""
	h.AccessTime, h.ChangeTime = time.Time{}, time.Time{}
	h.Mode &= 0o777
	return h, nil
}

func (t *tarWriter) dir(name string, fi fs.FileInfo) error {
	h, err := t.header(name+"/", fi)
	if err != nil {
		return err
	}
	return t.tw.WriteHeader(h)
}

func (t *tarWriter) file(name string, fi fs.FileInfo) (io.Writer, error) {
	h, err := t.header(name, fi)
	if err != nil {
		return nil, err
	}
	return t.tw, t.tw.WriteHeader(h)
}

func (t *tarWriter) close() error { return t.tw.Close() }

type zipWriter struct {
	zw       *zip.Writer
	compress bool
}

func (z *zipWriter) dir(name string, fi fs.FileInfo) error {
	h, err := zip.FileInfoHeader(fi)
	if err != nil {
		return err
	}
	h.Name = name + "/"
	h.Method = zip.Store
	_, err = z.zw.CreateHeader(h)
	return err
}

func (z *zipWriter) file(name string, fi fs.FileInfo) (io.Writer, error) {
	h, err := zip.FileInfoHeader(fi)
	if err != nil {
		return nil, err
	}
	h.Name = name
	h.Method = zip.Store
	if z.compress {
		h.Method = zip.Deflate
	}
	return z.zw.CreateHeader(h)
}

func (z *zipWriter) close() error { return z.zw.Close() }

// EncryptDir streams the folder root into an encrypted archive at outPath
// ("" → crypt.EncryptedName(ArchiveName(root, opts.Format))), via
// crypt.EncryptToFile: no plaintext ever touches the disk, and the partial
// output is removed on error or cancellation. Progress uses opts.Progress.
func EncryptDir(ctx context.Context, root, outPath string, recipients []age.Recipient, opts Options, fopts crypt.FileOptions) (string, *Report, error) {
	if err := checkDir(root); err != nil {
		return "", nil, err
	}
	if outPath == "" {
		outPath = crypt.EncryptedName(ArchiveName(root, opts.Format))
	}
	if abs, err := filepath.Abs(outPath); err == nil {
		if rootAbs, err := filepath.Abs(root); err == nil && strings.HasPrefix(abs, rootAbs+string(filepath.Separator)) {
			return "", nil, fmt.Errorf("the output can't be inside the folder being encrypted: %w", crypt.ErrSameFile)
		}
	}
	var rep *Report
	err := crypt.EncryptToFile(ctx, outPath, recipients, fopts, func(w io.Writer) error {
		var err error
		rep, err = Write(ctx, w, root, opts)
		return err
	})
	if err != nil {
		return "", rep, err
	}
	return outPath, rep, nil
}

// DetectSize is the prefix length Detect needs.
const DetectSize = 512

// Detect reports whether a decrypted stream prefix is a tar or zip archive.
func Detect(prefix []byte) Format {
	if len(prefix) >= 4 && (bytes.HasPrefix(prefix, []byte("PK\x03\x04")) ||
		bytes.HasPrefix(prefix, []byte("PK\x05\x06")) || bytes.HasPrefix(prefix, []byte("PK\x07\x08"))) {
		return FormatZip
	}
	if len(prefix) >= 262 && string(prefix[257:262]) == "ustar" {
		return FormatTar
	}
	return FormatNone
}

type progress struct {
	mu       sync.Mutex
	fn       ProgressFunc
	n, total int64
	last     time.Time
	finished bool
}

func (p *progress) add(n int) {
	if p == nil || p.fn == nil || n == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.n += int64(n)
	if time.Since(p.last) >= crypt.ProgressInterval {
		p.last = time.Now()
		p.fn(p.n, p.total)
	}
}

func (p *progress) finish() {
	if p == nil || p.fn == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.finished {
		p.finished = true
		p.fn(p.n, p.total)
	}
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
	p   *progress
}

func (c *ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(b)
	c.p.add(n)
	return n, err
}
