// Package testutil holds helpers shared by the cross-package tests in test/:
// locating the official age CLI, running it, and generating key fixtures.
package testutil

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// NeedCLI returns the absolute paths of the named binaries or skips the test
// if any is missing from PATH.
func NeedCLI(t testing.TB, names ...string) map[string]string {
	t.Helper()
	out := make(map[string]string, len(names))
	for _, n := range names {
		p, err := exec.LookPath(n)
		if err != nil {
			t.Skipf("%s not on PATH", n)
		}
		out[n] = p
	}
	return out
}

// Result is the outcome of a CLI run.
type Result struct {
	Stdout, Stderr []byte
	Err            error
}

// Run executes name with args. env entries are appended to os.Environ();
// stdin may be nil. AGE_PQC_WARNINGS is silenced so that classic-key warnings
// don't clutter logs.
func Run(t testing.TB, env []string, stdin []byte, name string, args ...string) Result {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "AGE_PQC_WARNINGS=SILENCE_I_KNOW_ITS_NOT_SAFE")
	cmd.Env = append(cmd.Env, env...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	return Result{Stdout: so.Bytes(), Stderr: se.Bytes(), Err: err}
}

// MustRun is Run that fails the test on a non-zero exit.
func MustRun(t testing.TB, env []string, stdin []byte, name string, args ...string) []byte {
	t.Helper()
	r := Run(t, env, stdin, name, args...)
	if r.Err != nil {
		t.Fatalf("%s %s: %v\n%s", filepath.Base(name), strings.Join(args, " "), r.Err, r.Stderr)
	}
	return r.Stdout
}

// WriteFile writes data to dir/name (0600) and returns the path.
func WriteFile(t testing.TB, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// ReadFile reads path or fails the test.
func ReadFile(t testing.TB, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// SSHKey is a generated unencrypted SSH key pair.
type SSHKey struct {
	PEM []byte // OpenSSH private key
	Pub string // authorized_keys line with comment
}

// SSHEd25519 generates an ssh-ed25519 key pair.
func SSHEd25519(t testing.TB, comment string) SSHKey {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return marshalSSH(t, priv, pub, comment)
}

// SSHRSA generates an ssh-rsa key pair of the given size.
func SSHRSA(t testing.TB, bits int, comment string) SSHKey {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return marshalSSH(t, priv, &priv.PublicKey, comment)
}

func marshalSSH(t testing.TB, priv, pub any, comment string) SSHKey {
	t.Helper()
	blk, err := ssh.MarshalPrivateKey(priv, comment)
	if err != nil {
		t.Fatal(err)
	}
	spk, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(spk))) + " " + comment
	return SSHKey{PEM: pem.EncodeToMemory(blk), Pub: line}
}

// Payload returns deterministic test plaintext of n bytes (not all zero, so
// chunk boundaries are exercised with real data).
func Payload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + i>>8)
	}
	return b
}

// NeedOptional returns the path of an optional binary, or "" if missing.
func NeedOptional(name string) string {
	p, _ := exec.LookPath(name)
	return p
}
