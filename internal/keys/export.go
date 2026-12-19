package keys

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/armor"

	"github.com/rafidalhaque/agedesk/internal/secure"
)

func commentSafe(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '\u2028' || r == '\u2029' || r == '\uFEFF' {
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

func writeKeyBlock(b *bytes.Buffer, k *Key) {
	if l := commentSafe(k.Label); l != "" {
		b.WriteString("# label: " + l + "\n")
	}
	if !k.Created.IsZero() {
		b.WriteString("# created: " + k.Created.UTC().Format(time.RFC3339) + "\n")
	}
	if k.Public != "" {
		b.WriteString("# public key: " + k.Public + "\n")
	}
	b.Write(k.Secret)
	b.WriteByte('\n')
}

// FormatKeysTxt renders native and plugin keys as a plain identity file in
// the age-keygen layout ("# created:", "# public key:", secret line), plus a
// "# label:" comment. The result is usable with `age -d -i`. SSH keys can't
// be placed in an identity list (OQ-01) and give ErrBackupMixedSSH.
// The caller must zero the result.
func FormatKeysTxt(ks []*Key) ([]byte, error) {
	var b bytes.Buffer
	for i, k := range ks {
		if k.Type.IsSSH() {
			secure.Zero(b.Bytes())
			return nil, ErrBackupMixedSSH
		}
		if len(k.Secret) == 0 {
			secure.Zero(b.Bytes())
			return nil, ErrMalformedIdentity
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		writeKeyBlock(&b, k)
	}
	if len(ks) == 0 {
		return nil, ErrNoIdentities
	}
	return b.Bytes(), nil
}

// backupPlaintext returns what goes inside a backup file: an identity list,
// or the original PEM for a single SSH key.
func backupPlaintext(ks []*Key) ([]byte, error) {
	hasSSH := false
	for _, k := range ks {
		hasSSH = hasSSH || k.Type.IsSSH()
	}
	if hasSSH {
		if len(ks) != 1 {
			return nil, ErrBackupMixedSSH
		}
		return append([]byte(nil), ks[0].Secret...), nil
	}
	return FormatKeysTxt(ks)
}

// EncryptWithPassphrase encrypts plain with an age scrypt recipient at the
// given work factor (0 = DefaultWorkFactor), optionally armored.
func EncryptWithPassphrase(plain, passphrase []byte, workFactor int, armored bool) ([]byte, error) {
	if len(passphrase) == 0 {
		return nil, ErrPassphraseEmpty
	}
	if workFactor == 0 {
		workFactor = DefaultWorkFactor
	}
	if workFactor < 1 || workFactor > MaxWorkFactor {
		return nil, fmt.Errorf("keys: work factor %d out of range (1-%d)", workFactor, MaxWorkFactor)
	}
	r, err := age.NewScryptRecipient(string(passphrase))
	if err != nil {
		return nil, err
	}
	r.SetWorkFactor(workFactor)
	var out bytes.Buffer
	var dst io.Writer = &out
	var aw io.WriteCloser
	if armored {
		aw = armor.NewWriter(&out)
		dst = aw
	}
	w, err := age.Encrypt(dst, r)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plain); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	if aw != nil {
		if err := aw.Close(); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// ExportBackup creates a passphrase-encrypted backup (age scrypt, logN 18).
// For native/plugin keys the content is an identity list, so the backup is
// directly usable with `age -d -i backup.age`. An SSH key is backed up on its
// own as scrypt(original PEM); restore it with `age -d backup.age > id_x`.
func ExportBackup(ks []*Key, passphrase []byte, armored bool) ([]byte, error) {
	plain, err := backupPlaintext(ks)
	if err != nil {
		return nil, err
	}
	defer secure.Zero(plain)
	return EncryptWithPassphrase(plain, passphrase, DefaultWorkFactor, armored)
}

// CheckBackup verifies that backup + passphrase restores k ("Backup check").
// For keys that can be used without interaction it encrypts a random test
// blob to k's public key and decrypts it with the identity from the backup.
// Passphrase-protected SSH keys and plugin keys are compared byte for byte
// instead (no SSH passphrase prompt, no plugin execution).
func CheckBackup(backup, passphrase []byte, k *Key) error {
	plain, err := DecryptPassphraseFile(backup, passphrase)
	if err != nil {
		return err
	}
	defer secure.Zero(plain)
	var restored []*Key
	if bytes.HasPrefix(bytes.TrimSpace(plain), []byte("-----BEGIN")) {
		var pub []byte
		if k.Type.IsSSH() {
			pub = []byte(k.Public)
		}
		rk, err := ParseSSHPrivateKey(plain, pub, nil)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrBackupMismatch, err)
		}
		restored = []*Key{rk}
	} else {
		restored, err = ParseIdentities(plain)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrBackupMismatch, err)
		}
	}
	defer func() {
		for _, r := range restored {
			r.Wipe()
		}
	}()
	var match *Key
	for _, r := range restored {
		if r.Type == k.Type && ((k.Public != "" && r.Public == k.Public) || bytes.Equal(r.Secret, k.Secret)) {
			match = r
			break
		}
	}
	if match == nil {
		return ErrBackupMismatch
	}
	if k.Type == TypePlugin || k.SSHEncrypted {
		if !bytes.Equal(match.Secret, k.Secret) {
			return ErrBackupMismatch
		}
		return nil
	}
	return roundTrip(k, match)
}

