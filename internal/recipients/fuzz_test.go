package recipients

import (
	"strings"
	"testing"
)

// M6-A fuzz targets. Seeds live in testdata/fuzz/<name>/ (committed).
// Invariants: never panic, a secret key is never accepted as a recipient,
// and error text never echoes a long input back (no key material in errors).

func FuzzParseRecipient(f *testing.F) {
	for _, s := range []string{
		"age1pq1", "age1", "age1tag1", "age1tagpq1", "age1yubikey1qq", "ssh-ed25519 AAAA", "ssh-rsa AAAA x",
		"github:alice", "AGE-SECRET-KEY-1ABC", "age1" + strings.Repeat("q", 2000), "sk-ssh-ed25519@openssh.com AAAA",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, parse := range []func(string) (*Recipient, error){Parse, ParseLenient} {
			r, err := parse(s)
			if err != nil {
				if len(s) > 64 && strings.Contains(err.Error(), s) {
					t.Fatalf("error echoes the whole input: %v", err)
				}
				continue
			}
			if strings.HasPrefix(strings.ToUpper(r.Text), "AGE-SECRET-KEY") {
				t.Fatalf("secret key accepted as recipient: %q", r.Text)
			}
			_ = r.Class()
		}
	})
}

func FuzzParseRecipientsFile(f *testing.F) {
	f.Add([]byte("# me\nage1pq1abc\n\nssh-ed25519 AAAA c\r\nage1tag1x # trailing\n"))
	f.Add([]byte("\xef\xbb\xbfage1xyz\nAGE-SECRET-KEY-1QQQ\n"))
	f.Add([]byte("\xff\xfe\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		res, err := ParseFile(data)
		if err != nil && strings.Contains(err.Error(), "AGE-SECRET-KEY-") {
			t.Fatalf("error leaks secret key text: %v", err)
		}
		if res != nil {
			for _, e := range res.Entries {
				if strings.HasPrefix(strings.ToUpper(e.Recipient.Text), "AGE-") {
					t.Fatalf("identity accepted: %q", e.Recipient.Text)
				}
			}
			CommaList(res.Recipients())
		}
	})
}
