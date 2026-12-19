package secure

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func listDir(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := WriteFileAtomic(p, []byte("hello"), false, false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "hello" {
		t.Fatalf("got %q", got)
	}
	err := WriteFileAtomic(p, []byte("again"), false, false)
	if !errors.Is(err, ErrExists) || !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	if got, _ := os.ReadFile(p); string(got) != "hello" {
		t.Fatalf("file was clobbered: %q", got)
	}
	if err := WriteFileAtomic(p, []byte("again"), false, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != "again" {
		t.Fatalf("overwrite failed: %q", got)
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Fatalf("leftover files: %v", names)
	}
}

func TestWriteFileAtomicSecretPerms(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "secret.txt")
	if err := WriteFileAtomic(p, []byte("s"), true, false); err != nil {
		t.Fatal(err)
	}
	pub := filepath.Join(dir, "public.txt")
	if err := WriteFileAtomic(pub, []byte("p"), false, false); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	fi, _ := os.Stat(p)
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("secret mode = %v", fi.Mode().Perm())
	}
	fi, _ = os.Stat(pub)
	if fi.Mode().Perm() != 0o644 {
		t.Fatalf("public mode = %v", fi.Mode().Perm())
	}
}

func TestCreateAtomicAbort(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "out.age")
	f, err := CreateAtomic(p, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if f.Path() != p {
		t.Fatalf("Path() = %q", f.Path())
	}
	if !strings.HasPrefix(filepath.Base(f.TempPath()), tempPrefix) {
		t.Fatalf("temp path %q", f.TempPath())
	}
	if _, err := f.Write([]byte("partial")); err != nil {
		t.Fatal(err)
	}
	if err := f.Abort(); err != nil {
		t.Fatal(err)
	}
	if err := f.Abort(); err != nil {
		t.Fatal("second Abort should be a no-op:", err)
	}
	if _, err := f.Write([]byte("x")); !errors.Is(err, ErrClosed) {
		t.Fatalf("write after abort: %v", err)
	}
	if err := f.Commit(); !errors.Is(err, ErrClosed) {
		t.Fatalf("commit after abort: %v", err)
	}
	if names := listDir(t, dir); len(names) != 0 {
		t.Fatalf("leftover files: %v", names)
	}
}

func TestCreateAtomicCommitRace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "out")
	f, err := CreateAtomic(p, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Abort()
	f.Write([]byte("mine"))
	// Someone else creates the destination meanwhile.
	if err := os.WriteFile(p, []byte("theirs"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.Commit(); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, []byte("theirs")) {
		t.Fatalf("clobbered: %q", got)
	}
	if err := f.Abort(); err != nil {
		t.Fatal(err)
	}
	if names := listDir(t, dir); len(names) != 1 {
		t.Fatalf("leftover files: %v", names)
	}
}

func TestCreateAtomicExisting(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x")
	os.WriteFile(p, nil, 0o644)
	if _, err := CreateAtomic(p, false, false); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	if _, err := CreateAtomic("", false, false); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := CreateAtomic(filepath.Join(dir, "missing", "x"), false, false); err == nil {
		t.Fatal("expected error for missing dir")
	}
}

func TestRestrictPerms(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "k")
	os.WriteFile(p, []byte("k"), 0o644)
	if err := RestrictPerms(p); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(p)
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v", fi.Mode().Perm())
		}
	}
	if err := RestrictPerms(filepath.Join(dir, "nope")); err == nil {
		t.Fatal("expected error on missing file")
	}
}

func TestSupportsOwnerOnly(t *testing.T) {
	ok, err := SupportsOwnerOnly(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Log("temp dir doesn't support owner-only permissions")
	}
	if _, err := SupportsOwnerOnly(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected error on missing dir")
	}
}

func TestZero(t *testing.T) {
	b := []byte("secret")
	Zero(b)
	if !bytes.Equal(b, make([]byte, 6)) {
		t.Fatalf("not zeroed: %v", b)
	}
	Zero(nil)
}
