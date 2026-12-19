package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
	"github.com/skip2/go-qrcode"
)

// MaxLabel bounds key and contact labels (characters).
const MaxLabel = 80

// KeysService manages the user's keys (My keys). It never returns secret
// key material: exports go straight to files, the paper backup is an image.
type KeysService struct{ a *App }

// BadgeDTO is the key type badge (D-016).
type BadgeDTO struct {
	Short  string `json:"short"`  // "PQ", "X25519", "SSH", "Plugin", "Tag"
	Detail string `json:"detail"` // e.g. "SSH ed25519", "Hardware · PQ"
	PQ     string `json:"pq"`     // "yes", "no", "unknown"
}

// KeyDTO is the public view of a vault key.
type KeyDTO struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	CreatedMs int64    `json:"createdMs"`
	Type      string   `json:"type"` // keys.Type
	Public    string   `json:"public"`
	Badge     BadgeDTO `json:"badge"`
	BackedUp  bool     `json:"backedUp"`
	// Backup is the last recorded backup (nil if none or only a legacy
	// "backed up" flag, OQ-49).
	Backup *BackupDTO `json:"backup,omitempty"`
	// SSHEncrypted: the SSH key keeps its own passphrase (OQ-03).
	SSHEncrypted   bool   `json:"sshEncrypted"`
	SSHFingerprint string `json:"sshFingerprint,omitempty"`
	Plugin         string `json:"plugin,omitempty"`
	// Unavailable is set when an SSH key file couldn't be read at unlock.
	Unavailable string `json:"unavailable,omitempty"`
}

// BackupDTO describes a key's last backup.
type BackupDTO struct {
	TimeMs int64 `json:"timeMs"`
	// Kind is "file", "paper", "restored" or "confirmed".
	Kind string `json:"kind"`
	// TestedMs is when a backup of this key last passed "Test a backup" (0 = never).
	TestedMs int64 `json:"testedMs"`
}

func backupDTO(b *vault.BackupInfo) *BackupDTO {
	if b == nil {
		return nil
	}
	d := &BackupDTO{TimeMs: b.Time.UnixMilli(), Kind: b.Kind}
	if !b.TestedAt.IsZero() {
		d.TestedMs = b.TestedAt.UnixMilli()
	}
	return d
}

func keyDTO(k vault.KeyInfo) KeyDTO {
	return KeyDTO{Backup: backupDTO(k.Backup),
		ID: k.ID, Label: k.Label, CreatedMs: k.Created.UnixMilli(), Type: string(k.Type),
		Public:   k.Public,
		Badge:    BadgeDTO{Short: k.Badge.Short, Detail: k.Badge.Detail, PQ: string(k.Badge.PQ)},
		BackedUp: k.BackedUp, SSHEncrypted: k.SSHEncrypted, SSHFingerprint: k.SSHFingerprint,
		Plugin: k.Plugin, Unavailable: k.Unavailable,
	}
}

func cleanLabel(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > MaxLabel || strings.ContainsAny(s, "\r\n\x00") {
		return "", errInvalidLabel
	}
	return s, nil
}

// List returns all keys (vault must be unlocked).
func (s *KeysService) List() ([]KeyDTO, error) {
	ks, err := s.a.vault.Keys()
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]KeyDTO, len(ks))
	for i, k := range ks {
		out[i] = keyDTO(k)
	}
	return out, nil
}

func (s *KeysService) info(id string) (vault.KeyInfo, error) {
	ks, err := s.a.vault.Keys()
	if err != nil {
		return vault.KeyInfo{}, err
	}
	for _, k := range ks {
		if k.ID == id {
			return k, nil
		}
	}
	return vault.KeyInfo{}, vault.ErrKeyNotFound
}

