package crypt

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"filippo.io/age/plugin"
	"filippo.io/age/tag"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

func pqID(t testing.TB) *age.HybridIdentity {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func x25519ID(t testing.TB) *age.X25519Identity {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func sshID(t testing.TB) *agessh.Ed25519Identity {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, err := agessh.NewEd25519Identity(priv)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func encryptBytes(t testing.TB, pt []byte, rs []age.Recipient, opts Options) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := Encrypt(context.Background(), &buf, bytes.NewReader(pt), rs, opts); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRoundTrip(t *testing.T) {
	pq := pqID(t)
	x := x25519ID(t)
	s := sshID(t)
	pt := bytes.Repeat([]byte("hello world "), 20000) // > 3 chunks
	cases := []struct {
		name string
		rs   []age.Recipient
		ids  []age.Identity
	}{
		{"pq", []age.Recipient{pq.Recipient()}, []age.Identity{pq}},
		{"x25519", []age.Recipient{x.Recipient()}, []age.Identity{x}},
		{"ssh", []age.Recipient{s.Recipient()}, []age.Identity{s}},
		{"classic-mix", []age.Recipient{x.Recipient(), s.Recipient()}, []age.Identity{s}},
		{"multi-ids", []age.Recipient{pq.Recipient()}, []age.Identity{x, s, pq}},
	}
	for _, c := range cases {
		for _, armored := range []bool{false, true} {
			ct := encryptBytes(t, pt, c.rs, Options{Armor: armored})
			if got := IsArmored(ct); got != armored {
				t.Fatalf("%s: IsArmored = %v", c.name, got)
			}
			if !LooksLikeAge(ct) {
				t.Fatalf("%s: LooksLikeAge false", c.name)
			}
			var out bytes.Buffer
			res, err := Decrypt(context.Background(), &out, bytes.NewReader(ct), c.ids, DecryptOptions{})
			if err != nil {
				t.Fatalf("%s armor=%v: %v", c.name, armored, err)
			}
			if !bytes.Equal(out.Bytes(), pt) {
				t.Fatalf("%s: plaintext mismatch", c.name)
			}
			if res.Written != int64(len(pt)) || res.Header.Armored != armored || res.Matched < 0 {
				t.Fatalf("%s: result %+v", c.name, res)
			}
		}
	}
}

func TestPassphrase(t *testing.T) {
	pt := []byte("secret message")
	ct := encryptBytes(t, pt, nil, Options{Passphrase: "correct horse", WorkFactor: MinWorkFactor})
	var out bytes.Buffer
	res, err := Decrypt(context.Background(), &out, bytes.NewReader(ct), nil, DecryptOptions{Passphrase: "correct horse"})
	if err != nil || out.String() != string(pt) {
		t.Fatalf("decrypt: %v %q", err, out.String())
	}
	if !res.Header.IsPassphrase() || res.Header.WorkFactor() != MinWorkFactor || res.Matched != -1 {
		t.Fatalf("header %+v", res.Header)
	}
	_, err = Decrypt(context.Background(), io.Discard, bytes.NewReader(ct), nil, DecryptOptions{Passphrase: "wrong"})
	if k := Classify(err); k != KindWrongPassphrase {
		t.Fatalf("wrong passphrase: kind %v (%v)", k, err)
	}
	_, err = Decrypt(context.Background(), io.Discard, bytes.NewReader(ct), []age.Identity{pqID(t)}, DecryptOptions{})
	if !errors.Is(err, ErrPassphraseRequired) || Classify(err) != KindPassphraseRequired {
		t.Fatalf("expected ErrPassphraseRequired, got %v", err)
	}
	// Caller-supplied scrypt identity works too.
	id, _ := PassphraseIdentity("correct horse")
	if _, err := Decrypt(context.Background(), io.Discard, bytes.NewReader(ct), []age.Identity{id}, DecryptOptions{}); err != nil {
		t.Fatal(err)
	}
	// Passphrase given for a key-encrypted file.
	pq := pqID(t)
	ct2 := encryptBytes(t, pt, []age.Recipient{pq.Recipient()}, Options{})
	_, err = Decrypt(context.Background(), io.Discard, bytes.NewReader(ct2), nil, DecryptOptions{Passphrase: "x"})
	if Classify(err) != KindNotPassphraseFile {
		t.Fatalf("expected not-passphrase-file, got %v", err)
	}
	// Passphrase + recipients is refused.
	_, err = Encrypt(context.Background(), io.Discard, strings.NewReader("x"), []age.Recipient{pq.Recipient()}, Options{Passphrase: "x"})
	if !errors.Is(err, ErrPassphraseNotAlone) {
		t.Fatalf("expected ErrPassphraseNotAlone, got %v", err)
	}
	for _, wf := range []int{14, 23} {
		if _, err := PassphraseRecipient("x", wf); !errors.Is(err, ErrWorkFactorRange) || Classify(err) != KindInvalidWorkFactor {
			t.Fatalf("wf %d: %v", wf, err)
		}
	}
	if _, err := PassphraseRecipient("", 0); Classify(err) != KindEmptyPassphrase {
		t.Fatalf("empty: %v", err)
	}
	if _, err := PassphraseIdentity(""); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("empty identity: %v", err)
	}
	if r, err := PassphraseRecipient("x", 0); err != nil || r == nil {
		t.Fatal(err)
	}
}

func TestWorkFactorTooHigh(t *testing.T) {
	ct := encryptBytes(t, []byte("x"), nil, Options{Passphrase: "p", WorkFactor: 15})
	ct = bytes.Replace(ct, []byte(" 15\n"), []byte(" 23\n"), 1)
	_, err := Decrypt(context.Background(), io.Discard, bytes.NewReader(ct), nil, DecryptOptions{Passphrase: "p"})
	info := Describe(err)
	if info.Kind != KindWorkFactorTooHigh || info.WorkFactor != 23 {
		t.Fatalf("got %+v (%v)", info, err)
	}
}

func TestCheckRecipients(t *testing.T) {
	pq := pqID(t).Recipient()
	x := x25519ID(t).Recipient()
	s := sshID(t).Recipient()
	sr, _ := PassphraseRecipient("p", 0)
	tagRaw := make([]byte, 33)
	tagRaw[0] = 2
	// Find a valid compressed P-256 point: use the generator's x-coordinate.
	gx, _ := hexDecode("6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296")
	copy(tagRaw[1:], gx)
	tg, err := tag.NewClassicRecipient(tagRaw)
	if err != nil {
		t.Fatal(err)
	}
	plugRec, err := plugin.NewRecipient(plugin.EncodeRecipient("zzznotinstalled", []byte{1, 2, 3}), &plugin.ClientUI{})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		rs   []age.Recipient
		want error
	}{
		{nil, ErrNoRecipients},
		{[]age.Recipient{pq}, nil},
		{[]age.Recipient{pq, pq}, nil},
		{[]age.Recipient{x, s, tg}, nil},
		{[]age.Recipient{pq, x}, ErrMixedPQClassic},
		{[]age.Recipient{s, pq}, ErrMixedPQClassic},
		{[]age.Recipient{pq, tg}, ErrMixedPQClassic},
		{[]age.Recipient{sr}, nil},
		{[]age.Recipient{sr, pq}, ErrPassphraseNotAlone},
		{[]age.Recipient{sr, sr}, ErrPassphraseNotAlone},
		{[]age.Recipient{pq, plugRec}, nil},
		{[]age.Recipient{pq, nil}, ErrNilRecipient},
		{make([]age.Recipient, MaxRecipients+1), ErrNilRecipient},
	}
	for i, c := range cases {
		err := CheckRecipients(c.rs)
		if c.want == nil && err != nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("case %d: got %v, want %v", i, err, c.want)
		}
	}
	var me *MixError
	if err := CheckRecipients([]age.Recipient{pq, x, pq}); !errors.As(err, &me) || len(me.PQ) != 2 || len(me.Classic) != 1 {
		t.Fatalf("MixError details: %+v", me)
	} else if Classify(err) != KindMixedPQClassic {
		t.Fatal("classify mix")
	}
	many := make([]Class, MaxRecipients+1)
	if err := CheckClasses(many); !errors.Is(err, ErrTooManyRecipients) || Classify(err) != KindTooManyRecipients {
		t.Fatalf("too many: %v", err)
	}
	if Classify(CheckClasses(nil)) != KindNoRecipients {
		t.Fatal("classify none")
	}
	if Classify(CheckClasses([]Class{ClassPassphrase, ClassPQ})) != KindPassphraseNotAlone {
		t.Fatal("classify passphrase")
	}
	if RecipientClass(pq) != ClassPQ || RecipientClass(x) != ClassClassic || RecipientClass(sr) != ClassPassphrase ||
		RecipientClass(plugRec) != ClassUnknown || RecipientClass(tg) != ClassClassic || RecipientClass(nil) != ClassUnknown {
		t.Fatal("RecipientClass")
	}
	for c, s := range map[Class]string{ClassPQ: "postquantum", ClassClassic: "classic", ClassPassphrase: "passphrase", ClassUnknown: "unknown"} {
		if c.String() != s {
			t.Fatalf("%d.String() = %q", c, c.String())
		}
	}
	// Mixing must be refused before anything is written.
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	os.WriteFile(in, []byte("x"), 0o644)
	if _, err := EncryptFile(context.Background(), in, "", []age.Recipient{pq, x}, FileOptions{}); !errors.Is(err, ErrMixedPQClassic) {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(dir); len(es) != 1 {
		t.Fatalf("output written despite mix error: %v", es)
	}
}

func hexDecode(s string) ([]byte, error) {
	b := make([]byte, len(s)/2)
	for i := range b {
		var v byte
		for _, c := range s[2*i : 2*i+2] {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= byte(c - '0')
			default:
				v |= byte(c-'a') + 10
			}
		}
		b[i] = v
	}
	return b, nil
}

