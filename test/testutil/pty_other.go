//go:build !linux

package testutil

import "testing"

// PTYSupported reports whether RunPTY can be used on this OS.
const PTYSupported = false

// RunPTY is only implemented on Linux; elsewhere it skips the test.
func RunPTY(t testing.TB, answer string, name string, args ...string) Result {
	t.Helper()
	t.Skip("pty-driven CLI tests run on Linux only")
	return Result{}
}
