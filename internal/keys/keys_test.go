package keys

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/plugin"
	"golang.org/x/crypto/ssh"
)

func encryptTo(t *testing.T, r age.Recipient, msg string) []byte {
	t.Helper()
	var b bytes.Buffer
	w, err := age.Encrypt(&b, r)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, msg)
	w.Close()
	return b.Bytes()
}

func decryptWith(t *testing.T, id age.Identity, ct []byte) string {
	t.Helper()
	r, err := age.Decrypt(bytes.NewReader(ct), id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	return string(b)
}

func roundTripKey(t *testing.T, k *Key) {
	t.Helper()
	rec, err := k.Recipient(nil)
	if err != nil {
		t.Fatal(err)
	}
	id, err := k.Identity(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := decryptWith(t, id, encryptTo(t, rec, "hi")); got != "hi" {
		t.Fatal("round trip failed")
	}
}

func TestGenerate(t *testing.T) {
	pq, err := GeneratePQ("Work")
	if err != nil {
		t.Fatal(err)
	}
	if pq.Type != TypePQ || !strings.HasPrefix(pq.Public, "age1pq1") || len(pq.Public) != 1959 ||
		!bytes.HasPrefix(pq.Secret, []byte("AGE-SECRET-KEY-PQ-1")) || pq.Label != "Work" || pq.Created.IsZero() {
		t.Fatalf("pq: %+v", pq.Badge())
	}
	if b := pq.Badge(); b.Short != "PQ" || b.PQ != PQYes {
		t.Error(b)
	}
	roundTripKey(t, pq)
	cl, err := GenerateX25519("Old")
	if err != nil {
		t.Fatal(err)
	}
	if cl.Type != TypeX25519 || cl.Badge().Short != "X25519" || cl.Badge().PQ != PQNo {
		t.Error("x25519")
	}
	roundTripKey(t, cl)
	if pub, err := PublicKey(string(pq.Secret)); err != nil || pub != pq.Public {
		t.Error("PublicKey", err)
	}
	if _, err := PublicKey("garbage"); !errors.Is(err, ErrUnknownIdentity) {
		t.Error(err)
	}
	if pq.SSHFingerprint() != "" {
		t.Error("fingerprint for non-ssh")
	}
	c := pq.Clone()
	c.Wipe()
	if c.Secret != nil || len(pq.Secret) == 0 {
		t.Error("clone/wipe")
	}
	if _, err := c.Identity(nil, nil); !errors.Is(err, ErrMalformedIdentity) {
		t.Error("identity after wipe")
	}
}

func TestShortID(t *testing.T) {
	id := ShortID("age1abc")
	if len(id) != 19 || strings.Count(id, "-") != 3 {
		t.Fatalf("format: %q", id)
	}
	if id != ShortID("age1abc") || id == ShortID("age1abd") {
		t.Error("not deterministic/unique")
	}
	for _, c := range strings.ReplaceAll(id, "-", "") {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", c) {
			t.Errorf("bad char %q", c)
		}
	}
	k, _ := GeneratePQ("")
	if k.ID() != ShortID(k.Public) {
		t.Error("ID")
	}
	p := &Key{Type: TypePlugin, Secret: []byte("AGE-PLUGIN-X-1")}
	if p.ID() == ShortID("AGE-PLUGIN-X-1") {
		t.Error("plugin ID must be domain separated")
	}
}

func TestParseIdentities(t *testing.T) {
	pq, _ := GeneratePQ("")
	cl, _ := GenerateX25519("")
	pl := plugin.EncodeIdentity("yubikey", []byte("slot1"))
	plRec := plugin.EncodeRecipient("yubikey", []byte("pub"))
	grouped := strings.ToLower(string(cl.Secret))
	grouped = grouped[:10] + " " + grouped[10:20] + "\t" + grouped[20:]
	text := "\uFEFF# created: 2024-01-02T03:04:05Z\r\n# label: Work\r\n# public key: " + pq.Public + "\r\n" +
		string(pq.Secret) + "\r\n\n" + grouped + "\n" +
		"#       Recipient: " + plRec + "\n" + pl + "\n" + string(pq.Secret) + "\n"
	ks, err := ParseIdentities([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if len(ks) != 3 {
		t.Fatalf("got %d keys", len(ks))
	}
	if ks[0].Label != "Work" || ks[0].Created.Format(time.RFC3339) != "2024-01-02T03:04:05Z" || ks[0].Public != pq.Public {
		t.Errorf("meta: %+v", ks[0])
	}
	if ks[1].Type != TypeX25519 || !bytes.Equal(ks[1].Secret, cl.Secret) || ks[1].Label != "" {
		t.Errorf("grouped lowercase key: %+v", ks[1])
	}
	if ks[2].Type != TypePlugin || ks[2].Plugin != "yubikey" || ks[2].Public != plRec {
		t.Errorf("plugin: %+v", ks[2])
	}
	if b := ks[2].Badge(); b.Short != "Plugin" || b.PQ != PQNo {
		t.Errorf("plugin badge: %+v", b)
	}

	bad := []struct {
		in  string
		err error
	}{
		{"# nothing\n", ErrNoIdentities},
		{"AGE-SECRET-KEY-1XXXX\n", ErrMalformedIdentity},
		{"AGE-SECRET-KEY-PQ-1XXXX\n", ErrMalformedIdentity},
		{"AGE-PLUGIN-!!-1XX\n", ErrMalformedIdentity},
		{pq.Public + "\n", ErrRecipientNotIdentity},
		{"hello\n", ErrUnknownIdentity},
		{"\xff\n", ErrNotUTF8},
	}
	for _, c := range bad {
		_, err := ParseIdentities([]byte(c.in))
		if !errors.Is(err, c.err) {
			t.Errorf("%.20q: %v want %v", c.in, err, c.err)
		}
	}
	_, err = ParseIdentities([]byte("# x\n" + string(pq.Secret) + "X\n"))
	var le *LineError
	if !errors.As(err, &le) || le.Line != 2 || strings.Contains(err.Error(), "AGE-SECRET") {
		t.Errorf("line error: %v", err)
	}
	if _, err := ParseIdentities(make([]byte, IdentityFileLimit+1)); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
}

func TestPluginIdentity(t *testing.T) {
	pl := plugin.EncodeIdentity("frood", []byte("x"))
	k, err := ParsePluginIdentity(pl, "")
	if err != nil || k.Public != "" || k.Plugin != "frood" {
		t.Fatal(err, k)
	}
	if b := k.Badge(); b.PQ != PQUnknown || b.Short != "Plugin" {
		t.Error(b)
	}
	if _, err := k.RecipientInfo(); !errors.Is(err, ErrNoPublicKey) {
		t.Error(err)
	}
	if r, err := k.Recipient(nil); err != nil || r == nil {
		t.Error("identity-based recipient", err)
	}
	if id, err := k.Identity(nil, nil); err != nil || id == nil {
		t.Error(err)
	}
	pq, _ := GeneratePQ("")
	k2, err := ParsePluginIdentity(pl, pq.Public)
	if err != nil || k2.Badge().PQ != PQYes {
		t.Error("pq plugin badge", err)
	}
	if _, err := ParsePluginIdentity(pl, "ssh-ed25519 AAAA"); !errors.Is(err, ErrPluginPublicMismatch) {
		t.Error(err)
	}
	if _, err := ParsePluginIdentity(string(pq.Secret), ""); !errors.Is(err, ErrUnknownIdentity) {
		t.Error(err)
	}
	if _, err := ParsePluginIdentity("AGE-PLUGIN-1", ""); !errors.Is(err, ErrMalformedIdentity) {
		t.Error(err)
	}
	// Tag badges.
	for pfx, want := range map[string]Badge{
		"age1tag1qq":   {"Tag", "Hardware · classic", PQNo},
		"age1tagpq1qq": {"Tag", "Hardware · PQ", PQYes},
	} {
		kk := &Key{Type: TypePlugin, Public: pfx}
		if b := kk.Badge(); b != want {
			t.Errorf("%s: %+v", pfx, b)
		}
	}
	if b := (&Key{Type: "weird"}).Badge(); b.PQ != PQUnknown {
		t.Error(b)
	}
	if _, err := (&Key{Type: "weird", Secret: []byte("x")}).Identity(nil, nil); !errors.Is(err, ErrUnknownIdentity) {
		t.Error(err)
	}
	if _, err := (&Key{Type: TypePQ}).Recipient(nil); !errors.Is(err, ErrNoPublicKey) {
		t.Error(err)
	}
}

func sshEd25519PEM(t *testing.T, pass []byte) ([]byte, ssh.PublicKey) {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	var blk *pem.Block
	var err error
	if pass != nil {
		blk, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "c", pass)
	} else {
		blk, err = ssh.MarshalPrivateKey(priv, "c")
	}
	if err != nil {
		t.Fatal(err)
	}
	pk, _ := ssh.NewPublicKey(pub)
	return pem.EncodeToMemory(blk), pk
}

func TestSSHKeys(t *testing.T) {
	// Unencrypted ed25519 (OpenSSH).
	pemB, pk := sshEd25519PEM(t, nil)
	k, err := ParseSSHPrivateKey(pemB, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if k.Type != TypeSSHEd25519 || k.SSHEncrypted || k.SSHFingerprint() != ssh.FingerprintSHA256(pk) || k.Badge().Short != "SSH" {
		t.Errorf("ed25519: %+v", k)
	}
	roundTripKey(t, k)

	// Encrypted OpenSSH: public key embedded, passphrase asked lazily.
	pass := []byte("hunter2")
	pemE, pkE := sshEd25519PEM(t, pass)
	ke, err := ParseSSHPrivateKey(pemE, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !ke.SSHEncrypted || !bytes.Equal(ke.Secret, pemE) || ke.SSHFingerprint() != ssh.FingerprintSHA256(pkE) {
		t.Error("encrypted ed25519")
	}
	rec, _ := ke.Recipient(nil)
	ct := encryptTo(t, rec, "x")
	asked := 0
	id, err := ke.Identity(nil, func() ([]byte, error) { asked++; return []byte("hunter2"), nil })
	if err != nil {
		t.Fatal(err)
	}
	if decryptWith(t, id, ct) != "x" || asked != 1 {
		t.Error("encrypted decrypt")
	}
	// Not asked when the stanza doesn't match.
	other, _ := GeneratePQ("")
	orec, _ := other.Recipient(nil)
	id2, _ := ke.Identity(nil, func() ([]byte, error) { t.Error("asked for passphrase"); return nil, nil })
	if _, err := age.Decrypt(bytes.NewReader(encryptTo(t, orec, "y")), id2); err == nil {
		t.Error("should not match")
	}
	// nil passphrase func → error on match.
	id3, _ := ke.Identity(nil, nil)
	if _, err := age.Decrypt(bytes.NewReader(ct), id3); err == nil {
		t.Error("expected passphrase error")
	}
	// Mismatched .pub.
	if _, err := ParseSSHPrivateKey(pemE, ssh.MarshalAuthorizedKey(pk), nil); !errors.Is(err, ErrSSHPublicKeyMismatch) {
		t.Errorf("mismatch: %v", err)
	}
	if _, err := ParseSSHPrivateKey(pemE, []byte("junk"), nil); !errors.Is(err, ErrSSHMalformed) {
		t.Errorf("bad pub: %v", err)
	}

	// Encrypted PKCS#1 RSA: needs .pub or a passphrase.
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	//lint:ignore SA1019 test fixture for legacy encrypted PEM
	blk, err := x509.EncryptPEMBlock(rand.Reader, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(rk), []byte("pw"), x509.PEMCipherAES256)
	if err != nil {
		t.Fatal(err)
	}
	pemR := pem.EncodeToMemory(blk)
	rpk, _ := ssh.NewPublicKey(&rk.PublicKey)
	if _, err := ParseSSHPrivateKey(pemR, nil, nil); !errors.Is(err, ErrSSHNeedsPublicKey) {
		t.Errorf("rsa no pub: %v", err)
	}
	kr, err := ParseSSHPrivateKey(pemR, ssh.MarshalAuthorizedKey(rpk), nil)
	if err != nil || kr.Type != TypeSSHRSA || !kr.SSHEncrypted {
		t.Fatalf("rsa with pub: %v", err)
	}
	kr2, err := ParseSSHPrivateKey(pemR, nil, func() ([]byte, error) { return []byte("pw"), nil })
	if err != nil || kr2.Public != kr.Public {
		t.Fatalf("rsa via passphrase: %v", err)
	}
	if _, err := ParseSSHPrivateKey(pemR, nil, func() ([]byte, error) { return []byte("bad"), nil }); !errors.Is(err, ErrWrongPassphrase) {
		t.Errorf("rsa wrong pass: %v", err)
	}
	rrec, _ := kr.Recipient(nil)
	rid, _ := kr.Identity(nil, func() ([]byte, error) { return []byte("pw"), nil })
	if decryptWith(t, rid, encryptTo(t, rrec, "rsa")) != "rsa" {
		t.Error("rsa decrypt")
	}

	// Unencrypted PKCS#8 RSA.
	p8, _ := x509.MarshalPKCS8PrivateKey(rk)
	k8, err := ParseSSHPrivateKey(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: p8}), nil, nil)
	if err != nil || k8.Type != TypeSSHRSA {
		t.Fatalf("pkcs8: %v", err)
	}
	roundTripKey(t, k8)

	// Unsupported: ECDSA, small RSA.
	ek, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	eb, _ := ssh.MarshalPrivateKey(ek, "")
	if _, err := ParseSSHPrivateKey(pem.EncodeToMemory(eb), nil, nil); !errors.Is(err, ErrSSHUnsupported) {
		t.Errorf("ecdsa: %v", err)
	}
	small, _ := rsa.GenerateKey(rand.Reader, 1024)
	if _, err := ParseSSHPrivateKey(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(small)}), nil, nil); !errors.Is(err, ErrSSHUnsupported) {
		t.Errorf("rsa1024: %v", err)
	}
	if _, err := ParseSSHPrivateKey([]byte("-----BEGIN NONSENSE-----\n-----END NONSENSE-----\n"), nil, nil); err == nil {
		t.Error("garbage accepted")
	}
	if _, err := ParseSSHPrivateKey(make([]byte, SSHKeyLimit), nil, nil); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
	if _, err := (&Key{Type: TypeSSHEd25519, Secret: []byte("x")}).Identity(nil, nil); !errors.Is(err, ErrSSHMalformed) {
		t.Error(err)
	}
	if _, err := (&Key{Type: TypeSSHEd25519, SSHEncrypted: true, Secret: []byte("x"), Public: "bad"}).Identity(nil, nil); !errors.Is(err, ErrSSHMalformed) {
		t.Error(err)
	}
}

