package vault

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// AsidePrefix starts the name of the folder MoveAside creates.
const AsidePrefix = "old-vault-"

// MoveAside locks the vault and moves its files (vault.age, the .bak, the
// public index and the SSH key files) into a new folder
// "old-vault-<date>-<time>" inside the data dir, so a new vault can be
// created ("Forgot your passphrase? Start over from a backup", OQ-45).
// Nothing is deleted: the old files still open with the old passphrase.
// Contacts, settings and plugin approvals stay where they are. It returns
// the folder's path.
func (v *Vault) MoveAside() (string, error) {
	if err := v.Lock(); err != nil {
		return "", err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := os.Stat(v.path(FileName)); errors.Is(err, fs.ErrNotExist) {
		return "", ErrNoVault
	}
	base := AsidePrefix + v.now().Format("20060102-150405")
	dest := v.path(base)
	for i := 2; ; i++ {
		err := os.Mkdir(dest, 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || i > 100 {
			return "", err
		}
		dest = v.path(base + "-" + strconv.Itoa(i))
	}
	names := []string{IndexName, BackupName}
	if m, err := filepath.Glob(v.path("ssh-*.age")); err == nil {
		for _, p := range m {
			if validSSHFileName(filepath.Base(p)) {
				names = append(names, filepath.Base(p))
			}
		}
	}
	// vault.age goes last: until it has moved, the vault still "exists"
	// and a failed move can be repeated.
	names = append(names, FileName)
	for _, n := range names {
		err := os.Rename(v.path(n), filepath.Join(dest, n))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return dest, err
		}
	}
	return dest, nil
}
