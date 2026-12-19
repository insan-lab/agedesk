// Package negative_test checks that every failure the user can run into is
// reported with the right plain-language kind (crypt.Classify), that failed
// operations never leave output files behind, and (when the age CLI is on
// PATH) that the official CLI rejects the same inputs.
package negative_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"filippo.io/age"
	"filippo.io/age/plugin"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/pack"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/test/testutil"
)

const missingPlugin = "agedeskmissingplugin"

func genKey(t *testing.T, pq bool) *keys.Key {
	t.Helper()
	gen := keys.GeneratePQ
	if !pq {
		gen = keys.GenerateX25519
	}
	k, err := gen("k")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func identity(t *testing.T, k *keys.Key) age.Identity {
	t.Helper()
	id, err := k.Identity(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func recipient(t *testing.T, s string) age.Recipient {
	t.Helper()
	r, err := recipients.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	ar, err := r.AgeRecipient(nil)
	if err != nil {
		t.Fatal(err)
	}
	return ar
}

func encrypt(t *testing.T, plain []byte, rs []age.Recipient, opts crypt.Options) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := crypt.Encrypt(context.Background(), &buf, bytes.NewReader(plain), rs, opts); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func flip(b []byte, i int) []byte {
	c := append([]byte(nil), b...)
	c[i] ^= 0x01
	return c
}

type decCase struct {
	name string
	ct   []byte
	ids  []*keys.Key
	// extra identities that aren't keys.Key (plugins)
	extra []age.Identity
	pass  string
	want  crypt.Kind
	// plugin is the expected Info.Plugin for needs-plugin.
	plugin string
	// workFactor is the expected Info.WorkFactor.
	workFactor int
}

func TestDecryptFailures(t *testing.T) {
	plain := testutil.Payload(200_000) // 4 chunks
	me, other := genKey(t, true), genKey(t, true)
	pqCT := encrypt(t, plain, []age.Recipient{recipient(t, me.Public)}, crypt.Options{})
	pqArmored := encrypt(t, plain, []age.Recipient{recipient(t, me.Public)}, crypt.Options{Armor: true})
	passCT := encrypt(t, plain, nil, crypt.Options{Passphrase: "right passphrase", WorkFactor: 15})
	hdrEnd := bytes.Index(pqCT, []byte("\n--- ")) + 1
	macEnd := hdrEnd + bytes.IndexByte(pqCT[hdrEnd:], '\n') + 1

	// Work factor 23 (would need 8 GiB to compute; AgeDesk refuses up front).
	wf23 := bytes.Replace(passCT, []byte(" 15\n"), []byte(" 23\n"), 1)
	// An extra stanza inserted before the MAC line: valid syntax, bad MAC.
	extraStanza := append(append(append([]byte{}, pqCT[:hdrEnd]...), "-> extra-stanza arg\n\n"...), pqCT[hdrEnd:]...)
	// Plugin-identity that isn't installed, against a file it can't know.
	pid, err := plugin.NewIdentity(plugin.EncodeIdentity(missingPlugin, []byte{1, 2, 3}), &plugin.ClientUI{})
	if err != nil {
		t.Fatal(err)
	}

	cases := []decCase{
		{name: "wrong-key", ct: pqCT, ids: []*keys.Key{other}, want: crypt.KindNoMatch},
		{name: "wrong-key-several", ct: pqCT, ids: []*keys.Key{other, genKey(t, false)}, want: crypt.KindNoMatch},
		{name: "no-keys", ct: pqCT, want: crypt.KindNoIdentities},
		{name: "wrong-passphrase", ct: passCT, pass: "wrong passphrase", want: crypt.KindWrongPassphrase},
		{name: "passphrase-required", ct: passCT, ids: []*keys.Key{me}, want: crypt.KindPassphraseRequired},
		{name: "passphrase-for-key-file", ct: pqCT, pass: "right passphrase", want: crypt.KindNotPassphraseFile},
		{name: "work-factor-23", ct: wf23, pass: "right passphrase", want: crypt.KindWorkFactorTooHigh, workFactor: 23},
		{name: "truncated-intro", ct: pqCT[:5], ids: []*keys.Key{me}, want: crypt.KindNotAgeFile},
		{name: "truncated-header", ct: pqCT[:hdrEnd-10], ids: []*keys.Key{me}, want: crypt.KindTruncated},
		{name: "truncated-after-header", ct: pqCT[:macEnd], ids: []*keys.Key{me}, want: crypt.KindTruncated},
		{name: "truncated-nonce", ct: pqCT[:macEnd+8], ids: []*keys.Key{me}, want: crypt.KindTruncated},
		// age can't tell a cut-off payload from a modified one: the last
		// (partial) chunk fails authentication. The UI text for "corrupted"
		// must cover "damaged or incomplete".
		{name: "truncated-payload", ct: pqCT[:len(pqCT)-1000], ids: []*keys.Key{me}, want: crypt.KindCorrupted},
		// Cut exactly at a chunk boundary, age notices the missing final chunk.
		{name: "truncated-at-chunk-boundary", ct: pqCT[:macEnd+16+2*(64<<10+16)], ids: []*keys.Key{me}, want: crypt.KindTruncated},
		{name: "truncated-armor-midline", ct: pqArmored[:len(pqArmored)/2], ids: []*keys.Key{me}, want: crypt.KindInvalidArmor},
		{name: "truncated-armor-line-boundary", ct: cutAtLine(pqArmored, len(pqArmored)/2), ids: []*keys.Key{me}, want: crypt.KindTruncated},
		{name: "tampered-mac", ct: flip(pqCT, hdrEnd+6), ids: []*keys.Key{me}, want: crypt.KindTamperedHeader},
		{name: "tampered-extra-stanza", ct: extraStanza, ids: []*keys.Key{me}, want: crypt.KindTamperedHeader},
		{name: "tampered-stanza-body", ct: flip(pqCT, hdrEnd-20), ids: []*keys.Key{me}, want: crypt.KindNoMatch},
		{name: "tampered-intro", ct: flip(pqCT, 3), ids: []*keys.Key{me}, want: crypt.KindNotAgeFile},
		{name: "tampered-payload-first-chunk", ct: flip(pqCT, macEnd+100), ids: []*keys.Key{me}, want: crypt.KindCorrupted},
		{name: "tampered-payload-last-byte", ct: flip(pqCT, len(pqCT)-1), ids: []*keys.Key{me}, want: crypt.KindCorrupted},
		{name: "tampered-nonce", ct: flip(pqCT, macEnd+1), ids: []*keys.Key{me}, want: crypt.KindCorrupted},
		{name: "trailing-garbage", ct: append(append([]byte{}, pqCT...), "junk"...), ids: []*keys.Key{me}, want: crypt.KindCorrupted},
		{name: "tampered-armor-body", ct: tamperArmor(pqArmored), ids: []*keys.Key{me}, want: crypt.KindCorrupted},
		{name: "not-age-text", ct: []byte("Dear diary,\nnothing to see here.\n"), ids: []*keys.Key{me}, want: crypt.KindNotAgeFile},
		{name: "not-age-binary", ct: []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), ids: []*keys.Key{me}, want: crypt.KindNotAgeFile},
		{name: "not-age-empty", ct: nil, ids: []*keys.Key{me}, want: crypt.KindNotAgeFile},
		{name: "powershell-crlf", ct: bytes.ReplaceAll(pqCT[:macEnd], []byte("\n"), []byte("\r\n")), ids: []*keys.Key{me}, want: crypt.KindPowerShellMangled},
		{name: "missing-plugin", ct: pqCT, extra: []age.Identity{pid}, want: crypt.KindNeedsPlugin, plugin: missingPlugin},
		// A working key next to a missing plugin still decrypts (D-009), so
		// only the failure case is listed here; see TestMissingPluginFallback.
	}
	bin := testutil.NeedOptional("age")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			in := testutil.WriteFile(t, dir, "input.age", c.ct)
			var ids []age.Identity
			for _, k := range c.ids {
				ids = append(ids, identity(t, k))
			}
			ids = append(ids, c.extra...)
			out := filepath.Join(dir, "output")
			_, _, err := crypt.DecryptFile(context.Background(), in, out, ids,
				crypt.DecryptFileOptions{DecryptOptions: crypt.DecryptOptions{Passphrase: c.pass}})
			if err == nil {
				t.Fatal("decryption succeeded")
			}
			info := crypt.Describe(err)
			if info.Kind != c.want {
				t.Fatalf("kind %s, want %s: %v", info.Kind, c.want, err)
			}
			if c.plugin != "" && info.Plugin != c.plugin {
				t.Errorf("Info.Plugin = %q", info.Plugin)
			}
			if c.workFactor != 0 && info.WorkFactor != c.workFactor {
				t.Errorf("Info.WorkFactor = %d", info.WorkFactor)
			}
			if info.Technical == "" {
				t.Error("no technical text")
			}
			assertOnly(t, dir, "input.age")
			if bin != "" && len(c.ids) > 0 && c.pass == "" {
				// Parity: the CLI must refuse it too.
				b, err := keys.FormatKeysTxt(c.ids)
				if err != nil {
					t.Fatal(err)
				}
				kp := testutil.WriteFile(t, t.TempDir(), "keys.txt", b)
				r := testutil.Run(t, nil, nil, bin, "-d", "-i", kp, "-o", filepath.Join(t.TempDir(), "o"), in)
				if r.Err == nil {
					t.Errorf("age -d accepted it")
				}
			}
		})
	}
}