func TestPluginFailureDoesNotAbort(t *testing.T) {
	s := sshID(t)
	ct := encryptBytes(t, []byte("data"), []age.Recipient{s.Recipient()}, Options{})
	pid, err := plugin.NewIdentity(plugin.EncodeIdentity("zzznotinstalled", []byte{1}), &plugin.ClientUI{})
	if err != nil {
		t.Fatal(err)
	}
	// The plugin is tried first (both non-native, stable order) and fails;
	// the SSH key must still be tried (D-009).
	var out bytes.Buffer
	res, err := Decrypt(context.Background(), &out, bytes.NewReader(ct), []age.Identity{pid, s}, DecryptOptions{})
	if err != nil || out.String() != "data" || res.Matched != 1 {
		t.Fatalf("got %v %q %+v", err, out.String(), res)
	}
	// Only the plugin: needs-plugin.
	_, err = Decrypt(context.Background(), io.Discard, bytes.NewReader(ct), []age.Identity{pid}, DecryptOptions{})
	info := Describe(err)
	if info.Kind != KindNeedsPlugin || info.Plugin != "zzznotinstalled" {
		t.Fatalf("got %+v", info)
	}
	var nm *NoMatchError
	if !errors.As(err, &nm) || len(nm.Failures) != 1 || nm.Failures[0].Index != 0 || nm.Tried != 1 {
		t.Fatalf("NoMatchError: %+v", nm)
	}
	if !strings.Contains(nm.Error(), "failed") || !strings.Contains(nm.Failures[0].Error(), "key #0") {
		t.Fatal(nm.Error())
	}
}

