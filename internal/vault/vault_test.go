package vault

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/plugin"
	"golang.org/x/crypto/ssh"

	"github.com/rafidalhaque/agedesk/internal/keys"
)

func init() { minWorkFactor = 10 } // fast scrypt in tests

const wf = 10

var pass = []byte("vault passphrase one")

func newVault(t *testing.T) (*Vault, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "AgeDesk")
	v := Open(dir)
	if v.Exists() {
		t.Fatal("exists")
	}
	if err := v.Create(pass, Options{WorkFactor: wf}); err != nil {
		t.Fatal(err)
	}
	return v, dir
}

func sshKey(t *testing.T, passphrase []byte) *keys.Key {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	var blk *pem.Block
	var err error
	if passphrase != nil {
		blk, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "", passphrase)
	} else {
		blk, err = ssh.MarshalPrivateKey(priv, "")
	}
	if err != nil {
		t.Fatal(err)
	}
	k, err := keys.ParseSSHPrivateKey(pem.EncodeToMemory(blk), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	k.Label = "Laptop SSH"
	return k
}

func encryptTo(t *testing.T, k *keys.Key, msg string) []byte {
	t.Helper()
	r, err := k.Recipient(nil)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	w, _ := age.Encrypt(&b, r)
	io.WriteString(w, msg)
	w.Close()
	return b.Bytes()
}

func TestDefaultDir(t *testing.T) {
	d, err := DefaultDir()
	if err != nil {
		t.Skip(err)
	}
	cfg, _ := os.UserConfigDir()
	if d != filepath.Join(cfg, "AgeDesk") {
		t.Error(d)
	}
}