func TestBackupAndIdentityFile(t *testing.T) {
	pq, _ := GeneratePQ("Work")
	cl, _ := GenerateX25519("Old")
	pass := []byte("correct horse battery staple")
	for _, armored := range []bool{false, true} {
		bk, err := ExportBackup([]*Key{pq, cl}, pass, armored)
		if err != nil {
			t.Fatal(err)
		}
		if !IsAgeEncrypted(bk) {
			t.Fatal("not age")
		}
		if armored != bytes.HasPrefix(bk, []byte("-----BEGIN AGE ENCRYPTED FILE-----")) {
			t.Error("armor flag")
		}
		if err := CheckBackup(bk, pass, pq); err != nil {
			t.Errorf("check pq: %v", err)
		}
		if err := CheckBackup(bk, pass, cl); err != nil {
			t.Errorf("check cl: %v", err)
		}
		other, _ := GeneratePQ("")
		if err := CheckBackup(bk, pass, other); !errors.Is(err, ErrBackupMismatch) {
			t.Errorf("other: %v", err)
		}
		if err := CheckBackup(bk, []byte("wrong"), pq); !errors.Is(err, ErrWrongPassphrase) {
			t.Errorf("wrong pass: %v", err)
		}
		ks, err := ParseIdentityFile(bk, ImportOptions{FilePassphrase: func() ([]byte, error) { return append([]byte(nil), pass...), nil }})
		if err != nil || len(ks) != 2 || ks[0].Label != "Work" || ks[1].Label != "Old" {
			t.Fatalf("import backup: %v", err)
		}
	}
	if _, err := ParseIdentityFile([]byte("age-encryption.org/v1\n"), ImportOptions{}); !errors.Is(err, ErrWrongPassphrase) {
		t.Error(err)
	}
	if _, err := ExportBackup([]*Key{pq}, nil, false); !errors.Is(err, ErrPassphraseEmpty) {
		t.Error(err)
	}
	if _, err := DecryptPassphraseFile([]byte("x"), nil); !errors.Is(err, ErrPassphraseEmpty) {
		t.Error(err)
	}
	if _, err := EncryptWithPassphrase([]byte("x"), pass, 23, false); err == nil {
		t.Error("wf 23 accepted")
	}

	// Not passphrase-encrypted.
	rec, _ := pq.Recipient(nil)
	if _, err := DecryptPassphraseFile(encryptTo(t, rec, "x"), pass); !errors.Is(err, ErrNotPassphraseFile) {
		t.Errorf("not pass: %v", err)
	}
	// Garbage.
	if _, err := DecryptPassphraseFile([]byte("age-encryption.org/v1\n-> junk\n"), pass); !errors.Is(err, ErrCorruptFile) {
		t.Errorf("corrupt: %v", err)
	}

	// SSH backups contain the PEM, alone.
	pemB, _ := sshEd25519PEM(t, []byte("sshpw"))
	sk, _ := ParseSSHPrivateKey(pemB, nil, nil)
	if _, err := ExportBackup([]*Key{sk, pq}, pass, false); !errors.Is(err, ErrBackupMixedSSH) {
		t.Error(err)
	}
	sbk, err := ExportBackup([]*Key{sk}, pass, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckBackup(sbk, pass, sk); err != nil {
		t.Errorf("ssh check: %v", err)
	}
	if err := CheckBackup(sbk, pass, pq); !errors.Is(err, ErrBackupMismatch) {
		t.Errorf("ssh vs pq: %v", err)
	}
	ks, err := ParseIdentityFile(sbk, ImportOptions{FilePassphrase: func() ([]byte, error) { return []byte("correct horse battery staple"), nil }})
	if err != nil || len(ks) != 1 || !bytes.Equal(ks[0].Secret, pemB) {
		t.Errorf("ssh import: %v", err)
	}
	pemU, _ := sshEd25519PEM(t, nil)
	su, _ := ParseSSHPrivateKey(pemU, nil, nil)
	ubk, _ := ExportBackup([]*Key{su}, pass, false)
	if err := CheckBackup(ubk, pass, su); err != nil {
		t.Errorf("ssh unenc check: %v", err)
	}

	// Plugin backup compares bytes.
	pl, _ := ParsePluginIdentity(plugin.EncodeIdentity("frood", []byte("x")), "")
	pbk, _ := ExportBackup([]*Key{pl}, pass, false)
	if err := CheckBackup(pbk, pass, pl); err != nil {
		t.Errorf("plugin check: %v", err)
	}

	// Plain file + PEM via ParseIdentityFile.
	if ks, err := ParseIdentityFile(append([]byte("\n\n"), pemU...), ImportOptions{}); err != nil || ks[0].Type != TypeSSHEd25519 {
		t.Errorf("pem: %v", err)
	}
	txt, _ := FormatKeysTxt([]*Key{pq})
	if ks, err := ParseIdentityFile(txt, ImportOptions{}); err != nil || ks[0].Public != pq.Public {
		t.Errorf("plain: %v", err)
	}
	if _, err := ParseIdentityFile([]byte("-----BEGIN X-----\n"), ImportOptions{}); err == nil {
		t.Error("bad pem")
	}
}

func TestFormatKeysTxt(t *testing.T) {
	pq, _ := GeneratePQ("Work\nkey")
	cl, _ := GenerateX25519("")
	out, err := FormatKeysTxt([]*Key{pq, cl})
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "# label: Work key\n# created: ") || !strings.Contains(s, "# public key: "+pq.Public+"\n"+string(pq.Secret)+"\n") {
		t.Errorf("format:\n%s", s)
	}
	if _, err := FormatKeysTxt(nil); !errors.Is(err, ErrNoIdentities) {
		t.Error(err)
	}
	if _, err := FormatKeysTxt([]*Key{{Type: TypePQ}}); !errors.Is(err, ErrMalformedIdentity) {
		t.Error(err)
	}
	pemB, _ := sshEd25519PEM(t, nil)
	sk, _ := ParseSSHPrivateKey(pemB, nil, nil)
	if _, err := FormatKeysTxt([]*Key{sk}); !errors.Is(err, ErrBackupMixedSSH) {
		t.Error(err)
	}

	// Interop: age CLI decrypts with the exported keys.txt.
	agePath, err := exec.LookPath("age")
	if err != nil {
		t.Skip("age CLI not on PATH")
	}
	dir := t.TempDir()
	kf := filepath.Join(dir, "keys.txt")
	os.WriteFile(kf, out, 0o600)
	rec, _ := cl.Recipient(nil)
	ef := filepath.Join(dir, "x.age")
	os.WriteFile(ef, encryptTo(t, rec, "cli"), 0o600)
	got, err := exec.Command(agePath, "-d", "-i", kf, ef).Output()
	if err != nil || string(got) != "cli" {
		t.Errorf("age -d -i: %v %q", err, got)
	}
}