// roundTrip encrypts a random blob to pub's recipient and decrypts it with
// priv's identity.
func roundTrip(pub, priv *Key) error {
	rec, err := pub.Recipient(nil)
	if err != nil {
		return err
	}
	id, err := priv.Identity(nil, nil)
	if err != nil {
		return err
	}
	blob := make([]byte, 32)
	if _, err := rand.Read(blob); err != nil {
		return err
	}
	var ct bytes.Buffer
	w, err := age.Encrypt(&ct, rec)
	if err != nil {
		return err
	}
	w.Write(blob)
	if err := w.Close(); err != nil {
		return err
	}
	r, err := age.Decrypt(&ct, id)
	if err != nil {
		return ErrBackupMismatch
	}
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, blob) {
		return ErrBackupMismatch
	}
	return nil
}

// SOPSKeysPath returns where SOPS looks for age keys, honouring
// SOPS_AGE_KEY_FILE (fromEnv=true). Otherwise it mirrors sops: on macOS
// $XDG_CONFIG_HOME if set, else os.UserConfigDir() (Linux: $XDG_CONFIG_HOME or
// ~/.config, Windows: %AppData%) + sops/age/keys.txt.
func SOPSKeysPath() (path string, fromEnv bool, err error) {
	if p := os.Getenv("SOPS_AGE_KEY_FILE"); p != "" {
		return p, true, nil
	}
	dir := ""
	if runtime.GOOS == "darwin" {
		dir = os.Getenv("XDG_CONFIG_HOME")
	}
	if dir == "" {
		dir, err = os.UserConfigDir()
		if err != nil {
			return "", false, err
		}
	}
	return filepath.Join(dir, "sops", "age", "keys.txt"), false, nil
}

// SOPSResult reports what AppendToSOPS did.
type SOPSResult struct {
	Path    string
	Added   []string // short IDs added
	Skipped []string // short IDs already present
}

// AppendToSOPS appends ks to the SOPS keys file at path (OQ-08). Existing
// content is never removed or changed: the new file is the old bytes plus
// new blocks, written atomically with owner-only permissions. Keys already
// present are skipped. Each block starts with
// "# added by AgeDesk <date> <label>". Only PQ and classic native keys are
// allowed. A symlinked keys file is followed and its target updated.
func AppendToSOPS(path string, ks []*Key) (SOPSResult, error) {
	res := SOPSResult{Path: path}
	for _, k := range ks {
		if k.Type != TypePQ && k.Type != TypeX25519 {
			return res, ErrSOPSUnsupported
		}
	}
	target := path
	if t, err := filepath.EvalSymlinks(path); err == nil {
		target = t
	} else if !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return res, err
	}
	old, err := os.ReadFile(target)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return res, err
	}
	defer secure.Zero(old)
	present := map[[32]byte]bool{}
	for _, l := range bytes.Split(old, []byte("\n")) {
		l = bytes.TrimSpace(l)
		if len(l) > 0 && l[0] != '#' {
			present[sha256.Sum256(l)] = true
		}
	}
	var add bytes.Buffer
	defer func() { secure.Zero(add.Bytes()) }()
	stamp := now().Format(time.RFC3339)
	for _, k := range ks {
		h := sha256.Sum256(k.Secret)
		if present[h] {
			res.Skipped = append(res.Skipped, k.ID())
			continue
		}
		present[h] = true
		add.WriteString("\n# added by AgeDesk " + stamp)
		if l := commentSafe(k.Label); l != "" {
			add.WriteString(" " + l)
		}
		add.WriteByte('\n')
		if !k.Created.IsZero() {
			add.WriteString("# created: " + k.Created.UTC().Format(time.RFC3339) + "\n")
		}
		add.WriteString("# public key: " + k.Public + "\n")
		add.Write(k.Secret)
		add.WriteByte('\n')
		res.Added = append(res.Added, k.ID())
	}
	if len(res.Added) == 0 {
		return res, nil
	}
	buf := make([]byte, 0, len(old)+add.Len()+1)
	buf = append(buf, old...)
	newData := add.Bytes()
	if len(old) == 0 {
		newData = bytes.TrimPrefix(newData, []byte("\n"))
	} else if old[len(old)-1] != '\n' {
		buf = append(buf, '\n')
	}
	buf = append(buf, newData...)
	defer secure.Zero(buf)
	// Refuse if someone else changed the file meanwhile (never lose content).
	if cur, err := os.ReadFile(target); (err == nil && !bytes.Equal(cur, old)) || (err != nil && len(old) > 0) {
		secure.Zero(cur)
		return SOPSResult{Path: path}, ErrSOPSChanged
	} else {
		secure.Zero(cur)
	}
	if err := secure.WriteFileAtomic(target, buf, true, true); err != nil {
		return SOPSResult{Path: path}, err
	}
	return res, nil
}