func TestCreateUnlockLock(t *testing.T) {
	v, dir := newVault(t)
	if v.Dir() != dir || !v.Exists() || !v.IsUnlocked() || v.WorkFactor() != wf {
		t.Fatal("state after create")
	}
	if err := v.Create(pass, Options{WorkFactor: wf}); !errors.Is(err, ErrVaultExists) {
		t.Error(err)
	}
	if err := Open(t.TempDir()).Create(nil, Options{}); !errors.Is(err, ErrPassphraseEmpty) {
		t.Error(err)
	}
	if err := Open(t.TempDir()).Create(pass, Options{WorkFactor: 23}); !errors.Is(err, ErrWorkFactor) {
		t.Error(err)
	}

	pq, _ := keys.GeneratePQ("Work")
	cl, _ := keys.GenerateX25519("Old")
	sk := sshKey(t, nil)
	ske := sshKey(t, []byte("sshpw"))
	pl, _ := keys.ParsePluginIdentity(plugin.EncodeIdentity("yubikey", []byte("x")), plugin.EncodeRecipient("yubikey", []byte("y")))
	pl.Label = "YubiKey"
	for _, k := range []*keys.Key{pq, cl, sk, ske, pl} {
		if _, err := v.AddKey(k); err != nil {
			t.Fatalf("add %s: %v", k.Type, err)
		}
	}
	if _, err := v.AddKey(pq); !errors.Is(err, ErrDuplicateKey) {
		t.Error(err)
	}
	if _, err := v.AddKey(&keys.Key{Type: keys.TypePQ}); !errors.Is(err, keys.ErrMalformedIdentity) {
		t.Error(err)
	}

	// Files on disk.
	for _, f := range []string{FileName, IndexName} {
		fi, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
			t.Errorf("%s perm %v", f, fi.Mode())
		}
	}
	sshFiles, _ := filepath.Glob(filepath.Join(dir, "ssh-*.age"))
	if len(sshFiles) != 2 {
		t.Errorf("ssh files: %v", sshFiles)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, FileName))
	idx, _ := os.ReadFile(filepath.Join(dir, IndexName))
	for _, secret := range [][]byte{pq.Secret, cl.Secret, []byte("Work"), []byte("YubiKey")} {
		if bytes.Contains(raw, secret) || bytes.Contains(idx, secret) {
			t.Error("plaintext leaked to disk")
		}
	}
	if !bytes.Contains(idx, []byte(pq.Public)) {
		t.Error("index missing public key")
	}

	// Lock zeroes secrets.
	internal := v.entries[0].key
	var locked atomic.Int32
	v.OnLock(func() { locked.Add(1) })
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	if internal.Secret != nil || v.pass != nil || v.IsUnlocked() || locked.Load() != 1 {
		t.Error("secrets not wiped")
	}
	v.Lock()
	if locked.Load() != 1 {
		t.Error("callback on double lock")
	}
	if _, err := v.Keys(); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	if _, err := v.Key(pq.ID()); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	if _, err := v.AddKey(pq); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	// Index works while locked.
	ix, err := v.PublicIndex()
	if err != nil || len(ix) != 5 {
		t.Fatalf("index: %v %d", err, len(ix))
	}
	mine, err := v.MyRecipients()
	if err != nil || len(mine) != 5 || mine[0].Text != pq.Public {
		t.Errorf("MyRecipients: %v", err)
	}

	if err := v.Unlock([]byte("wrong")); !errors.Is(err, ErrWrongPassphrase) {
		t.Errorf("wrong pass: %v", err)
	}
	if err := v.Unlock(nil); !errors.Is(err, ErrPassphraseEmpty) {
		t.Error(err)
	}
	if err := Open(t.TempDir()).Unlock(pass); !errors.Is(err, ErrNoVault) {
		t.Error(err)
	}
	if err := v.Unlock(pass); err != nil {
		t.Fatal(err)
	}
	ks, err := v.Keys()
	if err != nil || len(ks) != 5 {
		t.Fatal(err)
	}
	want := []struct {
		label string
		typ   keys.Type
	}{{"Work", keys.TypePQ}, {"Old", keys.TypeX25519}, {"Laptop SSH", keys.TypeSSHEd25519}, {"Laptop SSH", keys.TypeSSHEd25519}, {"YubiKey", keys.TypePlugin}}
	for i, w := range want {
		if ks[i].Label != w.label || ks[i].Type != w.typ || ks[i].Unavailable != "" || ks[i].Created.IsZero() {
			t.Errorf("key %d: %+v", i, ks[i])
		}
	}
	if !ks[3].SSHEncrypted || ks[3].SSHFingerprint == "" || ks[4].Public != pl.Public || ks[4].Badge.Short != "Plugin" {
		t.Error("metadata lost")
	}
	got, err := v.Key(ske.ID())
	if err != nil || !bytes.Equal(got.Secret, ske.Secret) {
		t.Error("ssh secret roundtrip")
	}
	got.Wipe()
	if _, err := v.Key("nope"); !errors.Is(err, ErrKeyNotFound) {
		t.Error(err)
	}

	// Identities decrypt.
	ids, err := v.Identities(nil, func(KeyInfo) func() ([]byte, error) {
		return func() ([]byte, error) { return []byte("sshpw"), nil }
	})
	if err != nil || len(ids) != 5 {
		t.Fatalf("identities: %v %d", err, len(ids))
	}
	for _, k := range []*keys.Key{pq, cl, sk, ske} {
		ct := encryptTo(t, k, "m")
		ok := false
		for _, id := range ids {
			if id.Key.ID != k.ID() {
				continue
			}
			r, err := age.Decrypt(bytes.NewReader(ct), id.Identity)
			if err == nil {
				b, _ := io.ReadAll(r)
				ok = string(b) == "m"
			}
		}
		if !ok {
			t.Errorf("%s: can't decrypt", k.Type)
		}
	}
	v.Lock()
	if _, err := v.Identities(nil, nil); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
}

func TestCLICompat(t *testing.T) {
	agePath, err := exec.LookPath("age")
	if err != nil {
		t.Skip("age CLI not on PATH")
	}
	// The vault is a standard passphrase-encrypted identity file; check the
	// plaintext (as age -d sees it) is a valid -i identity file.
	v, dir := newVault(t)
	pq, _ := keys.GeneratePQ("Work")
	v.AddKey(pq)
	v.AddHistory(HistoryEntry{Action: "encrypt", Name: "a.txt"})
	v.FlushHistory()
	raw, _ := os.ReadFile(filepath.Join(dir, FileName))
	plain, err := keys.DecryptPassphraseFile(raw, pass)
	if err != nil {
		t.Fatal(err)
	}
	kf := filepath.Join(t.TempDir(), "plain.txt")
	os.WriteFile(kf, plain, 0o600)
	ef := filepath.Join(t.TempDir(), "x.age")
	os.WriteFile(ef, encryptTo(t, pq, "cli"), 0o600)
	out, err := exec.Command(agePath, "-d", "-i", kf, ef).CombinedOutput()
	if err != nil || string(out) != "cli" {
		t.Errorf("age -d -i vault plaintext: %v %s", err, out)
	}
}