func TestClassifyRealErrors(t *testing.T) {
	pq := pqID(t)
	other := pqID(t)
	pt := bytes.Repeat([]byte{7}, 200000)
	ct := encryptBytes(t, pt, []age.Recipient{pq.Recipient()}, Options{})
	act := encryptBytes(t, pt, []age.Recipient{pq.Recipient()}, Options{Armor: true})
	ids := []age.Identity{pq}

	hdrEnd := bytes.Index(ct, []byte("\n---")) + 1
	tamperedMAC := bytes.Clone(ct)
	macLine := bytes.IndexByte(tamperedMAC[hdrEnd:], '\n') + hdrEnd
	if tamperedMAC[macLine-10] == 'A' {
		tamperedMAC[macLine-10] = 'B'
	} else {
		tamperedMAC[macLine-10] = 'A'
	}
	tamperedPayload := bytes.Clone(ct)
	tamperedPayload[len(ct)-100] ^= 1
	trailing := append(bytes.Clone(ct), 'x')
	actTrunc := []byte(strings.Replace(string(act), "-----END AGE ENCRYPTED FILE-----\n", "", 1))
	actCorrupt := []byte(strings.Replace(string(act), "\n", "\n!", 3))

	cases := []struct {
		name string
		in   []byte
		ids  []age.Identity
		want Kind
	}{
		{"wrong key", ct, []age.Identity{other}, KindNoMatch},
		{"truncated payload", ct[:len(ct)-1000], ids, KindCorrupted},
		{"truncated header", ct[:hdrEnd-10], ids, KindTruncated},
		{"truncated nonce", ct[:macLine+5], ids, KindTruncated},
		{"tampered mac", tamperedMAC, ids, KindTamperedHeader},
		{"tampered payload", tamperedPayload, ids, KindCorrupted},
		{"trailing data", trailing, ids, KindCorrupted},
		{"not age", []byte("hello, this is just text\n"), ids, KindNotAgeFile},
		{"empty", nil, ids, KindNotAgeFile},
		{"powershell crlf", bytes.ReplaceAll(ct, []byte("\n"), []byte("\r\n")), ids, KindPowerShellMangled},
		{"powershell utf16", append([]byte("\xff\xfea\x00g\x00e\x00-\x00e\x00n\x00c\x00r\x00y\x00p\x00"), 0), ids, KindPowerShellMangled},
		{"armor truncated", actTrunc, ids, KindTruncated},
		{"armor corrupt", actCorrupt, ids, KindInvalidArmor},
		{"no identities", ct, nil, KindNoIdentities},
		{"malformed header", []byte("age-encryption.org/v1\n-> \n--- x\n"), ids, KindMalformedHeader},
		{"newer version", []byte("age-encryption.org/v2\n-> X25519 abc\n--- x\n"), ids, KindUnsupportedVersion},
		{"newer version, intro only", []byte("age-encryption.org/v10"), ids, KindUnsupportedVersion},
		{"v1 prefix junk", []byte("age-encryption.org/v1x\n"), ids, KindNotAgeFile},
	}
	for _, c := range cases {
		_, err := Decrypt(context.Background(), io.Discard, bytes.NewReader(c.in), c.ids, DecryptOptions{})
		if err == nil {
			t.Errorf("%s: expected error", c.name)
			continue
		}
		info := Describe(err)
		if info.Kind != c.want {
			t.Errorf("%s: got %v want %v (%v)", c.name, info.Kind, c.want, err)
		}
		if info.Technical != err.Error() {
			t.Errorf("%s: technical text mismatch", c.name)
		}
		if c.want == KindNoMatch && len(info.StanzaTypes) != 1 {
			t.Errorf("%s: stanza types %v", c.name, info.StanzaTypes)
		}
	}
}

