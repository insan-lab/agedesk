package keys

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// M6-A fuzz targets: identity line, identity list and identity file parsing.
// Invariants: no panic; an error never contains the secret-looking input;
// passphrase callbacks fail so no scrypt/bcrypt work is started.

func FuzzParseIdentity(f *testing.F) {
	for _, s := range []string{
		"AGE-SECRET-KEY-1QQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQQ",
		"age-secret-key-1qqqq", "AGE-SECRET-KEY-PQ-1QQQ", "AGE-PLUGIN-YUBIKEY-1QQQ", "AGE-SECRET-KEY-1 QQ QQ",
		"", "# comment",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		in := append([]byte(nil), b...)
		k, err := ParseIdentityLine(in)
		if err != nil {
			if tb := bytes.TrimSpace(b); len(tb) >= 16 && bytes.Contains([]byte(err.Error()), tb) {
				t.Fatalf("error echoes input: %v", err)
			}
			return
		}
		k.Wipe()
	})
}

func FuzzParseIdentityFile(f *testing.F) {
	f.Add([]byte("# created: 2024-01-01T00:00:00Z\n# label: x\nAGE-SECRET-KEY-1QQQ\n"))
	f.Add([]byte("-----BEGIN OPENSSH PRIVATE KEY-----\nAAAA\n-----END OPENSSH PRIVATE KEY-----\n"))
	f.Add([]byte("age-encryption.org/v1\n-> scrypt AAAA 18\n--- AAAA\n"))
	f.Add([]byte("-----BEGIN AGE ENCRYPTED FILE-----\nAAAA\n-----END AGE ENCRYPTED FILE-----\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		fail := func() ([]byte, error) { return nil, errors.New("no passphrase in fuzz") }
		ks, err := ParseIdentityFile(append([]byte(nil), data...), ImportOptions{FilePassphrase: fail, SSHPassphrase: fail})
		if err != nil {
			if s := err.Error(); strings.Contains(s, "SECRET-KEY-") {
				t.Fatalf("error leaks key text: %v", err)
			}
			return
		}
		for _, k := range ks {
			k.Wipe()
		}
		if ks2, err := ParseIdentities(data); err == nil {
			for _, k := range ks2 {
				k.Wipe()
			}
		}
	})
}