func TestAgeKeygenInterop(t *testing.T) {
	kg, err := exec.LookPath("age-keygen")
	if err != nil {
		t.Skip("age-keygen not on PATH")
	}
	out, err := exec.Command(kg).Output()
	if err != nil {
		t.Fatal(err)
	}
	ks, err := ParseIdentities(out)
	if err != nil || len(ks) != 1 || ks[0].Type != TypePQ || ks[0].Created.IsZero() {
		t.Fatalf("parse age-keygen output: %v", err)
	}
	cmd := exec.Command(kg, "-y")
	cmd.Stdin = bytes.NewReader(out)
	pub, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(pub)) != ks[0].Public {
		t.Errorf("public key mismatch: %v", err)
	}
}

func TestSOPS(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SOPS_AGE_KEY_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	p, fromEnv, err := SOPSKeysPath()
	if err != nil || fromEnv {
		t.Fatal(err)
	}
	cfg, _ := os.UserConfigDir()
	if p != filepath.Join(cfg, "sops", "age", "keys.txt") {
		t.Errorf("path %s", p)
	}
	custom := filepath.Join(dir, "custom", "k.txt")
	t.Setenv("SOPS_AGE_KEY_FILE", custom)
	if p, fromEnv, _ := SOPSKeysPath(); p != custom || !fromEnv {
		t.Error("env override")
	}

	existing := []byte("# my old key\nAGE-SECRET-KEY-1EXISTING") // no trailing newline
	os.MkdirAll(filepath.Dir(custom), 0o700)
	os.WriteFile(custom, existing, 0o644)
	pq, _ := GeneratePQ("Work")
	cl, _ := GenerateX25519("")
	res, err := AppendToSOPS(custom, []*Key{pq, cl})
	if err != nil || len(res.Added) != 2 || res.Path != custom {
		t.Fatalf("append: %v %+v", err, res)
	}
	got, _ := os.ReadFile(custom)
	if !bytes.HasPrefix(got, append(existing, '\n')) {
		t.Error("existing content changed")
	}
	if !bytes.Contains(got, []byte("# added by AgeDesk ")) || !bytes.Contains(got, pq.Secret) || !bytes.Contains(got, cl.Secret) {
		t.Errorf("content:\n%s", got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(custom); fi.Mode().Perm() != 0o600 {
			t.Errorf("perm %v", fi.Mode())
		}
	}
	res, err = AppendToSOPS(custom, []*Key{pq})
	if err != nil || len(res.Added) != 0 || len(res.Skipped) != 1 {
		t.Errorf("dup: %v %+v", err, res)
	}
	got2, _ := os.ReadFile(custom)
	if !bytes.Equal(got, got2) {
		t.Error("file changed on no-op")
	}
	// New file in a new directory; symlink is followed.
	fresh := filepath.Join(dir, "a", "b", "keys.txt")
	if _, err := AppendToSOPS(fresh, []*Key{pq}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(fresh); !bytes.HasPrefix(b, []byte("# added by AgeDesk")) {
		t.Errorf("fresh:\n%s", b)
	}
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "link.txt")
		os.Symlink(fresh, link)
		if _, err := AppendToSOPS(link, []*Key{cl}); err != nil {
			t.Fatal(err)
		}
		if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
			t.Error("symlink replaced")
		}
		if b, _ := os.ReadFile(fresh); !bytes.Contains(b, cl.Secret) {
			t.Error("target not updated")
		}
	}
	pemB, _ := sshEd25519PEM(t, nil)
	sk, _ := ParseSSHPrivateKey(pemB, nil, nil)
	if _, err := AppendToSOPS(custom, []*Key{sk}); !errors.Is(err, ErrSOPSUnsupported) {
		t.Error(err)
	}

	// Interop with sops if installed.
	if _, err := exec.LookPath("sops"); err == nil {
		t.Log("sops present; end-to-end SOPS test lives in test/ (M2 interop)")
	}
}

func TestParseIdentityLine(t *testing.T) {
	pq, _ := GeneratePQ("")
	b := append([]byte(nil), pq.Secret...)
	k, err := ParseIdentityLine(b)
	if err != nil || k.Public != pq.Public {
		t.Fatal(err)
	}
	for i := range b {
		b[i] = 0
	}
	if !bytes.Equal(k.Secret, pq.Secret) {
		t.Error("input retained")
	}
	if _, err := ParseIdentityLine([]byte("nope")); !errors.Is(err, ErrUnknownIdentity) {
		t.Error(err)
	}
}