// Generate creates a key: kind "pq" (default) or "x25519" (Advanced mode
// only, E-17).
func (s *KeysService) Generate(label, kind string) (KeyDTO, error) {
	l, err := cleanLabel(label)
	if err != nil {
		return KeyDTO{}, wrap(err)
	}
	var k *keys.Key
	switch kind {
	case "", "pq":
		k, err = keys.GeneratePQ(l)
	case "x25519":
		if s.a.settings.get().Mode != "advanced" {
			return KeyDTO{}, wrap(errAdvancedOnly)
		}
		k, err = keys.GenerateX25519(l)
	default:
		return KeyDTO{}, wrap(fmt.Errorf("%w: key kind %q", errInvalidSetting, kind))
	}
	if err != nil {
		return KeyDTO{}, wrap(err)
	}
	defer k.Wipe()
	info, err := s.a.vault.AddKey(k)
	if err != nil {
		return KeyDTO{}, wrap(err)
	}
	return keyDTO(info), nil
}

// Rename changes a key's label.
func (s *KeysService) Rename(id, label string) error {
	l, err := cleanLabel(label)
	if err != nil {
		return wrap(err)
	}
	return wrap(s.a.vault.SetLabel(id, l))
}

// Delete removes a key. typedLabel must equal the key's label (DlgDelete:
// "Type the key's name to confirm").
func (s *KeysService) Delete(id, typedLabel string) error {
	info, err := s.info(id)
	if err != nil {
		return wrap(err)
	}
	if strings.TrimSpace(typedLabel) != info.Label {
		return wrap(errConfirmMismatch)
	}
	return wrap(s.a.vault.RemoveKey(id))
}

// SetBackedUp records the user's "I've backed this up" confirmation.
func (s *KeysService) SetBackedUp(id string, backedUp bool) error {
	return wrap(s.a.vault.SetBackedUp(id, backedUp))
}

// CopyPublic copies a key's public key (safe to share, no auto-clear) and
// ticks the setup checklist item.
func (s *KeysService) CopyPublic(id string) error {
	info, err := s.info(id)
	if err != nil {
		return wrap(err)
	}
	if info.Public == "" {
		return wrap(keys.ErrNoPublicKey)
	}
	if err := s.a.clip.copyPublic(info.Public); err != nil {
		return wrap(err)
	}
	s.a.settings.update(func(x *Settings) { x.Setup.PublicShared = true })
	return nil
}

// SavePublic writes the public key to path as a recipients file (label as
// "# comment", D-014). Not secret: normal permissions.
func (s *KeysService) SavePublic(id, path string, overwrite bool) error {
	info, err := s.info(id)
	if err != nil {
		return wrap(err)
	}
	if info.Public == "" {
		return wrap(keys.ErrNoPublicKey)
	}
	data := []byte("# " + info.Label + "\n" + info.Public + "\n")
	if err := secure.WriteFileAtomic(path, data, false, overwrite); err != nil {
		return wrap(err)
	}
	s.a.settings.update(func(x *Settings) { x.Setup.PublicShared = true })
	return nil
}

// PublicQR renders the public key as a QR code at level M (OQ-05).
func (s *KeysService) PublicQR(id string) (QRImage, error) {
	info, err := s.info(id)
	if err != nil {
		return QRImage{}, wrap(err)
	}
	if info.Public == "" {
		return QRImage{}, wrap(keys.ErrNoPublicKey)
	}
	q, err := renderQR(info.Public, qrcode.Medium, 4)
	return q, wrap(err)
}

// withKeys loads copies of the keys (with secrets), runs f, and wipes them.
func (s *KeysService) withKeys(ids []string, f func([]*keys.Key) error) error {
	if len(ids) == 0 {
		return keys.ErrNoIdentities
	}
	ks := make([]*keys.Key, 0, len(ids))
	defer func() {
		for _, k := range ks {
			k.Wipe()
		}
	}()
	for _, id := range ids {
		k, err := s.a.vault.Key(id)
		if err != nil {
			return err
		}
		ks = append(ks, k)
	}
	return f(ks)
}

