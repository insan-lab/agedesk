// Package cli is AgeDesk's command-line mode (D-058): `agedesk encrypt |
// decrypt | inspect | keygen | --help`. It reuses internal/crypt, keys,
// recipients, vault and inspect, starts no GUI, and never takes a passphrase
// as an argument or from stdin/env: passphrases are read from the terminal.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// Exit codes (documented in docs/CLI.md).
const (
	ExitOK          = 0
	ExitFailure     = 1   // anything else (I/O, plugin, unknown)
	ExitUsage       = 2   // bad flags or arguments
	ExitNoKey       = 3   // no matching key, wrong or missing passphrase
	ExitBadFile     = 4   // not an age file, damaged, truncated, unsupported
	ExitOutput      = 5   // output exists / would overwrite the input
	ExitVault       = 6   // vault missing, locked, or wrong vault passphrase
	ExitInterrupted = 130 // Ctrl-C
)

// SubCommands are the first arguments that select CLI mode.
var SubCommands = map[string]bool{"encrypt": true, "decrypt": true, "inspect": true, "keygen": true, "help": true}

// IsCLI reports whether args (after the program name) ask for CLI mode.
func IsCLI(args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "--help", "-h", "--version":
		return true
	}
	return SubCommands[args[0]]
}

// IO is the process environment, replaceable in tests.
type IO struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	// StdoutTTY: stdout is a terminal (binary output is refused there).
	StdoutTTY bool
	// Secret reads a secret from the terminal without echo. nil → /dev/tty.
	Secret func(prompt string) ([]byte, error)
	// Version is printed by --version.
	Version string
	// Ctx is cancelled by Ctrl-C; nil → a signal-aware context.
	Ctx context.Context
}

// Stdio returns the IO of the real process.
func Stdio(version string) IO {
	return IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, StdoutTTY: isTerminal(os.Stdout), Version: version}
}

const usage = `AgeDesk command-line mode

Usage:
  agedesk encrypt [-r KEY]... [-R FILE]... [-i IDFILE]... [--vault] [-p] [-a] [-o OUT] [--force] [INPUT]
  agedesk decrypt [-i IDFILE]... [--vault] [-o OUT] [--force] [INPUT]
  agedesk inspect [--json] [INPUT]
  agedesk keygen  [--pq=false] [-o FILE] [--force]      agedesk keygen -y IDFILE

Without INPUT (or with "-") input is read from stdin; without -o output goes to
stdout. Passphrases (-p, passphrase files, SSH keys, --vault) are asked on the
terminal only. Folders are not packed here: use the app, or tar first.

Options:
  -r KEY       encrypt to this public key (age1…, age1pq1…, ssh-…); repeatable
  -R FILE      encrypt to the keys listed in a recipients file; repeatable
  -i IDFILE    identity file (keys.txt, SSH private key, or passphrase-protected
               identity file); with encrypt its public key is used
  --vault      encrypt: also to the public keys of my vault; decrypt: use the
               keys of the vault (asks the vault passphrase)
  --vault-dir DIR  vault folder (default: the app's data folder, or $AGEDESK_DATA_DIR)
  -p           encrypt with a passphrase (asked twice)
  -a           ASCII-armored output
  -o OUT       write to OUT atomically; never replaces a file unless --force
  --json       inspect: age-inspect compatible JSON
  -h, --help   this text        --version   print the version

Exit codes: 0 ok · 1 failure · 2 usage · 3 no matching key / wrong passphrase
 · 4 not an age file or damaged · 5 output exists · 6 vault missing/locked/wrong
 passphrase · 130 interrupted. Details: docs/CLI.md
`

// Run executes the CLI with args (after the program name) and returns the
// process exit code.
func Run(args []string, e IO) (code int) {
	defer func() { // F-10: Go's panic exit status is 2 = "usage error"; a crash is 1, with no stack trace or values
		if recover() != nil {
			fmt.Fprintln(e.Stderr, "agedesk: internal error")
			code = ExitFailure
		}
	}()
	if e.Ctx == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP) // F-03: a killed run must abort and clean up too
		defer stop()
		e.Ctx = ctx
	}
	if e.Secret == nil {
		e.Secret = ttySecret
	}
	if d := vaultDir(""); d != "" {
		secure.SetJournal(filepath.Join(d, "pending-tmp.json"))
		secure.Sweep()
	}
	if len(args) == 0 {
		fmt.Fprint(e.Stderr, usage)
		return ExitUsage
	}
	cmd, rest := args[0], args[1:]
	var err error
	switch cmd {
	case "--help", "-h", "help":
		fmt.Fprint(e.Stdout, usage)
		return ExitOK
	case "--version":
		fmt.Fprintln(e.Stdout, "agedesk", e.Version)
		return ExitOK
	case "encrypt":
		err = runEncrypt(rest, e)
	case "decrypt":
		err = runDecrypt(rest, e)
	case "inspect":
		err = runInspect(rest, e)
	case "keygen":
		err = runKeygen(rest, e)
	default:
		fmt.Fprintf(e.Stderr, "agedesk: unknown command %q (try --help)\n", cmd)
		return ExitUsage
	}
	return report(err, e)
}

