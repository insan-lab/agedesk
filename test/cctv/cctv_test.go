// Package cctv_test runs the C2SP CCTV age test vectors
// (test/testdata/cctv/age, 0BSD) through AgeDesk's decryption path:
// crypt.NewDecryptReader (streaming, header auto-detection incl. armor) and
// crypt.DecryptToFile (atomic output, committed only after full
// authentication). Every vector must give the expected outcome, the expected
// plaintext hash (also for partial output released before a payload
// failure), and an error that crypt.Classify maps to a sensible kind.
package cctv_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/keys"
)

const dir = "../testdata/cctv/age"

type vector struct {
	name        string
	expect      string
	payloadHash []byte
	identities  []string
	passphrases []string
	armored     bool
	comment     string
	file        []byte
}

func parseVector(t *testing.T, data []byte) *vector {
	t.Helper()
	v := &vector{}
	compressed := false
	rest := data
	for {
		line, r, ok := bytes.Cut(rest, []byte("\n"))
		if !ok {
			t.Fatal("invalid vector: no payload")
		}
		rest = r
		if len(line) == 0 {
			break
		}
		key, value, _ := strings.Cut(string(line), ": ")
		switch key {
		case "expect":
			v.expect = value
		case "payload":
			h, err := hex.DecodeString(value)
			if err != nil {
				t.Fatal(err)
			}
			v.payloadHash = h
		case "identity":
			v.identities = append(v.identities, value)
		case "passphrase":
			v.passphrases = append(v.passphrases, value)
		case "armored":
			v.armored = value == "yes"
		case "compressed":
			if value != "zlib" {
				t.Fatalf("unknown compression %q", value)
			}
			compressed = true
		case "comment":
			v.comment = value
		case "file key":
		default:
			// The README says vectors with unknown keys should be ignored.
			t.Skipf("unknown header key %q", key)
		}
	}
	v.file = rest
	if compressed {
		zr, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			t.Fatal(err)
		}
		v.file, err = io.ReadAll(zr)
		if err != nil {
			t.Fatal(err)
		}
	}
	return v
}

// allowed lists the crypt.Classify kinds acceptable for each expectation.
var allowed = map[string][]crypt.Kind{
	"no match":        {crypt.KindNoMatch, crypt.KindWrongPassphrase, crypt.KindWorkFactorTooHigh},
	"HMAC failure":    {crypt.KindTamperedHeader},
	"header failure":  {crypt.KindMalformedHeader, crypt.KindNotAgeFile, crypt.KindHeaderTooLarge, crypt.KindPassphraseNotAlone},
	"payload failure": {crypt.KindCorrupted, crypt.KindTruncated},
	"armor failure":   {crypt.KindInvalidArmor, crypt.KindTruncated},
}

// aliases are vectors where AgeDesk reports a more specific kind than the
// vector's generic expectation. Each one is the kind the user should see.
var aliases = map[string]crypt.Kind{
	// Armor that isn't recognised as armor at all (wrong/lowercase label,
	// space in "BEGIN", leading garbage) is read as a binary file with a bad
	// intro, exactly like cmd/age's detection: "this isn't an age file".
	"armor_wrong_type":       crypt.KindNotAgeFile,
	"armor_lowercase":        crypt.KindNotAgeFile,
	"armor_whitespace_begin": crypt.KindNotAgeFile,
	"armor_garbage_leading":  crypt.KindNotAgeFile,
	// CRLF header lines: the PowerShell-redirection hint from cmd/age (D-012).
	"header_crlf": crypt.KindPowerShellMangled,
	// The file ends right after the header: no payload nonce.
	"stream_no_nonce":    crypt.KindTruncated,
	"stream_short_nonce": crypt.KindTruncated,
	// logN 23 > 22: dedicated message with the work factor (D-011).
	"scrypt_work_factor_23": crypt.KindWorkFactorTooHigh,
	// age-encryption.org/v2: "made by a newer version, update AgeDesk" (OQ-43).
	"version_unsupported": crypt.KindUnsupportedVersion,
	// The stanza type is "Scrypt" (not "scrypt"), so the file is not a
	// passphrase file and a passphrase was all we had.
	"scrypt_uppercase": crypt.KindNotPassphraseFile,
}