// verifyVault checks the vault passphrase that confirms a secret export
// (OQ-28: always required).
func (s *KeysService) verifyVault(vaultPass string) error {
	p := secret(vaultPass)
	defer secure.Zero(p)
	return s.a.vault.VerifyPassphrase(p)
}

// ExportBackup writes a passphrase-encrypted backup of ids to path (secret
// file: owner-only, never overwritten). The passphrase must meet the
// strength policy, match confirm and differ from the vault passphrase
// (E-23). The keys are marked as backed up.
func (s *KeysService) ExportBackup(ids []string, passphrase, confirm, path string, armored bool) error {
	p, c := secret(passphrase), secret(confirm)
	defer secure.Zero(p)
	defer secure.Zero(c)
	if err := checkConfirm(p, c); err != nil {
		return wrap(err)
	}
	if err := checkStrength(p); err != nil {
		return wrap(err)
	}
	if err := s.a.vault.VerifyPassphrase(p); err == nil {
		return wrap(errSamePassphrase)
	} else if errors.Is(err, vault.ErrLocked) {
		return wrap(err)
	}
	err := s.withKeys(ids, func(ks []*keys.Key) error {
		data, err := keys.ExportBackup(ks, p, armored)
		if err != nil {
			return err
		}
		return secure.WriteFileAtomic(path, data, true, false)
	})
	if err != nil {
		return wrap(err)
	}
	for _, id := range ids {
		s.a.vault.RecordBackup(id, vault.BackupFile, false)
	}
	return nil
}

// CheckBackup tests that the backup at path opens with passphrase and
// contains key id ("Test a backup"). On success the key is marked as
// backed up.
func (s *KeysService) CheckBackup(id, path, passphrase string) error {
	p := secret(passphrase)
	defer secure.Zero(p)
	data, err := readLimited(path, keys.IdentityFileLimit)
	if err != nil {
		return wrap(err)
	}
	err = s.withKeys([]string{id}, func(ks []*keys.Key) error {
		return keys.CheckBackup(data, p, ks[0])
	})
	if err != nil {
		return wrap(err)
	}
	return wrap(s.a.vault.RecordBackupTest(id))
}

// ConfirmPaperBackup records that the user printed (or wrote down) the
// paper backup of key id.
func (s *KeysService) ConfirmPaperBackup(id string) error {
	return wrap(s.a.vault.RecordBackup(id, vault.BackupPaper, false))
}

// PaperBackup is the data for the printable page. The secret key appears
// only inside the two images (QR + text), which the frontend shows once
// and never stores.
type PaperBackup struct {
	Label     string   `json:"label"`
	Type      string   `json:"type"`
	Badge     BadgeDTO `json:"badge"`
	CreatedMs int64    `json:"createdMs"`
	Public    string   `json:"public"`
	QR        QRImage  `json:"qr"`
	// KeyImage shows the key on one line (type it without spaces, E-11) and
	// below it the same key in groups of four as a reading aid.
	KeyImage string `json:"keyImage"`
}

// PaperBackup renders the paper backup for a native key. It needs the
// vault passphrase (secret export, OQ-28).
func (s *KeysService) PaperBackup(id, vaultPass string) (PaperBackup, error) {
	if err := s.verifyVault(vaultPass); err != nil {
		return PaperBackup{}, wrap(err)
	}
	var out PaperBackup
	err := s.withKeys([]string{id}, func(ks []*keys.Key) error {
		k := ks[0]
		if k.Type != keys.TypePQ && k.Type != keys.TypeX25519 {
			return keys.ErrSOPSUnsupported // only native one-line keys fit on paper
		}
		line := string(k.Secret)
		q, err := renderQR(line, qrcode.Medium, 6)
		if err != nil {
			return err
		}
		g := groups(line, 4)
		img, err := renderText([]string{line, "", g[0], g[1]}, 13)
		if err != nil {
			return err
		}
		b := k.Badge()
		out = PaperBackup{
			Label: k.Label, Type: string(k.Type), CreatedMs: k.Created.UnixMilli(), Public: k.Public,
			Badge: BadgeDTO{b.Short, b.Detail, string(b.PQ)}, QR: q, KeyImage: img,
		}
		return nil
	})
	return out, wrap(err)
}

