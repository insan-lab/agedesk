//go:build windows

package secure

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// ownerOnlyACL builds a DACL with exactly two ACEs: full control for the
// current user and for SYSTEM (OQ-07). Administrators are not included.
func ownerOnlyACL() (*windows.ACL, error) {
	tok := windows.GetCurrentProcessToken()
	user, err := tok.GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("failed to get current user: %w", err)
	}
	system, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, fmt.Errorf("failed to get SYSTEM SID: %w", err)
	}
	entries := []windows.EXPLICIT_ACCESS{
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_USER,
				TrusteeValue: windows.TrusteeValueFromSID(user.User.Sid),
			},
		},
		{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       windows.NO_INHERITANCE,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_WELL_KNOWN_GROUP,
				TrusteeValue: windows.TrusteeValueFromSID(system),
			},
		},
	}
	return windows.ACLFromEntries(entries, nil)
}

// persistentACLs reports whether the volume holding the open file stores ACLs
// (false on FAT/exFAT).
func persistentACLs(f *os.File) (bool, error) {
	var flags uint32
	err := windows.GetVolumeInformationByHandle(windows.Handle(f.Fd()), nil, 0, nil, nil, &flags, nil, 0)
	if err != nil {
		return false, err
	}
	return flags&windows.FILE_PERSISTENT_ACLS != 0, nil
}

func applyACL(path string) error {
	acl, err := ownerOnlyACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil)
}

func restrictFile(f *os.File) error {
	ok, err := persistentACLs(f)
	if err == nil && !ok {
		return ErrPermsUnsupported
	}
	return applyACL(f.Name())
}

func restrictPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	ok, verr := persistentACLs(f)
	f.Close()
	if verr == nil && !ok {
		return ErrPermsUnsupported
	}
	return applyACL(path)
}

// publicFile: non-secret files keep the inherited ACL of the folder.
func publicFile(f *os.File) error { return nil }

func renameNoClobber(tmp, path string) error {
	from, err := windows.UTF16PtrFromString(tmp)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Without MOVEFILE_REPLACE_EXISTING the move fails if path exists.
	err = windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
		return &fs.PathError{Op: "rename", Path: path, Err: ErrExists}
	}
	if err != nil {
		return &fs.PathError{Op: "rename", Path: path, Err: err}
	}
	return nil
}

func renameReplace(tmp, path string) error {
	return os.Rename(tmp, path)
}

func syncDir(string) {}