func TestClassifyMisc(t *testing.T) {
	cases := map[error]Kind{
		nil:                     KindNone,
		errors.New("weird"):     KindUnknown,
		context.Canceled:        KindCanceled,
		&ExistsError{Path: "x"}: KindExists,
		ErrSameFile:             KindSameFile,
		ErrArmoredNotSeekable:   KindNotSeekable,
		ErrTooLarge:             KindTooLarge,
		os.ErrNotExist:          KindNotFound,
		os.ErrPermission:        KindPermission,
		errors.New("yubikey plugin: PIN cancelled"):                                   KindPluginFailed,
		errors.New("incompatible recipients: [\"a\"] and [] can't be mixed"):          KindPassphraseNotAlone,
		errors.New("too many recipient stanzas: maximum is 1024"):                     KindTooManyRecipients,
		errors.New("failed to read header: parsing age header: header exceeds 2 MiB"): KindHeaderTooLarge,
	}
	for err, want := range cases {
		if got := Classify(err); got != want {
			t.Errorf("%v: got %v want %v", err, got, want)
		}
	}
	if Describe(errors.New("yubikey plugin: x")).Plugin != "yubikey" {
		t.Fatal("plugin name")
	}
	for k := KindNone; k <= KindUnsupportedVersion; k++ {
		if k.String() == "unknown" && k != KindUnknown {
			t.Errorf("kind %d has no name", k)
		}
	}
	if Kind(999).String() != "unknown" {
		t.Fatal("out of range kind")
	}
}