// usageError is a bad command line.
type usageError struct{ msg string }

func (u usageError) Error() string { return u.msg }

// vaultError is a vault problem with its own message.
type vaultError struct{ msg string }

func (v vaultError) Error() string { return v.msg }

func usagef(format string, a ...any) error { return usageError{fmt.Sprintf(format, a...)} }

// hints are the next steps for the common error kinds.
var hints = map[crypt.Kind]string{
	crypt.KindNoMatch:            "none of your keys opens this file; check you used the right key (-i or --vault)",
	crypt.KindWrongPassphrase:    "wrong passphrase",
	crypt.KindPassphraseRequired: "this file needs a passphrase",
	crypt.KindNotPassphraseFile:  "this file is encrypted to keys, not a passphrase",
	crypt.KindNoIdentities:       "no keys given: use -i FILE or --vault",
	crypt.KindNotAgeFile:         "this is not an age-encrypted file",
	crypt.KindMixedPQClassic:     "post-quantum and classic keys can't be mixed in one file; encrypt twice",
	crypt.KindPassphraseNotAlone: "a passphrase can't be combined with keys",
	crypt.KindNoRecipients:       "no recipients: use -r, -R, -i, --vault or -p",
	crypt.KindExists:             "the output already exists (use --force to replace it)",
	crypt.KindNeedsPlugin:        "plugin keys are not supported in command-line mode; use the app",
	crypt.KindCorrupted:          "the file is damaged or was changed; ask for a new copy",
	crypt.KindTruncated:          "the file is incomplete; ask for a new copy",
	crypt.KindTamperedHeader:     "the file's header was changed; don't trust it",
}

func exitFor(k crypt.Kind) int {
	switch k {
	case crypt.KindCanceled:
		return ExitInterrupted
	case crypt.KindNoMatch, crypt.KindWrongPassphrase, crypt.KindPassphraseRequired, crypt.KindNotPassphraseFile, crypt.KindNoIdentities:
		return ExitNoKey
	case crypt.KindNotAgeFile, crypt.KindCorrupted, crypt.KindTruncated, crypt.KindTamperedHeader, crypt.KindMalformedHeader,
		crypt.KindHeaderTooLarge, crypt.KindInvalidArmor, crypt.KindPowerShellMangled, crypt.KindUnsupportedVersion, crypt.KindWorkFactorTooHigh:
		return ExitBadFile
	case crypt.KindExists, crypt.KindSameFile:
		return ExitOutput
	case crypt.KindMixedPQClassic, crypt.KindPassphraseNotAlone, crypt.KindNoRecipients, crypt.KindTooManyRecipients,
		crypt.KindInvalidWorkFactor, crypt.KindEmptyPassphrase:
		return ExitUsage
	}
	return ExitFailure
}

func report(err error, e IO) int {
	if err == nil {
		return ExitOK
	}
	var ue usageError
	var ve vaultError
	switch {
	case errors.As(err, &ue):
		fmt.Fprintf(e.Stderr, "agedesk: %s (try --help)\n", ue.msg)
		return ExitUsage
	case errors.As(err, &ve):
		fmt.Fprintf(e.Stderr, "agedesk: %s\n", ve.msg)
		return ExitVault
	}
	info := crypt.Describe(err)
	msg := info.Technical
	if h, ok := hints[info.Kind]; ok {
		msg = h
		if info.Kind != crypt.KindWrongPassphrase && info.Kind != crypt.KindNoMatch {
			msg += " (" + strings.TrimSpace(info.Technical) + ")"
		}
	}
	if info.Kind == crypt.KindCanceled {
		msg = "interrupted"
	}
	fmt.Fprintf(e.Stderr, "agedesk: %s\n", msg)
	return exitFor(info.Kind)
}
