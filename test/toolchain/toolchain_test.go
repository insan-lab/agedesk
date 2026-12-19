package toolchain

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// F-01: go.mod must pin a patched toolchain (14 reachable stdlib CVEs in 1.26.0, fixed in 1.26.12).
func TestToolchainPatched(t *testing.T) {
	b, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^toolchain go1\.26\.(\d+)\r?$`).FindSubmatch(b)
	if m == nil {
		t.Fatal("go.mod has no `toolchain go1.26.N` line")
	}
	if n, _ := strconv.Atoi(string(m[1])); n < 12 {
		t.Fatalf("toolchain go1.26.%d is older than go1.26.12", n)
	}
}
