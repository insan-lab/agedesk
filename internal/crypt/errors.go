package crypt

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"filippo.io/age"
	"filippo.io/age/armor"
	"filippo.io/age/plugin"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// Kind is a plain-language error category. Its String() value is a stable key
// for UI message lookup (i18n), e.g. "wrong-passphrase".
type Kind int

const (
	KindNone               Kind = iota // nil error
	KindUnknown                        // anything not recognised; show the technical text
	KindCanceled                       // user cancelled
	KindNoMatch                        // not encrypted to any of the given keys
	KindWrongPassphrase                // scrypt file, passphrase didn't match
	KindPassphraseRequired             // scrypt file, no passphrase given
	KindNotPassphraseFile              // passphrase given, file is for keys
	KindNoIdentities                   // no keys available at all
	KindWorkFactorTooHigh              // scrypt work factor > 22
	KindTruncated                      // file ends early
	KindCorrupted                      // payload failed authentication / trailing data
	KindTamperedHeader                 // bad header MAC
	KindMalformedHeader                // header syntactically invalid
	KindHeaderTooLarge                 // > 2 MiB or > 1024 stanzas
	KindNotAgeFile                     // not an age file at all (or empty)
	KindPowerShellMangled              // CRLF / UTF-16 mangled intro
	KindInvalidArmor                   // armored text incomplete or changed
	KindNeedsPlugin                    // age-plugin-X not installed
	KindPluginFailed                   // a plugin reported an error / was cancelled
	KindMixedPQClassic                 // PQ + classic recipients
	KindPassphraseNotAlone             // scrypt + anything
	KindNoRecipients                   // nothing selected
	KindTooManyRecipients              // > 1024
	KindInvalidWorkFactor              // outside 15..22 on encrypt
	KindEmptyPassphrase                // empty passphrase
	KindExists                         // output exists (no-clobber)
	KindSameFile                       // output == input
	KindDiskFull                       // ENOSPC
	KindPermission                     // EACCES / EPERM
	KindNotFound                       // input missing
	KindTooLarge                       // input over an in-memory limit
	KindNotSeekable                    // armored file opened for random access
	KindUnsupportedVersion             // age-encryption.org/vN with N != 1 (OQ-43)
)

var kindNames = map[Kind]string{
	KindNone:               "none",
	KindUnknown:            "unknown",
	KindCanceled:           "canceled",
	KindNoMatch:            "no-match",
	KindWrongPassphrase:    "wrong-passphrase",
	KindPassphraseRequired: "passphrase-required",
	KindNotPassphraseFile:  "not-passphrase-file",
	KindNoIdentities:       "no-identities",
	KindWorkFactorTooHigh:  "work-factor-too-high",
	KindTruncated:          "truncated",
	KindCorrupted:          "corrupted",
	KindTamperedHeader:     "tampered-header",
	KindMalformedHeader:    "malformed-header",
	KindHeaderTooLarge:     "header-too-large",
	KindNotAgeFile:         "not-age-file",
	KindPowerShellMangled:  "powershell-mangled",
	KindInvalidArmor:       "invalid-armor",
	KindNeedsPlugin:        "needs-plugin",
	KindPluginFailed:       "plugin-failed",
	KindMixedPQClassic:     "mixed-pq-classic",
	KindPassphraseNotAlone: "passphrase-not-alone",
	KindNoRecipients:       "no-recipients",
	KindTooManyRecipients:  "too-many-recipients",
	KindInvalidWorkFactor:  "invalid-work-factor",
	KindEmptyPassphrase:    "empty-passphrase",
	KindExists:             "exists",
	KindSameFile:           "same-file",
	KindDiskFull:           "disk-full",
	KindPermission:         "permission",
	KindNotFound:           "not-found",
	KindTooLarge:           "too-large",
	KindNotSeekable:        "not-seekable",
	KindUnsupportedVersion: "unsupported-version",
}

func (k Kind) String() string {
	if s, ok := kindNames[k]; ok {
		return s
	}
	return "unknown"
}

// Info is the result of Describe: the Kind plus details the UI can show.
type Info struct {
	Kind Kind
	// Plugin is the plugin name for KindNeedsPlugin / KindPluginFailed.
	Plugin string
	// WorkFactor is the requested scrypt log2(N) for KindWorkFactorTooHigh.
	WorkFactor int
	// StanzaTypes are the file's recipient types for KindNoMatch.
	StanzaTypes []string
	// Technical is the exact library/OS error text (D-027).
	Technical string
}

// Classify maps an error from this package (or age, armor, plugin, the OS)
// to a plain-language Kind.
func Classify(err error) Kind { return Describe(err).Kind }

var (
	reWorkFactor   = regexp.MustCompile(`scrypt work factor too large: (\d+)`)
	rePluginPrefix = regexp.MustCompile(`(?:^|: )([A-Za-z0-9+\-._]+) plugin: `)
	// reOtherVersion matches age's quoted intro line when it names a format
	// version other than v1, e.g. `unexpected intro: "age-encryption.org/v2\n"`
	// (OQ-43: a file made by a newer age, not a random file).
	reOtherVersion = regexp.MustCompile(`intro: "age-encryption\.org/v([0-9]+)`)
)

func isOtherVersion(msg string) bool {
	m := reOtherVersion.FindStringSubmatch(msg)
	return m != nil && m[1] != "1"
}

