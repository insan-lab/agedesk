package crypt

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"filippo.io/age"
)

// patternReader yields n deterministic, non-constant bytes.
type patternReader struct{ n, off int64 }

func (p *patternReader) Read(b []byte) (int, error) {
	if p.off >= p.n {
		return 0, io.EOF
	}
	if int64(len(b)) > p.n-p.off {
		b = b[:p.n-p.off]
	}
	for i := range b {
		x := p.off + int64(i)
		b[i] = byte(x ^ x>>8 ^ x>>16)
	}
	p.off += int64(len(b))
	return len(b), nil
}

// TestLargeFileStreaming streams 1 GiB through encryption to disk and back,
// checking that heap usage stays bounded. Gated by AGEDESK_LARGE=1.
func TestLargeFileStreaming(t *testing.T) {
	if os.Getenv("AGEDESK_LARGE") != "1" {
		t.Skip("set AGEDESK_LARGE=1 to run the 1 GiB streaming test")
	}
	const size = 1 << 30
	const heapLimit = 64 << 20
	pq := pqID(t)
	out := filepath.Join(t.TempDir(), "large.age")

	var maxHeap uint64
	sample := func(_, _ int64) {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		maxHeap = max(maxHeap, ms.HeapInuse)
	}

	h1 := sha256.New()
	err := EncryptToFile(context.Background(), out, []age.Recipient{pq.Recipient()},
		FileOptions{Options: Options{Total: size, Progress: sample}},
		func(w io.Writer) error {
			_, err := io.Copy(w, io.TeeReader(&patternReader{n: size}, h1))
			return err
		})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h2 := sha256.New()
	res, err := Decrypt(context.Background(), h2, f, []age.Identity{pq}, DecryptOptions{Progress: sample})
	if err != nil {
		t.Fatal(err)
	}
	if res.Written != size || string(h1.Sum(nil)) != string(h2.Sum(nil)) {
		t.Fatalf("round trip mismatch: %d bytes", res.Written)
	}
	t.Logf("max HeapInuse during 1 GiB round trip: %.1f MiB", float64(maxHeap)/(1<<20))
	if maxHeap > heapLimit {
		t.Fatalf("heap grew to %d bytes (limit %d)", maxHeap, heapLimit)
	}
}
