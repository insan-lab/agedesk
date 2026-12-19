package app

import (
	"io"
	"os"
	"testing"
)

// F-02: the logger handed to Wails must not write a secret anywhere.
func TestQuietLoggerWritesNothing(t *testing.T) {
	r, w, _ := os.Pipe()
	so, se := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	l := QuietLogger{}
	for _, f := range []func(string){l.Print, l.Trace, l.Debug, l.Info, l.Warning, l.Error, l.Fatal} {
		f(`{"name":"app.VaultService.Unlock","args":["hunter2"]}`)
	}
	os.Stdout, os.Stderr = so, se
	w.Close()
	if b, _ := io.ReadAll(r); len(b) != 0 {
		t.Fatalf("logger wrote %q", b)
	}
}