func TestBackupAndGC(t *testing.T) {
	v, dir := newVault(t)
	pq, _ := keys.GeneratePQ("A")
	v.AddKey(pq)
	sk := sshKey(t, nil)
	v.AddKey(sk)
	if _, err := os.Stat(filepath.Join(dir, BackupName)); err != nil {
		t.Fatal("no .bak")
	}
	// .bak holds the previous version (only pq).
	bak, _ := os.ReadFile(filepath.Join(dir, BackupName))
	plain, err := keys.DecryptPassphraseFile(bak, pass)
	if err != nil || !bytes.Contains(plain, pq.Secret) || bytes.Contains(plain, []byte(`"ssh_file"`)) {
		t.Error("bak content")
	}
	if err := v.SetLabel(pq.ID(), "Renamed"); err != nil {
		t.Fatal(err)
	}
	if err := v.SetBackedUp(pq.ID(), true); err != nil {
		t.Fatal(err)
	}
	if err := v.SetLabel("nope", "x"); !errors.Is(err, ErrKeyNotFound) {
		t.Error(err)
	}
	ks, _ := v.Keys()
	if ks[0].Label != "Renamed" || !ks[0].BackedUp {
		t.Error("update")
	}
	// Removing purges the .bak and the SSH file.
	if err := v.RemoveKey(sk.ID()); err != nil {
		t.Fatal(err)
	}
	if err := v.RemoveKey(sk.ID()); !errors.Is(err, ErrKeyNotFound) {
		t.Error(err)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "ssh-*.age")); len(m) != 0 {
		t.Errorf("ssh file left: %v", m)
	}
	bak, _ = os.ReadFile(filepath.Join(dir, BackupName))
	plain, _ = keys.DecryptPassphraseFile(bak, pass)
	if bytes.Contains(plain, []byte(sk.ID())) {
		t.Error("removed key in .bak")
	}
	ix, _ := v.PublicIndex()
	if len(ix) != 1 {
		t.Error("index not updated")
	}
}

func TestChangePassphrase(t *testing.T) {
	v, dir := newVault(t)
	pq, _ := keys.GeneratePQ("A")
	v.AddKey(pq)
	sk := sshKey(t, []byte("sshpw"))
	v.AddKey(sk)
	newPass := []byte("second passphrase")
	if err := v.ChangePassphrase([]byte("bad"), newPass); !errors.Is(err, ErrWrongPassphrase) {
		t.Error(err)
	}
	if err := v.ChangePassphrase(pass, nil); !errors.Is(err, ErrPassphraseEmpty) {
		t.Error(err)
	}
	if err := v.ChangePassphrase(pass, newPass); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "ssh-*.age"))
	if len(files) != 1 || !strings.HasSuffix(files[0], "-2.age") {
		t.Errorf("ssh files after change: %v", files)
	}
	for _, f := range append(files, filepath.Join(dir, FileName), filepath.Join(dir, BackupName)) {
		b, _ := os.ReadFile(f)
		if _, err := keys.DecryptPassphraseFile(b, pass); err == nil {
			t.Errorf("%s still opens with the old passphrase", filepath.Base(f))
		}
	}
	v.Lock()
	if err := v.ChangePassphrase(newPass, pass); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	if err := v.Unlock(pass); !errors.Is(err, ErrWrongPassphrase) {
		t.Error(err)
	}
	if err := v.Unlock(newPass); err != nil {
		t.Fatal(err)
	}
	if k, err := v.Key(sk.ID()); err != nil || !bytes.Equal(k.Secret, sk.Secret) {
		t.Error("ssh key after passphrase change")
	}
}

func TestMissingSSHFile(t *testing.T) {
	v, dir := newVault(t)
	sk := sshKey(t, nil)
	v.AddKey(sk)
	pq, _ := keys.GeneratePQ("A")
	v.AddKey(pq)
	v.Lock()
	files, _ := filepath.Glob(filepath.Join(dir, "ssh-*.age"))
	os.Remove(files[0])
	if err := v.Unlock(pass); err != nil {
		t.Fatal(err)
	}
	ks, _ := v.Keys()
	if ks[0].Unavailable == "" || ks[1].Unavailable != "" {
		t.Error("unavailable flag")
	}
	if _, err := v.Key(sk.ID()); !errors.Is(err, ErrKeyUnavailable) {
		t.Error(err)
	}
	if err := v.ChangePassphrase(pass, []byte("x")); !errors.Is(err, ErrKeyUnavailable) {
		t.Error(err)
	}
	ids, _ := v.Identities(nil, nil)
	if len(ids) != 1 {
		t.Error("unavailable key used")
	}
	// The key can still be removed.
	if err := v.RemoveKey(sk.ID()); err != nil {
		t.Error(err)
	}
}

