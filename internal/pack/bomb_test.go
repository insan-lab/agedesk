package pack

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
)

type zeros struct{ n int64 }

func (z *zeros) Read(p []byte) (int, error) {
	if z.n <= 0 {
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > z.n {
		n = z.n
	}
	clear(p[:n])
	z.n -= n
	return int(n), nil
}

// F-05: a small zip that unpacks to far more than its size is refused before any file is written.
func TestExtractZipRefusesCompressionBomb(t *testing.T) {
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("zeros")
	io.Copy(w, &zeros{n: 256 << 20}) // ~250 KiB compressed, ratio ~1000:1
	zw.Close()
	dest := t.TempDir()
	_, err := ExtractZip(context.Background(), bytes.NewReader(zb.Bytes()), int64(zb.Len()), dest, "z", ExtractOptions{})
	if !errors.Is(err, ErrCompressionBomb) {
		t.Fatalf("want ErrCompressionBomb, got %v", err)
	}
	if es, _ := os.ReadDir(dest); len(es) != 0 {
		t.Fatalf("left %d entries behind", len(es))
	}
	// An explicit opt-out still works.
	if _, err := ExtractZip(context.Background(), bytes.NewReader(zb.Bytes()), int64(zb.Len()), dest, "z", ExtractOptions{MaxRatio: -1}); err != nil {
		t.Fatal(err)
	}
}
