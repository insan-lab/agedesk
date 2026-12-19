package cli

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"
)

func isTerminal(f *os.File) bool { return term.IsTerminal(int(f.Fd())) }

var errNoTTY = errors.New("a passphrase is needed but there is no terminal to ask on (passphrases are never read from arguments, stdin or the environment)")

// ttySecret prompts on the controlling terminal only (/dev/tty, CONIN$) and
// reads without echo.
func ttySecret(prompt string) ([]byte, error) {
	in, out, err := openTTY()
	if err != nil {
		return nil, errNoTTY
	}
	defer in.Close()
	defer out.Close()
	fmt.Fprint(out, prompt)
	b, err := term.ReadPassword(int(in.Fd()))
	fmt.Fprintln(out)
	return b, err
}
