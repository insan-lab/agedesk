//go:build windows

package pack

import (
	"errors"
	"io/fs"

	"golang.org/x/sys/windows"
)

// renameDirNoClobber renames a folder; without MOVEFILE_REPLACE_EXISTING the
// move fails if newpath exists.
func renameDirNoClobber(oldpath, newpath string) error {
	from, err := windows.UTF16PtrFromString(oldpath)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(newpath)
	if err != nil {
		return err
	}
	err = windows.MoveFileEx(from, to, 0)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
		return &fs.PathError{Op: "rename", Path: newpath, Err: fs.ErrExist}
	}
	if err != nil {
		return &fs.PathError{Op: "rename", Path: newpath, Err: err}
	}
	return nil
}
