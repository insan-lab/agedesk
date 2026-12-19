package pack

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// Default extraction limits (OQ-19). Callers may tighten them (e.g. to the
// free disk space).
const (
	DefaultMaxEntries   = 100_000
	DefaultMaxTotalSize = 1 << 40 // 1 TiB
	// DefaultMaxRatio caps unpacked:archive size for zips (F-05). Deflate reaches
	// ~1000:1 on zeros, ordinary data is under 20:1.
	DefaultMaxRatio = 200
	// ratioFloor: archives that unpack to less than this are never judged by ratio.
	ratioFloor = 64 << 20
)

// ExtractOptions configure extraction.
type ExtractOptions struct {
	// MaxEntries limits the number of archive entries (0 → default).
	MaxEntries int
	// MaxTotalSize limits the total extracted bytes (0 → default).
	MaxTotalSize int64
	// MaxRatio refuses a zip whose declared unpacked size exceeds this many
	// times its own size (0 → DefaultMaxRatio, <0 → no check).
	MaxRatio int
	// Progress reports extracted bytes (total -1 if unknown).
	Progress ProgressFunc
	// Private makes extracted files and folders owner-only (files 0600/0700,
	// folders 0700) on Unix, like crypt.DecryptFileOptions.Private (D-039).
	// On Windows the extracted tree inherits the destination's ACL either way.
	Private bool
	// StripRoot: if the archive has exactly one top-level folder (as AgeDesk's
	// own packs do), its content becomes the extracted folder instead of
	// nesting it as "name/name/…".
	StripRoot bool
}

func (o *ExtractOptions) limits() (int, int64) {
	n, s := o.MaxEntries, o.MaxTotalSize
	if n <= 0 {
		n = DefaultMaxEntries
	}
	if s <= 0 {
		s = DefaultMaxTotalSize
	}
	return n, s
}

// ExtractReport summarises an extraction.
type ExtractReport struct {
	// Dir is the final extracted folder (destDir/name).
	Dir     string
	Files   int
	Dirs    int
	Bytes   int64
	Skipped []Skipped
}

const stagingPrefix = ".agedesk-extract-"

// SafePath validates an archive entry name and returns it cleaned (forward
// slashes, no "." components). It rejects empty names, NUL bytes, absolute
// paths, drive letters, UNC paths, ".." components and — when goos is
// "windows" — names Windows can't represent safely (reserved device names,
// ':' alternate streams, trailing dots/spaces, <>"|?* and control chars).
// Backslashes are treated as separators.
func SafePath(name, goos string) (string, error) {
	bad := func(why string) (string, error) {
		return "", fmt.Errorf("%w: %q (%s)", ErrUnsafePath, name, why)
	}
	if name == "" {
		return bad("empty name")
	}
	if strings.IndexByte(name, 0) >= 0 {
		return bad("NUL byte")
	}
	n := strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(n, "/") {
		return bad("absolute path")
	}
	if len(n) >= 2 && n[1] == ':' && ((n[0] >= 'a' && n[0] <= 'z') || (n[0] >= 'A' && n[0] <= 'Z')) {
		return bad("drive letter")
	}
	var parts []string
	for _, c := range strings.Split(n, "/") {
		switch c {
		case "", ".":
			continue
		case "..":
			return bad("parent directory reference")
		}
		if goos == "windows" {
			if err := windowsComponentOK(c); err != "" {
				return bad(err)
			}
		}
		parts = append(parts, c)
	}
	if len(parts) == 0 {
		return bad("empty name")
	}
	return strings.Join(parts, "/"), nil
}

var windowsReserved = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	"COM¹": true, "COM²": true, "COM³": true, "LPT¹": true, "LPT²": true, "LPT³": true,
}

func windowsComponentOK(c string) string {
	for _, r := range c {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return "character not allowed on Windows"
		}
	}
	if strings.HasSuffix(c, ".") || strings.HasSuffix(c, " ") {
		return "trailing dot or space"
	}
	stem := c
	if i := strings.IndexByte(stem, '.'); i >= 0 {
		stem = stem[:i]
	}
	if windowsReserved[strings.ToUpper(strings.TrimRight(stem, " "))] {
		return "reserved Windows device name"
	}
	return ""
}

// FolderName suggests the extracted folder name for an archive file name:
// "contracts.tar.age" → "contracts", "x.zip" → "x".
func FolderName(archivePath string) string {
	b := filepath.Base(archivePath)
	lower := strings.ToLower(b)
	for _, s := range []string{".age", ".tar", ".zip"} {
		if strings.HasSuffix(lower, s) && len(b) > len(s) {
			b, lower = b[:len(b)-len(s)], lower[:len(lower)-len(s)]
		}
	}
	if b == "" || b == "." || b == ".." {
		b = "extracted"
	}
	return b
}

