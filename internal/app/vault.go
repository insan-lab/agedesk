package app

import (
	"crypto/subtle"
	"errors"

	"github.com/rafidalhaque/agedesk/internal/passgen"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

// MinScore is the minimum passgen score for the vault and backup
// passphrases (OQ-02 "score ≥ 3", thresholds OQ-39: ≥ 55 estimated bits).
const MinScore = 3

// secret converts a passphrase that arrived from JS into a byte slice the
// caller must secure.Zero when done. (The JS string itself can't be wiped;
// the frontend drops its reference right after the call.)
func secret(s string) []byte { return []byte(s) }

// checkStrength enforces the passphrase policy (OQ-02 / OQ-39).
func checkStrength(p []byte) error {
	if len(p) == 0 {
		return vault.ErrPassphraseEmpty
	}
	if passgen.Estimate(string(p)).Score < MinScore {
		return errWeakPassphrase
	}
	return nil
}

func checkConfirm(a, b []byte) error {
	if subtle.ConstantTimeCompare(a, b) != 1 {
		return errConfirmMismatch
	}
	return nil
}

// VaultService creates, unlocks and locks the key vault.
type VaultService struct{ a *App }

// VaultStatus is the non-secret vault state for the sidebar and Unlock.
type VaultStatus struct {
	Exists   bool `json:"exists"`
	Unlocked bool `json:"unlocked"`
	// KeyCount comes from the public index while locked (E-07: always
	// derived from real data).
	KeyCount        int       `json:"keyCount"`
	AutoLockMinutes int       `json:"autoLockMinutes"`
	Countdown       Countdown `json:"countdown"`
	WorkFactor      int       `json:"workFactor,omitempty"`
	HistoryEnabled  bool      `json:"historyEnabled"`
}

// Status returns the current state.
func (s *VaultService) Status() VaultStatus {
	a := s.a
	st := VaultStatus{
		Exists:          a.vault.Exists(),
		Unlocked:        a.vault.IsUnlocked(),
		AutoLockMinutes: a.settings.get().AutoLockMinutes,
	}
	if st.Unlocked {
		if ks, err := a.vault.Keys(); err == nil {
			st.KeyCount = len(ks)
		}
		st.Countdown = a.countdown()
		st.WorkFactor = a.vault.WorkFactor()
		st.HistoryEnabled, _ = a.vault.HistoryEnabled()
	} else if st.Exists {
		if idx, err := a.vault.PublicIndex(); err == nil {
			st.KeyCount = len(idx)
		}
	}
	return st
}

// Create makes the vault (first-run wizard step 2). The passphrase must
// meet the strength policy and match confirm. The vault is left unlocked.
func (s *VaultService) Create(passphrase, confirm string) (VaultStatus, error) {
	p, c := secret(passphrase), secret(confirm)
	defer secure.Zero(p)
	defer secure.Zero(c)
	if err := checkConfirm(p, c); err != nil {
		return s.Status(), wrap(err)
	}
	if err := checkStrength(p); err != nil {
		return s.Status(), wrap(err)
	}
	if err := s.a.vault.Create(p, vault.Options{WorkFactor: s.a.cfg.WorkFactor}); err != nil {
		return s.Status(), wrap(err)
	}
	s.a.applyAutoLock()
	s.a.runtime().Emit(EventVaultUnlocked)
	return s.Status(), nil
}

// Unlock opens the vault. This takes about a second (scrypt); the UI shows
// progress meanwhile.
func (s *VaultService) Unlock(passphrase string) (VaultStatus, error) {
	p := secret(passphrase)
	defer secure.Zero(p)
	if err := s.a.vault.Unlock(p); err != nil {
		return s.Status(), wrap(err)
	}
	s.a.applyAutoLock()
	s.a.runtime().Emit(EventVaultUnlocked)
	return s.Status(), nil
}

// Lock locks now ("Lock now" in the sidebar). The vault:locked event
// follows from the OnLock hook.
func (s *VaultService) Lock() error {
	return wrap(s.a.vault.Lock())
}

// Touch is the UI activity ping: it restarts the auto-lock countdown. The
// frontend calls it at most every few seconds while the user is active.
func (s *VaultService) Touch() Countdown {
	s.a.vault.Touch()
	return s.a.countdown()
}

// ChangePassphrase re-encrypts the vault under a new passphrase.
func (s *VaultService) ChangePassphrase(oldPass, newPass, confirm string) error {
	o, n, c := secret(oldPass), secret(newPass), secret(confirm)
	defer secure.Zero(o)
	defer secure.Zero(n)
	defer secure.Zero(c)
	if err := s.a.vault.VerifyPassphrase(o); err != nil {
		return wrap(err)
	}
	if err := checkConfirm(n, c); err != nil {
		return wrap(err)
	}
	if err := checkStrength(n); err != nil {
		return wrap(err)
	}
	return wrap(s.a.vault.ChangePassphrase(o, n))
}

// HistoryItem is one Recent activity row.
type HistoryItem struct {
	TimeMs     int64  `json:"timeMs"`
	Action     string `json:"action"`
	Name       string `json:"name"`
	Protection string `json:"protection"`
}

// History returns recent activity, newest first. Locked → empty list.
func (s *VaultService) History() ([]HistoryItem, error) {
	hs, err := s.a.vault.History()
	if errors.Is(err, vault.ErrLocked) {
		return []HistoryItem{}, nil
	}
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]HistoryItem, 0, len(hs))
	for i := len(hs) - 1; i >= 0; i-- {
		h := hs[i]
		out = append(out, HistoryItem{TimeMs: h.Time.UnixMilli(), Action: h.Action, Name: h.Name, Protection: h.Protection})
	}
	return out, nil
}

// ClearHistory deletes recent activity (also from the .bak, D-031).
func (s *VaultService) ClearHistory() error { return wrap(s.a.vault.ClearHistory()) }

// SetHistoryEnabled turns recent activity on or off (OQ-11).
func (s *VaultService) SetHistoryEnabled(on bool) error {
	return wrap(s.a.vault.SetHistoryEnabled(on))
}

// StartOver moves the current vault aside so a new one can be created and
// keys restored from a backup ("Forgot it? Restore from your key backup",
// OQ-45). Nothing is deleted: the old vault files go into an
// "old-vault-<date>-<time>" folder in the data dir and still open with the
// old passphrase. Contacts and settings stay. It returns that folder. The
// UI then runs the first-run wizard.
func (s *VaultService) StartOver() (string, error) {
	dest, err := s.a.vault.MoveAside()
	if err != nil {
		return dest, wrap(err)
	}
	s.a.settings.update(func(x *Settings) { x.Setup = SetupState{} })
	return dest, nil
}