func TestCorrupt(t *testing.T) {
	v, dir := newVault(t)
	v.Lock()
	write := func(plain string) {
		ct, err := keys.EncryptWithPassphrase([]byte(plain), pass, wf, false)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, FileName), ct, 0o600)
	}
	for _, bad := range []string{
		prefixVault + "{\n",
		prefixVault + `{"v":2}` + "\n",
		prefixKey + "{\n",
		"AGE-SECRET-KEY-1BAD\n",
		prefixKey + `{"type":"ssh-ed25519","ssh_file":"../x.age","public":"ssh-ed25519 AAAA"}` + "\n",
		prefixKey + `{"type":"pq","ssh_file":"ssh-a.age"}` + "\n",
		prefixKey + `{"type":"ssh-ed25519","ssh_file":"ssh-a.age","public":"junk"}` + "\n",
	} {
		write(bad)
		if err := v.Unlock(pass); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// A hand-made vault (e.g. age-keygen output) with no metadata still opens.
	pq, _ := keys.GeneratePQ("")
	write("# created: 2024-01-01T00:00:00Z\n" + string(pq.Secret) + "\n" + prefixHistory + "{bad\n")
	if err := v.Unlock(pass); err != nil {
		t.Fatal(err)
	}
	if ks, _ := v.Keys(); len(ks) != 1 || ks[0].Public != pq.Public {
		t.Error("plain vault")
	}
	v.Lock()
	os.WriteFile(filepath.Join(dir, FileName), []byte("garbage"), 0o600)
	if err := v.Unlock(pass); !errors.Is(err, ErrCorrupt) {
		t.Error(err)
	}
	os.WriteFile(filepath.Join(dir, IndexName), []byte("{"), 0o600)
	if _, err := v.PublicIndex(); !errors.Is(err, ErrCorrupt) {
		t.Error(err)
	}
	os.Remove(filepath.Join(dir, IndexName))
	if _, err := v.PublicIndex(); !errors.Is(err, ErrNoVault) {
		t.Error(err)
	}
	if _, err := v.MyRecipients(); !errors.Is(err, ErrNoVault) {
		t.Error(err)
	}
}

func TestHistory(t *testing.T) {
	v, dir := newVault(t)
	if on, _ := v.HistoryEnabled(); !on {
		t.Fatal("history should default on")
	}
	for i := 0; i < MaxHistory+5; i++ {
		v.AddHistory(HistoryEntry{Action: "encrypt", Name: "report.pdf", Protection: "pq"})
	}
	h, _ := v.History()
	if len(h) != MaxHistory || h[0].Time.IsZero() {
		t.Fatalf("len %d", len(h))
	}
	// Flushed on lock, encrypted on disk.
	if err := v.Lock(); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, FileName))
	if bytes.Contains(raw, []byte("report.pdf")) {
		t.Error("history in plaintext")
	}
	if _, err := v.History(); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	if err := v.AddHistory(HistoryEntry{}); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	v.Unlock(pass)
	if h, _ := v.History(); len(h) != MaxHistory {
		t.Errorf("after reload: %d", len(h))
	}
	if err := v.FlushHistory(); err != nil {
		t.Error(err)
	}
	if err := v.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{FileName, BackupName} {
		b, _ := os.ReadFile(filepath.Join(dir, f))
		p, _ := keys.DecryptPassphraseFile(b, pass)
		if bytes.Contains(p, []byte("report.pdf")) {
			t.Errorf("history left in %s", f)
		}
	}
	v.AddHistory(HistoryEntry{Name: "x"})
	if err := v.SetHistoryEnabled(false); err != nil {
		t.Fatal(err)
	}
	v.AddHistory(HistoryEntry{Name: "y"})
	if h, _ := v.History(); len(h) != 0 {
		t.Error("history recorded while disabled")
	}
	v.Lock()
	v.Unlock(pass)
	if on, _ := v.HistoryEnabled(); on {
		t.Error("disabled setting not persisted")
	}
	v.SetHistoryEnabled(true)
	v.Lock()
	for _, f := range []func() error{v.FlushHistory, v.ClearHistory, func() error { return v.SetHistoryEnabled(true) }, func() error { _, err := v.HistoryEnabled(); return err }} {
		if err := f(); !errors.Is(err, ErrLocked) {
			t.Error(err)
		}
	}
}

