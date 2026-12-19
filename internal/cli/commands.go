package cli

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/inspect"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

// multi is a repeatable string flag.
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }

func newFlags(name string, e IO) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard) // usage errors are reported by report()
	return fs
}

// parse parses flags and returns the single optional positional argument.
// Flags may follow the input ("encrypt file -r KEY").
func parse(fs *flag.FlagSet, args []string) (string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return "", usagef("unexpected -h")
			}
			return "", usagef("%v", err)
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
	if len(pos) > 1 {
		return "", usagef("one input at a time (got %d)", len(pos))
	}
	if len(pos) == 0 || pos[0] == "-" {
		return "", nil
	}
	return pos[0], nil
}

func secret(e IO, prompt string) (string, error) {
	b, err := e.Secret(prompt)
	if err != nil {
		return "", err
	}
	defer secure.Zero(b)
	return string(b), nil
}

// ---- encrypt ----

func runEncrypt(args []string, e IO) error {
	fs := newFlags("encrypt", e)
	var rs, rfiles, ids multi
	fs.Var(&rs, "r", "")
	fs.Var(&rfiles, "R", "")
	fs.Var(&ids, "i", "")
	pass := fs.Bool("p", false, "")
	armorOut := fs.Bool("a", false, "")
	out := fs.String("o", "", "")
	force := fs.Bool("force", false, "")
	useVault := fs.Bool("vault", false, "")
	vdir := fs.String("vault-dir", "", "")
	in, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *pass && (len(rs)+len(rfiles)+len(ids) > 0 || *useVault) {
		return &crypt.MixError{Err: crypt.ErrPassphraseNotAlone}
	}
	var recips []age.Recipient
	add := func(r *recipients.Recipient) error {
		if r.Kind == recipients.KindPlugin {
			return usagef("plugin keys (age-plugin-%s) are not supported in command-line mode; use the app", r.Plugin)
		}
		ar, err := r.AgeRecipient(nil)
		if err != nil {
			return err
		}
		recips = append(recips, ar)
		return nil
	}
	for _, s := range rs {
		r, err := recipients.ParseLenient(s)
		if err != nil {
			return usagef("-r: %v", err)
		}
		if err := add(r); err != nil {
			return err
		}
	}
	for _, f := range rfiles {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		res, err := recipients.ParseFile(data)
		if err != nil {
			return fmt.Errorf("-R %s: %w", f, err)
		}
		for _, sk := range res.Skipped {
			fmt.Fprintf(e.Stderr, "agedesk: %s line %d skipped: %v\n", f, sk.Line, sk.Reason)
		}
		for _, r := range res.Recipients() {
			if err := add(r); err != nil {
				return err
			}
		}
	}
	for _, f := range ids {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		ks, err := importKeys(data, e)
		if err != nil {
			return fmt.Errorf("-i %s: %w", f, err)
		}
		for _, k := range ks {
			ar, err := k.Recipient(nil)
			if err != nil {
				return err
			}
			recips = append(recips, ar)
		}
	}
	if *useVault {
		// Public keys only: works while the vault is locked, no passphrase.
		v := vault.Open(vaultDir(*vdir))
		if !v.Exists() {
			return vaultError{"no AgeDesk vault found (set one up in the app first, or use --vault-dir)"}
		}
		mine, err := v.MyRecipients()
		if err != nil {
			return vaultError{err.Error()}
		}
		for _, r := range mine {
			if err := add(r); err != nil {
				return err
			}
		}
	}
	opts := crypt.Options{Armor: *armorOut}
	if *pass {
		p1, err := secret(e, "Enter passphrase: ")
		if err != nil {
			return err
		}
		p2, err := secret(e, "Confirm passphrase: ")
		if err != nil {
			return err
		}
		if p1 != p2 {
			return usagef("the passphrases don't match")
		}
		opts.Passphrase = p1
	} else if len(recips) == 0 {
		return &crypt.MixError{Err: crypt.ErrNoRecipients}
	}
	if *out == "" && e.StdoutTTY && !*armorOut {
		return usagef("refusing to write binary to a terminal: use -a or -o")
	}
	if in != "" {
		if fi, err := os.Stat(in); err == nil && fi.IsDir() {
			return usagef("%q is a folder; pack it first (tar) or use the app", in)
		}
	}
	switch {
	case *out != "" && in != "":
		_, err = crypt.EncryptFile(e.Ctx, in, *out, recips, crypt.FileOptions{Options: opts, Overwrite: *force})
	case *out != "":
		err = crypt.EncryptToFile(e.Ctx, *out, recips, crypt.FileOptions{Options: opts, Overwrite: *force}, func(w io.Writer) error {
			_, err := io.Copy(w, e.Stdin)
			return err
		})
	default:
		var src io.Reader = e.Stdin
		if in != "" {
			f, oerr := os.Open(in)
			if oerr != nil {
				return oerr
			}
			defer f.Close()
			src = f
		}
		_, err = crypt.Encrypt(e.Ctx, e.Stdout, src, recips, opts)
	}
	return err
}