// extractor writes entries below a staging folder through os.Root, which
// also refuses symlink escapes (none are ever created).
type extractor struct {
	ctx      context.Context
	root     *os.Root
	staging  string
	rep      *ExtractReport
	maxN     int
	maxSize  int64
	entries  int
	prog     *progress
	modTimes map[string]time.Time
	private  bool
	strip    bool
}

func newExtractor(ctx context.Context, destDir, name string, opts ExtractOptions, total int64) (*extractor, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, err := SafePath(name, runtime.GOOS); err != nil || strings.ContainsAny(name, `/\`) {
		return nil, fmt.Errorf("invalid folder name %q: %w", name, ErrUnsafePath)
	}
	final := filepath.Join(destDir, name)
	if _, err := os.Lstat(final); err == nil {
		s, _ := crypt.AvailableName(final)
		return nil, &crypt.ExistsError{Path: final, Suggestion: s}
	}
	staging, err := os.MkdirTemp(destDir, stagingPrefix+"*")
	if err != nil {
		return nil, err
	}
	secure.Track(staging)
	root, err := os.OpenRoot(staging)
	if err != nil {
		os.RemoveAll(staging)
		secure.Untrack(staging)
		return nil, err
	}
	n, s := opts.limits()
	return &extractor{
		ctx: ctx, root: root, staging: staging,
		rep:  &ExtractReport{Dir: final},
		maxN: n, maxSize: s,
		prog:     &progress{fn: opts.Progress, total: total},
		modTimes: map[string]time.Time{},
		private:  opts.Private,
		strip:    opts.StripRoot,
	}, nil
}

func (e *extractor) abort() {
	e.root.Close()
	os.RemoveAll(e.staging)
	secure.Untrack(e.staging)
}

func (e *extractor) skip(name, reason string) {
	e.rep.Skipped = append(e.rep.Skipped, Skipped{name, reason})
}

func (e *extractor) count() error {
	e.entries++
	if e.entries > e.maxN {
		return fmt.Errorf("%w (limit %d)", ErrTooManyEntries, e.maxN)
	}
	return e.ctx.Err()
}

// dirPerm is the mode for extracted folders.
func (e *extractor) dirPerm() fs.FileMode {
	if e.private {
		return 0o700
	}
	return 0o755
}

func (e *extractor) mkdir(name string, mt time.Time) error {
	if err := e.root.MkdirAll(filepath.FromSlash(name), e.dirPerm()); err != nil {
		e.skip(name, "can't create folder: "+err.Error())
		return nil
	}
	e.rep.Dirs++
	if !mt.IsZero() {
		e.modTimes[name] = mt
	}
	return nil
}

// file extracts one regular file of declared size (-1: unknown) from r.
func (e *extractor) file(name string, mode fs.FileMode, mt time.Time, size int64, r io.Reader) error {
	if size > e.maxSize-e.rep.Bytes {
		return fmt.Errorf("%w (limit %d bytes)", ErrTooLarge, e.maxSize)
	}
	if dir := path.Dir(name); dir != "." {
		if err := e.root.MkdirAll(filepath.FromSlash(dir), e.dirPerm()); err != nil {
			e.skip(name, "can't create parent folder: "+err.Error())
			return nil
		}
	}
	perm := (mode.Perm() & 0o755) | 0o600
	if e.private {
		perm &= 0o700
	}
	f, err := e.root.OpenFile(filepath.FromSlash(name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			e.skip(name, "duplicate entry")
		} else {
			e.skip(name, "can't create file: "+err.Error())
		}
		return nil
	}
	limit := e.maxSize - e.rep.Bytes
	if size >= 0 {
		limit = min(limit, size)
	}
	n, err := io.Copy(f, &ctxReader{ctx: e.ctx, r: io.LimitReader(r, limit+1), p: e.prog})
	cerr := f.Close()
	e.rep.Bytes += n
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	if n > limit {
		if size >= 0 && n > size {
			return fmt.Errorf("entry %q is larger than declared: %w", name, ErrUnsafePath)
		}
		return fmt.Errorf("%w (limit %d bytes)", ErrTooLarge, e.maxSize)
	}
	e.rep.Files++
	if !mt.IsZero() {
		e.root.Chtimes(filepath.FromSlash(name), mt, mt)
	}
	return nil
}

// commit renames the staging folder to its final name (no-clobber).
func (e *extractor) commit() error {
	defer secure.Untrack(e.staging)
	for name, mt := range e.modTimes {
		e.root.Chtimes(filepath.FromSlash(name), mt, mt)
	}
	e.root.Close()
	src := e.staging
	if es, err := os.ReadDir(e.staging); err == nil && e.strip && len(es) == 1 && es[0].IsDir() {
		src = filepath.Join(e.staging, es[0].Name())
	}
	os.Chmod(src, e.dirPerm())
	err := renameDirNoClobber(src, e.rep.Dir)
	if src != e.staging {
		os.RemoveAll(e.staging) // the now empty wrapper
	}
	if err != nil {
		os.RemoveAll(e.staging)
		if errors.Is(err, fs.ErrExist) || errors.Is(err, secure.ErrExists) {
			s, _ := crypt.AvailableName(e.rep.Dir)
			return &crypt.ExistsError{Path: e.rep.Dir, Suggestion: s}
		}
		return err
	}
	e.prog.finish()
	return nil
}

// ExtractTar extracts a tar stream into destDir/name. Entries go to a hidden
// staging folder inside destDir, r is drained to EOF (so an age stream is
// fully authenticated), and only then the folder is renamed into place
// (D-023). Entries with unsafe paths (SafePath), symlinks, hard links,
// devices and other special entries are refused and listed in Skipped;
// duplicate names are never overwritten. Exceeding the entry/size limits is
// an error. On any error the staging folder is removed.
func ExtractTar(ctx context.Context, r io.Reader, destDir, name string, opts ExtractOptions) (*ExtractReport, error) {
	e, err := newExtractor(ctx, destDir, name, opts, -1)
	if err != nil {
		return nil, err
	}
	rep, err := e.tar(r)
	if err != nil {
		e.abort()
		return nil, err
	}
	return rep, nil
}

func (e *extractor) tar(r io.Reader) (*ExtractReport, error) {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return nil, err
		}
		if err := e.count(); err != nil {
			return nil, err
		}
		name, perr := SafePath(h.Name, runtime.GOOS)
		switch h.Typeflag {
		case tar.TypeDir:
			if perr != nil {
				e.skip(h.Name, "unsafe path (refused)")
				continue
			}
			if err := e.mkdir(name, h.ModTime); err != nil {
				return nil, err
			}
		case tar.TypeReg, tar.TypeRegA:
			if perr != nil {
				e.skip(h.Name, "unsafe path (refused)")
				continue
			}
			if err := e.file(name, h.FileInfo().Mode(), h.ModTime, h.Size, tr); err != nil {
				return nil, err
			}
		case tar.TypeSymlink:
			e.skip(h.Name, "symbolic link")
		case tar.TypeLink:
			e.skip(h.Name, "hard link")
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			e.skip(h.Name, "device or pipe")
		default:
			e.skip(h.Name, fmt.Sprintf("unsupported entry type %q", h.Typeflag))
		}
	}
	// Drain the rest so the whole (age) stream is authenticated before the
	// folder becomes visible.
	if _, err := io.Copy(io.Discard, &ctxReader{ctx: e.ctx, r: r}); err != nil {
		return nil, err
	}
	if err := e.commit(); err != nil {
		return nil, err
	}
	return e.rep, nil
}

// ExtractZip extracts a zip archive (random access) into destDir/name with
// the same rules as ExtractTar. With crypt.NewReaderAt every byte read is
// authenticated before use.
func ExtractZip(ctx context.Context, ra io.ReaderAt, size int64, destDir, name string, opts ExtractOptions) (*ExtractReport, error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	maxN, maxSize := opts.limits()
	if len(zr.File) > maxN {
		return nil, fmt.Errorf("%w (limit %d)", ErrTooManyEntries, maxN)
	}
	var total uint64
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > uint64(maxSize) {
			return nil, fmt.Errorf("%w (limit %d bytes)", ErrTooLarge, maxSize)
		}
	}
	ratio := opts.MaxRatio
	if ratio == 0 {
		ratio = DefaultMaxRatio
	}
	if ratio > 0 && total > ratioFloor && total > uint64(ratio)*uint64(max(size, 1)) {
		return nil, fmt.Errorf("%w (more than %d:1)", ErrCompressionBomb, ratio)
	}
	e, err := newExtractor(ctx, destDir, name, opts, int64(total))
	if err != nil {
		return nil, err
	}
	if err := e.zip(zr); err != nil {
		e.abort()
		return nil, err
	}
	if err := e.commit(); err != nil {
		return nil, err
	}
	return e.rep, nil
}

func (e *extractor) zip(zr *zip.Reader) error {
	for _, f := range zr.File {
		if err := e.count(); err != nil {
			return err
		}
		mode := f.Mode()
		name, perr := SafePath(f.Name, runtime.GOOS)
		switch {
		case mode&fs.ModeSymlink != 0:
			e.skip(f.Name, "symbolic link")
		case mode.IsDir() || strings.HasSuffix(f.Name, "/"):
			if perr != nil {
				e.skip(f.Name, "unsafe path (refused)")
				continue
			}
			if err := e.mkdir(name, f.Modified); err != nil {
				return err
			}
		case mode.IsRegular():
			if perr != nil {
				e.skip(f.Name, "unsafe path (refused)")
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return err
			}
			err = e.file(name, mode, f.Modified, int64(f.UncompressedSize64), rc)
			rc.Close()
			if err != nil {
				return err
			}
		default:
			e.skip(f.Name, "special file")
		}
	}
	return nil
}

// Entry is one archive entry, for listing without extracting.
type Entry struct {
	Name    string
	Size    int64
	Dir     bool
	ModTime time.Time
	// Skip is non-empty if extraction would skip or reject this entry.
	Skip string
}

// ListTar lists a tar stream (reads it to the end).
func ListTar(r io.Reader, max int) ([]Entry, error) {
	if max <= 0 {
		max = DefaultMaxEntries
	}
	var out []Entry
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return out, err
		}
		if len(out) >= max {
			return out, ErrTooManyEntries
		}
		e := Entry{Name: h.Name, Size: h.Size, Dir: h.Typeflag == tar.TypeDir, ModTime: h.ModTime}
		if _, err := SafePath(h.Name, runtime.GOOS); err != nil {
			e.Skip = "unsafe path"
		} else if h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA {
			e.Skip = "not a regular file or folder"
		}
		out = append(out, e)
	}
}

// ListZip lists a zip archive via random access.
func ListZip(ra io.ReaderAt, size int64) ([]Entry, error) {
	zr, err := zip.NewReader(ra, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, err
	}
	var out []Entry
	for _, f := range zr.File {
		m := f.Mode()
		e := Entry{Name: f.Name, Size: int64(f.UncompressedSize64), Dir: m.IsDir(), ModTime: f.Modified}
		if _, err := SafePath(f.Name, runtime.GOOS); err != nil {
			e.Skip = "unsafe path"
		} else if !m.IsDir() && !m.IsRegular() {
			e.Skip = "not a regular file or folder"
		}
		out = append(out, e)
	}
	return out, nil
}

// DecryptAndExtract decrypts the age file at agePath and extracts the archive
// inside it into destDir/name ("" → FolderName(agePath)). Binary files are
// opened with random access (zip or tar); armored files are streamed (tar
// only). ErrNotArchive is returned if the plaintext is neither tar nor zip.
func DecryptAndExtract(ctx context.Context, agePath, destDir, name string, ids []age.Identity, dopts crypt.DecryptOptions, eopts ExtractOptions) (*ExtractReport, *crypt.DecryptResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if name == "" {
		name = FolderName(agePath)
	}
	if final := filepath.Join(destDir, name); fileExists(final) {
		s, _ := crypt.AvailableName(final)
		return nil, nil, &crypt.ExistsError{Path: final, Suggestion: s}
	}
	f, err := os.Open(agePath)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	prefix := make([]byte, 2048)
	n, _ := f.ReadAt(prefix, 0)
	if !crypt.IsArmored(prefix[:n]) {
		ra, size, res, err := crypt.NewReaderAt(ctx, f, fi.Size(), ids, dopts)
		if err != nil {
			return nil, res, err
		}
		head := make([]byte, min(size, DetectSize))
		if _, err := ra.ReadAt(head, 0); err != nil && err != io.EOF {
			return nil, res, err
		}
		switch Detect(head) {
		case FormatZip:
			rep, err := ExtractZip(ctx, ra, size, destDir, name, eopts)
			return rep, res, err
		case FormatTar:
			eopts.Progress = withTotal(eopts.Progress, size)
			rep, err := ExtractTar(ctx, io.NewSectionReader(ra, 0, size), destDir, name, eopts)
			return rep, res, err
		default:
			return nil, res, ErrNotArchive
		}
	}
	r, res, err := crypt.NewDecryptReader(ctx, f, ids, dopts)
	if err != nil {
		return nil, res, err
	}
	br := bufio.NewReaderSize(r, 64*1024)
	head, _ := br.Peek(DetectSize)
	switch Detect(head) {
	case FormatTar:
		rep, err := ExtractTar(ctx, br, destDir, name, eopts)
		return rep, res, err
	case FormatZip:
		return nil, res, ErrZipArmored
	default:
		return nil, res, ErrNotArchive
	}
}

func withTotal(fn ProgressFunc, total int64) ProgressFunc {
	if fn == nil {
		return nil
	}
	return func(done, _ int64) { fn(done, total) }
}

func fileExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}