func TestAutoLock(t *testing.T) {
	v, _ := newVault(t)
	if v.AutoLock() != DefaultAutoLock {
		t.Error("default auto-lock")
	}
	if d := v.LockDeadline(); time.Until(d) < 9*time.Minute {
		t.Errorf("deadline %v", d)
	}
	done := make(chan struct{})
	v.OnLock(func() { close(done) })
	v.SetAutoLock(80 * time.Millisecond)
	// Activity keeps it unlocked.
	for i := 0; i < 4; i++ {
		time.Sleep(40 * time.Millisecond)
		v.Touch()
	}
	if !v.IsUnlocked() {
		t.Fatal("locked despite activity")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("did not auto-lock")
	}
	if v.IsUnlocked() || !v.LockDeadline().IsZero() {
		t.Error("state after auto-lock")
	}
	v.Touch() // no-op while locked
	// Disabled auto-lock.
	v.SetAutoLock(0)
	v.Unlock(pass)
	if !v.LockDeadline().IsZero() {
		t.Error("deadline with auto-lock off")
	}
	time.Sleep(100 * time.Millisecond)
	if !v.IsUnlocked() {
		t.Error("locked with auto-lock off")
	}
}

func TestVerifyPassphrase(t *testing.T) {
	v, _ := newVault(t)
	if err := v.VerifyPassphrase(pass); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{nil, []byte("vault passphrase on"), []byte("vault passphrase one!")} {
		if err := v.VerifyPassphrase(bad); !errors.Is(err, ErrWrongPassphrase) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	v.Lock()
	if err := v.VerifyPassphrase(pass); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
}

// F-04: after a suspend the monotonic timer is far behind; the wall-clock check must still lock.
func TestLockIfExpiredAfterSuspend(t *testing.T) {
	v, _ := newVault(t)
	base := time.Now()
	offset := time.Duration(0)
	v.now = func() time.Time { return base.Add(offset).Round(0) }
	v.SetAutoLock(10 * time.Minute)
	if v.LockIfExpired() || !v.IsUnlocked() {
		t.Fatal("locked too early")
	}
	offset = 9 * time.Minute
	if v.LockIfExpired() || !v.IsUnlocked() {
		t.Fatal("locked before the deadline")
	}
	offset = 11 * time.Minute // the "laptop lid" gap; the real timer has not fired
	if !v.LockIfExpired() || v.IsUnlocked() {
		t.Fatal("not locked after the wall clock passed the deadline")
	}
}

// F-06: an attacker key appended to index.json must not become one of "my" keys, and unlocking repairs the file.
func TestIndexTamperingIgnoredAndHealed(t *testing.T) {
	v, dir := newVault(t)
	mine, _ := keys.GeneratePQ("Mine")
	if _, err := v.AddKey(mine); err != nil {
		t.Fatal(err)
	}
	evil, _ := keys.GeneratePQ("Evil")
	idxPath := filepath.Join(dir, IndexName)
	raw := fmt.Sprintf(`{"version":1,"keys":[{"id":%q,"public":%q},{"id":%q,"public":%q}]}`,
		mine.ID(), mine.Public, evil.ID(), evil.Public)
	if err := os.WriteFile(idxPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	// Unlocked: the vault decides.
	rs, err := v.MyRecipients()
	if err != nil || len(rs) != 1 || rs[0].Text != mine.Public {
		t.Fatalf("unlocked me = %v %v", rs, err)
	}
	// Locked: the file is read, but the next unlock rewrites it.
	v.Lock()
	if rs, _ := v.MyRecipients(); len(rs) != 2 {
		t.Fatalf("locked me = %d (test setup)", len(rs))
	}
	if err := v.Unlock(pass); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(idxPath)
	if strings.Contains(string(b), evil.Public) {
		t.Fatal("tampered index not repaired")
	}
}
