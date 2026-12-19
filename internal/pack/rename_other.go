//go:build !linux && !windows

package pack

import (
	"io/fs"
	"os"
)

// renameDirNoClobber renames a folder after checking newpath is free (a race
// with an empty folder created meanwhile is possible on these platforms).
func renameDirNoClobber(oldpath, newpath string) error {
	if _, err := os.Lstat(newpath); err == nil {
		return &fs.PathError{Op: "rename", Path: newpath, Err: fs.ErrExist}
	}
	return os.Rename(oldpath, newpath)
}