func TestHeader(t *testing.T) {
	pq := pqID(t)
	x := x25519ID(t)
	ct := encryptBytes(t, []byte("x"), []age.Recipient{x.Recipient(), x25519ID(t).Recipient()}, Options{Armor: true})
	h, rest, err := ReadHeader(bytes.NewReader(ct))
	if err != nil {
		t.Fatal(err)
	}
	if !h.Armored || len(h.Stanzas) != 2 || h.Types()[0] != "X25519" || h.IsPassphrase() || h.HasScrypt() || h.WorkFactor() != 0 {
		t.Fatalf("header %+v", h)
	}
	if len(h.Stanzas[0].Args) != 1 || len(h.Stanzas[0].Body) != 32 {
		t.Fatalf("stanza %+v", h.Stanzas[0])
	}
	r, err := age.Decrypt(rest, x)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(r); string(b) != "x" {
		t.Fatal("replay failed")
	}
	if _, err := ParseHeaderBytes([]byte("nope")); !errors.Is(err, ErrNotAgeFile) {
		t.Fatal(err)
	}
	if _, err := ParseHeaderBytes([]byte("age-encryption.org/v1\n-> X25519 a\n")); err == nil {
		t.Fatal("expected missing MAC error")
	}
	if _, err := ParseHeaderBytes([]byte("age-encryption.org/v1\nAAAA\n--- x\n")); err == nil {
		t.Fatal("expected malformed error")
	}
	// FindFileKey directly.
	ct = encryptBytes(t, []byte("x"), []age.Recipient{pq.Recipient()}, Options{})
	h, _, _ = ReadHeader(bytes.NewReader(ct))
	key, idx, err := FindFileKey(context.Background(), h, []age.Identity{pqID(t), nil, pq})
	if err != nil || idx != 2 || len(key) != 16 {
		t.Fatalf("FindFileKey: %v %d", err, idx)
	}
	secure.Zero(key)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := FindFileKey(ctx, h, []age.Identity{pq}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := FindFileKey(context.Background(), h, nil); !errors.Is(err, ErrNoIdentities) {
		t.Fatal(err)
	}
}

func TestNewEncryptWriter(t *testing.T) {
	pq := pqID(t)
	var buf bytes.Buffer
	w, err := NewEncryptWriter(&buf, []age.Recipient{pq.Recipient()}, Options{Armor: true})
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, "streamed")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal("double close:", err)
	}
	r, _, err := NewDecryptReader(context.Background(), &buf, []age.Identity{pq}, DecryptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(r); string(b) != "streamed" {
		t.Fatalf("got %q", b)
	}
	if _, err := NewEncryptWriter(&buf, nil, Options{}); !errors.Is(err, ErrNoRecipients) {
		t.Fatal(err)
	}
}

