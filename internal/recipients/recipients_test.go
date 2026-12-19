package recipients

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/plugin"
	"filippo.io/age/tag"
	"filippo.io/hpke"
	"golang.org/x/crypto/ssh"
)

func pqKey(t *testing.T) string {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id.Recipient().String()
}

func x25519Key(t *testing.T) string {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id.Recipient().String()
}

func sshEd(t *testing.T, comment string) string {
	t.Helper()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	pk, _ := ssh.NewPublicKey(pub)
	s := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk)))
	if comment != "" {
		s += " " + comment
	}
	return s
}

func sshRSA(t *testing.T, bits int) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	pk, _ := ssh.NewPublicKey(&k.PublicKey)
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk)))
}

func sshECDSA(t *testing.T) string {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	pk, _ := ssh.NewPublicKey(&k.PublicKey)
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pk)))
}

func tagKey(t *testing.T) string {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	b := elliptic.MarshalCompressed(elliptic.P256(), k.X, k.Y)
	r, err := tag.NewClassicRecipient(b)
	if err != nil {
		t.Fatal(err)
	}
	return r.String()
}

func pluginKey(t *testing.T, name string) string {
	t.Helper()
	s := plugin.EncodeRecipient(name, []byte("some data here"))
	if s == "" {
		t.Fatal("encode failed")
	}
	return s
}

func TestParseKinds(t *testing.T) {
	ed := sshEd(t, "me@laptop")
	cases := []struct {
		in    string
		kind  Kind
		class Class
	}{
		{pqKey(t), KindPQ, ClassPQ},
		{x25519Key(t), KindX25519, ClassClassic},
		{ed, KindSSHEd25519, ClassClassic},
		{sshRSA(t, 2048), KindSSHRSA, ClassClassic},
		{tagKey(t), KindTag, ClassClassic},
		{pluginKey(t, "frood"), KindPlugin, ClassUnknownPlugin},
		{pluginKey(t, "yubikey"), KindPlugin, ClassClassic},
	}
	for _, c := range cases {
		r, err := Parse(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.kind, err)
		}
		if r.Kind != c.kind || r.Class() != c.class {
			t.Errorf("%s: got kind %s class %s", c.in[:12], r.Kind, r.Class())
		}
		if r.IsPQ() != (c.class == ClassPQ) {
			t.Errorf("IsPQ mismatch for %s", c.kind)
		}
		ar, err := r.AgeRecipient(nil)
		if err != nil || ar == nil {
			t.Errorf("%s: AgeRecipient: %v", c.kind, err)
		}
	}
	r, _ := Parse(ed)
	if r.Comment != "me@laptop" || !strings.HasPrefix(r.Fingerprint, "SHA256:") || strings.Contains(r.Text, "laptop") {
		t.Errorf("ssh metadata: %+v", r)
	}
	if r, _ := Parse(cases[3].in); r.Bits != 2048 {
		t.Errorf("bits = %d", r.Bits)
	}
}

