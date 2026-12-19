// Package large_test streams a very large file (default 10 GiB) through
// AgeDesk's file encryption and decryption and checks that memory stays
// bounded, progress is monotonic and cancellation removes partial output.
//
// Gated: runs only with AGEDESK_LARGE=1. Optional settings:
//
//	AGEDESK_LARGE_SIZE  plaintext size, e.g. 2GiB, 512MiB or bytes (default 10GiB)
//	AGEDESK_LARGE_DIR   working folder (default: the test temp dir; avoid tmpfs)
//
// The source is a sparse all-zero file created on the fly, so only the
// ciphertext needs disk space (size + ~0.03 %). The decrypted plaintext is
// hashed, not written, except in the cancellation test.
package large_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/keys"
)

const (
	defaultSize = 10 << 30
	// heapLimit bounds Go heap in use during streaming.
	heapLimit = 64 << 20
	// rssLimit bounds the process peak RSS (VmHWM, Linux). The test binary
	// itself starts around 10–20 MiB.
	rssLimit = 256 << 20
)

func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	mult := int64(1)
	for _, u := range []struct {
		suf string
		m   int64
	}{{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}, {"G", 1 << 30}, {"M", 1 << 20}} {
		if strings.HasSuffix(s, u.suf) {
			s, mult = strings.TrimSuffix(s, u.suf), u.m
			break
		}
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("bad AGEDESK_LARGE_SIZE %q", s)
	}
	return n * mult, nil
}

func TestParseSize(t *testing.T) {
	for in, want := range map[string]int64{"2GiB": 2 << 30, "512MiB": 512 << 20, "1000": 1000, "3G": 3 << 30} {
		if got, err := parseSize(in); err != nil || got != want {
			t.Errorf("parseSize(%q) = %d, %v", in, got, err)
		}
	}
	if _, err := parseSize("lots"); err == nil {
		t.Error("parseSize accepted garbage")
	}
}

// memWatch tracks peak HeapInuse (sampled from progress callbacks and a
// ticker) and peak VmRSS.
type memWatch struct {
	maxHeap atomic.Uint64
	maxRSS  atomic.Uint64
	stop    chan struct{}
	wg      sync.WaitGroup
}

func newMemWatch() *memWatch {
	resetPeakRSS()
	m := &memWatch{stop: make(chan struct{})}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		tk := time.NewTicker(200 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-m.stop:
				return
			case <-tk.C:
				m.sample()
			}
		}
	}()
	return m
}

func (m *memWatch) sample() {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	for {
		old := m.maxHeap.Load()
		if ms.HeapInuse <= old || m.maxHeap.CompareAndSwap(old, ms.HeapInuse) {
			break
		}
	}
	if rss := procStatus("VmRSS"); rss > 0 {
		for {
			old := m.maxRSS.Load()
			if rss <= old || m.maxRSS.CompareAndSwap(old, rss) {
				break
			}
		}
	}
}

func (m *memWatch) done() { close(m.stop); m.wg.Wait(); m.sample() }

// procStatus returns a /proc/self/status field in bytes (0 if unavailable).
func procStatus(field string) uint64 {
	f, err := os.Open("/proc/self/status")
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if ok && k == field {
			n, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
			return n << 10
		}
	}
	return 0
}

// resetPeakRSS resets VmHWM (Linux ≥ 4.0) so it reflects only this test.
func resetPeakRSS() { _ = os.WriteFile("/proc/self/clear_refs", []byte("5"), 0) }

// progressLog records ProgressFunc calls and checks they are monotonic.
type progressLog struct {
	mu     sync.Mutex
	calls  int
	last   int64
	total  int64
	errs   []string
	onCall func(done, total int64)
	mem    *memWatch
}

func (p *progressLog) fn(done, total int64) {
	p.mu.Lock()
	if p.calls > 0 && done < p.last {
		p.errs = append(p.errs, fmt.Sprintf("progress went backwards: %d after %d", done, p.last))
	}
	if p.calls > 0 && total != p.total {
		p.errs = append(p.errs, fmt.Sprintf("total changed: %d → %d", p.total, total))
	}
	if total > 0 && done > total {
		p.errs = append(p.errs, fmt.Sprintf("done %d > total %d", done, total))
	}
	p.calls++
	p.last, p.total = done, total
	cb := p.onCall
	p.mu.Unlock()
	if p.mem != nil {
		p.mem.sample()
	}
	if cb != nil {
		cb(done, total)
	}
}

func (p *progressLog) check(t *testing.T, wantFinal int64) {
	t.Helper()
	for _, e := range p.errs {
		t.Error(e)
	}
	if wantFinal >= 0 && p.last != wantFinal {
		t.Errorf("final progress %d, want %d", p.last, wantFinal)
	}
	if p.calls < 2 {
		t.Errorf("only %d progress calls", p.calls)
	}
}

func setup(t *testing.T) (size int64, dir string) {
	t.Helper()
	if os.Getenv("AGEDESK_LARGE") != "1" {
		t.Skip("set AGEDESK_LARGE=1 (and optionally AGEDESK_LARGE_SIZE, AGEDESK_LARGE_DIR) to run")
	}
	size = defaultSize
	if s := os.Getenv("AGEDESK_LARGE_SIZE"); s != "" {
		var err error
		if size, err = parseSize(s); err != nil {
			t.Fatal(err)
		}
	}
	if base := os.Getenv("AGEDESK_LARGE_DIR"); base != "" {
		if err := os.MkdirAll(base, 0o700); err != nil {
			t.Fatal(err)
		}
		d, err := os.MkdirTemp(base, "agedesk-large-*")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(d) })
		dir = d
	} else {
		dir = t.TempDir()
	}
	if free, ok := freeSpace(dir); ok && free < uint64(size+size/50+(256<<20)) {
		t.Skipf("not enough free space in %s: %d MiB free, need ~%d MiB (set AGEDESK_LARGE_DIR)", dir, free>>20, size>>20)
	}
	return size, dir
}