// importKeys reads an identity file like the app does; passphrases come from
// the terminal.
func importKeys(data []byte, e IO) ([]*keys.Key, error) {
	return keys.ParseIdentityFile(data, keys.ImportOptions{
		FilePassphrase: func() ([]byte, error) { return e.Secret("Passphrase for the identity file: ") },
		SSHPassphrase:  func() ([]byte, error) { return e.Secret("Passphrase for the SSH key: ") },
	})
}

func vaultDir(flagDir string) string {
	if flagDir != "" {
		return flagDir
	}
	if d := os.Getenv("AGEDESK_DATA_DIR"); d != "" {
		return d
	}
	d, err := vault.DefaultDir()
	if err != nil {
		return ""
	}
	return d
}

// ---- decrypt ----

func runDecrypt(args []string, e IO) error {
	fs := newFlags("decrypt", e)
	var ids multi
	fs.Var(&ids, "i", "")
	out := fs.String("o", "", "")
	force := fs.Bool("force", false, "")
	useVault := fs.Bool("vault", false, "")
	vdir := fs.String("vault-dir", "", "")
	in, err := parse(fs, args)
	if err != nil {
		return err
	}
	var src io.Reader = e.Stdin
	if in != "" {
		f, err := os.Open(in)
		if err != nil {
			return err
		}
		defer f.Close()
		src = f
	}
	hdr, replay, err := crypt.ReadHeader(src)
	if err != nil {
		return err
	}
	var identities []age.Identity
	opts := crypt.DecryptOptions{}
	if hdr.IsPassphrase() {
		if opts.Passphrase, err = secret(e, "Enter passphrase: "); err != nil {
			return err
		}
	} else {
		for _, f := range ids {
			data, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			ks, err := importKeys(data, e)
			if err != nil {
				return fmt.Errorf("-i %s: %w", f, err)
			}
			for _, k := range ks {
				id, err := k.Identity(nil, func() ([]byte, error) { return e.Secret("Passphrase for the SSH key: ") })
				if err != nil {
					return err
				}
				identities = append(identities, id)
			}
		}
		if *useVault {
			v := vault.Open(vaultDir(*vdir))
			if !v.Exists() {
				return vaultError{"no AgeDesk vault found (use --vault-dir to point at one)"}
			}
			p, err := e.Secret("Vault passphrase: ")
			if err != nil {
				return err
			}
			err = v.Unlock(p)
			secure.Zero(p)
			if err != nil {
				return vaultError{err.Error()}
			}
			defer v.Lock()
			named, err := v.Identities(nil, func(vault.KeyInfo) func() ([]byte, error) {
				return func() ([]byte, error) { return e.Secret("Passphrase for the SSH key: ") }
			})
			if err != nil {
				return vaultError{err.Error()}
			}
			for _, n := range named {
				if n.Key.Type == keys.TypePlugin {
					continue // plugins need the app's approval flow (D-058)
				}
				identities = append(identities, n.Identity)
			}
		}
		if len(identities) == 0 {
			return crypt.ErrNoIdentities
		}
	}
	if *out != "" {
		_, err = crypt.DecryptToFile(e.Ctx, replay, *out, identities, crypt.DecryptFileOptions{DecryptOptions: opts, Overwrite: *force, Private: true})
		return err
	}
	// To stdout, like age: plaintext is streamed, so a damaged file is only
	// detected at the end (exit code 4); use -o for an all-or-nothing result.
	_, err = crypt.Decrypt(e.Ctx, e.Stdout, replay, identities, opts)
	return err
}

