package app

import (
	"encoding/json"
	"errors"

	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/pack"
	"github.com/rafidalhaque/agedesk/internal/plugins"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

// Error is what the frontend receives when a bound method fails (via the
// Wails ErrorFormatter). Message and Next are i18n keys; Technical is the
// exact library/OS text for the small "for IT" line (D-027). Params carry
// non-secret details (plugin name, line number, path, hash) for the
// message template.
type Error struct {
	Kind      string         `json:"kind"`
	Message   string         `json:"message"`
	Next      string         `json:"next"`
	Technical string         `json:"technical,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
}

func (e *Error) Error() string {
	b, _ := json.Marshal(e)
	return string(b)
}

// App-level error kinds (in addition to crypt.Kind strings).
const (
	KindWeakPassphrase   = "weak-passphrase"
	KindSamePassphrase   = "same-as-vault-passphrase"
	KindConfirmMismatch  = "confirm-mismatch"
	KindAdvancedOnly     = "advanced-only"
	KindNotImplemented   = "not-implemented"
	KindInvalidSetting   = "invalid-setting"
	KindInvalidLabel     = "invalid-label"
	KindVaultLocked      = "vault-locked"
	KindNoVault          = "no-vault"
	KindVaultExists      = "vault-exists"
	KindWrongVaultPass   = "wrong-vault-passphrase"
	KindVaultCorrupt     = "vault-corrupt"
	KindKeyNotFound      = "key-not-found"
	KindDuplicateKey     = "duplicate-key"
	KindKeyUnavailable   = "key-unavailable"
	KindPermsUnsupported = "perms-unsupported"
	KindPluginNotTrusted = "plugin-not-trusted"
	KindPluginChanged    = "plugin-changed"
	KindPluginNotFound   = "plugin-not-found"
)

var (
	errWeakPassphrase  = errors.New("passphrase is too weak")
	errSamePassphrase  = errors.New("the backup passphrase must differ from the vault passphrase")
	errConfirmMismatch = errors.New("confirmation doesn't match")
	errAdvancedOnly    = errors.New("only available in Advanced mode")
	errNotImplemented  = errors.New("not implemented yet")
	errInvalidSetting  = errors.New("invalid setting")
	errInvalidLabel    = errors.New("invalid label")
)

// kindTable maps sentinel errors to kinds. Order matters: the first match
// wins, so more specific errors come first.
var kindTable = []struct {
	err  error
	kind string
}{
	{errWeakPassphrase, KindWeakPassphrase},
	{errSamePassphrase, KindSamePassphrase},
	{errConfirmMismatch, KindConfirmMismatch},
	{errAdvancedOnly, KindAdvancedOnly},
	{errNotImplemented, KindNotImplemented},
	{errInvalidSetting, KindInvalidSetting},
	{errInvalidLabel, KindInvalidLabel},
	{errClassicBlocked, "classic-blocked"},
	{errClassicConfirm, "classic-confirm"},
	{errDeleteNeedsMe, "delete-needs-myself"},
	{errVerifyFailed, "verify-failed"},
	{errNotAllPacked, "not-all-packed"},
	{errOutputNotFolder, "output-not-folder"},
	{errEmptyText, "empty-text"},
	{errNotAgeText, "not-locked-text"},
	{errNoPreview, "no-preview"},
	{pack.ErrNotArchive, "not-archive"},
	{pack.ErrZipArmored, "zip-armored"},
	{pack.ErrTooManyEntries, "archive-too-many-entries"},
	{pack.ErrTooLarge, "archive-too-large"},
	{pack.ErrCompressionBomb, "archive-too-large"},
	{pack.ErrUnsafePath, "archive-unsafe"},
	{pack.ErrUnsupportedType, "archive-unsupported"},
	{errQRUnreadable, "qr-unreadable"},
	{errNotImage, "not-image"},
	{errSeveralKeys, "several-keys"},
	{errNotMine, "not-my-key"},

	{vault.ErrLocked, KindVaultLocked},
	{vault.ErrNoVault, KindNoVault},
	{vault.ErrVaultExists, KindVaultExists},
	{vault.ErrWrongPassphrase, KindWrongVaultPass},
	{vault.ErrCorrupt, KindVaultCorrupt},
	{vault.ErrKeyNotFound, KindKeyNotFound},
	{vault.ErrDuplicateKey, KindDuplicateKey},
	{vault.ErrPassphraseEmpty, "empty-passphrase"},
	{vault.ErrWorkFactor, "invalid-work-factor"},
	{vault.ErrKeyUnavailable, KindKeyUnavailable},

	{keys.ErrUnknownIdentity, "unknown-identity"},
	{keys.ErrMalformedIdentity, "malformed-identity"},
	{keys.ErrRecipientNotIdentity, "public-not-secret"},
	{keys.ErrNoIdentities, "no-keys-found"},
	{keys.ErrTooLarge, "file-too-large"},
	{keys.ErrNotUTF8, "not-utf8"},
	{keys.ErrWrongPassphrase, "wrong-passphrase"},
	{keys.ErrNotPassphraseFile, "not-passphrase-file"},
	{keys.ErrWorkFactorTooLarge, "work-factor-too-high"},
	{keys.ErrCorruptFile, "corrupted"},
	{keys.ErrSSHUnsupported, "ssh-unsupported"},
	{keys.ErrSSHMalformed, "ssh-malformed"},
	{keys.ErrSSHNeedsPublicKey, "ssh-needs-public-key"},
	{keys.ErrSSHPublicKeyMismatch, "ssh-public-mismatch"},
	{keys.ErrSSHPassphraseRequired, "ssh-passphrase-required"},
	{keys.ErrPassphraseEmpty, "empty-passphrase"},
	{keys.ErrBackupMixedSSH, "backup-mixed-ssh"},
	{keys.ErrSOPSUnsupported, "sops-unsupported"},
	{keys.ErrPluginPublicMismatch, "plugin-public-mismatch"},
	{keys.ErrBackupMismatch, "backup-mismatch"},
	{keys.ErrNoPublicKey, "no-public-key"},
	{keys.ErrSOPSChanged, "sops-changed"},

	{recipients.ErrIdentityNotRecipient, "secret-not-public"},
	{recipients.ErrUnsupportedSSHKey, "ssh-unsupported"},
	{recipients.ErrGitHubRemoved, "github-removed"},
	{recipients.ErrEmpty, "empty-recipient"},
	{recipients.ErrUnknownType, "unknown-recipient"},
	{recipients.ErrMalformed, "malformed-recipient"},
	{recipients.ErrFileTooLarge, "file-too-large"},
	{recipients.ErrLineTooLong, "line-too-long"},
	{recipients.ErrNotUTF8, "not-utf8"},
	{recipients.ErrNoRecipients, "no-recipients-found"},
	{recipients.ErrMixedPQClassic, "mixed-pq-classic"},
	{recipients.ErrPassphraseNotAlone, "passphrase-not-alone"},
	{recipients.ErrTooManyRecipients, "too-many-recipients"},
	{recipients.ErrNoCompatibleOwnKey, "no-compatible-own-key"},
	{recipients.ErrDuplicateContact, "duplicate-contact"},
	{recipients.ErrContactNotFound, "contact-not-found"},
	{recipients.ErrGroupNotFound, "group-not-found"},
	{recipients.ErrDuplicateGroup, "duplicate-group"},
	{recipients.ErrEmptyName, "empty-name"},
	{recipients.ErrStoreCorrupt, "contacts-corrupt"},

	{plugins.ErrTrustChanged, KindPluginChanged},
	{plugins.ErrNotTrusted, KindPluginNotTrusted},
	{plugins.ErrNotFound, KindPluginNotFound},
	{plugins.ErrInvalidName, "plugin-invalid-name"},
	{plugins.ErrTrustCorrupt, "plugin-trust-corrupt"},
	{plugins.ErrCancelled, "canceled"},
	{plugins.ErrUnknownPrompt, "plugin-prompt-gone"},

	{secure.ErrPermsUnsupported, KindPermsUnsupported},
}

// ToError converts any backend error to the frontend shape. Error texts
// from the backend never contain key material or passphrases (the packages
// guarantee it), so Technical is safe to show.
func ToError(err error) *Error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	e := &Error{Kind: "unknown", Technical: err.Error()}
	found := false
	for _, k := range kindTable {
		if errors.Is(err, k.err) {
			e.Kind, found = k.kind, true
			break
		}
	}
	var le *keys.LineError
	var rle *recipients.LineError
	switch {
	case errors.As(err, &le):
		e.param("line", le.Line)
	case errors.As(err, &rle):
		e.param("line", rle.Line)
	}
	var pte *plugins.PluginTrustError
	if errors.As(err, &pte) {
		e.param("plugin", pte.Plugin.Name)
		e.param("path", pte.Plugin.Path)
		e.param("sha256", pte.Plugin.SHA256)
	}
	if !found {
		info := crypt.Describe(err)
		e.Kind = info.Kind.String()
		if info.Plugin != "" {
			e.param("plugin", info.Plugin)
		}
		if info.WorkFactor != 0 {
			e.param("workFactor", info.WorkFactor)
		}
		if len(info.StanzaTypes) > 0 {
			e.param("stanzaTypes", info.StanzaTypes)
		}
		var ee *crypt.ExistsError
		if errors.As(err, &ee) {
			e.param("path", ee.Path)
			e.param("suggestion", ee.Suggestion)
		}
	}
	e.Message = "errors." + e.Kind + ".message"
	e.Next = "errors." + e.Kind + ".next"
	return e
}

func (e *Error) param(k string, v any) {
	if e.Params == nil {
		e.Params = map[string]any{}
	}
	e.Params[k] = v
}

// FormatError is the Wails options.App.ErrorFormatter. Wails v2.17's JS
// runtime wraps the formatter's result in `new Error(x)`, which would turn
// an object into "[object Object]", so the *Error travels as its JSON text
// in Error.message; the frontend parses it back (lib/errors.ts).
func FormatError(err error) any { return ToError(err).Error() }

// wrap returns ToError(err) as an error (nil stays nil). Every bound method
// returns its error through wrap so the shape is the same even when the
// ErrorFormatter isn't installed (tests).
func wrap(err error) error {
	if err == nil {
		return nil
	}
	return ToError(err)
}
