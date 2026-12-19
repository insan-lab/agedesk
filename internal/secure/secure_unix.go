//go:build !windows

package secure

import (
	"errors"
	"fmt"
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
	if _, serr := os.Lstat(path); serr == nil {
		return &fs.PathError{Op: "rename", Path: path, Err: ErrExists}
	}
	return os.Rename(tmp, path)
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
