//go:build !windows

package secure

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
)

func restrictFile(f *os.File) error {
	if err := f.Chmod(0o600); err != nil {
		if errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("%w: %v", ErrPermsUnsupported, err)
		}
		return err
	}
	return checkMode(f.Stat())
}

func restrictPath(path string) error {
	if err := os.Chmod(path, 0o600); err != nil {
		if errors.Is(err, syscall.EPERM) {
			return fmt.Errorf("%w: %v", ErrPermsUnsupported, err)
		}
		return err
	}
	return checkMode(os.Stat(path))
}

// checkMode verifies that the chmod actually took effect (some mounts, e.g.
// vfat, silently ignore it).
func checkMode(fi fs.FileInfo, err error) error {
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return ErrPermsUnsupported
	}
	return nil
}

// publicFile gives non-secret outputs ordinary permissions (0644);
// os.CreateTemp creates files as 0600.
func publicFile(f *os.File) error {
	return f.Chmod(0o644)
}

// renameNoClobber moves tmp to path, failing with ErrExists if path exists.
// link(2) fails atomically with EEXIST; file systems without hard links fall
// back to a check-then-rename (racy, but only against other local writers).
func renameNoClobber(tmp, path string) error {
	err := os.Link(tmp, path)
	if err == nil {
		return os.Remove(tmp)
	}
	if errors.Is(err, fs.ErrExist) {
		return &fs.PathError{Op: "rename", Path: path, Err: ErrExists}
	}
	// No hard links (FAT/exFAT): copy into an O_EXCL file. Not atomic, but it
	// can never replace a file that appeared meanwhile.
	return copyExclusive(tmp, path)
}

func copyExclusive(tmp, path string) error {
	in, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if errors.Is(err, fs.ErrExist) {
		return &fs.PathError{Op: "rename", Path: path, Err: ErrExists}
	}
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return err
	}
	return os.Remove(tmp)
}

func renameReplace(tmp, path string) error {
	return os.Rename(tmp, path)
}

func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	d.Sync()
	d.Close()
}

// FreeSpace returns the bytes available to this user on the volume holding dir.
func FreeSpace(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

func pidAlive(pid int) bool {
	if pid == os.Getpid() {
		return true
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// DisableCoreDumps stops a crash from writing process memory (keys, passphrases)
// to disk (F-11). Best effort; Windows has no equivalent switch here.
func DisableCoreDumps() {
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})
}