// groups splits a Bech32 key into its prefix (up to the last "1") and
// space-separated groups of n characters of the data part, on two lines (a
// reading aid on the paper backup; the one-line form is what you type).
func groups(s string, n int) [2]string {
	prefix, data := "", s
	if i := strings.LastIndex(s, "1"); i >= 0 {
		prefix, data = s[:i+1], s[i+1:]
	}
	var gs []string
	for i := 0; i < len(data); i += n {
		gs = append(gs, data[i:min(i+n, len(data))])
	}
	half := (len(gs) + 1) / 2
	first := strings.Join(gs[:half], " ")
	if prefix != "" {
		first = prefix + " " + first
	}
	return [2]string{first, strings.Join(gs[half:], " ")}
}

// ExportPlain writes the keys as an unprotected keys.txt to path (danger
// confirmation in the UI + vault passphrase; owner-only, never overwrites).
func (s *KeysService) ExportPlain(ids []string, vaultPass, path string) error {
	if err := s.verifyVault(vaultPass); err != nil {
		return wrap(err)
	}
	return wrap(s.withKeys(ids, func(ks []*keys.Key) error {
		data, err := keys.FormatKeysTxt(ks)
		if err != nil {
			return err
		}
		defer secure.Zero(data)
		return secure.WriteFileAtomic(path, data, true, false)
	}))
}

// SOPSInfo is where "Add to SOPS keys.txt" writes (shown before writing).
type SOPSInfo struct {
	Path    string `json:"path"`
	FromEnv bool   `json:"fromEnv"` // SOPS_AGE_KEY_FILE is set
	Exists  bool   `json:"exists"`
}

// SOPSPath resolves the SOPS keys file (OQ-08).
func (s *KeysService) SOPSPath() (SOPSInfo, error) {
	p, env, err := keys.SOPSKeysPath()
	if err != nil {
		return SOPSInfo{}, wrap(err)
	}
	_, statErr := os.Stat(p)
	return SOPSInfo{Path: p, FromEnv: env, Exists: statErr == nil}, nil
}

// SOPSResult reports what AddToSOPS did (short IDs).
type SOPSResult struct {
	Path    string   `json:"path"`
	Added   []string `json:"added"`
	Skipped []string `json:"skipped"`
}

