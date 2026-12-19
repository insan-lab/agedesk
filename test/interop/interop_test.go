// Package interop_test checks that AgeDesk's backend and the official age
// v1.4.0 CLI (age, age-keygen, age-inspect, age-plugin-batchpass) can read
// each other's files, in both directions, for every recipient/identity kind.
// Tests skip when the CLI isn't on PATH.
package interop_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/inspect"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/pack"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/test/testutil"
)

const testPassphrase = "correct-horse-battery-staple-interop"

// direction describes one leg of an interop case.
//
// agedesk→CLI: AgeDesk encrypts to adRecips (or adPassphrase), the CLI
// decrypts with `age -d cliDecArgs`.
// CLI→AgeDesk: the CLI encrypts with `age -e cliEncArgs`, AgeDesk decrypts
// with adIDs (or adPassphrase).
type fixture struct {
	adRecips     []age.Recipient
	adPassphrase string
	cliDecArgs   []string
	cliDecEnv    []string
	cliDecPTY    bool // the CLI prompts for a passphrase on the terminal

	cliEncArgs []string
	cliEncEnv  []string
	cliEncPTY  bool
	adIDs      []age.Identity

	// inspectOnly: the file can't be decrypted in a test (hardware keys);
	// only encryption and header interop are checked.
	inspectOnly bool
	// match is a public key that inspect.MatchKeys must tag-match.
	match string
}

type env struct {
	bin     map[string]string
	dir     string
	armored bool
}

func (e *env) keygen(t *testing.T, name string, pq bool) (path, pub string) {
	t.Helper()
	args := []string{"-o", filepath.Join(e.dir, name)}
	if !pq {
		args = append([]string{"-pq=false"}, args...)
	}
	testutil.MustRun(t, nil, nil, e.bin["age-keygen"], args...)
	path = filepath.Join(e.dir, name)
	pub = strings.TrimSpace(string(testutil.MustRun(t, nil, nil, e.bin["age-keygen"], "-y", path)))
	if strings.HasPrefix(pub, "age1pq1") != pq {
		t.Fatalf("age-keygen pq=%v produced %.10s…", pq, pub)
	}
	return path, pub
}

// adKeys writes AgeDesk-generated keys as one keys.txt (FormatKeysTxt).
func (e *env) adKeys(t *testing.T, name string, ks ...*keys.Key) string {
	t.Helper()
	b, err := keys.FormatKeysTxt(ks)
	if err != nil {
		t.Fatal(err)
	}
	return testutil.WriteFile(t, e.dir, name, b)
}

