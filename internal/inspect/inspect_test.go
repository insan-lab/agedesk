package inspect

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/armor"
	"filippo.io/age/tag"
	"golang.org/x/crypto/ssh"
)

func tagRecipients(t *testing.T) (classic, hybrid *tag.Recipient, classicStr, hybridStr string) {
	t.Helper()
	b, err := os.ReadFile("testdata/tag-recipients.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Fields(string(b))
	c, err := tag.ParseRecipient(lines[0])
	if err != nil {
		t.Fatal(err)
	}
	h, err := tag.ParseRecipient(lines[1])
	if err != nil {
		t.Fatal(err)
	}
	return c, h, lines[0], lines[1]
}

func enc(t *testing.T, pt []byte, armored bool, rs ...age.Recipient) []byte {
	t.Helper()
	var buf bytes.Buffer
	var w io.Writer = &buf
	var aw io.WriteCloser
	if armored {
		aw = armor.NewWriter(&buf)
		w = aw
	}
	ew, err := age.Encrypt(w, rs...)
	if err != nil {
		t.Fatal(err)
	}
	ew.Write(pt)
	ew.Close()
	if aw != nil {
		aw.Close()
	}
	return buf.Bytes()
}

type fixture struct {
	name string
	data []byte
}

func fixtures(t *testing.T) []fixture {
	t.Helper()
	pq1, _ := age.GenerateHybridIdentity()
	pq2, _ := age.GenerateHybridIdentity()
	x, _ := age.GenerateX25519Identity()
	_, edPriv, _ := ed25519.GenerateKey(rand.Reader)
	ed, _ := agessh.NewEd25519Identity(edPriv)
	rsaKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	rsaID, _ := agessh.NewRSAIdentity(rsaKey)
	sc, _ := age.NewScryptRecipient("pw")
	sc.SetWorkFactor(10)
	tc, th, _, _ := tagRecipients(t)

	big := make([]byte, 3*64*1024+7)
	exact := make([]byte, 64*1024)
	var fs []fixture
	for _, armored := range []bool{false, true} {
		suffix := ""
		if armored {
			suffix = "-armor"
		}
		add := func(name string, pt []byte, rs ...age.Recipient) {
			fs = append(fs, fixture{name + suffix, enc(t, pt, armored, rs...)})
		}
		add("pq", []byte("hello"), pq1.Recipient())
		add("pq2-big", big, pq1.Recipient(), pq2.Recipient())
		add("x25519-empty", nil, x.Recipient())
		add("x25519-exact-chunk", exact, x.Recipient())
		add("ssh-ed25519", []byte("x"), ed.Recipient())
		add("ssh-rsa", []byte("x"), rsaID.Recipient())
		add("classic-mix", []byte("x"), x.Recipient(), ed.Recipient(), tc)
		add("scrypt", []byte("x"), sc)
		add("tagpq", []byte("x"), th, pq1.Recipient())
	}
	// Hand-made header with plugin and grease stanzas (MAC not checked).
	hdr := "age-encryption.org/v1\n-> piv-p256 abc def\nAAAA\n-> foo-grease x\n\n-> unknown-type\n\n--- " +
		strings.Repeat("A", 43) + "\n"
	fs = append(fs, fixture{"plugin-grease", append([]byte(hdr), make([]byte, 32)...)})
	hdr2 := "age-encryption.org/v1\n-> mlkem768x25519-grease\n\n-> unknown-type\n\n--- " + strings.Repeat("A", 43) + "\n"
	fs = append(fs, fixture{"unknown", append([]byte(hdr2), make([]byte, 32)...)})
	return fs
}

// Golden comparison with the real age-inspect --json (D-006).
func TestCompatWithAgeInspect(t *testing.T) {
	bin, err := exec.LookPath("age-inspect")
	if err != nil {
		t.Skip("age-inspect not on PATH")
	}
	dir := t.TempDir()
	for _, f := range fixtures(t) {
		p := filepath.Join(dir, f.name+".age")
		os.WriteFile(p, f.data, 0o644)
		want, err := exec.Command(bin, "--json", p).Output()
		if err != nil {
			t.Fatalf("%s: age-inspect: %v", f.name, err)
		}
		rep, err := InspectFile(p)
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		got, _ := rep.CompatJSON()
		if !bytes.Equal(got, want) {
			t.Errorf("%s: mismatch\n got: %s\nwant: %s", f.name, got, want)
		}
		// Unknown size (stdin) path.
		cmd := exec.Command(bin, "--json")
		cmd.Stdin = bytes.NewReader(f.data)
		want2, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		rep2, err := Inspect(bytes.NewReader(f.data), -1)
		if err != nil {
			t.Fatal(err)
		}
		got2, _ := rep2.CompatJSON()
		if !bytes.Equal(got2, want2) {
			t.Errorf("%s (stdin): mismatch\n got: %s\nwant: %s", f.name, got2, want2)
		}
	}
}

func TestReportExtras(t *testing.T) {
	fx := map[string][]byte{}
	for _, f := range fixtures(t) {
		fx[f.name] = f.data
	}
	r, err := Inspect(bytes.NewReader(fx["pq2-big"]), int64(len(fx["pq2-big"])))
	if err != nil {
		t.Fatal(err)
	}
	if r.Postquantum != "yes" || r.Recipients != 2 || len(r.Types) != 1 || r.Types[0].Count != 2 || r.Passphrase {
		t.Fatalf("%+v", r)
	}
	if r.Sizes.MinPayload != 3*64*1024+7 || r.Sizes.Overhead != 16+4*16 {
		t.Fatalf("sizes %+v", r.Sizes)
	}
	total := r.Sizes.Header + r.Sizes.Armor + r.Sizes.Overhead + r.Sizes.MinPayload
	if total != int64(len(fx["pq2-big"])) {
		t.Fatal("sizes don't add up")
	}
	r, _ = Inspect(bytes.NewReader(fx["scrypt-armor"]), -1)
	if !r.Passphrase || r.WorkFactor != 10 || r.WorkFactorTooHigh || !r.Armor || r.Sizes.Armor <= 0 {
		t.Fatalf("%+v", r)
	}
	r, _ = Inspect(bytes.NewReader(fx["classic-mix"]), -1)
	if r.Postquantum != "no" || len(r.Types) != 3 || !r.Types[1].Linkable || r.Types[0].Linkable || r.Types[0].Algorithm != "ECC" {
		t.Fatalf("%+v", r.Types)
	}
	r, _ = Inspect(bytes.NewReader(fx["plugin-grease"]), -1)
	if r.Postquantum != "no" || r.Recipients != 2 || r.Types[1].PQ != "ignored" || r.Types[2].PQ != "unknown" {
		t.Fatalf("%+v", r.Types)
	}
	high := bytes.Replace(fx["scrypt"], []byte(" 10\n"), []byte(" 23\n"), 1)
	r, _ = Inspect(bytes.NewReader(high), -1)
	if !r.WorkFactorTooHigh || r.WorkFactor != 23 {
		t.Fatalf("%+v", r)
	}
	if r.Header() == nil || !r.Header().IsPassphrase() {
		t.Fatal("Header()")
	}
	// Extended JSON is a superset of the compat JSON.
	ext, _ := json.Marshal(r)
	var m map[string]any
	json.Unmarshal(ext, &m)
	for _, k := range []string{"version", "postquantum", "armor", "stanza_types", "sizes", "agedesk_types", "agedesk_passphrase"} {
		if _, ok := m[k]; !ok {
			t.Errorf("missing JSON key %q", k)
		}
	}
}

func TestInspectErrors(t *testing.T) {
	cases := map[string][]byte{
		"not age":   []byte("hello world\n"),
		"empty":     nil,
		"too small": []byte("age-encryption.org/v1\n-> X25519 a\n\n--- " + strings.Repeat("A", 43) + "\n123"),
		"bad size":  append([]byte("age-encryption.org/v1\n-> X25519 a\n\n--- "+strings.Repeat("A", 43)+"\n"), make([]byte, 16+64*1024+16+16)...),
	}
	for name, data := range cases {
		if _, err := Inspect(bytes.NewReader(data), int64(len(data))); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := InspectFile(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error")
	}
	// age-inspect doesn't authenticate: a truncated file still inspects (OQ-17).
	pq, _ := age.GenerateHybridIdentity()
	ct := enc(t, make([]byte, 200000), false, pq.Recipient())
	if _, err := Inspect(bytes.NewReader(ct[:len(ct)-1000]), int64(len(ct)-1000)); err != nil {
		t.Fatal(err)
	}
}

func TestClassify(t *testing.T) {
	if Postquantum([]string{"mlkem768x25519", "scrypt"}) != "yes" ||
		Postquantum([]string{"mlkem768x25519", "X25519"}) != "no" ||
		Postquantum([]string{"mlkem768x25519", "x-grease", "weird"}) != "unknown" ||
		Postquantum([]string{"x-grease"}) != "yes" {
		t.Fatal("Postquantum")
	}
	if StanzaPQ("ssh-rsa") != "no" || StanzaPQ("a-grease") != "ignored" || StanzaPQ("fido") != "yes" || StanzaPQ("zz") != "unknown" {
		t.Fatal("StanzaPQ")
	}
	if ClassicAlgorithm("ssh-rsa") != "RSA" || ClassicAlgorithm("mlkem768x25519") != "" {
		t.Fatal("ClassicAlgorithm")
	}
}

func TestMatchKeys(t *testing.T) {
	mine, _ := age.GenerateHybridIdentity()
	other, _ := age.GenerateHybridIdentity()
	_, edPriv, _ := ed25519.GenerateKey(rand.Reader)
	ed, _ := agessh.NewEd25519Identity(edPriv)
	sshPub, _ := ssh.NewPublicKey(edPriv.Public())
	sshStr := string(ssh.MarshalAuthorizedKey(sshPub))
	_, edPriv2, _ := ed25519.GenerateKey(rand.Reader)
	sshPub2, _ := ssh.NewPublicKey(edPriv2.Public())
	tc, th, tcStr, thStr := tagRecipients(t)
	x, _ := age.GenerateX25519Identity()

	// PQ file for mine + hardware PQ key.
	ct := enc(t, []byte("x"), false, mine.Recipient(), th)
	r, err := Inspect(bytes.NewReader(ct), int64(len(ct)))
	if err != nil {
		t.Fatal(err)
	}
	ms := r.MatchKeys([]Candidate{
		{Label: "other", Identity: other},
		{Label: "mine", Identity: mine, Recipient: mine.Recipient().String()},
		{Label: "yubi-pq", Recipient: thStr},
		{Label: "yubi-classic", Recipient: tcStr},
	})
	if len(ms) != 2 || ms[0].Label != "mine" || ms[0].Confidence != CanOpen || ms[0].Stanza != -1 ||
		ms[1].Label != "yubi-pq" || ms[1].Confidence != Probably || ms[1].Stanza != 1 || ms[1].Index != 2 {
		t.Fatalf("%+v", ms)
	}

	// Classic file: SSH tag match without secrets; SSH identity unwraps.
	ct = enc(t, []byte("x"), true, x.Recipient(), ed.Recipient(), tc)
	r, _ = Inspect(bytes.NewReader(ct), -1)
	ms = r.MatchKeys([]Candidate{
		{Label: "laptop", Recipient: sshStr},
		{Label: "laptop-unlocked", Identity: ed},
		{Label: "other-ssh", Recipient: string(ssh.MarshalAuthorizedKey(sshPub2))},
		{Label: "yubi", Recipient: tcStr},
		{Label: "bad", Recipient: "ssh-ed25519 garbage"},
		{Label: "bad-tag", Recipient: "age1tag1garbage"},
		{Label: "x", Identity: x},
	})
	if len(ms) != 4 || ms[0].Label != "laptop" || ms[0].Confidence != Probably || ms[0].Stanza != 1 ||
		ms[1].Confidence != CanOpen || ms[2].Label != "yubi" || ms[2].Stanza != 2 || ms[3].Label != "x" {
		t.Fatalf("%+v", ms)
	}

	// Tampered header MAC is detected when a key unwraps.
	ct = enc(t, []byte("x"), false, mine.Recipient())
	i := bytes.Index(ct, []byte("\n--- ")) + 10
	if ct[i] == 'A' {
		ct[i] = 'B'
	} else {
		ct[i] = 'A'
	}
	r, _ = Inspect(bytes.NewReader(ct), int64(len(ct)))
	if ms := r.MatchKeys([]Candidate{{Label: "mine", Identity: mine}}); len(ms) != 0 || !r.HeaderTampered {
		t.Fatalf("%+v tampered=%v", ms, r.HeaderTampered)
	}
	if (&Report{}).MatchKeys([]Candidate{{Identity: mine}}) != nil {
		t.Fatal("empty report")
	}
	kt, tg, err := SSHTag(sshStr)
	if err != nil || kt != "ssh-ed25519" || len(tg) != 6 {
		t.Fatal(kt, tg, err)
	}
	if _, _, err := SSHTag("nope"); err == nil {
		t.Fatal("expected error")
	}
}
