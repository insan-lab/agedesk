package app

import "testing"

// F-05: the unpack cap is finite and never above the 64 GiB default.
func TestExtractLimitBounded(t *testing.T) {
	l := extractLimit(t.TempDir())
	if l < minExtractSz || l > maxExtract {
		t.Fatalf("limit %d out of range", l)
	}
	if extractLimit("/nonexistent-dir-for-test") != maxExtract {
		t.Fatal("unknown free space should fall back to the default cap")
	}
}
