package pack

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M6-A fuzz targets: SafePath and both extractors. Invariant: whatever the
// archive says, nothing is created outside the destination folder, no
// symlink or special file is created, and a failed run leaves no staging dir.

func FuzzSafePath(f *testing.F) {
	for _, s := range []string{"a/b", "../x", "/etc/passwd", `C:\x`, `a\..\b`, "a/./b", "CON", "a:b", "x.", "", "\x00", "//server/share"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for _, goos := range []string{"linux", "windows"} {
			p, err := SafePath(s, goos)
			if err != nil {
				continue
			}
			if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) || strings.ContainsRune(p, 0) {
				t.Fatalf("%s: unsafe result %q for %q", goos, p, s)
			}
			for _, c := range strings.Split(p, "/") {
				if c == ".." || c == "." || c == "" {
					t.Fatalf("%s: component %q in %q", goos, c, p)
				}
			}
		}
	})
}

func checkTree(t *testing.T, parent string) {
	t.Helper()
	filepath.WalkDir(parent, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type()&(fs.ModeSymlink|fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) != 0 {
			t.Fatalf("special file created: %s (%v)", p, d.Type())
		}
		return nil
	})
	es, _ := os.ReadDir(parent)
	for _, e := range es {
		if strings.HasPrefix(e.Name(), stagingPrefix) {
			t.Fatalf("staging folder left behind: %s", e.Name())
		}
	}
}

func tarSeed() []byte {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	w.WriteHeader(&tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755})
	w.WriteHeader(&tar.Header{Name: "d/a.txt", Mode: 0o644, Size: 2})
	w.Write([]byte("hi"))
	w.WriteHeader(&tar.Header{Name: "d/ln", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	w.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Size: 1})
	w.Write([]byte("x"))
	w.Close()
	return b.Bytes()
}

func FuzzExtractTar(f *testing.F) {
	f.Add(tarSeed())
	f.Add([]byte{})
	f.Add(bytes.Repeat([]byte{0}, 1024))
	f.Fuzz(func(t *testing.T, data []byte) {
		parent := t.TempDir()
		dest := filepath.Join(parent, "dest")
		os.Mkdir(dest, 0o700)
		_, err := ExtractTar(nil, bytes.NewReader(data), dest, "out", ExtractOptions{MaxEntries: 200, MaxTotalSize: 1 << 20})
		checkTree(t, dest)
		if _, serr := os.Lstat(filepath.Join(parent, "evil")); serr == nil {
			t.Fatal("file escaped the destination")
		}
		if err != nil {
			if _, serr := os.Lstat(filepath.Join(dest, "out")); serr == nil {
				t.Fatal("failed extraction left the final folder behind")
			}
		}
	})
}

func zipSeed() []byte {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, n := range []string{"d/a.txt", "../evil", "/abs", `d\..\..\x`} {
		fw, _ := w.Create(n)
		fw.Write([]byte("hi"))
	}
	hdr := &zip.FileHeader{Name: "d/link", Method: zip.Store}
	hdr.SetMode(fs.ModeSymlink | 0o777)
	lw, _ := w.CreateHeader(hdr)
	lw.Write([]byte("/etc/passwd"))
	w.Close()
	return b.Bytes()
}

func FuzzExtractZip(f *testing.F) {
	f.Add(zipSeed())
	f.Add([]byte("PK\x05\x06" + strings.Repeat("\x00", 18)))
	f.Fuzz(func(t *testing.T, data []byte) {
		parent := t.TempDir()
		dest := filepath.Join(parent, "dest")
		os.Mkdir(dest, 0o700)
		_, err := ExtractZip(nil, bytes.NewReader(data), int64(len(data)), dest, "out", ExtractOptions{MaxEntries: 200, MaxTotalSize: 1 << 20})
		checkTree(t, dest)
		if _, serr := os.Lstat(filepath.Join(parent, "evil")); serr == nil {
			t.Fatal("file escaped the destination")
		}
		if err != nil {
			if _, serr := os.Lstat(filepath.Join(dest, "out")); serr == nil {
				t.Fatal("failed extraction left the final folder behind")
			}
		}
	})
}
