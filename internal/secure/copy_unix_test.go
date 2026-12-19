//go:build !windows

package secure

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyExclusiveNeverClobbers(t *testing.T) {
	d := t.TempDir()
	tmp, dst := filepath.Join(d, "tmp"), filepath.Join(d, "dst")
	os.WriteFile(tmp, []byte("new"), 0o600)
	os.WriteFile(dst, []byte("old"), 0o600)
	if err := copyExclusive(tmp, dst); !errors.Is(err, ErrExists) {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "old" {
		t.Fatal("destination was replaced")
	}
	os.Remove(dst)
	if err := copyExclusive(tmp, dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "new" {
		t.Fatal("not copied")
	}
	if _, err := os.Stat(tmp); err == nil {
		t.Fatal("tmp left behind")
	}
}
