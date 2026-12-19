//go:build linux

package testutil

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// PTYSupported reports whether RunPTY can be used on this OS.
const PTYSupported = true

func openPTY() (master, slave *os.File, err error) {
	m, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	fd := int(m.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		m.Close()
		return nil, nil, err
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		m.Close()
		return nil, nil, err
	}
	s, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		m.Close()
		return nil, nil, err
	}
	return m, s, nil
}

// RunPTY runs name with a fresh pseudo-terminal as its controlling terminal
// (stdin and /dev/tty), so the age CLI prompts for passphrases there. Every
// time the terminal output contains another "passphrase" prompt, answer+"\n"
// is typed. Stdout and stderr are captured separately (not the terminal).
func RunPTY(t testing.TB, answer string, name string, args ...string) Result {
	t.Helper()
	master, slave, err := openPTY()
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	defer master.Close()
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "AGE_PQC_WARNINGS=SILENCE_I_KNOW_ITS_NOT_SAFE")
	var so, se bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, &so, &se
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatal(err)
	}
	slave.Close()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		var screen strings.Builder
		answered := 0
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			screen.Write(buf[:n])
			for strings.Count(strings.ToLower(screen.String()), "passphrase") > answered {
				answered++
				io.WriteString(master, answer+"\n")
			}
			if err != nil {
				return // EIO once the child closed the terminal
			}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(2 * time.Minute):
		cmd.Process.Kill()
		err = <-done
		t.Errorf("%s timed out", name)
	}
	master.Close()
	wg.Wait()
	return Result{Stdout: so.Bytes(), Stderr: se.Bytes(), Err: err}
}