// Describe classifies err and extracts details. Error strings were verified
// against filippo.io/age v1.4.0 (see errors_test.go).
func Describe(err error) Info {
	if err == nil {
		return Info{Kind: KindNone}
	}
	info := Info{Kind: KindUnknown, Technical: err.Error()}
	msg := err.Error()

	var nm *NoMatchError
	var nim *age.NoIdentityMatchError
	var nf *plugin.NotFoundError
	var ae *armor.Error
	var mix *MixError

	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		info.Kind = KindCanceled
	case errors.As(err, &nf):
		info.Kind, info.Plugin = KindNeedsPlugin, nf.Name
	case errors.Is(err, ErrSameFile):
		info.Kind = KindSameFile
	case errors.Is(err, secure.ErrExists):
		info.Kind = KindExists
	case errors.Is(err, ErrPowerShellMangled):
		info.Kind = KindPowerShellMangled
	case errors.Is(err, ErrPassphraseRequired):
		info.Kind = KindPassphraseRequired
	case errors.Is(err, ErrNotPassphraseFile):
		info.Kind = KindNotPassphraseFile
	case errors.Is(err, ErrNoIdentities), msg == "no identities specified":
		info.Kind = KindNoIdentities
	case errors.Is(err, ErrMalformedStanza):
		info.Kind = KindMalformedHeader
	case errors.Is(err, ErrHeaderMAC), strings.Contains(msg, "bad header MAC"):
		info.Kind = KindTamperedHeader
	case errors.Is(err, ErrArmoredNotSeekable):
		info.Kind = KindNotSeekable
	case errors.Is(err, ErrTooLarge):
		info.Kind = KindTooLarge
	case errors.As(err, &mix):
		info.Kind = mixKind(mix.Err)
	case errors.Is(err, ErrMixedPQClassic), strings.Contains(msg, "can't mix post-quantum and classic recipients"):
		info.Kind = KindMixedPQClassic
	case errors.Is(err, ErrPassphraseNotAlone), strings.Contains(msg, "an scrypt recipient must be the only one"),
		strings.Contains(msg, "incompatible recipients:"):
		info.Kind = KindPassphraseNotAlone
	case errors.Is(err, ErrNoRecipients), msg == "no recipients specified":
		info.Kind = KindNoRecipients
	case errors.Is(err, ErrTooManyRecipients), strings.Contains(msg, "too many recipient stanzas"):
		info.Kind = KindTooManyRecipients
	case errors.Is(err, ErrWorkFactorRange):
		info.Kind = KindInvalidWorkFactor
	case errors.Is(err, ErrEmptyPassphrase), strings.Contains(msg, "passphrase can't be empty"):
		info.Kind = KindEmptyPassphrase
	case reWorkFactor.MatchString(msg):
		info.Kind = KindWorkFactorTooHigh
		info.WorkFactor, _ = strconv.Atoi(reWorkFactor.FindStringSubmatch(msg)[1])
	case strings.Contains(msg, "incorrect passphrase"):
		info.Kind = KindWrongPassphrase
	case errors.As(err, &nm):
		info.StanzaTypes = nm.StanzaTypes
		info.Kind = KindNoMatch
		if len(nm.Failures) > 0 {
			// Only failures, no clean "wrong key": report the first plugin failure.
			sub := Describe(nm.Failures[0].Err)
			if sub.Kind == KindNeedsPlugin || sub.Kind == KindPluginFailed {
				info.Kind, info.Plugin = sub.Kind, sub.Plugin
			}
		}
	case errors.As(err, &nim):
		info.Kind, info.StanzaTypes = KindNoMatch, nim.StanzaTypes
	case errors.As(err, &ae):
		info.Kind = KindInvalidArmor
		if errors.Is(err, io.ErrUnexpectedEOF) {
			info.Kind = KindTruncated
		}
	case strings.Contains(msg, "header exceeds 2 MiB"), strings.Contains(msg, "header contains more than"):
		info.Kind = KindHeaderTooLarge
	case isOtherVersion(msg):
		info.Kind = KindUnsupportedVersion
	case strings.Contains(msg, "unexpected intro"), strings.Contains(msg, "file is empty"),
		strings.Contains(msg, "unexpected EOF reading intro"), errors.Is(err, ErrNotAgeFile):
		info.Kind = KindNotAgeFile
	case strings.Contains(msg, "failed to decrypt and authenticate"),
		strings.Contains(msg, "trailing data after end of encrypted file"),
		strings.Contains(msg, "last chunk is empty"):
		info.Kind = KindCorrupted
	case strings.Contains(msg, "invalid encrypted payload size"), strings.Contains(msg, "encrypted size too small"):
		info.Kind = KindTruncated
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF), strings.Contains(msg, "failed to read nonce"):
		info.Kind = KindTruncated
	case strings.Contains(msg, "parsing age header"), strings.Contains(msg, "failed to read header"):
		info.Kind = KindMalformedHeader
	case rePluginPrefix.MatchString(msg):
		info.Kind = KindPluginFailed
		info.Plugin = rePluginPrefix.FindStringSubmatch(msg)[1]
	case isDiskFull(err):
		info.Kind = KindDiskFull
	case errors.Is(err, fs.ErrPermission):
		info.Kind = KindPermission
	case errors.Is(err, fs.ErrNotExist):
		info.Kind = KindNotFound
	}
	return info
}

func mixKind(err error) Kind {
	switch {
	case errors.Is(err, ErrMixedPQClassic):
		return KindMixedPQClassic
	case errors.Is(err, ErrPassphraseNotAlone):
		return KindPassphraseNotAlone
	case errors.Is(err, ErrNoRecipients):
		return KindNoRecipients
	case errors.Is(err, ErrTooManyRecipients):
		return KindTooManyRecipients
	}
	return KindUnknown
}

func isDiskFull(err error) bool {
	var en syscall.Errno
	if !errors.As(err, &en) {
		return false
	}
	if en == syscall.ENOSPC {
		return true
	}
	// ERROR_HANDLE_DISK_FULL (39), ERROR_DISK_FULL (112).
	return runtime.GOOS == "windows" && (en == 39 || en == 112)
}
