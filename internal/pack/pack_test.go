package pack

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
)

func makeTree(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "contracts")
	files := map[string]string{
		"a.txt":            "alpha",
		"sub/b.txt":        strings.Repeat("bravo", 30000),
		"sub/deeper/c.bin": "\x00\x01\x02",
		"Ünïcödé name.txt": "unicode",
		"sub/empty.txt":    "",
	}
	for p, c := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.MkdirAll(filepath.Join(root, "emptydir"), 0o755)
	if runtime.GOOS != "windows" {
		os.Symlink("/etc/passwd", filepath.Join(root, "link"))
	}
	return root
}

// treeOf returns relative path → content ("/" suffix for dirs).
func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		switch {
		case d.IsDir():
			out[rel+"/"] = ""
		case d.Type().IsRegular():
			b, _ := os.ReadFile(p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

func equalTrees(t *testing.T, a, b map[string]string) {
	t.Helper()
	if len(a) != len(b) {
		t.Fatalf("tree sizes differ: %v vs %v", keys(a), keys(b))
	}
	for k, v := range a {
		if b[k] != v {
			t.Fatalf("entry %q differs", k)
		}
	}
}

func keys(m map[string]string) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}

func TestEncryptDirRoundTrip(t *testing.T) {
	id, _ := age.GenerateHybridIdentity()
	for _, format := range []Format{FormatTar, FormatZip} {
		for _, armored := range []bool{false, true} {
			root := makeTree(t)
			want := treeOf(t, root)
			out, rep, err := EncryptDir(context.Background(), root, "", []age.Recipient{id.Recipient()},
				Options{Format: format}, crypt.FileOptions{Options: crypt.Options{Armor: armored}})
			if err != nil {
				t.Fatal(err)
			}
			if out != root+format.Ext()+".age" {
				t.Fatalf("output %q", out)
			}
			if rep.Files != 5 || rep.Dirs != 4 {
				t.Fatalf("report %+v", rep)
			}
			if runtime.GOOS != "windows" && (len(rep.Skipped) != 1 || rep.Skipped[0].Path != "contracts/link") {
				t.Fatalf("skipped %+v", rep.Skipped)
			}
			dest := t.TempDir()
			erep, res, err := DecryptAndExtract(context.Background(), out, dest, "", []age.Identity{id}, crypt.DecryptOptions{}, ExtractOptions{})
			if format == FormatZip && armored {
				if !errors.Is(err, ErrZipArmored) {
					t.Fatalf("expected ErrZipArmored, got %v", err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%v armored=%v: %v", format, armored, err)
			}
			if res == nil || erep.Dir != filepath.Join(dest, "contracts") || erep.Files != 5 || len(erep.Skipped) != 0 {
				t.Fatalf("extract report %+v", erep)
			}
			// The archive's top-level folder is inside the extracted folder.
			equalTrees(t, want, treeOf(t, filepath.Join(erep.Dir, "contracts")))
			es, _ := os.ReadDir(dest)
			if len(es) != 1 {
				t.Fatalf("staging leftovers: %v", es)
			}
			// Second extraction: no clobber, with suggestion.
			_, _, err = DecryptAndExtract(context.Background(), out, dest, "", []age.Identity{id}, crypt.DecryptOptions{}, ExtractOptions{})
			var ee *crypt.ExistsError
			if !errors.As(err, &ee) || ee.Suggestion != filepath.Join(dest, "contracts (2)") {
				t.Fatalf("expected ExistsError, got %v", err)
			}
		}
	}
}

func TestDecryptAndExtractNotArchive(t *testing.T) {
	id, _ := age.GenerateHybridIdentity()
	dir := t.TempDir()
	in := filepath.Join(dir, "plain.txt")
	os.WriteFile(in, []byte("not an archive"), 0o644)
	for _, armored := range []bool{false, true} {
		out := filepath.Join(dir, "p.age")
		os.Remove(out)
		if _, err := crypt.EncryptFile(context.Background(), in, out, []age.Recipient{id.Recipient()}, crypt.FileOptions{Options: crypt.Options{Armor: armored}}); err != nil {
			t.Fatal(err)
		}
		if _, _, err := DecryptAndExtract(context.Background(), out, dir, "x", []age.Identity{id}, crypt.DecryptOptions{}, ExtractOptions{}); !errors.Is(err, ErrNotArchive) {
			t.Fatalf("armored=%v: %v", armored, err)
		}
	}
	if _, _, err := DecryptAndExtract(context.Background(), filepath.Join(dir, "missing"), dir, "", nil, crypt.DecryptOptions{}, ExtractOptions{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestTruncatedArchiveLeavesNothing(t *testing.T) {
	id, _ := age.GenerateHybridIdentity()
	root := makeTree(t)
	for _, armored := range []bool{false, true} {
		out := filepath.Join(t.TempDir(), "c.tar.age")
		if _, _, err := EncryptDir(context.Background(), root, out, []age.Recipient{id.Recipient()}, Options{}, crypt.FileOptions{Options: crypt.Options{Armor: armored}}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(out)
		if armored {
			data = bytes.Replace(data, []byte("-----END AGE ENCRYPTED FILE-----\n"), nil, 1)
		} else {
			data = data[:len(data)-50]
		}
		os.WriteFile(out, data, 0o644)
		dest := t.TempDir()
		_, _, err := DecryptAndExtract(context.Background(), out, dest, "", []age.Identity{id}, crypt.DecryptOptions{}, ExtractOptions{})
		if err == nil {
			t.Fatal("expected error")
		}
		if k := crypt.Classify(err); k != crypt.KindCorrupted && k != crypt.KindTruncated {
			t.Fatalf("kind %v: %v", k, err)
		}
		if es, _ := os.ReadDir(dest); len(es) != 0 {
			t.Fatalf("leftovers: %v", es)
		}
	}
}

func TestEncryptDirCancelAndErrors(t *testing.T) {
	id, _ := age.GenerateHybridIdentity()
	root := makeTree(t)
	os.WriteFile(filepath.Join(root, "big"), make([]byte, 8<<20), 0o644)
	crypt.ProgressInterval = 0
	defer func() { crypt.ProgressInterval = 50 * time.Millisecond }()
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	outDir := t.TempDir()
	_, _, err := EncryptDir(ctx, root, filepath.Join(outDir, "x.tar.age"), []age.Recipient{id.Recipient()}, Options{Progress: func(d, tot int64) {
		calls++
		if tot <= 0 {
			t.Errorf("total unknown")
		}
		if calls == 3 {
			cancel()
		}
	}}, crypt.FileOptions{})
	if crypt.Classify(err) != crypt.KindCanceled {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(outDir); len(es) != 0 {
		t.Fatalf("partial output left: %v", es)
	}
	if _, _, err := EncryptDir(context.Background(), root, filepath.Join(root, "inside.age"), []age.Recipient{id.Recipient()}, Options{}, crypt.FileOptions{}); !errors.Is(err, crypt.ErrSameFile) {
		t.Fatal(err)
	}
	if _, _, err := EncryptDir(context.Background(), filepath.Join(root, "a.txt"), "", []age.Recipient{id.Recipient()}, Options{}, crypt.FileOptions{}); !errors.Is(err, ErrNotDir) {
		t.Fatal(err)
	}
	if _, err := Write(context.Background(), io.Discard, root, Options{Format: Format(9)}); !errors.Is(err, ErrUnsupportedType) {
		t.Fatal(err)
	}
}

func TestWriteZipCompressAndList(t *testing.T) {
	root := makeTree(t)
	var buf bytes.Buffer
	if _, err := Write(context.Background(), &buf, root, Options{Format: FormatZip, Compress: true}); err != nil {
		t.Fatal(err)
	}
	if Detect(buf.Bytes()) != FormatZip {
		t.Fatal("detect zip")
	}
	entries, err := ListZip(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(entries) != 9 {
		t.Fatalf("%v %d", err, len(entries))
	}
	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, "/") && f.UncompressedSize64 > 1000 && f.Method != zip.Deflate {
			t.Fatal("expected deflate")
		}
	}
	buf.Reset()
	if _, err := Write(context.Background(), &buf, root, Options{}); err != nil {
		t.Fatal(err)
	}
	if Detect(buf.Bytes()) != FormatTar {
		t.Fatal("detect tar")
	}
	tr := tar.NewReader(bytes.NewReader(buf.Bytes()))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if h.Uname != "" || h.Gname != "" || h.Uid != 0 || h.Gid != 0 {
			t.Fatalf("owner info recorded: %+v", h)
		}
		if !strings.HasPrefix(h.Name, "contracts") {
			t.Fatalf("name %q", h.Name)
		}
	}
	entries, err = ListTar(bytes.NewReader(buf.Bytes()), 0)
	if err != nil || len(entries) != 9 {
		t.Fatalf("%v %d", err, len(entries))
	}
	if _, err := ListTar(bytes.NewReader(buf.Bytes()), 2); !errors.Is(err, ErrTooManyEntries) {
		t.Fatal(err)
	}
	n, total, err := Scan(root)
	if err != nil || n != 5 || total != int64(5+150000+3+7) {
		t.Fatalf("Scan: %d %d %v", n, total, err)
	}
	if _, _, err := Scan(filepath.Join(root, "a.txt")); !errors.Is(err, ErrNotDir) {
		t.Fatal(err)
	}
}

type tarEntry struct {
	h    tar.Header
	body string
}

func buildTar(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := e.h
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if e.body != "" {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	return buf.Bytes()
}

func TestExtractTarMalicious(t *testing.T) {
	data := buildTar(t, []tarEntry{
		{tar.Header{Name: "ok/", Typeflag: tar.TypeDir}, ""},
		{tar.Header{Name: "ok/good.txt", Typeflag: tar.TypeReg}, "good"},
		{tar.Header{Name: "../evil.txt", Typeflag: tar.TypeReg}, "evil"},
		{tar.Header{Name: "ok/../../evil2.txt", Typeflag: tar.TypeReg}, "evil"},
		{tar.Header{Name: "/abs.txt", Typeflag: tar.TypeReg}, "evil"},
		{tar.Header{Name: `C:\win.txt`, Typeflag: tar.TypeReg}, "evil"},
		{tar.Header{Name: `ok\..\..\bs.txt`, Typeflag: tar.TypeReg}, "evil"},
		{tar.Header{Name: "ok/link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}, ""},
		{tar.Header{Name: "ok/hard", Typeflag: tar.TypeLink, Linkname: "ok/good.txt"}, ""},
		{tar.Header{Name: "ok/dev", Typeflag: tar.TypeChar, Devmajor: 1, Devminor: 3}, ""},
		{tar.Header{Name: "ok/fifo", Typeflag: tar.TypeFifo}, ""},
		{tar.Header{Name: "ok/good.txt", Typeflag: tar.TypeReg}, "duplicate"},
		{tar.Header{Name: "ok/setuid", Typeflag: tar.TypeReg, Mode: 0o4777}, "x"},
	})
	parent := t.TempDir()
	dest := filepath.Join(parent, "dest")
	os.Mkdir(dest, 0o755)
	rep, err := ExtractTar(context.Background(), bytes.NewReader(data), dest, "out", ExtractOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := treeOf(t, rep.Dir)
	want := map[string]string{"ok/": "", "ok/good.txt": "good", "ok/setuid": "x"}
	equalTrees(t, want, got)
	if len(rep.Skipped) != 10 {
		t.Fatalf("skipped %d: %+v", len(rep.Skipped), rep.Skipped)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(rep.Dir, "ok/setuid"))
		if fi.Mode()&(fs.ModeSetuid|0o022) != 0 {
			t.Fatalf("unsafe mode %v", fi.Mode())
		}
	}
	// Nothing escaped.
	es, _ := os.ReadDir(parent)
	if len(es) != 1 {
		t.Fatalf("escaped files: %v", es)
	}
	es, _ = os.ReadDir(dest)
	if len(es) != 1 {
		t.Fatalf("dest contents: %v", es)
	}
}

func TestExtractLimits(t *testing.T) {
	data := buildTar(t, []tarEntry{
		{tar.Header{Name: "a", Typeflag: tar.TypeReg}, "1234"},
		{tar.Header{Name: "b", Typeflag: tar.TypeReg}, "5678"},
		{tar.Header{Name: "c", Typeflag: tar.TypeReg}, "9"},
	})
	dest := t.TempDir()
	if _, err := ExtractTar(context.Background(), bytes.NewReader(data), dest, "x", ExtractOptions{MaxEntries: 2}); !errors.Is(err, ErrTooManyEntries) {
		t.Fatal(err)
	}
	if _, err := ExtractTar(context.Background(), bytes.NewReader(data), dest, "x", ExtractOptions{MaxTotalSize: 6}); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(dest); len(es) != 0 {
		t.Fatalf("leftovers: %v", es)
	}
	// Zip limits.
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for _, n := range []string{"a", "b", "c"} {
		w, _ := zw.Create(n)
		w.Write([]byte("1234"))
	}
	zw.Close()
	if _, err := ExtractZip(context.Background(), bytes.NewReader(zb.Bytes()), int64(zb.Len()), dest, "z", ExtractOptions{MaxEntries: 2}); !errors.Is(err, ErrTooManyEntries) {
		t.Fatal(err)
	}
	if _, err := ExtractZip(context.Background(), bytes.NewReader(zb.Bytes()), int64(zb.Len()), dest, "z", ExtractOptions{MaxTotalSize: 6}); !errors.Is(err, ErrTooLarge) {
		t.Fatal(err)
	}
	rep, err := ExtractZip(context.Background(), bytes.NewReader(zb.Bytes()), int64(zb.Len()), dest, "z", ExtractOptions{})
	if err != nil || rep.Files != 3 || rep.Bytes != 12 {
		t.Fatalf("%v %+v", err, rep)
	}
	// Invalid folder names.
	for _, bad := range []string{"", "..", "a/b", `a\b`} {
		if _, err := ExtractTar(context.Background(), bytes.NewReader(data), dest, bad, ExtractOptions{}); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	// Cancelled.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ExtractTar(ctx, bytes.NewReader(data), dest, "c", ExtractOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if es, _ := os.ReadDir(dest); len(es) != 1 {
		t.Fatalf("leftovers: %v", es)
	}
}

func TestExtractZipMalicious(t *testing.T) {
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for _, n := range []string{"ok.txt", "../evil.txt", "/abs.txt"} {
		w, _ := zw.Create(n)
		w.Write([]byte("x"))
	}
	h := &zip.FileHeader{Name: "link"}
	h.SetMode(fs.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	w.Write([]byte("/etc/passwd"))
	zw.Close()
	dest := t.TempDir()
	rep, err := ExtractZip(context.Background(), bytes.NewReader(zb.Bytes()), int64(zb.Len()), dest, "z", ExtractOptions{})
	if err != nil {
		t.Fatal(err)
	}
	equalTrees(t, map[string]string{"ok.txt": "x"}, treeOf(t, rep.Dir))
	if len(rep.Skipped) != 3 {
		t.Fatalf("%+v", rep.Skipped)
	}
	entries, _ := ListZip(bytes.NewReader(zb.Bytes()), int64(zb.Len()))
	skips := 0
	for _, e := range entries {
		if e.Skip != "" {
			skips++
		}
	}
	if skips != 3 {
		t.Fatalf("list skips %d", skips)
	}
	if _, err := ExtractZip(context.Background(), bytes.NewReader([]byte("nope")), 4, dest, "q", ExtractOptions{}); err == nil {
		t.Fatal("expected error")
	}
}

func TestSafePath(t *testing.T) {
	ok := map[string]string{
		"a/b.txt":    "a/b.txt",
		"./a//b/":    "a/b",
		`a\b`:        "a/b",
		"a/./b":      "a/b",
		"con.txt":    "con.txt", // fine on Unix
		"weird:name": "weird:name",
	}
	for in, want := range ok {
		got, err := SafePath(in, "linux")
		if err != nil || got != want {
			t.Errorf("SafePath(%q) = %q, %v", in, got, err)
		}
	}
	bad := []string{"", ".", "../x", "a/../../x", "/etc/passwd", `\\server\share`, "C:/x", "c:x", "a\x00b", "a/.."}
	for _, in := range bad {
		if _, err := SafePath(in, "linux"); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("SafePath(%q) accepted", in)
		}
	}
	winBad := []string{"con.txt", "NUL", "a/COM1.log", "aux", "a:b", "x?", "trail.", "trail ", "a/\x01"}
	for _, in := range winBad {
		if _, err := SafePath(in, "windows"); !errors.Is(err, ErrUnsafePath) {
			t.Errorf("windows SafePath(%q) accepted", in)
		}
	}
	if _, err := SafePath("console.txt", "windows"); err != nil {
		t.Error(err)
	}
}

func TestNamesAndDetect(t *testing.T) {
	if FolderName("/x/contracts.tar.age") != "contracts" || FolderName("a.zip") != "a" ||
		FolderName("data.age") != "data" || FolderName("..") != "extracted" {
		t.Fatal("FolderName")
	}
	if ArchiveName("/x/contracts/", FormatTar) != filepath.Clean("/x/contracts")+".tar" ||
		ArchiveName("c", FormatZip) != "c.zip" || ArchiveName("c", FormatNone) != "c.tar" {
		t.Fatal("ArchiveName")
	}
	if FormatTar.String() != "tar" || FormatZip.String() != "zip" || FormatNone.String() != "none" || FormatNone.Ext() != "" {
		t.Fatal("Format strings")
	}
	if Detect([]byte("hello")) != FormatNone || Detect(nil) != FormatNone || Detect([]byte("PK\x05\x06")) != FormatZip {
		t.Fatal("Detect")
	}
}

func TestExtractPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix modes only")
	}
	data := buildTar(t, []tarEntry{
		{tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755}, ""},
		{tar.Header{Name: "d/f.txt", Typeflag: tar.TypeReg, Mode: 0o644}, "f"},
		{tar.Header{Name: "d/x.sh", Typeflag: tar.TypeReg, Mode: 0o755}, "x"},
		{tar.Header{Name: "e/g.txt", Typeflag: tar.TypeReg, Mode: 0o664}, "g"},
	})
	for _, private := range []bool{true, false} {
		dest := t.TempDir()
		rep, err := ExtractTar(context.Background(), bytes.NewReader(data), dest, "out", ExtractOptions{Private: private})
		if err != nil {
			t.Fatal(err)
		}
		mask := fs.FileMode(0o077)
		filepath.WalkDir(rep.Dir, func(p string, d fs.DirEntry, err error) error {
			fi, _ := os.Stat(p)
			open := fi.Mode().Perm()&mask != 0
			if private && open {
				t.Errorf("private: %s has mode %v", p, fi.Mode())
			}
			if !private && !open {
				t.Errorf("shared: %s has mode %v", p, fi.Mode())
			}
			return nil
		})
		if fi, _ := os.Stat(filepath.Join(rep.Dir, "d/x.sh")); fi.Mode().Perm()&0o100 == 0 {
			t.Errorf("exec bit lost: %v", fi.Mode())
		}
	}
}

func TestExtractStripRoot(t *testing.T) {
	id, _ := age.GenerateHybridIdentity()
	root := makeTree(t)
	want := treeOf(t, root)
	for _, f := range []Format{FormatTar, FormatZip} {
		out := filepath.Join(t.TempDir(), "c.age")
		if _, _, err := EncryptDir(context.Background(), root, out, []age.Recipient{id.Recipient()}, Options{Format: f}, crypt.FileOptions{}); err != nil {
			t.Fatal(err)
		}
		dest := t.TempDir()
		rep, _, err := DecryptAndExtract(context.Background(), out, dest, "", []age.Identity{id}, crypt.DecryptOptions{}, ExtractOptions{StripRoot: true})
		if err != nil {
			t.Fatal(err)
		}
		equalTrees(t, want, treeOf(t, rep.Dir))
		if es, _ := os.ReadDir(dest); len(es) != 1 {
			t.Fatalf("%v: staging left over: %v", f, es)
		}
	}
	// Two top-level entries are kept as they are.
	b := buildTar(t, []tarEntry{{h: tar.Header{Name: "one.txt", Typeflag: tar.TypeReg}, body: "1"}, {h: tar.Header{Name: "two.txt", Typeflag: tar.TypeReg}, body: "2"}})
	dest := t.TempDir()
	rep, err := ExtractTar(context.Background(), bytes.NewReader(b), dest, "x", ExtractOptions{StripRoot: true})
	if err != nil || rep.Files != 2 {
		t.Fatalf("%+v %v", rep, err)
	}
}
