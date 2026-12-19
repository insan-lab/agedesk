package inspect

import (
	"bytes"
	"testing"

	"filippo.io/age"
	"filippo.io/age/armor"
	"github.com/rafidalhaque/agedesk/internal/crypt"
)

// M6-A fuzz target: header parsing (armored and binary) must never panic or
// run away, and the size breakdown must stay self-consistent when it succeeds.

func FuzzInspectHeader(f *testing.F) {
	id, _ := age.GenerateX25519Identity()
	var bin bytes.Buffer
	w, _ := age.Encrypt(&bin, id.Recipient())
	w.Write([]byte("hello"))
	w.Close()
	var arm bytes.Buffer
	aw := armor.NewWriter(&arm)
	aw.Write(bin.Bytes())
	aw.Close()
	pw, _ := crypt.PassphraseRecipient("fuzz-pass", 15)
	var pb bytes.Buffer
	w, _ = age.Encrypt(&pb, pw)
	w.Close()
	f.Add(bin.Bytes())
	f.Add(arm.Bytes())
	f.Add(pb.Bytes())
	f.Add([]byte("age-encryption.org/v1\n-> X25519 AAAA\nAAAA\n--- AAAA\n"))
	f.Add([]byte("age-encryption.org/v1\r\n-> scrypt AAAA 99\n"))
	f.Add([]byte("-----BEGIN AGE ENCRYPTED FILE-----\n!!!\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		rep, err := Inspect(bytes.NewReader(data), int64(len(data)))
		if _, _, err2 := crypt.ReadHeader(bytes.NewReader(data)); (err == nil) != (err2 == nil) && err == nil {
			t.Fatalf("Inspect ok but ReadHeader failed: %v", err2)
		}
		if err != nil {
			return
		}
		if rep.Sizes.Header <= 0 || rep.Sizes.Overhead < 0 {
			t.Fatalf("bad sizes %+v", rep.Sizes)
		}
		rep.CompatJSON()
	})
}