func genPQ(t *testing.T) *keys.Key {
	k, err := keys.GeneratePQ("pq")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func genX(t *testing.T) *keys.Key {
	k, err := keys.GenerateX25519("x")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// recips parses public keys the way the UI does (lenient paste parsing).
func recips(t *testing.T, texts ...string) []age.Recipient {
	t.Helper()
	var out []age.Recipient
	for _, s := range texts {
		r, err := recipients.ParseLenient(s)
		if err != nil {
			t.Fatalf("parse recipient %.30q: %v", s, err)
		}
		ar, err := r.AgeRecipient(nil)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, ar)
	}
	return out
}

// idsFromFile imports an identity file the way the UI does.
func idsFromFile(t *testing.T, path string, opt keys.ImportOptions) []age.Identity {
	t.Helper()
	ks, err := keys.ParseIdentityFile(testutil.ReadFile(t, path), opt)
	if err != nil {
		t.Fatalf("import %s: %v", filepath.Base(path), err)
	}
	var out []age.Identity
	for _, k := range ks {
		id, err := k.Identity(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func filePass() func() ([]byte, error) {
	return func() ([]byte, error) { return []byte(testPassphrase), nil }
}

func cases() []struct {
	name  string
	setup func(t *testing.T, e *env) fixture
} {
	return []struct {
		name  string
		setup func(t *testing.T, e *env) fixture
	}{
		{"pq", func(t *testing.T, e *env) fixture {
			k := genPQ(t)
			adPath := e.adKeys(t, "ad.txt", k)
			cliPath, cliPub := e.keygen(t, "cli.txt", true)
			return fixture{
				adRecips: recips(t, k.Public), cliDecArgs: []string{"-i", adPath},
				cliEncArgs: []string{"-r", cliPub}, adIDs: idsFromFile(t, cliPath, keys.ImportOptions{}),
			}
		}},
		{"x25519", func(t *testing.T, e *env) fixture {
			k := genX(t)
			adPath := e.adKeys(t, "ad.txt", k)
			cliPath, cliPub := e.keygen(t, "cli.txt", false)
			return fixture{
				adRecips: recips(t, k.Public), cliDecArgs: []string{"-i", adPath},
				cliEncArgs: []string{"-r", cliPub}, adIDs: idsFromFile(t, cliPath, keys.ImportOptions{}),
			}
		}},
		{"ssh-ed25519", func(t *testing.T, e *env) fixture {
			k := testutil.SSHEd25519(t, "alice@example")
			priv := testutil.WriteFile(t, e.dir, "id_ed25519", k.PEM)
			return fixture{
				adRecips: recips(t, k.Pub), cliDecArgs: []string{"-i", priv},
				cliEncArgs: []string{"-r", k.Pub}, adIDs: idsFromFile(t, priv, keys.ImportOptions{}),
				match: k.Pub,
			}
		}},
		{"ssh-rsa", func(t *testing.T, e *env) fixture {
			k := testutil.SSHRSA(t, 2048, "bob@example")
			priv := testutil.WriteFile(t, e.dir, "id_rsa", k.PEM)
			pub := testutil.WriteFile(t, e.dir, "id_rsa.pub", []byte(k.Pub+"\n"))
			return fixture{
				adRecips: recips(t, k.Pub), cliDecArgs: []string{"-i", priv},
				cliEncArgs: []string{"-R", pub}, adIDs: idsFromFile(t, priv, keys.ImportOptions{}),
				match: k.Pub,
			}
		}},
		{"passphrase-terminal", func(t *testing.T, e *env) fixture {
			if !testutil.PTYSupported {
				t.Skip("needs a pty")
			}
			return fixture{adPassphrase: testPassphrase, cliDecPTY: true, cliEncArgs: []string{"-p"}, cliEncPTY: true}
		}},
		{"passphrase-batchpass", func(t *testing.T, e *env) fixture {
			if _, ok := e.bin["age-plugin-batchpass"]; !ok {
				t.Skip("age-plugin-batchpass not on PATH")
			}
			pe := []string{"AGE_PASSPHRASE=" + testPassphrase, "AGE_PASSPHRASE_WORK_FACTOR=15"}
			return fixture{
				adPassphrase: testPassphrase, cliDecArgs: []string{"-j", "batchpass"}, cliDecEnv: pe,
				cliEncArgs: []string{"-j", "batchpass"}, cliEncEnv: pe,
			}
		}},
		{"multiple-pq", func(t *testing.T, e *env) fixture {
			k1, k2, k3 := genPQ(t), genPQ(t), genPQ(t)
			only3 := e.adKeys(t, "ad3.txt", k3)
			_, p1 := e.keygen(t, "c1.txt", true)
			c2, p2 := e.keygen(t, "c2.txt", true)
			_, p3 := e.keygen(t, "c3.txt", true)
			return fixture{
				adRecips: recips(t, k1.Public, k2.Public, k3.Public), cliDecArgs: []string{"-i", only3},
				cliEncArgs: []string{"-r", p1, "-r", p2, "-r", p3}, adIDs: idsFromFile(t, c2, keys.ImportOptions{}),
			}
		}},
		{"multiple-classic", func(t *testing.T, e *env) fixture {
			x := genX(t)
			ed := testutil.SSHEd25519(t, "ed")
			rsa := testutil.SSHRSA(t, 2048, "rsa")
			edPriv := testutil.WriteFile(t, e.dir, "id_ed25519", ed.PEM)
			rsaPriv := testutil.WriteFile(t, e.dir, "id_rsa", rsa.PEM)
			cx, px := e.keygen(t, "cx.txt", false)
			_ = cx
			return fixture{
				adRecips: recips(t, x.Public, ed.Pub, rsa.Pub), cliDecArgs: []string{"-i", rsaPriv},
				cliEncArgs: []string{"-r", px, "-r", ed.Pub, "-r", rsa.Pub}, adIDs: idsFromFile(t, edPriv, keys.ImportOptions{}),
			}
		}},
		{"recipients-file", func(t *testing.T, e *env) fixture {
			// A hand-written CLI-style file (comments, blank lines, CRLF,
			// trailing comment) parsed by AgeDesk ...
			c1, p1 := e.keygen(t, "c1.txt", true)
			_, p2 := e.keygen(t, "c2.txt", true)
			hand := "# team keys\r\n\r\n# alice\r\n" + p1 + "\r\n" + p2 + "   # bob\r\n"
			res, err := recipients.ParseFile([]byte(hand))
			if err != nil || len(res.Entries) != 2 || len(res.Skipped) != 0 {
				t.Fatalf("ParseFile: %v %+v", err, res)
			}
			var texts []string
			for _, r := range res.Recipients() {
				texts = append(texts, r.Text)
			}
			// ... and an AgeDesk-written file (FormatFile) read by the CLI.
			k1, k2 := genPQ(t), genPQ(t)
			r1, _ := recipients.Parse(k1.Public)
			r2, _ := recipients.Parse(k2.Public)
			formatted := recipients.FormatFile("AgeDesk group: test", []recipients.Labeled{
				{Recipient: r1, Label: "Carol"}, {Recipient: r2, Label: "Dave"}})
			rf := testutil.WriteFile(t, e.dir, "group.txt", formatted)
			return fixture{
				adRecips: recips(t, texts...), cliDecArgs: []string{"-i", c1},
				cliEncArgs: []string{"-R", rf}, adIDs: idsFromFile(t, e.adKeys(t, "k2.txt", k2), keys.ImportOptions{}),
			}
		}},
		{"identity-file-several-keys", func(t *testing.T, e *env) fixture {
			x, p1, p2 := genX(t), genPQ(t), genPQ(t)
			adPath := e.adKeys(t, "ad-keys.txt", x, p1, p2)
			cx, _ := e.keygen(t, "cx.txt", false)
			cp1, _ := e.keygen(t, "cp1.txt", true)
			cp2, cpub2 := e.keygen(t, "cp2.txt", true)
			all := bytes.Join([][]byte{testutil.ReadFile(t, cx), testutil.ReadFile(t, cp1), testutil.ReadFile(t, cp2)}, []byte("\n"))
			cliAll := testutil.WriteFile(t, e.dir, "cli-keys.txt", all)
			ids := idsFromFile(t, cliAll, keys.ImportOptions{})
			if len(ids) != 3 {
				t.Fatalf("imported %d keys, want 3", len(ids))
			}
			return fixture{
				adRecips: recips(t, p2.Public), cliDecArgs: []string{"-i", adPath},
				cliEncArgs: []string{"-r", cpub2}, adIDs: ids,
			}
		}},
		{"passphrase-encrypted-identity-file", func(t *testing.T, e *env) fixture {
			if !testutil.PTYSupported {
				t.Skip("needs a pty")
			}
			// AgeDesk backup (scrypt-encrypted keys.txt) used by `age -d -i`.
			x, p := genX(t), genPQ(t)
			backup, err := keys.ExportBackup([]*keys.Key{x, p}, []byte(testPassphrase), e.armored)
			if err != nil {
				t.Fatal(err)
			}
			bpath := testutil.WriteFile(t, e.dir, "backup.age", backup)
			// CLI: age-keygen output encrypted with `age -p` (typed passphrase).
			cp, cpub := e.keygen(t, "cli.txt", true)
			encID := filepath.Join(e.dir, "cli-id.age")
			if r := testutil.RunPTY(t, testPassphrase, e.bin["age"], "-p", "-o", encID, cp); r.Err != nil {
				t.Fatalf("age -p: %v %s", r.Err, r.Stderr)
			}
			return fixture{
				adRecips: recips(t, p.Public), cliDecArgs: []string{"-i", bpath}, cliDecPTY: true,
				cliEncArgs: []string{"-r", cpub}, adIDs: idsFromFile(t, encID, keys.ImportOptions{FilePassphrase: filePass()}),
			}
		}},
		{"tag", func(t *testing.T, e *env) fixture {
			tagC, _ := tagRecipients(t)
			return fixture{adRecips: recips(t, tagC), cliEncArgs: []string{"-r", tagC}, inspectOnly: true, match: tagC}
		}},
		{"tagpq", func(t *testing.T, e *env) fixture {
			_, tagPQ := tagRecipients(t)
			return fixture{adRecips: recips(t, tagPQ), cliEncArgs: []string{"-r", tagPQ}, inspectOnly: true, match: tagPQ}
		}},
	}
}

func tagRecipients(t *testing.T) (classic, hybrid string) {
	t.Helper()
	lines := strings.Fields(string(testutil.ReadFile(t, "../testdata/tag-recipients.txt")))
	if len(lines) != 2 {
		t.Fatal("bad tag-recipients.txt")
	}
	return lines[0], lines[1]
}

func TestInterop(t *testing.T) {
	bin := testutil.NeedCLI(t, "age", "age-keygen", "age-inspect")
	for _, opt := range []string{"age-plugin-batchpass"} {
		if r := testutil.NeedOptional(opt); r != "" {
			bin[opt] = r
		}
	}
	plain := testutil.Payload(150_000) // three STREAM chunks
	for _, c := range cases() {
		for _, armored := range []bool{false, true} {
			name := c.name
			if armored {
				name += "/armor"
			} else {
				name += "/binary"
			}
			t.Run(name, func(t *testing.T) {
				e := &env{bin: bin, dir: t.TempDir(), armored: armored}
				fx := c.setup(t, e)
				in := testutil.WriteFile(t, e.dir, "plain.bin", plain)
				t.Run("agedesk-to-cli", func(t *testing.T) { agedeskToCLI(t, e, fx, in, plain, armored) })
				t.Run("cli-to-agedesk", func(t *testing.T) { cliToAgedesk(t, e, fx, in, plain, armored) })
			})
		}
	}
}

func agedeskToCLI(t *testing.T, e *env, fx fixture, in string, plain []byte, armored bool) {
	enc := filepath.Join(e.dir, "ad.age")
	opts := crypt.FileOptions{Options: crypt.Options{Armor: armored, Passphrase: fx.adPassphrase}}
	if fx.adPassphrase != "" {
		opts.WorkFactor = crypt.MinWorkFactor
	}
	if _, err := crypt.EncryptFile(context.Background(), in, enc, fx.adRecips, opts); err != nil {
		t.Fatalf("AgeDesk encrypt: %v", err)
	}
	checkArmor(t, enc, armored)
	compareInspect(t, e, enc, fx.match)
	if fx.inspectOnly {
		return
	}
	out := filepath.Join(e.dir, "ad.out")
	args := append([]string{"-d", "-o", out}, fx.cliDecArgs...)
	args = append(args, enc)
	var r testutil.Result
	if fx.cliDecPTY {
		r = testutil.RunPTY(t, testPassphrase, e.bin["age"], args...)
	} else {
		r = testutil.Run(t, fx.cliDecEnv, nil, e.bin["age"], args...)
	}
	if r.Err != nil {
		t.Fatalf("age -d: %v\n%s", r.Err, r.Stderr)
	}
	if !bytes.Equal(testutil.ReadFile(t, out), plain) {
		t.Fatal("CLI plaintext differs")
	}
}

func cliToAgedesk(t *testing.T, e *env, fx fixture, in string, plain []byte, armored bool) {
	enc := filepath.Join(e.dir, "cli.age")
	args := []string{"-e", "-o", enc}
	if armored {
		args = append(args, "-a")
	}
	args = append(args, fx.cliEncArgs...)
	args = append(args, in)
	var r testutil.Result
	if fx.cliEncPTY {
		r = testutil.RunPTY(t, testPassphrase, e.bin["age"], args...)
	} else {
		r = testutil.Run(t, fx.cliEncEnv, nil, e.bin["age"], args...)
	}
	if r.Err != nil {
		t.Fatalf("age -e: %v\n%s", r.Err, r.Stderr)
	}
	checkArmor(t, enc, armored)
	compareInspect(t, e, enc, fx.match)
	if fx.inspectOnly {
		return
	}
	out := filepath.Join(e.dir, "cli.out")
	_, res, err := crypt.DecryptFile(context.Background(), enc, out, fx.adIDs,
		crypt.DecryptFileOptions{DecryptOptions: crypt.DecryptOptions{Passphrase: fx.adPassphrase}})
	if err != nil {
		t.Fatalf("AgeDesk decrypt: %v (kind %s)", err, crypt.Classify(err))
	}
	if res.Header.Armored != armored {
		t.Errorf("Header.Armored = %v", res.Header.Armored)
	}
	if !bytes.Equal(testutil.ReadFile(t, out), plain) {
		t.Fatal("AgeDesk plaintext differs")
	}
}

func checkArmor(t *testing.T, path string, armored bool) {
	t.Helper()
	b := testutil.ReadFile(t, path)
	if got := bytes.HasPrefix(b, []byte("-----BEGIN AGE ENCRYPTED FILE-----")); got != armored {
		t.Fatalf("armored = %v, want %v", got, armored)
	}
}

// compareInspect checks inspect.CompatJSON against `age-inspect --json` and,
// if match is set, that MatchKeys finds the public key by its stanza tag.
func compareInspect(t *testing.T, e *env, path, match string) {
	t.Helper()
	want := testutil.MustRun(t, nil, nil, e.bin["age-inspect"], "--json", path)
	rep, err := inspect.InspectFile(path)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	got, err := rep.CompatJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("inspect JSON differs\n got: %s\nwant: %s", got, want)
	}
	if match != "" {
		m := rep.MatchKeys([]inspect.Candidate{{Label: "me", Recipient: match}})
		if len(m) != 1 || m[0].Confidence != inspect.Probably {
			t.Errorf("MatchKeys(%q…) = %+v, want a tag match", match[:12], m)
		}
	}
}

// TestFolderPackPipe: an AgeDesk-encrypted folder can be listed with the
// classic `age -d x.tar.age | tar -t` idiom.
func TestFolderPackPipe(t *testing.T) {
	testutil.NeedCLI(t, "age", "tar", "sh")
	for _, armored := range []bool{false, true} {
		t.Run(map[bool]string{false: "binary", true: "armor"}[armored], func(t *testing.T) {
			dir := t.TempDir()
			k := genPQ(t)
			keyPath := (&env{dir: dir}).adKeys(t, "key.txt", k)
			root := filepath.Join(dir, "Project Files")
			files := map[string][]byte{
				"readme.txt":            []byte("hello\n"),
				"sub/data.bin":          testutil.Payload(200_000),
				"sub/deeper/empty.txt":  nil,
				"Ümlaut & spaces/ü.txt": []byte("unicode"),
			}
			for name, data := range files {
				p := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out := filepath.Join(dir, "project.tar.age")
			fopts := crypt.FileOptions{Options: crypt.Options{Armor: armored}}
			_, rep, err := pack.EncryptDir(context.Background(), root, out, recips(t, k.Public), pack.Options{}, fopts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Files != len(files) {
				t.Fatalf("packed %d files", rep.Files)
			}
			list := testutil.MustRun(t, []string{"KEY=" + keyPath, "IN=" + out}, nil, "sh", "-c",
				`set -o pipefail 2>/dev/null; age -d -i "$KEY" "$IN" | tar -t`)
			for name := range files {
				want := "Project Files/" + name
				if !strings.Contains(string(list), want+"\n") {
					t.Errorf("tar -t lacks %q:\n%s", want, list)
				}
			}
			// And the content survives: extract one file with tar -xO.
			data := testutil.MustRun(t, []string{"KEY=" + keyPath, "IN=" + out}, nil, "sh", "-c",
				`age -d -i "$KEY" "$IN" | tar -xO "Project Files/sub/data.bin"`)
			if !bytes.Equal(data, files["sub/data.bin"]) {
				t.Error("tar -xO content differs")
			}
		})
	}
}
