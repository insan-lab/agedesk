package pack

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
)

// The CLI idiom `age -d x.tar.age | tar x` must work on our archives.
func TestTarCLIInterop(t *testing.T) {
	ageBin, err := exec.LookPath("age")
	if err != nil {
		t.Skip("age CLI not on PATH")
	}
	tarBin, err := exec.LookPath("tar")
	if err != nil {
		t.Skip("tar not on PATH")
	}
	id, _ := age.GenerateHybridIdentity()
	dir := t.TempDir()
	key := filepath.Join(dir, "key.txt")
	os.WriteFile(key, []byte(id.String()+"\n"), 0o600)
	root := makeTree(t)
	out, _, err := EncryptDir(context.Background(), root, filepath.Join(dir, "c.tar.age"), []age.Recipient{id.Recipient()}, Options{}, crypt.FileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	plainTar := filepath.Join(dir, "c.tar")
	if b, err := exec.Command(ageBin, "-d", "-i", key, "-o", plainTar, out).CombinedOutput(); err != nil {
		t.Fatalf("age -d: %v %s", err, b)
	}
	b, err := exec.Command(tarBin, "-tf", plainTar).CombinedOutput()
	if err != nil {
		t.Fatalf("tar -t: %v %s", err, b)
	}
	if !strings.Contains(string(b), "contracts/sub/deeper/c.bin") {
		t.Fatalf("tar listing: %s", b)
	}
}

// TestLargeFolderStreaming packs a folder with a 1 GiB file into an encrypted
// tar and extracts it again, checking bounded heap usage. AGEDESK_LARGE=1.
func TestLargeFolderStreaming(t *testing.T) {
	if os.Getenv("AGEDESK_LARGE") != "1" {
		t.Skip("set AGEDESK_LARGE=1 to run the 1 GiB folder test")
	}
	root := filepath.Join(t.TempDir(), "big")
	os.Mkdir(root, 0o755)
	f, _ := os.Create(filepath.Join(root, "blob"))
	if err := f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	f.Close()
	id, _ := age.GenerateHybridIdentity()
	var maxHeap uint64
	sample := func(_, _ int64) {
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		maxHeap = max(maxHeap, ms.HeapInuse)
	}
	out, _, err := EncryptDir(context.Background(), root, filepath.Join(t.TempDir(), "big.tar.age"), []age.Recipient{id.Recipient()}, Options{Progress: sample}, crypt.FileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	rep, _, err := DecryptAndExtract(context.Background(), out, dest, "", []age.Identity{id}, crypt.DecryptOptions{}, ExtractOptions{Progress: sample})
	if err != nil || rep.Bytes != 1<<30 {
		t.Fatal(err, rep)
	}
	t.Logf("max HeapInuse: %.1f MiB", float64(maxHeap)/(1<<20))
	if maxHeap > 64<<20 {
		t.Fatalf("heap grew to %d bytes", maxHeap)
	}
}
