package interop

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rafidalhaque/agedesk/test/testutil"
)

// CLI mode (agedesk-cli = the same internal/cli as `agedesk encrypt …`) against
// the official age v1.4.0, both directions: PQ, X25519, SSH (ed25519 + RSA),
// passphrase on a pseudo-terminal, and armor.

func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "agedesk-cli")
	cmd := exec.Command("go", "build", "-o", bin, "github.com/rafidalhaque/agedesk/cmd/agedesk-cli")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build agedesk-cli: %v\n%s", err, out)
	}
	return bin
}

func TestCLIModeInterop(t *testing.T) {
	bins := testutil.NeedCLI(t, "age", "age-keygen")
	ad := buildCLI(t)
	dir := t.TempDir()
	plain := testutil.Payload(200_000) // several 64 KiB chunks

	// Identities: age-keygen (PQ, X25519), agedesk keygen (PQ, X25519), SSH.
	type id struct{ name, file, pub string }
	var ids []id
	for _, pq := range []bool{true, false} {
		for _, maker := range []string{"age", "agedesk"} {
			name := maker + map[bool]string{true: "-pq", false: "-x25519"}[pq]
			file := filepath.Join(dir, name+".txt")
			if maker == "age" {
				a := []string{"-o", file}
				if !pq {
					a = append([]string{"-pq=false"}, a...)
				}
				testutil.MustRun(t, nil, nil, bins["age-keygen"], a...)
			} else {
				a := []string{"keygen", "-o", file}
				if !pq {
					a = append(a, "--pq=false")
				}
				testutil.MustRun(t, nil, nil, ad, a...)
			}
			pub := strings.TrimSpace(string(testutil.MustRun(t, nil, nil, ad, "keygen", "-y", file)))
			if ref := strings.TrimSpace(string(testutil.MustRun(t, nil, nil, bins["age-keygen"], "-y", file))); ref != pub {
				t.Fatalf("%s: keygen -y %s != age-keygen -y %s", name, pub, ref)
			}
			ids = append(ids, id{name, file, pub})
		}
	}
	ed := testutil.SSHEd25519(t, "ed")
	rsa := testutil.SSHRSA(t, 2048, "rsa")
	ids = append(ids,
		id{"ssh-ed25519", testutil.WriteFile(t, dir, "ed", ed.PEM), ed.Pub},
		id{"ssh-rsa", testutil.WriteFile(t, dir, "rsa", rsa.PEM), rsa.Pub})

	for _, c := range ids {
		for _, armored := range []bool{false, true} {
			name := c.name + map[bool]string{true: "-armor", false: ""}[armored]
			t.Run(name, func(t *testing.T) {
				a := map[bool][]string{true: {"-a"}, false: nil}[armored]
				// agedesk encrypts → age decrypts.
				ct := testutil.MustRun(t, nil, plain, ad, append([]string{"encrypt", "-r", c.pub}, a...)...)
				if armored != bytes.HasPrefix(ct, []byte("-----BEGIN AGE ENCRYPTED FILE-----")) {
					t.Fatal("armor mismatch")
				}
				if got := testutil.MustRun(t, nil, ct, bins["age"], "-d", "-i", c.file); !bytes.Equal(got, plain) {
					t.Fatal("age -d of agedesk output differs")
				}
				// age encrypts → agedesk decrypts.
				ct = testutil.MustRun(t, nil, plain, bins["age"], append([]string{"-e", "-r", c.pub}, a...)...)
				if got := testutil.MustRun(t, nil, ct, ad, "decrypt", "-i", c.file); !bytes.Equal(got, plain) {
					t.Fatal("agedesk decrypt of age output differs")
				}
				// agedesk inspect agrees with age-inspect's shape.
				in := testutil.WriteFile(t, t.TempDir(), "x.age", ct)
				if !strings.Contains(string(testutil.MustRun(t, nil, nil, ad, "inspect", "--json", in)), `"stanza_types"`) {
					t.Fatal("inspect --json")
				}
			})
		}
	}

	t.Run("passphrase", func(t *testing.T) {
		if !testutil.PTYSupported {
			t.Skip("needs a pty")
		}
		const pw = "correct-horse-battery-staple-cli"
		src := testutil.WriteFile(t, dir, "pw.bin", plain)
		// agedesk -p → age -d (age asks on its own terminal).
		f1 := filepath.Join(dir, "pw1.age")
		if r := testutil.RunPTY(t, pw, ad, "encrypt", "-p", "-o", f1, src); r.Err != nil {
			t.Fatalf("agedesk encrypt -p: %v %s", r.Err, r.Stderr)
		}
		r := testutil.RunPTY(t, pw, bins["age"], "-d", f1)
		if r.Err != nil || !bytes.Equal(r.Stdout, plain) {
			t.Fatalf("age -d: %v %s", r.Err, r.Stderr)
		}
		// age -p → agedesk decrypt.
		f2 := filepath.Join(dir, "pw2.age")
		if r := testutil.RunPTY(t, pw, bins["age"], "-e", "-p", "-o", f2, src); r.Err != nil {
			t.Fatalf("age -p: %v %s", r.Err, r.Stderr)
		}
		r = testutil.RunPTY(t, pw, ad, "decrypt", f2)
		if r.Err != nil || !bytes.Equal(r.Stdout, plain) {
			t.Fatalf("agedesk decrypt: %v %s", r.Err, r.Stderr)
		}
		// Wrong passphrase: exit code 3.
		r = testutil.RunPTY(t, "wrong", ad, "decrypt", f2)
		if ee, ok := r.Err.(*exec.ExitError); !ok || ee.ExitCode() != 3 {
			t.Fatalf("want exit 3, got %v", r.Err)
		}
	})

	t.Run("exit-codes", func(t *testing.T) {
		for _, c := range []struct {
			args []string
			in   string
			want int
		}{
			{[]string{"nope"}, "", 2},
			{[]string{"decrypt", "-i", ids[0].file}, "not age", 4},
			{[]string{"decrypt", "-i", ids[2].file, filepath.Join(dir, "missing")}, "", 1},
		} {
			r := testutil.Run(t, nil, []byte(c.in), ad, c.args...)
			code := 0
			if ee, ok := r.Err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			}
			if code != c.want {
				t.Errorf("%v: exit %d, want %d (%s)", c.args, code, c.want, r.Stderr)
			}
		}
	})
}
