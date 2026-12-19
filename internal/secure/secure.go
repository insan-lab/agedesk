// Package secure provides atomic file writes with restrictive permissions
// (0600 on Unix, a protected owner+SYSTEM DACL on Windows) and best-effort
// zeroing of secret byte slices.
//
// Every output written by AgeDesk goes through this package: data is written to
// a temporary file in the destination directory, fsynced, and then renamed into
// place. Existing files are never replaced unless the caller explicitly asks for
// it (D-013).
package secure

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ErrExists is returned when the destination already exists and overwrite is
// false. It wraps fs.ErrExist, so errors.Is(err, fs.ErrExist) also holds.
var ErrExists = fmt.Errorf("destination already exists: %w", fs.ErrExist)

// ErrClosed is returned when writing to, or committing, an AtomicFile that was
// already committed or aborted.
var ErrClosed = errors.New("atomic file already committed or aborted")

// ErrPermsUnsupported is returned by RestrictPerms (and SupportsOwnerOnly reports
// false) when the file system can't store owner-only permissions, e.g. FAT/exFAT
// USB drives. Callers should warn the user that the file is readable by anyone
// with access to the drive (OQ-07).
var ErrPermsUnsupported = errors.New("this drive can't restrict who may read the file")

// tempPrefix marks AgeDesk temporary files so they're recognisable if a crash
// ever leaves one behind.
const tempPrefix = ".agedesk-tmp-"

// AtomicFile is a temporary file that becomes visible at its final path only
// on Commit. It is safe to call Abort after Commit (it's then a no-op), which
// allows `defer f.Abort()`.
type AtomicFile struct {
	mu        sync.Mutex
	f         *os.File
	tmp       string
	path      string
	secret    bool
	overwrite bool
	done      bool
}

// CreateAtomic returns a writer to a temp file in the same directory as path.
// Commit() renames it to path (no-clobber unless overwrite), Abort() removes
// the temp file. Used for streaming outputs.
func CreateAtomic(path string, secret, overwrite bool) (*AtomicFile, error) {
	if path == "" {
		return nil, errors.New("empty output path")
	}
	path = filepath.Clean(path)
	if !overwrite {
		if _, err := os.Lstat(path); err == nil {
			return nil, &fs.PathError{Op: "create", Path: path, Err: ErrExists}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	dir, base := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	// The temp name is derived from the target name but kept short.
	short := base
	if len(short) > 40 {
		short = short[:40]
	}
	short = strings.ReplaceAll(short, "*", "_")
	f, err := os.CreateTemp(dir, tempPrefix+short+"-*")
	if err != nil {
		return nil, err
	}
	af := &AtomicFile{f: f, tmp: f.Name(), path: path, secret: secret, overwrite: overwrite}
	Track(af.tmp)
	if secret {
		if err := restrictFile(f); err != nil && !errors.Is(err, ErrPermsUnsupported) {
			f.Close()
			os.Remove(af.tmp)
			return nil, fmt.Errorf("failed to restrict permissions: %w", err)
		}
	} else {
		if err := publicFile(f); err != nil {
			f.Close()
			os.Remove(af.tmp)
			return nil, err
		}
	}
	return af, nil
}

// Path returns the final destination path.
func (f *AtomicFile) Path() string { return f.path }

// TempPath returns the path of the temporary file (valid until Commit/Abort).
func (f *AtomicFile) TempPath() string { return f.tmp }

// Write writes to the temporary file.
func (f *AtomicFile) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return 0, ErrClosed
	}
	return f.f.Write(p)
}

// Commit fsyncs the temporary file and renames it to the final path. If the
// destination exists and overwrite was false, the temp file is removed and an
// error wrapping ErrExists is returned.
func (f *AtomicFile) Commit() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return ErrClosed
	}
	f.done = true
	defer Untrack(f.tmp)
	if err := f.f.Sync(); err != nil {
		f.f.Close()
		os.Remove(f.tmp)
		return err
	}
	if err := f.f.Close(); err != nil {
		os.Remove(f.tmp)
		return err
	}
	var err error
	if f.overwrite {
		err = renameReplace(f.tmp, f.path)
	} else {
		err = renameNoClobber(f.tmp, f.path)
	}
	if err != nil {
		os.Remove(f.tmp)
		return err
	}
	syncDir(filepath.Dir(f.path))
	return nil
}

// Abort closes and removes the temporary file. It is a no-op after Commit or
// a previous Abort.
func (f *AtomicFile) Abort() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.done {
		return nil
	}
	f.done = true
	defer Untrack(f.tmp)
	f.f.Close()
	if err := os.Remove(f.tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// WriteFileAtomic writes data via temp file in the same dir + fsync + rename.
// secret=true → 0600 on Unix, protected owner+SYSTEM DACL on Windows (OQ-07).
// Fails with ErrExists if path exists and overwrite==false.
func WriteFileAtomic(path string, data []byte, secret, overwrite bool) error {
	f, err := CreateAtomic(path, secret, overwrite)
	if err != nil {
		return err
	}
	defer f.Abort()
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Commit()
}

// RestrictPerms applies owner-only permissions to an existing file: mode 0600
// on Unix, a protected DACL granting only the current user and SYSTEM on
// Windows. It returns an error wrapping ErrPermsUnsupported when the file
// system can't store such permissions.
func RestrictPerms(path string) error {
	return restrictPath(path)
}

// SupportsOwnerOnly reports whether files created in dir can be restricted to
// the owner (false on FAT/exFAT and similar). The UI uses it to warn before
// saving secrets to such a drive.
func SupportsOwnerOnly(dir string) (bool, error) {
	f, err := os.CreateTemp(dir, tempPrefix+"probe-*")
	if err != nil {
		return false, err
	}
	name := f.Name()
	defer os.Remove(name)
	err = restrictFile(f)
	f.Close()
	if errors.Is(err, ErrPermsUnsupported) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// Zero overwrites b with zeros (best effort: the Go runtime may have copied
// the data elsewhere).
func Zero(b []byte) {
	clear(b)
	runtime.KeepAlive(b)
}