// TestMissingPluginFallback: a missing plugin doesn't stop the other keys.
func TestMissingPluginFallback(t *testing.T) {
	me := genKey(t, true)
	ct := encrypt(t, []byte("data"), []age.Recipient{recipient(t, me.Public)}, crypt.Options{})
	pid, _ := plugin.NewIdentity(plugin.EncodeIdentity(missingPlugin, []byte{1}), &plugin.ClientUI{})
	var out bytes.Buffer
	res, err := crypt.Decrypt(context.Background(), &out, bytes.NewReader(ct), []age.Identity{pid, identity(t, me)}, crypt.DecryptOptions{})
	if err != nil || out.String() != "data" || res.Matched != 1 {
		t.Fatalf("%v %q %+v", err, out.String(), res)
	}
}

func cutAtLine(armored []byte, near int) []byte {
	i := bytes.IndexByte(armored[near:], '\n')
	return armored[:near+i+1]
}

// tamperArmor changes one base64 character in the middle of the armor body
// (keeping it valid base64) so the payload fails authentication.
func tamperArmor(a []byte) []byte {
	c := append([]byte(nil), a...)
	i := len(c) / 2
	for c[i] == '\n' || c[i] == '=' {
		i++
	}
	if c[i] == 'A' {
		c[i] = 'B'
	} else {
		c[i] = 'A'
	}
	return c
}

func assertOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != len(names) {
		var got []string
		for _, e := range ents {
			got = append(got, e.Name())
		}
		t.Fatalf("directory has %q, want only %q", got, names)
	}
}

type encCase struct {
	name  string
	rs    func(t *testing.T) []age.Recipient
	opts  crypt.Options
	want  crypt.Kind
	check func(t *testing.T, err error)
}

func TestEncryptFailures(t *testing.T) {
	pq, x := genKey(t, true), genKey(t, false)
	ssh := testutil.SSHEd25519(t, "c")
	tagC, tagPQ := tagRecipients(t)
	scrypt, err := crypt.PassphraseRecipient("pass", 15)
	if err != nil {
		t.Fatal(err)
	}
	missing := plugin.EncodeRecipient(missingPlugin, []byte{1, 2, 3})
	cases := []encCase{
		{name: "mixed-pq-x25519", rs: func(t *testing.T) []age.Recipient {
			return []age.Recipient{recipient(t, pq.Public), recipient(t, x.Public)}
		}, want: crypt.KindMixedPQClassic, check: func(t *testing.T, err error) {
			var me *crypt.MixError
			if !errors.As(err, &me) || len(me.PQ) != 1 || me.PQ[0] != 0 || len(me.Classic) != 1 || me.Classic[0] != 1 {
				t.Fatalf("MixError %+v", me)
			}
		}},
		{name: "mixed-pq-ssh", rs: func(t *testing.T) []age.Recipient {
			return []age.Recipient{recipient(t, ssh.Pub), recipient(t, pq.Public)}
		}, want: crypt.KindMixedPQClassic},
		{name: "mixed-tagpq-tag", rs: func(t *testing.T) []age.Recipient {
			return []age.Recipient{recipient(t, tagPQ), recipient(t, tagC)}
		}, want: crypt.KindMixedPQClassic},
		{name: "mixed-tagpq-x25519", rs: func(t *testing.T) []age.Recipient {
			return []age.Recipient{recipient(t, tagPQ), recipient(t, x.Public)}
		}, want: crypt.KindMixedPQClassic},
		{name: "passphrase-plus-recipient-option", rs: func(t *testing.T) []age.Recipient {
			return []age.Recipient{recipient(t, pq.Public)}
		}, opts: crypt.Options{Passphrase: "pass"}, want: crypt.KindPassphraseNotAlone},
		{name: "passphrase-plus-recipient-list", rs: func(t *testing.T) []age.Recipient {
			return []age.Recipient{scrypt, recipient(t, x.Public)}
		}, want: crypt.KindPassphraseNotAlone},
		{name: "two-passphrases", rs: func(t *testing.T) []age.Recipient {
			s2, _ := crypt.PassphraseRecipient("other", 15)
			return []age.Recipient{scrypt, s2}
		}, want: crypt.KindPassphraseNotAlone},
		{name: "no-recipients", rs: func(t *testing.T) []age.Recipient { return nil }, want: crypt.KindNoRecipients},
		{name: "work-factor-23", rs: func(t *testing.T) []age.Recipient { return nil },
			opts: crypt.Options{Passphrase: "pass", WorkFactor: 23}, want: crypt.KindInvalidWorkFactor},
		{name: "work-factor-14", rs: func(t *testing.T) []age.Recipient { return nil },
			opts: crypt.Options{Passphrase: "pass", WorkFactor: 14}, want: crypt.KindInvalidWorkFactor},
		{name: "missing-plugin-recipient", rs: func(t *testing.T) []age.Recipient {
			r, err := recipients.Parse(missing)
			if err != nil {
				t.Fatal(err)
			}
			ar, err := r.AgeRecipient(&plugin.ClientUI{})
			if err != nil {
				t.Fatal(err)
			}
			return []age.Recipient{ar}
		}, want: crypt.KindNeedsPlugin, check: func(t *testing.T, err error) {
			if p := crypt.Describe(err).Plugin; p != missingPlugin {
				t.Fatalf("Plugin = %q", p)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			in := testutil.WriteFile(t, dir, "plain.txt", []byte("secret"))
			rs := c.rs(t)
			_, err := crypt.EncryptFile(context.Background(), in, "", rs, crypt.FileOptions{Options: c.opts})
			if got := crypt.Classify(err); got != c.want {
				t.Fatalf("kind %s, want %s: %v", got, c.want, err)
			}
			if c.check != nil {
				c.check(t, err)
			}
			assertOnly(t, dir, "plain.txt")

			// Folders go through the same up-front check.
			if len(rs) > 0 {
				root := filepath.Join(dir, "folder")
				os.Mkdir(root, 0o755)
				testutil.WriteFile(t, root, "a.txt", []byte("a"))
				_, _, err := pack.EncryptDir(context.Background(), root, filepath.Join(dir, "folder.tar.age"), rs, pack.Options{},
					crypt.FileOptions{Options: c.opts})
				if got := crypt.Classify(err); got != c.want {
					t.Fatalf("EncryptDir kind %s, want %s: %v", got, c.want, err)
				}
				assertOnly(t, dir, "folder", "plain.txt")
			}
		})
	}
}

// TestMixBlockedUpFront: the mixing rule is checked before any work is done:
// NewEncryptWriter writes nothing to dst, and the recipients package reports
// the same conflict on parsed public keys (for the UI's live warning).
func TestMixBlockedUpFront(t *testing.T) {
	pq, x := genKey(t, true), genKey(t, false)
	var dst bytes.Buffer
	_, err := crypt.NewEncryptWriter(&dst, []age.Recipient{recipient(t, pq.Public), recipient(t, x.Public)}, crypt.Options{})
	if crypt.Classify(err) != crypt.KindMixedPQClassic || dst.Len() != 0 {
		t.Fatalf("%v, wrote %d bytes", err, dst.Len())
	}
	rp, _ := recipients.Parse(pq.Public)
	rx, _ := recipients.Parse(x.Public)
	if err := recipients.ValidateGroup([]*recipients.Recipient{rp, rx}); !errors.Is(err, recipients.ErrMixedPQClassic) {
		t.Fatalf("ValidateGroup: %v", err)
	}
	if err := recipients.ValidateGroup([]*recipients.Recipient{rp, recipients.Passphrase()}); !errors.Is(err, recipients.ErrPassphraseNotAlone) {
		t.Fatalf("ValidateGroup passphrase: %v", err)
	}
	// The CLI refuses the same mix.
	if bin := testutil.NeedOptional("age"); bin != "" {
		r := testutil.Run(t, nil, []byte("x"), bin, "-e", "-r", pq.Public, "-r", x.Public)
		if r.Err == nil || !regexp.MustCompile(`can't mix post-quantum and classic`).Match(r.Stderr) {
			t.Fatalf("age -e: %v %s", r.Err, r.Stderr)
		}
	}
}

func tagRecipients(t *testing.T) (classic, hybrid string) {
	t.Helper()
	f := bytes.Fields(testutil.ReadFile(t, "../testdata/tag-recipients.txt"))
	return string(f[0]), string(f[1])
}
