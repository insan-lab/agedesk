package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

type run struct {
	out, err bytes.Buffer
	code     int
}

// do runs the CLI with stdin and the given terminal answers (in order).
func do(t *testing.T, stdin string, secrets []string, args ...string) *run {
	t.Helper()
	r := &run{}
	i := 0
	r.code = Run(args, IO{
		Stdin: strings.NewReader(stdin), Stdout: &r.out, Stderr: &r.err, Version: "test",
		Secret: func(string) ([]byte, error) {
			if i >= len(secrets) {
				return nil, errNoTTY
			}
			i++
			return []byte(secrets[i-1]), nil
		},
	})
	return r
}

func TestIsCLI(t *testing.T) {
	for _, a := range [][]string{{"encrypt"}, {"decrypt", "x"}, {"inspect"}, {"keygen"}, {"--help"}, {"--version"}} {
		if !IsCLI(a) {
			t.Errorf("%v", a)
		}
	}
	for _, a := range [][]string{nil, {"--encrypt", "a"}, {"a.age"}, {"--decrypt"}} {
		if IsCLI(a) {
			t.Errorf("%v", a)
		}
	}
}

func TestHelpAndUsage(t *testing.T) {
	if r := do(t, "", nil, "--help"); r.code != 0 || !strings.Contains(r.out.String(), "Exit codes") {
		t.Fatal(r.code)
	}
	if r := do(t, "", nil, "--version"); r.code != 0 || !strings.Contains(r.out.String(), "test") {
		t.Fatal(r.out.String())
	}
	if r := do(t, "", nil, "bogus"); r.code != ExitUsage {
		t.Fatal(r.code)
	}
	if r := do(t, "x", nil, "encrypt"); r.code != ExitUsage { // no recipients
		t.Fatalf("%d %s", r.code, r.err.String())
	}
	if r := do(t, "x", nil, "encrypt", "-nope"); r.code != ExitUsage {
		t.Fatal(r.code)
	}
	if r := do(t, "x", nil, "encrypt", "-r", "age1bogus"); r.code != ExitUsage {
		t.Fatal(r.code)
	}
}

func keygen(t *testing.T, dir string, pq bool) (file, pub string) {
	t.Helper()
	file = filepath.Join(dir, "k.txt")
	a := []string{"keygen", "-o", file}
	if !pq {
		a = append(a, "--pq=false")
	}
	r := do(t, "", nil, a...)
	if r.code != 0 {
		t.Fatal(r.err.String())
	}
	pub = strings.TrimSpace(strings.TrimPrefix(r.err.String(), "Public key:"))
	y := do(t, "", nil, "keygen", "-y", file)
	if strings.TrimSpace(y.out.String()) != pub {
		t.Fatalf("-y %q vs %q", y.out.String(), pub)
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("key file perms %v", fi.Mode())
	}
	if r := do(t, "", nil, "keygen", "-o", file); r.code != ExitOutput {
		t.Fatalf("keygen over existing: %d", r.code)
	}
	return file, pub
}

func TestRoundTrip(t *testing.T) {
	for _, pq := range []bool{true, false} {
		dir := t.TempDir()
		kf, pub := keygen(t, dir, pq)
		if strings.HasPrefix(pub, "age1pq1") != pq {
			t.Fatalf("pq=%v pub %.8s", pq, pub)
		}
		msg := "hello CLI"
		enc := do(t, msg, nil, "encrypt", "-r", pub, "-a")
		if enc.code != 0 || !strings.HasPrefix(enc.out.String(), "-----BEGIN AGE ENCRYPTED FILE-----") {
			t.Fatalf("encrypt: %d %s", enc.code, enc.err.String())
		}
		dec := do(t, enc.out.String(), nil, "decrypt", "-i", kf)
		if dec.code != 0 || dec.out.String() != msg {
			t.Fatalf("decrypt: %d %q %s", dec.code, dec.out.String(), dec.err.String())
		}
		// file → file, atomic, no clobber.
		in := filepath.Join(dir, "in.txt")
		os.WriteFile(in, []byte(msg), 0o600)
		ef := filepath.Join(dir, "in.txt.age")
		if r := do(t, "", nil, "encrypt", "-i", kf, "-o", ef, in); r.code != 0 {
			t.Fatal(r.err.String())
		}
		if r := do(t, "", nil, "encrypt", "-i", kf, "-o", ef, in); r.code != ExitOutput {
			t.Fatalf("clobber: %d", r.code)
		}
		if r := do(t, "", nil, "encrypt", "-i", kf, "-o", ef, "--force", in); r.code != 0 {
			t.Fatal(r.err.String())
		}
		of := filepath.Join(dir, "out.txt")
		if r := do(t, "", nil, "decrypt", "-i", kf, "-o", of, ef); r.code != 0 {
			t.Fatal(r.err.String())
		}
		if b, _ := os.ReadFile(of); string(b) != msg {
			t.Fatal("content")
		}
		ins := do(t, "", nil, "inspect", ef)
		if ins.code != 0 || !strings.Contains(ins.out.String(), "Only the header") {
			t.Fatal(ins.err.String())
		}
		if j := do(t, "", nil, "inspect", "--json", ef); !strings.Contains(j.out.String(), `"postquantum"`) {
			t.Fatal(j.out.String())
		}
		// wrong key → exit 3; garbage → 4; no keys → 3.
		k2, _ := keygen(t, t.TempDir(), pq)
		if r := do(t, "", nil, "decrypt", "-i", k2, ef); r.code != ExitNoKey {
			t.Fatalf("wrong key: %d %s", r.code, r.err.String())
		}
		if r := do(t, "", nil, "decrypt", "-i", k2, in); r.code != ExitBadFile {
			t.Fatalf("not age: %d %s", r.code, r.err.String())
		}
		if r := do(t, "", nil, "decrypt", ef); r.code != ExitNoKey {
			t.Fatalf("no keys: %d", r.code)
		}
	}
}