func tagPQKey(t *testing.T) string {
	t.Helper()
	k, err := hpke.MLKEM768P256().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	r, err := tag.NewHybridRecipient(k.PublicKey().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return r.String()
}

func TestParseTagPQ(t *testing.T) {
	k := tagPQKey(t)
	r, err := Parse(k)
	if err != nil || r.Kind != KindTagPQ || r.Class() != ClassPQ || r.Text != k {
		t.Fatalf("tagpq: %v %+v", err, r)
	}
	if _, err := r.AgeRecipient(nil); err != nil {
		t.Fatal(err)
	}
	pq, _ := Parse(pqKey(t))
	if m := CheckMix([]*Recipient{r, pq}); m.Err != nil {
		t.Errorf("tagpq+pq should mix: %v", m.Err)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		in  string
		err error
	}{
		{"", ErrEmpty},
		{"hello", ErrUnknownType},
		{"age1pq1xxxx", ErrMalformed},
		{"age1tagpq1xxxx", ErrMalformed},
		{"age1qqqq", ErrMalformed},
		{"age1frood1zzzz", ErrMalformed},
		{"github:octocat", ErrGitHubRemoved},
		{"AGE-SECRET-KEY-1QQQQ", ErrIdentityNotRecipient},
		{"ssh-ed25519 AAAAbad", ErrMalformed},
		{sshECDSA(t), ErrUnsupportedSSHKey},
		{sshRSA(t, 1024), ErrUnsupportedSSHKey},
	}
	for _, c := range cases {
		_, err := Parse(c.in)
		if !errors.Is(err, c.err) {
			t.Errorf("%.20q: got %v, want %v", c.in, err, c.err)
		}
		if err != nil && len(c.in) > 12 && strings.Contains(err.Error(), c.in[8:]) {
			t.Errorf("error echoes key material: %v", err)
		}
	}
	_, err := Parse(sshECDSA(t))
	var u *UnsupportedSSHKeyError
	if !errors.As(err, &u) || u.Type != "ecdsa-sha2-nistp256" {
		t.Errorf("unsupported type: %v", err)
	}
	// Uppercase is rejected strictly.
	if _, err := Parse(strings.ToUpper(x25519Key(t))); err == nil {
		t.Error("strict parse accepted uppercase")
	}
}

func TestParseLenient(t *testing.T) {
	k := x25519Key(t)
	for _, in := range []string{
		"\uFEFF" + k, "  " + k + "\r\n", strings.ToUpper(k), k + "  # alice",
	} {
		r, err := ParseLenient(in)
		if err != nil || r.Text != k {
			t.Errorf("%q: %v", in, err)
		}
	}
	ed := sshEd(t, "c")
	if r, err := ParseLenient("  " + strings.Replace(ed, " ", "   ", 1)); err != nil || r.Kind != KindSSHEd25519 {
		t.Errorf("ssh lenient: %v", err)
	}
	// Mixed case stays invalid.
	if _, err := ParseLenient("Age1" + k[4:]); err == nil {
		t.Error("mixed case accepted")
	}
}

func TestPassphraseAndDedupe(t *testing.T) {
	p := Passphrase()
	if p.Class() != ClassPassphrase {
		t.Fatal(p.Class())
	}
	if _, err := p.AgeRecipient(nil); err == nil {
		t.Error("passphrase AgeRecipient should fail")
	}
	a, _ := Parse(pqKey(t))
	b, _ := Parse(a.Text)
	if got := Dedupe([]*Recipient{a, b, a}); len(got) != 1 {
		t.Errorf("dedupe: %d", len(got))
	}
}

func TestCheckMix(t *testing.T) {
	pq1, _ := Parse(pqKey(t))
	pq2, _ := Parse(pqKey(t))
	cl, _ := Parse(x25519Key(t))
	ssh1, _ := Parse(sshEd(t, ""))
	unk, _ := Parse(pluginKey(t, "frood"))

	if m := CheckMix([]*Recipient{pq1, pq2}); m.Err != nil || m.Class != ClassPQ {
		t.Errorf("pq: %+v", m)
	}
	if m := CheckMix([]*Recipient{cl, ssh1}); m.Err != nil || m.Class != ClassClassic {
		t.Errorf("classic: %+v", m)
	}
	if m := CheckMix([]*Recipient{pq1, cl}); !errors.Is(m.Err, ErrMixedPQClassic) || len(m.PQ) != 1 || len(m.Classic) != 1 {
		t.Errorf("mixed: %+v", m)
	}
	if m := CheckMix([]*Recipient{Passphrase()}); m.Err != nil || m.Class != ClassPassphrase {
		t.Errorf("pass alone: %+v", m)
	}
	if m := CheckMix([]*Recipient{Passphrase(), pq1}); !errors.Is(m.Err, ErrPassphraseNotAlone) {
		t.Errorf("pass+pq: %+v", m)
	}
	if m := CheckMix(nil); !errors.Is(m.Err, ErrNoRecipients) {
		t.Errorf("empty: %+v", m)
	}
	if m := CheckMix([]*Recipient{pq1, unk}); m.Err != nil || len(m.Unknown) != 1 || m.Class != ClassPQ {
		t.Errorf("unknown plugin: %+v", m)
	}
	if m := CheckMix([]*Recipient{unk}); m.Class != ClassUnknownPlugin {
		t.Errorf("only unknown: %+v", m)
	}
	many := make([]*Recipient, 0, MaxRecipients+1)
	for i := 0; i <= MaxRecipients; i++ {
		id, _ := age.GenerateX25519Identity()
		r, _ := Parse(id.Recipient().String())
		many = append(many, r)
	}
	if m := CheckMix(many); !errors.Is(m.Err, ErrTooManyRecipients) {
		t.Errorf("too many: %v", m.Err)
	}

	// The library agrees with our verdict.
	r1, _ := pq1.AgeRecipient(nil)
	r2, _ := cl.AgeRecipient(nil)
	if _, err := age.Encrypt(&bytes.Buffer{}, r1, r2); err == nil {
		t.Error("library accepted mixed recipients")
	}
}

func TestValidateGroup(t *testing.T) {
	pq1, _ := Parse(pqKey(t))
	cl, _ := Parse(x25519Key(t))
	if err := ValidateGroup(nil); err != nil {
		t.Error(err)
	}
	if err := ValidateGroup([]*Recipient{pq1}); err != nil {
		t.Error(err)
	}
	if err := ValidateGroup([]*Recipient{pq1, cl}); !errors.Is(err, ErrMixedPQClassic) {
		t.Error(err)
	}
	if err := ValidateGroup([]*Recipient{Passphrase()}); !errors.Is(err, ErrPassphraseNotAlone) {
		t.Error(err)
	}
}

func TestIncludeMyself(t *testing.T) {
	myPQ, _ := Parse(pqKey(t))
	myCl, _ := Parse(x25519Key(t))
	mine := []*Recipient{myPQ, myCl}
	them, _ := Parse(pqKey(t))
	themCl, _ := Parse(sshEd(t, ""))

	out, added, err := IncludeMyself([]*Recipient{them}, mine)
	if err != nil || added != myPQ || len(out) != 2 {
		t.Errorf("pq: %v %v", err, added)
	}
	out, added, err = IncludeMyself([]*Recipient{themCl}, mine)
	if err != nil || added != myCl || len(out) != 2 {
		t.Errorf("classic: %v", err)
	}
	_, added, err = IncludeMyself(nil, mine)
	if err != nil || added != myPQ {
		t.Errorf("empty: %v", err)
	}
	_, added, err = IncludeMyself([]*Recipient{them, myPQ}, mine)
	if err != nil || added != nil {
		t.Errorf("already included: %v %v", err, added)
	}
	if _, _, err = IncludeMyself([]*Recipient{themCl}, []*Recipient{myPQ}); !errors.Is(err, ErrNoCompatibleOwnKey) {
		t.Errorf("no compatible: %v", err)
	}
	if _, _, err = IncludeMyself([]*Recipient{Passphrase()}, mine); !errors.Is(err, ErrPassphraseNotAlone) {
		t.Errorf("passphrase: %v", err)
	}
	if _, _, err = IncludeMyself([]*Recipient{them, themCl}, mine); !errors.Is(err, ErrMixedPQClassic) {
		t.Errorf("mixed: %v", err)
	}
}

func TestParseFileAndFormat(t *testing.T) {
	pq := pqKey(t)
	cl := x25519Key(t)
	ed := sshEd(t, "bob@host")
	data := "\uFEFF# Alice\r\n" + pq + "\r\n\r\n" + strings.ToUpper(cl) + " # trailing\n" +
		ed + "\n" + sshECDSA(t) + "\nnot a key\n" + pq + "\n# dangling comment\n"
	res, err := ParseFile([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 3 {
		t.Fatalf("entries: %d", len(res.Entries))
	}
	if res.Entries[0].Label != "Alice" || res.Entries[2].Label != "bob@host" || res.Entries[1].Label != "" {
		t.Errorf("labels: %+v", res.Entries)
	}
	if len(res.Skipped) != 3 {
		t.Fatalf("skipped: %+v", res.Skipped)
	}
	if res.Skipped[0].Type != "ecdsa-sha2-nistp256" || !errors.Is(res.Skipped[1].Reason, ErrUnknownType) || !errors.Is(res.Skipped[2].Reason, ErrDuplicate) {
		t.Errorf("skipped reasons: %+v", res.Skipped)
	}
	if len(res.Recipients()) != 3 {
		t.Error("Recipients()")
	}

	out := FormatFile("Team\nline2", []Labeled{
		{Label: "Alice\nEvil", Recipient: res.Entries[0].Recipient},
		{Recipient: res.Entries[1].Recipient},
		{Label: "dup", Recipient: res.Entries[0].Recipient},
		{Label: "pw", Recipient: Passphrase()},
	})
	want := "# Team\n# line2\n# Alice Evil\n" + pq + "\n" + cl + "\n"
	if string(out) != want {
		t.Errorf("format:\n%s\nwant\n%s", out, want)
	}
	if bytes.Contains(out, []byte("\r")) || bytes.HasPrefix(out, []byte("\xef\xbb\xbf")) {
		t.Error("non-strict output")
	}
	// Round trip.
	res2, err := ParseFile(out)
	if err != nil || len(res2.Entries) != 2 || res2.Entries[0].Label != "Alice Evil" {
		t.Errorf("roundtrip: %v %+v", err, res2)
	}

	if _, err := ParseFile([]byte("# x\n" + "AGE-SECRET-KEY-1ABC\n")); !errors.Is(err, ErrIdentityNotRecipient) {
		t.Errorf("identity: %v", err)
	} else if le := new(LineError); !errors.As(err, &le) || le.Line != 2 {
		t.Errorf("line error: %v", err)
	}
	if _, err := ParseFile([]byte{0xff, 0xfe, 'a'}); !errors.Is(err, ErrNotUTF8) {
		t.Errorf("utf8: %v", err)
	}
	if _, err := ParseFile(make([]byte, FileSizeLimit+1)); !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("size: %v", err)
	}
	if r, err := ParseFile([]byte("# only\n")); !errors.Is(err, ErrNoRecipients) || r == nil {
		t.Errorf("empty: %v", err)
	}
	long := strings.Repeat("a", LineLengthLimit+1)
	if r, _ := ParseFile([]byte(long + "\n" + pq)); len(r.Skipped) != 1 || !errors.Is(r.Skipped[0].Reason, ErrLineTooLong) {
		t.Errorf("long line: %+v", r.Skipped)
	}
}

func TestCommaList(t *testing.T) {
	a, b := pqKey(t), pqKey(t)
	ra, _ := Parse(a)
	rb, _ := Parse(b)
	rs, _ := Parse(sshEd(t, ""))
	if got := CommaList([]*Recipient{ra, rb, ra, rs, Passphrase()}); got != a+","+b+","+rs.Text {
		t.Errorf("comma list: %q", got)
	}
	if strings.Contains(rs.Text, ",") || strings.Count(rs.Text, " ") != 1 {
		t.Errorf("SSH key text must be 'type base64' without comment: %q", rs.Text)
	}
}

// TestFormatFileCLI checks that an exported recipients file is accepted by
// the official CLI.
func TestFormatFileCLI(t *testing.T) {
	agePath, err := exec.LookPath("age")
	if err != nil {
		t.Skip("age CLI not on PATH")
	}
	id, _ := age.GenerateHybridIdentity()
	r1, _ := Parse(id.Recipient().String())
	r2, _ := Parse(pqKey(t))
	dir := t.TempDir()
	rf := filepath.Join(dir, "r.txt")
	os.WriteFile(rf, FormatFile("hdr", []Labeled{{"me", r1}, {"you", r2}}), 0o600)
	cmd := exec.Command(agePath, "-R", rf)
	cmd.Stdin = strings.NewReader("hello")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("age -R: %v", err)
	}
	d, err := age.Decrypt(bytes.NewReader(out), id)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	b.ReadFrom(d)
	if b.String() != "hello" {
		t.Error("bad plaintext")
	}
}