// AddToSOPS appends the keys to the SOPS keys file (append-only).
func (s *KeysService) AddToSOPS(ids []string, vaultPass string) (SOPSResult, error) {
	if err := s.verifyVault(vaultPass); err != nil {
		return SOPSResult{}, wrap(err)
	}
	p, _, err := keys.SOPSKeysPath()
	if err != nil {
		return SOPSResult{}, wrap(err)
	}
	var res keys.SOPSResult
	err = s.withKeys(ids, func(ks []*keys.Key) error {
		var e error
		res, e = keys.AppendToSOPS(p, ks)
		return e
	})
	if err != nil {
		return SOPSResult{}, wrap(err)
	}
	return SOPSResult{Path: res.Path, Added: nonNil(res.Added), Skipped: nonNil(res.Skipped)}, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ImportResult lists what an import added.
type ImportResult struct {
	Added []KeyDTO `json:"added"`
	// Duplicates counts keys that were already in the vault.
	Duplicates int `json:"duplicates"`
	// Plugins lists the plugins the added keys need that the user hasn't
	// approved yet (or that aren't installed: Trust "missing"), so the UI
	// can ask for approval right away (OQ-14).
	Plugins []PluginDTO `json:"plugins"`
}

// ImportOptions are the optional inputs of an import. Passphrases are
// zeroed after use.
type ImportOptions struct {
	// FilePassphrase opens a passphrase-encrypted identity file / backup.
	FilePassphrase string `json:"filePassphrase"`
	// SSHPassphrase derives the public key of an encrypted SSH key without
	// an embedded one (used once, not stored, OQ-03).
	SSHPassphrase string `json:"sshPassphrase"`
	// SSHPublicKeyPath is the matching .pub file (optional).
	SSHPublicKeyPath string `json:"sshPublicKeyPath"`
	// DefaultLabel names keys that carry no "# label:" (translated by the UI).
	DefaultLabel string `json:"defaultLabel"`
	// FromBackup records the imported keys as backed up ("restored"): they
	// came from a backup file or a paper backup, which still exists.
	FromBackup bool `json:"fromBackup"`
}

// ImportText imports pasted key text (identity lines, a typed paper key,
// an armored passphrase-protected file).
func (s *KeysService) ImportText(text string, opt ImportOptions) (ImportResult, error) {
	data := []byte(text)
	defer secure.Zero(data)
	return s.importData(data, opt)
}

// ImportFile imports an identity file, backup, or SSH private key.
func (s *KeysService) ImportFile(path string, opt ImportOptions) (ImportResult, error) {
	data, err := readLimited(path, keys.IdentityFileLimit)
	if err != nil {
		return ImportResult{}, wrap(err)
	}
	defer secure.Zero(data)
	return s.importData(data, opt)
}

func (s *KeysService) importData(data []byte, opt ImportOptions) (ImportResult, error) {
	if !s.a.vault.IsUnlocked() {
		return ImportResult{}, wrap(vault.ErrLocked)
	}
	fp, sp := secret(opt.FilePassphrase), secret(opt.SSHPassphrase)
	defer secure.Zero(fp)
	defer secure.Zero(sp)
	iopt := keys.ImportOptions{
		FilePassphrase: func() ([]byte, error) {
			if len(fp) == 0 {
				return nil, keys.ErrPassphraseEmpty
			}
			return append([]byte(nil), fp...), nil
		},
		SSHPassphrase: func() ([]byte, error) {
			if len(sp) == 0 {
				return nil, keys.ErrSSHPassphraseRequired
			}
			return append([]byte(nil), sp...), nil
		},
	}
	if opt.SSHPublicKeyPath != "" {
		pub, err := readLimited(opt.SSHPublicKeyPath, 64<<10)
		if err != nil {
			return ImportResult{}, wrap(err)
		}
		iopt.SSHPublicKey = pub
	}
	ks, err := keys.ParseIdentityFile(data, iopt)
	if err != nil {
		return ImportResult{}, wrap(err)
	}
	defer func() {
		for _, k := range ks {
			k.Wipe()
		}
	}()
	res := ImportResult{Added: []KeyDTO{}, Plugins: []PluginDTO{}}
	for _, k := range ks {
		if strings.TrimSpace(k.Label) == "" {
			l, err := cleanLabel(opt.DefaultLabel)
			if err != nil {
				l = "Imported key"
			}
			k.Label = l
		}
		if k.Created.IsZero() {
			k.Created = time.Now()
		}
		info, err := s.a.vault.AddKey(k)
		if errors.Is(err, vault.ErrDuplicateKey) {
			res.Duplicates++
			continue
		}
		if err != nil {
			return res, wrap(err)
		}
		if opt.FromBackup {
			if err := s.a.vault.RecordBackup(info.ID, vault.BackupRestored, false); err == nil {
				info.BackedUp = true
				if ks, err := s.a.vault.Keys(); err == nil {
					for _, k := range ks {
						if k.ID == info.ID {
							info = k
						}
					}
				}
			}
		}
		res.Added = append(res.Added, keyDTO(info))
		if k.Type == keys.TypePlugin && k.Plugin != "" {
			res.Plugins = s.a.Plugins.needsApproval(res.Plugins, k.Plugin)
		}
	}
	return res, nil
}

// readLimited reads at most max bytes of path (error if larger).
func readLimited(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() > max {
		return nil, keys.ErrTooLarge
	}
	buf := make([]byte, fi.Size())
	n, err := io.ReadFull(f, buf)
	return buf[:n], err
}
