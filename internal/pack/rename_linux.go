//go:build linux

package pack

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/unix"
)

// renameDirNoClobber renames a folder, failing if newpath exists (even as an
// empty folder, which plain rename(2) would replace).
func renameDirNoClobber(oldpath, newpath string) error {
	err := unix.Renameat2(unix.AT_FDCWD, oldpath, unix.AT_FDCWD, newpath, unix.RENAME_NOREPLACE)
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.EEXIST) {
		return &fs.PathError{Op: "rename", Path: newpath, Err: fs.ErrExist}
	}
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) {
		if _, err := os.Lstat(newpath); err == nil {
			return &fs.PathError{Op: "rename", Path: newpath, Err: fs.ErrExist}
		}
		return os.Rename(oldpath, newpath)
	}
	return &fs.PathError{Op: "rename", Path: newpath, Err: err}
}