// ---- inspect ----

func runInspect(args []string, e IO) error {
	fs := newFlags("inspect", e)
	asJSON := fs.Bool("json", false, "")
	in, err := parse(fs, args)
	if err != nil {
		return err
	}
	var rep *inspect.Report
	if in == "" {
		rep, err = inspect.Inspect(e.Stdin, -1)
	} else {
		rep, err = inspect.InspectFile(in)
	}
	if err != nil {
		return err
	}
	if *asJSON {
		b, err := rep.CompatJSON()
		if err != nil {
			return err
		}
		_, err = e.Stdout.Write(b)
		return err
	}
	w := bufio.NewWriter(e.Stdout)
	defer w.Flush()
	fmt.Fprintf(w, "Format:        %s%s\n", rep.Version, map[bool]string{true: " (armored)", false: ""}[rep.Armor])
	fmt.Fprintf(w, "Post-quantum:  %s\n", rep.Postquantum)
	fmt.Fprintf(w, "Recipients:    %d\n", rep.Recipients)
	for _, t := range rep.Types {
		extra := ""
		if t.Algorithm != "" {
			extra = " (" + t.Algorithm + ")"
		}
		fmt.Fprintf(w, "  %s × %d%s\n", t.Type, t.Count, extra)
	}
	if rep.Passphrase {
		fmt.Fprintf(w, "Passphrase:    yes, scrypt work factor %d\n", rep.WorkFactor)
	}
	fmt.Fprintf(w, "Header:        %d bytes\n", rep.Sizes.Header)
	fmt.Fprintf(w, "Payload:       %d bytes\n", rep.Sizes.MinPayload)
	fmt.Fprintln(w, "Only the header was read; the contents are not checked.")
	return nil
}

// ---- keygen ----

func runKeygen(args []string, e IO) error {
	fs := newFlags("keygen", e)
	pq := fs.Bool("pq", true, "")
	out := fs.String("o", "", "")
	force := fs.Bool("force", false, "")
	toPub := fs.Bool("y", false, "")
	in, err := parse(fs, args)
	if err != nil {
		return err
	}
	if *toPub {
		var data []byte
		if in == "" {
			data, err = io.ReadAll(e.Stdin)
		} else {
			data, err = os.ReadFile(in)
		}
		if err != nil {
			return err
		}
		ks, err := importKeys(data, e)
		if err != nil {
			return err
		}
		for _, k := range ks {
			fmt.Fprintln(e.Stdout, k.Public)
		}
		return nil
	}
	if in != "" {
		return usagef("keygen takes no input (use -o FILE)")
	}
	var k *keys.Key
	if *pq {
		k, err = keys.GeneratePQ("")
	} else {
		k, err = keys.GenerateX25519("")
	}
	if err != nil {
		return err
	}
	defer k.Wipe()
	txt, err := keys.FormatKeysTxt([]*keys.Key{k})
	if err != nil {
		return err
	}
	defer secure.Zero(txt)
	if *out == "" {
		if e.StdoutTTY {
			fmt.Fprintln(e.Stderr, "agedesk: the secret key below is shown once; copy it somewhere safe or use -o FILE")
		}
		_, err = e.Stdout.Write(txt)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o700); err != nil {
		return err
	}
	if err := secure.WriteFileAtomic(*out, txt, true, *force); err != nil {
		return err
	}
	fmt.Fprintln(e.Stderr, "Public key:", k.Public)
	return nil
}