// decryptInputs builds identities the way the UI does: native keys are
// imported with keys.ParseIdentity; a single passphrase goes through
// DecryptOptions (the passphrase dialog), several become scrypt identities.
func decryptInputs(t *testing.T, v *vector) ([]age.Identity, crypt.DecryptOptions) {
	t.Helper()
	var ids []age.Identity
	for _, s := range v.identities {
		k, err := keys.ParseIdentity(s)
		if err != nil {
			t.Fatalf("import identity: %v", err)
		}
		id, err := k.Identity(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	var opts crypt.DecryptOptions
	if len(v.passphrases) == 1 && len(ids) == 0 {
		opts.Passphrase = v.passphrases[0]
	} else {
		for _, p := range v.passphrases {
			id, err := crypt.PassphraseIdentity(p)
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
	}
	return ids, opts
}

func TestCCTVVectors(t *testing.T) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if e.IsDir() || strings.Contains(e.Name(), ".") {
			continue // README.md, .gitattributes
		}
		n++
		name := e.Name()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := parseVector(t, data)
			v.name = name
			if _, ok := allowed[v.expect]; !ok && v.expect != "success" {
				t.Fatalf("unknown expect %q", v.expect)
			}
			kind := testStream(t, v)
			testFile(t, v, kind)
		})
	}
	if n < 140 {
		t.Fatalf("only %d vectors found; vendoring broken?", n)
	}
}

// testStream decrypts with NewDecryptReader and returns the error kind.
func testStream(t *testing.T, v *vector) crypt.Kind {
	t.Helper()
	ids, opts := decryptInputs(t, v)
	r, res, err := crypt.NewDecryptReader(context.Background(), bytes.NewReader(v.file), ids, opts)
	if err != nil {
		return checkErr(t, v, err, "header")
	}
	if res.Header.Armored != v.armored {
		t.Errorf("Header.Armored = %v, vector armored = %v", res.Header.Armored, v.armored)
	}
	out, err := io.ReadAll(r)
	if v.payloadHash != nil {
		if got := sha256.Sum256(out); !bytes.Equal(got[:], v.payloadHash) {
			t.Errorf("payload hash mismatch after %d bytes (err %v)", len(out), err)
		}
	}
	if err != nil {
		if v.expect != "payload failure" && v.expect != "armor failure" {
			t.Fatalf("expected %s, got payload error: %v", v.expect, err)
		}
		return checkErr(t, v, err, "payload")
	}
	if v.expect != "success" {
		t.Fatalf("expected %s, got success", v.expect)
	}
	return crypt.KindNone
}

func checkErr(t *testing.T, v *vector, err error, stage string) crypt.Kind {
	t.Helper()
	info := crypt.Describe(err)
	if v.expect == "success" {
		t.Fatalf("expected success, got %s error (%s): %v", stage, info.Kind, err)
	}
	if want, ok := aliases[v.name]; ok {
		if info.Kind != want {
			t.Fatalf("expected %s (alias for %s), got %s error classified %q: %v", want, v.expect, stage, info.Kind, err)
		}
	} else if !slices.Contains(allowed[v.expect], info.Kind) {
		t.Fatalf("expected %s, got %s error classified %q: %v", v.expect, stage, info.Kind, err)
	}
	if info.Technical == "" {
		t.Error("Describe lost the technical text")
	}
	t.Logf("%s → %s (%v)", v.expect, info.Kind, err)
	return info.Kind
}

// testFile runs the file helper: on success the output must exist with the
// right content; on any failure no output (and no temp file) may remain.
func testFile(t *testing.T, v *vector, wantKind crypt.Kind) {
	t.Helper()
	ids, opts := decryptInputs(t, v)
	outDir := t.TempDir()
	out := filepath.Join(outDir, "plain")
	_, err := crypt.DecryptToFile(context.Background(), bytes.NewReader(v.file), out, ids,
		crypt.DecryptFileOptions{DecryptOptions: opts})
	if got := crypt.Classify(err); got != wantKind {
		t.Errorf("DecryptToFile kind %s, stream kind %s (%v)", got, wantKind, err)
	}
	left, _ := os.ReadDir(outDir)
	if err != nil {
		if len(left) != 0 {
			t.Errorf("failed decryption left %d file(s) behind: %s", len(left), left[0].Name())
		}
		return
	}
	b, rerr := os.ReadFile(out)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if got := sha256.Sum256(b); !bytes.Equal(got[:], v.payloadHash) {
		t.Error("file output hash mismatch")
	}
	if len(left) != 1 {
		t.Errorf("expected exactly the output file, found %d entries", len(left))
	}
}