func TestMixAndFolder(t *testing.T) {
	d := t.TempDir()
	_, pq := keygen(t, d, true)
	_, cl := keygen(t, t.TempDir(), false)
	if r := do(t, "x", nil, "encrypt", "-r", pq, "-r", cl); r.code != ExitUsage || !strings.Contains(r.err.String(), "can't be mixed") {
		t.Fatalf("%d %s", r.code, r.err.String())
	}
	if r := do(t, "x", nil, "encrypt", "-r", pq, d); r.code != ExitUsage {
		t.Fatalf("folder: %d", r.code)
	}
}

func TestPassphrase(t *testing.T) {
	enc := do(t, "secret data", []string{"pw-1", "pw-1"}, "encrypt", "-p", "-a")
	if enc.code != 0 {
		t.Fatal(enc.err.String())
	}
	if r := do(t, "x", []string{"a", "b"}, "encrypt", "-p"); r.code != ExitUsage {
		t.Fatalf("mismatch %d", r.code)
	}
	if r := do(t, "x", nil, "encrypt", "-p"); r.code != ExitFailure || !strings.Contains(r.err.String(), "no terminal") {
		t.Fatalf("no tty: %d %s", r.code, r.err.String())
	}
	if r := do(t, enc.out.String(), []string{"pw-1"}, "decrypt"); r.code != 0 || r.out.String() != "secret data" {
		t.Fatalf("%d %s", r.code, r.err.String())
	}
	if r := do(t, enc.out.String(), []string{"nope"}, "decrypt"); r.code != ExitNoKey {
		t.Fatalf("wrong pw: %d %s", r.code, r.err.String())
	}
	if r := do(t, "x", []string{"a", "a"}, "encrypt", "-p", "-r", "age1x"); r.code != ExitUsage {
		t.Fatalf("pass+key: %d", r.code)
	}
}

func TestVault(t *testing.T) {
	dir := t.TempDir()
	if r := do(t, "x", nil, "encrypt", "--vault", "--vault-dir", dir); r.code != ExitVault {
		t.Fatalf("no vault: %d", r.code)
	}
	v := vault.Open(dir)
	if err := v.Create([]byte("vault-pass"), vault.Options{WorkFactor: 15}); err != nil {
		t.Fatal(err)
	}
	k := newKey(t)
	if _, err := v.AddKey(k); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	enc := do(t, "vault data", nil, "encrypt", "--vault", "--vault-dir", dir, "-a")
	if enc.code != 0 {
		t.Fatal(enc.err.String())
	}
	if r := do(t, enc.out.String(), []string{"wrong"}, "decrypt", "--vault", "--vault-dir", dir); r.code != ExitVault {
		t.Fatalf("wrong vault pass: %d %s", r.code, r.err.String())
	}
	if r := do(t, enc.out.String(), nil, "decrypt", "--vault", "--vault-dir", dir); r.code != ExitFailure {
		t.Fatalf("no tty: %d", r.code)
	}
	r := do(t, enc.out.String(), []string{"vault-pass"}, "decrypt", "--vault", "--vault-dir", dir)
	if r.code != 0 || r.out.String() != "vault data" {
		t.Fatalf("%d %s", r.code, r.err.String())
	}
}

func newKey(t *testing.T) *keys.Key {
	t.Helper()
	k, err := keys.GeneratePQ("cli")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// F-10: a panic exits 1 (not Go's 2 = usage) with no stack trace.
func TestRunPanicExitsOne(t *testing.T) {
	var out, errb bytes.Buffer
	in := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(in, []byte("x"), 0o600)
	code := Run([]string{"encrypt", "-p", in}, IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errb,
		Secret: func(string) ([]byte, error) { panic("boom hunter2") }})
	if code != ExitFailure || strings.Contains(errb.String(), "hunter2") || strings.Contains(errb.String(), "goroutine") {
		t.Fatalf("code %d stderr %q", code, errb.String())
	}
}