func TestProgressAndCancel(t *testing.T) {
	pq := pqID(t)
	pt := make([]byte, 1<<20)
	var last, total int64
	calls := 0
	ProgressInterval = 0
	defer func() { ProgressInterval = defaultProgressInterval }()
	ct := encryptBytes(t, pt, []age.Recipient{pq.Recipient()}, Options{Total: int64(len(pt)), Progress: func(d, tot int64) {
		calls++
		last, total = d, tot
	}})
	if calls == 0 || last != int64(len(pt)) || total != int64(len(pt)) {
		t.Fatalf("encrypt progress: calls=%d last=%d total=%d", calls, last, total)
	}
	calls = 0
	_, err := Decrypt(context.Background(), io.Discard, bytes.NewReader(ct), []age.Identity{pq}, DecryptOptions{Progress: func(d, tot int64) {
		calls++
		last, total = d, tot
	}})
	if err != nil || calls == 0 || last != int64(len(ct)) || total != -1 {
		t.Fatalf("decrypt progress: %v calls=%d last=%d total=%d", err, calls, last, total)
	}

	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	_, err = Encrypt(ctx, io.Discard, bytes.NewReader(pt), []age.Recipient{pq.Recipient()}, Options{Progress: func(d, _ int64) {
		n++
		if n == 2 {
			cancel()
		}
	}})
	if Classify(err) != KindCanceled {
		t.Fatalf("expected cancel, got %v", err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	n = 0
	_, err = Decrypt(ctx, io.Discard, bytes.NewReader(ct), []age.Identity{pq}, DecryptOptions{Progress: func(d, _ int64) {
		n++
		if n == 2 {
			cancel()
		}
	}})
	if Classify(err) != KindCanceled {
		t.Fatalf("expected cancel, got %v", err)
	}
}

func TestText(t *testing.T) {
	pq := pqID(t)
	armored, err := EncryptText([]byte("hi there"), []age.Recipient{pq.Recipient()}, Options{})
	if err != nil || !strings.HasPrefix(armored, "-----BEGIN AGE ENCRYPTED FILE-----") {
		t.Fatalf("%v %q", err, armored)
	}
	pt, res, err := DecryptText([]byte("\n\n"+armored), []age.Identity{pq}, DecryptOptions{})
	if err != nil || string(pt) != "hi there" || !res.Header.Armored || res.Written != 8 {
		t.Fatalf("%v %q", err, pt)
	}
	if _, _, err := DecryptText([]byte(armored[:len(armored)-40]), []age.Identity{pq}, DecryptOptions{}); err == nil {
		t.Fatal("expected error on truncated text")
	}
	if _, err := EncryptText(make([]byte, MaxTextSize+1), []age.Recipient{pq.Recipient()}, Options{}); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	big := encryptBytes(t, make([]byte, MaxTextSize+1), []age.Recipient{pq.Recipient()}, Options{})
	if _, _, err := DecryptText(big, []age.Identity{pq}, DecryptOptions{}); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	pass, err := EncryptText([]byte("pw"), nil, Options{Passphrase: "p", WorkFactor: 15})
	if err != nil {
		t.Fatal(err)
	}
	if pt, _, err := DecryptText([]byte(pass), nil, DecryptOptions{Passphrase: "p"}); err != nil || string(pt) != "pw" {
		t.Fatal(err)
	}
}

func TestSeekable(t *testing.T) {
	pq := pqID(t)
	pt := make([]byte, 300000)
	rand.Read(pt)
	dir := t.TempDir()
	in := filepath.Join(dir, "f")
	os.WriteFile(in, pt, 0o644)
	out, err := EncryptFile(context.Background(), in, "", []age.Recipient{pq.Recipient()}, FileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sf, err := OpenSeekable(context.Background(), out, []age.Identity{pq}, DecryptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer sf.Close()
	if sf.Size() != int64(len(pt)) || sf.Result.Matched != 0 {
		t.Fatalf("size %d", sf.Size())
	}
	buf := make([]byte, 1000)
	if _, err := sf.ReadAt(buf, 150000); err != nil || !bytes.Equal(buf, pt[150000:151000]) {
		t.Fatal("ReadAt mismatch", err)
	}
	// Armored refused.
	aout := filepath.Join(dir, "a.age")
	if _, err := EncryptFile(context.Background(), in, aout, []age.Recipient{pq.Recipient()}, FileOptions{Options: Options{Armor: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenSeekable(context.Background(), aout, []age.Identity{pq}, DecryptOptions{}); !errors.Is(err, ErrArmoredNotSeekable) {
		t.Fatal(err)
	}
	// Truncated fails up front.
	data, _ := os.ReadFile(out)
	if _, _, _, err := NewReaderAt(context.Background(), bytes.NewReader(data[:len(data)-10]), int64(len(data)-10), []age.Identity{pq}, DecryptOptions{}); err == nil {
		t.Fatal("expected error on truncated")
	}
	if _, _, _, err := NewReaderAt(context.Background(), bytes.NewReader(data), int64(len(data)), []age.Identity{pqID(t)}, DecryptOptions{}); Classify(err) != KindNoMatch {
		t.Fatal(err)
	}
	if _, err := OpenSeekable(context.Background(), filepath.Join(dir, "missing"), nil, DecryptOptions{}); Classify(err) != KindNotFound {
		t.Fatal(err)
	}
}
