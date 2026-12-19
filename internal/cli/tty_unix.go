//go:build !windows

package cli

import "os"

func openTTY() (in, out *os.File, err error) {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	g, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, g, nil
}
