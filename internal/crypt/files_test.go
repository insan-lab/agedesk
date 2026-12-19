package crypt

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age"
)

func TestNames(t *testing.T) {
	cases := map[string]string{
		"report.pdf":          "report.pdf.age",
		"/a/b/report.pdf.age": "/a/b/report.pdf.age.age",
	}
	for in, want := range cases {
		if got := EncryptedName(in); got != want {
			t.Errorf("EncryptedName(%q) = %q", in, got)
		}
	}
	dec := map[string]string{
		"report.pdf.age": "report.pdf",
		"x.AGE":          "x",
		"notes.txt":      "notes.txt.decrypted",
		".age":           ".age.decrypted",
	}
	for in, want := range dec {
		if got := DecryptedName(in); got != want {
			t.Errorf("DecryptedName(%q) = %q", in, got)
		}
	}
	alt := map[string]string{
		"report.pdf.age":     "report (2).pdf.age",
		"report.pdf":         "report (2).pdf",
		"archive.tar.gz.age": "archive (2).tar.gz.age",
		"contracts.tar.age":  "contracts (2).tar.age",
		".bashrc.age":        ".bashrc (2).age",
		"README":             "README (2)",
		"dir/x.age":          "dir/x (2).age",
		"weird.":             "weird (2).",
	}
	for in, want := range alt {
		in, want = filepath.FromSlash(in), filepath.FromSlash(want)
		if got := AlternativeName(in, 2); got != want {
			t.Errorf("AlternativeName(%q) = %q, want %q", in, got, want)
		}
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt.age")
	if got, _ := AvailableName(p); got != p {
		t.Fatal(got)
	}
	os.WriteFile(p, nil, 0o644)
	os.WriteFile(filepath.Join(dir, "a (2).txt.age"), nil, 0o644)
	if got, _ := AvailableName(p); got != filepath.Join(dir, "a (3).txt.age") {
		t.Fatal(got)
	}
}

func TestFileRoundTrip(t *testing.T) {
	pq := pqID(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "report.pdf")
	data := bytes.Repeat([]byte("pdf"), 100000)
	os.WriteFile(in, data, 0o644)

	out, err := EncryptFile(context.Background(), in, "", []age.Recipient{pq.Recipient()}, FileOptions{})
	if err != nil || out != in+".age" {
		t.Fatal(err, out)
	}
	// No clobber, with suggestion.
	_, err = EncryptFile(context.Background(), in, "", []age.Recipient{pq.Recipient()}, FileOptions{})
	var ee *ExistsError
	if !errors.As(err, &ee) || ee.Suggestion != filepath.Join(dir, "report (2).pdf.age") || Classify(err) != KindExists {
		t.Fatalf("expected ExistsError, got %v", err)
	}
	if !strings.Contains(ee.Error(), "already exists") {
		t.Fatal(ee.Error())
	}
	// Overwrite allowed explicitly.
	if _, err := EncryptFile(context.Background(), in, out, []age.Recipient{pq.Recipient()}, FileOptions{Overwrite: true}); err != nil {
		t.Fatal(err)
	}
	// Never overwrite the input.
	if _, err := EncryptFile(context.Background(), in, in, []age.Recipient{pq.Recipient()}, FileOptions{Overwrite: true}); !errors.Is(err, ErrSameFile) {
		t.Fatal(err)
	}
	if _, err := EncryptFile(context.Background(), dir, filepath.Join(dir, "d.age"), []age.Recipient{pq.Recipient()}, FileOptions{}); err == nil {
		t.Fatal("expected error for folder input")
	}
	if _, err := EncryptFile(context.Background(), filepath.Join(dir, "missing"), "", []age.Recipient{pq.Recipient()}, FileOptions{}); Classify(err) != KindNotFound {
		t.Fatal(err)
	}

	decOut := filepath.Join(dir, "plain.pdf")
	got, res, err := DecryptFile(context.Background(), out, decOut, []age.Identity{pq}, DecryptFileOptions{Private: true})
	if err != nil || got != decOut || res.Written != int64(len(data)) {
		t.Fatal(err, got)
	}
	if b, _ := os.ReadFile(decOut); !bytes.Equal(b, data) {
		t.Fatal("plaintext mismatch")
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(decOut); fi.Mode().Perm() != 0o600 {
			t.Fatalf("private output mode %v", fi.Mode().Perm())
		}
	}
	// Default name exists (the original) → ExistsError.
	if _, _, err := DecryptFile(context.Background(), out, "", []age.Identity{pq}, DecryptFileOptions{}); Classify(err) != KindExists {
		t.Fatal(err)
	}
	if _, _, err := DecryptFile(context.Background(), out, out, []age.Identity{pq}, DecryptFileOptions{Overwrite: true}); !errors.Is(err, ErrSameFile) {
		t.Fatal(err)
	}
	if _, _, err := DecryptFile(context.Background(), filepath.Join(dir, "nope.age"), "", nil, DecryptFileOptions{}); Classify(err) != KindNotFound {
		t.Fatal(err)
	}
}

// Partial output must be removed on error or cancellation (D-013).
func TestFilePartialOutputRemoved(t *testing.T) {
	pq := pqID(t)
	dir := t.TempDir()
	in := filepath.Join(dir, "big")
	os.WriteFile(in, make([]byte, 4<<20), 0o644)
	ProgressInterval = 0
	defer func() { ProgressInterval = defaultProgressInterval }()

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := EncryptFile(ctx, in, "", []age.Recipient{pq.Recipient()}, FileOptions{Options: Options{Progress: func(d, tot int64) {
		calls++
		if calls == 3 {
			cancel()
		}
	}}})
	if Classify(err) != KindCanceled {
		t.Fatal(err)
	}
	assertOnly(t, dir, "big")

	out, err := EncryptFile(context.Background(), in, "", []age.Recipient{pq.Recipient()}, FileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	calls = 0
	_, _, err = DecryptFile(ctx, out, filepath.Join(dir, "plain"), []age.Identity{pq}, DecryptFileOptions{DecryptOptions: DecryptOptions{Progress: func(d, tot int64) {
		calls++
		if calls == 3 {
			cancel()
		}
	}}})
	if Classify(err) != KindCanceled {
		t.Fatal(err)
	}
	assertOnly(t, dir, "big", "big.age")

	// Truncated ciphertext: authenticated chunks are decrypted but nothing is
	// committed.
	data, _ := os.ReadFile(out)
	trunc := filepath.Join(dir, "trunc.age")
	os.WriteFile(trunc, data[:len(data)-100], 0o644)
	_, _, err = DecryptFile(context.Background(), trunc, "", []age.Identity{pq}, DecryptFileOptions{})
	if Classify(err) != KindCorrupted {
		t.Fatal(err)
	}
	assertOnly(t, dir, "big", "big.age", "trunc.age")

	// Error inside the producer.
	boom := errors.New("boom")
	err = EncryptToFile(context.Background(), filepath.Join(dir, "p.age"), []age.Recipient{pq.Recipient()}, FileOptions{}, func(w io.Writer) error {
		w.Write([]byte("partial"))
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	assertOnly(t, dir, "big", "big.age", "trunc.age")
}

func assertOnly(t *testing.T, dir string, names ...string) {
	t.Helper()
	es, _ := os.ReadDir(dir)
	var got []string
	for _, e := range es {
		got = append(got, e.Name())
	}
	if strings.Join(got, ",") != strings.Join(names, ",") {
		t.Fatalf("dir contents %v, want %v", got, names)
	}
}

// Interop with the official CLI, if installed.
func TestCLIInterop(t *testing.T) {
	ageBin, err := exec.LookPath("age")
	if err != nil {
		t.Skip("age CLI not on PATH")
	}
	pq := pqID(t)
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "key.txt")
	os.WriteFile(keyFile, []byte(pq.String()+"\n"), 0o600)
	in := filepath.Join(dir, "msg.txt")
	os.WriteFile(in, []byte("interop message\n"), 0o644)

	for _, armored := range []bool{false, true} {
		out := filepath.Join(dir, "msg.txt.age")
		os.Remove(out)
		if _, err := EncryptFile(context.Background(), in, out, []age.Recipient{pq.Recipient()}, FileOptions{Options: Options{Armor: armored}}); err != nil {
			t.Fatal(err)
		}
		b, err := exec.Command(ageBin, "-d", "-i", keyFile, out).Output()
		if err != nil || string(b) != "interop message\n" {
			t.Fatalf("age -d: %v %q", err, b)
		}
		// CLI → app.
		cliOut := filepath.Join(dir, "cli.age")
		os.Remove(cliOut)
		args := []string{"-r", pq.Recipient().String(), "-o", cliOut}
		if armored {
			args = append(args, "-a")
		}
		if b, err := exec.Command(ageBin, append(args, in)...).CombinedOutput(); err != nil {
			t.Fatalf("age -e: %v %s", err, b)
		}
		plain := filepath.Join(dir, "cli.txt")
		os.Remove(plain)
		if _, _, err := DecryptFile(context.Background(), cliOut, plain, []age.Identity{pq}, DecryptFileOptions{}); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(plain); string(b) != "interop message\n" {
			t.Fatalf("got %q", b)
		}
	}
}

func TestDefaultPrivateOutput(t *testing.T) {
	if DefaultPrivateOutput != (runtime.GOOS != "windows") {
		t.Fatal("D-039: decrypted output must default to owner-only except on Windows")
	}
}
