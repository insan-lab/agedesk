package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/secure"
)

// SettingsFileName is the preferences file in the data dir. It holds no
// secrets, but it's written owner-only like every other AgeDesk file.
const SettingsFileName = "settings.json"

// Settings are the user's preferences. They live outside the vault because
// some are needed before it's unlocked (theme, language, auto-lock).
type Settings struct {
	// Theme: "system" (follow the OS), "light" or "dark".
	Theme string `json:"theme"`
	// Language: "en" or "bn".
	Language string `json:"language"`
	// Mode: "simple" or "advanced".
	Mode string `json:"mode"`
	// AutoLockMinutes is the idle timeout; 0 = lock only when AgeDesk closes.
	AutoLockMinutes int `json:"autoLockMinutes"`
	// ClipboardClearSeconds: copied secrets are cleared after this (30–60).
	ClipboardClearSeconds int `json:"clipboardClearSeconds"`
	// PrivateOutput: decrypted files are owner-only (D-039, Advanced).
	PrivateOutput bool `json:"privateOutput"`
	// PQPolicy mirrors AGE_PQC_REQUIRED (OQ-09, Advanced): "allow-insecure"
	// (default; Simple mode asks for confirmation), "allow-only-decrypt"
	// or "yes".
	PQPolicy string `json:"pqPolicy"`
	// ArmorFiles: "Text-safe output (armor)" default for files.
	ArmorFiles bool `json:"armorFiles"`
	// Setup tracks the "Finish setting up" checklist on Home (D-025).
	Setup SetupState `json:"setup"`
}

// SetupState is the part of the setup checklist that can't be derived
// from the vault/contacts (creating a key, backup and team list can).
type SetupState struct {
	PublicShared bool `json:"publicShared"`
	Dismissed    bool `json:"dismissed"`
}

// Allowed values.
var (
	AutoLockChoices = []int{0, 1, 5, 10, 15, 30, 60}
	themes          = map[string]bool{"system": true, "light": true, "dark": true}
	languages       = map[string]bool{"en": true, "bn": true}
	modes           = map[string]bool{"simple": true, "advanced": true}
	pqPolicies      = map[string]bool{"allow-insecure": true, "allow-only-decrypt": true, "yes": true}
)

// DefaultSettings returns the defaults (OQ-02: 10 min auto-lock; D-039).
func DefaultSettings() Settings {
	return Settings{
		Theme: "system", Language: "en", Mode: "simple",
		AutoLockMinutes: 10, ClipboardClearSeconds: 45,
		PrivateOutput: crypt.DefaultPrivateOutput,
		PQPolicy:      "allow-insecure",
	}
}

// Validate checks every field.
func (s Settings) Validate() error {
	bad := func(f string) error { return fmt.Errorf("%w: %s", errInvalidSetting, f) }
	switch {
	case !themes[s.Theme]:
		return bad("theme")
	case !languages[s.Language]:
		return bad("language")
	case !modes[s.Mode]:
		return bad("mode")
	case !pqPolicies[s.PQPolicy]:
		return bad("pqPolicy")
	case s.ClipboardClearSeconds < 30 || s.ClipboardClearSeconds > 60:
		return bad("clipboardClearSeconds")
	}
	for _, m := range AutoLockChoices {
		if m == s.AutoLockMinutes {
			return nil
		}
	}
	return bad("autoLockMinutes")
}

// settingsStore loads and saves Settings.
type settingsStore struct {
	mu   sync.Mutex
	path string
	cur  Settings
}

func loadSettings(dir string) (*settingsStore, error) {
	st := &settingsStore{path: filepath.Join(dir, SettingsFileName), cur: DefaultSettings()}
	b, err := os.ReadFile(st.path)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	s := DefaultSettings()
	if json.Unmarshal(b, &s) != nil || s.Validate() != nil {
		// A damaged preferences file isn't worth blocking the app for:
		// fall back to defaults (it holds nothing that can't be re-chosen).
		return st, nil
	}
	st.cur = s
	return st, nil
}

func (st *settingsStore) get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.cur
}

func (st *settingsStore) set(s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
		return err
	}
	if err := secure.WriteFileAtomic(st.path, append(b, '\n'), true, true); err != nil {
		return err
	}
	st.cur = s
	return nil
}

func (st *settingsStore) update(f func(*Settings)) (Settings, error) {
	s := st.get()
	f(&s)
	if err := st.set(s); err != nil {
		return st.get(), err
	}
	return s, nil
}

// SettingsService exposes preferences to the UI.
type SettingsService struct{ a *App }

// Get returns the current settings.
func (s *SettingsService) Get() Settings { return s.a.settings.get() }

// Save validates and stores all settings, and applies the auto-lock time.
func (s *SettingsService) Save(n Settings) (Settings, error) {
	if err := n.Validate(); err != nil {
		return s.a.settings.get(), wrap(err)
	}
	if err := s.a.settings.set(n); err != nil {
		return s.a.settings.get(), wrap(err)
	}
	s.a.applyAutoLock()
	return n, nil
}

// SetMode switches between "simple" and "advanced".
func (s *SettingsService) SetMode(mode string) (Settings, error) {
	n, err := s.a.settings.update(func(x *Settings) { x.Mode = mode })
	return n, wrap(err)
}

// SetTheme sets "system", "light" or "dark".
func (s *SettingsService) SetTheme(theme string) (Settings, error) {
	n, err := s.a.settings.update(func(x *Settings) { x.Theme = theme })
	return n, wrap(err)
}

// SetLanguage sets "en" or "bn".
func (s *SettingsService) SetLanguage(lang string) (Settings, error) {
	n, err := s.a.settings.update(func(x *Settings) { x.Language = lang })
	return n, wrap(err)
}

// SetAutoLock sets the idle timeout in minutes (0 = when AgeDesk closes).
// It works while the vault is locked (the Unlock screen offers it).
func (s *SettingsService) SetAutoLock(minutes int) (Settings, error) {
	n, err := s.a.settings.update(func(x *Settings) { x.AutoLockMinutes = minutes })
	if err == nil {
		s.a.applyAutoLock()
	}
	return n, wrap(err)
}

// MarkPublicShared ticks "Send your public key" on the setup checklist.
func (s *SettingsService) MarkPublicShared() (Settings, error) {
	n, err := s.a.settings.update(func(x *Settings) { x.Setup.PublicShared = true })
	return n, wrap(err)
}

// DismissSetup hides the setup checklist.
func (s *SettingsService) DismissSetup() (Settings, error) {
	n, err := s.a.settings.update(func(x *Settings) { x.Setup.Dismissed = true })
	return n, wrap(err)
}