func sparseFile(t *testing.T, path string, size int64) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// zeroHash is SHA-256 of n zero bytes.
func zeroHash(n int64) []byte {
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for n > 0 {
		k := min(n, int64(len(buf)))
		h.Write(buf[:k])
		n -= k
	}
	return h.Sum(nil)
}

func TestLargeFile(t *testing.T) {
	size, dir := setup(t)
	k, err := keys.GeneratePQ("large")
	if err != nil {
		t.Fatal(err)
	}
	id, err := k.Identity(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	rcpt, err := k.Recipient(nil)
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "source.bin")
	sparseFile(t, src, size)
	wantHash := make(chan []byte, 1)
	go func() { wantHash <- zeroHash(size) }()

	// Encrypt.
	mem := newMemWatch()
	encProg := &progressLog{mem: mem}
	enc := filepath.Join(dir, "source.bin.age")
	start := time.Now()
	if _, err := crypt.EncryptFile(context.Background(), src, enc, []age.Recipient{rcpt},
		crypt.FileOptions{Options: crypt.Options{Progress: encProg.fn}}); err != nil {
		t.Fatal(err)
	}
	encDur := time.Since(start)
	mem.done()
	encProg.check(t, size)
	if encProg.total != size {
		t.Errorf("encrypt total %d, want %d", encProg.total, size)
	}
	fi, err := os.Stat(enc)
	if err != nil {
		t.Fatal(err)
	}
	report(t, "encrypt", size, encDur, mem, encProg.calls)
	checkMem(t, mem)

	// Decrypt (streamed into a hash).
	mem = newMemWatch()
	decProg := &progressLog{mem: mem}
	f, err := os.Open(enc)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	start = time.Now()
	res, err := crypt.Decrypt(context.Background(), h, f, []age.Identity{id},
		crypt.DecryptOptions{Total: fi.Size(), Progress: decProg.fn})
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	decDur := time.Since(start)
	mem.done()
	decProg.check(t, fi.Size())
	if res.Written != size {
		t.Errorf("decrypted %d bytes, want %d", res.Written, size)
	}
	if !bytes.Equal(h.Sum(nil), <-wantHash) {
		t.Error("plaintext hash mismatch")
	}
	report(t, "decrypt", size, decDur, mem, decProg.calls)
	checkMem(t, mem)

	// Cancel a decryption to a file half-way: the partial plaintext must be
	// removed and the error must classify as canceled.
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelProg := &progressLog{onCall: func(done, total int64) {
		if done > total/2 {
			cancel()
		}
	}}
	_, _, err = crypt.DecryptFile(ctx, enc, filepath.Join(outDir, "source.bin"), []age.Identity{id},
		crypt.DecryptFileOptions{DecryptOptions: crypt.DecryptOptions{Progress: cancelProg.fn}})
	if crypt.Classify(err) != crypt.KindCanceled {
		t.Fatalf("cancelled decrypt: %v (kind %s)", err, crypt.Classify(err))
	}
	cancelProg.check(t, -1)
	assertEmpty(t, outDir)
	t.Logf("decrypt cancelled at %.0f%%; partial output removed", 100*float64(cancelProg.last)/float64(cancelProg.total))

	// Same for encryption.
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	cancelEnc := &progressLog{onCall: func(done, total int64) {
		if done > total/2 {
			cancel2()
		}
	}}
	_, err = crypt.EncryptFile(ctx2, src, filepath.Join(outDir, "again.age"), []age.Recipient{rcpt},
		crypt.FileOptions{Options: crypt.Options{Progress: cancelEnc.fn}})
	if crypt.Classify(err) != crypt.KindCanceled {
		t.Fatalf("cancelled encrypt: %v (kind %s)", err, crypt.Classify(err))
	}
	cancelEnc.check(t, -1)
	assertEmpty(t, outDir)
}

func report(t *testing.T, op string, size int64, d time.Duration, m *memWatch, calls int) {
	t.Helper()
	t.Logf("%s %.2f GiB in %v (%.0f MiB/s), peak HeapInuse %.1f MiB, peak VmRSS %.1f MiB, VmHWM %.1f MiB, %d progress calls",
		op, float64(size)/(1<<30), d.Round(time.Millisecond), float64(size)/(1<<20)/d.Seconds(),
		float64(m.maxHeap.Load())/(1<<20), float64(m.maxRSS.Load())/(1<<20), float64(procStatus("VmHWM"))/(1<<20), calls)
}

func checkMem(t *testing.T, m *memWatch) {
	t.Helper()
	if h := m.maxHeap.Load(); h > heapLimit {
		t.Errorf("peak HeapInuse %d MiB > %d MiB", h>>20, heapLimit>>20)
	}
	if hwm := procStatus("VmHWM"); hwm > rssLimit {
		t.Errorf("peak RSS (VmHWM) %d MiB > %d MiB", hwm>>20, rssLimit>>20)
	}
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		t.Errorf("left behind: %s", e.Name())
	}
}
