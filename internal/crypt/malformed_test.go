package crypt

import (
	"bytes"
	"context"
	"errors"
	"io"
	"regexp"
	"testing"

	"filippo.io/age"
)

// An invalid stanza of a native key's own type is a damaged header, not "no
// matching key": FindFileKey must stop (like age.Decrypt) and Classify must
// say malformed-header. Found by the CCTV vectors (x25519_short_share etc.).
func TestMalformedNativeStanza(t *testing.T) {
	x := x25519ID(t)
	ct := encryptBytes(t, []byte("data"), []age.Recipient{x.Recipient()}, Options{})
	// Truncate the ephemeral share argument of the X25519 stanza.
	re := regexp.MustCompile(`(?m)^-> X25519 ([A-Za-z0-9+/]{43})$`)
	m := re.FindSubmatchIndex(ct)
	if m == nil {
		t.Fatal("no X25519 stanza")
	}
	bad := append(append([]byte{}, ct[:m[2]+40]...), ct[m[3]:]...)

	other := pqID(t)
	for _, ids := range [][]age.Identity{{x}, {x, other}, {other, x}} {
		_, err := Decrypt(context.Background(), io.Discard, bytes.NewReader(bad), ids, DecryptOptions{})
		if !errors.Is(err, ErrMalformedStanza) || Classify(err) != KindMalformedHeader {
			t.Fatalf("got %v (kind %s)", err, Classify(err))
		}
	}

	// Malformed scrypt stanza via the passphrase path.
	pct := encryptBytes(t, []byte("x"), nil, Options{Passphrase: "p", WorkFactor: 15})
	pct = bytes.Replace(pct, []byte(" 15\n"), []byte(" 015\n"), 1)
	_, err := Decrypt(context.Background(), io.Discard, bytes.NewReader(pct), nil, DecryptOptions{Passphrase: "p"})
	if !errors.Is(err, ErrMalformedStanza) || Classify(err) != KindMalformedHeader {
		t.Fatalf("scrypt: got %v (kind %s)", err, Classify(err))
	}

	// Work factor too high keeps its own kind (TestWorkFactorTooHigh), and a
	// wrong passphrase is still wrong-passphrase, not malformed.
	pct = encryptBytes(t, []byte("x"), nil, Options{Passphrase: "p", WorkFactor: 15})
	_, err = Decrypt(context.Background(), io.Discard, bytes.NewReader(pct), nil, DecryptOptions{Passphrase: "q"})
	if Classify(err) != KindWrongPassphrase {
		t.Fatalf("wrong passphrase: got %v (kind %s)", err, Classify(err))
	}
}
