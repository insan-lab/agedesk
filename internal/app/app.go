// Package app is the Go side of the AgeDesk GUI: thin services bound to
// Wails (one per area), the auto-lock countdown, the plugin prompt bridge
// and the clipboard manager. It holds every secret; the frontend only gets
// public data (DTOs), and sends passphrases in, which are converted to
// []byte and zeroed as soon as they've been used.
//
// The Wails runtime is behind the Runtime interface, so everything here is
// unit-tested without a webview.
package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rafidalhaque/agedesk/internal/plugins"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/secure"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

// DataDirEnv overrides the data directory (development, tests, portable use).
const DataDirEnv = "AGEDESK_DATA_DIR"

// Config configures New.
type Config struct {
	// DataDir is where the vault, contacts and settings live. "" means
	// $AGEDESK_DATA_DIR, else vault.DefaultDir().
	DataDir string
	// Version is the AgeDesk version shown in Settings → About.
	Version string
	// WorkFactor is the scrypt logN for a new vault (0 = vault default, 18).
	WorkFactor int
	// Args are the command-line arguments after the program name. File paths
	// among them are kept for M5 (open with / Explorer menu).
	Args []string
	// CountdownInterval is how often vault:countdown is emitted (0 = 5 s).
	CountdownInterval time.Duration
}

// App wires the backend packages to the UI.
type App struct {
	cfg     Config
	dataDir string

	mu      sync.Mutex
	rt      Runtime
	ctx     context.Context
	cancel  context.CancelFunc
	bridge  *plugins.Bridge
	pending []string
	// pendingMode is "encrypt", "decrypt" or "" (D-058): set by the
	// --encrypt / --decrypt launch flags, taken by the UI with the paths.
	pendingMode string

	vault    *vault.Vault
	contacts *recipients.Store
	trust    *plugins.TrustStore
	settings *settingsStore
	clip     *clipboard

	// Bound services (Wails binds every exported method of these).
	System    *SystemService
	Vault     *VaultService
	Keys      *KeysService
	Contacts  *ContactsService
	Settings  *SettingsService
	Plugins   *PluginsService
	Pass      *PassService
	Clipboard *ClipboardService
	Crypto    *CryptoService
}

// New loads the stores from the data dir. It doesn't unlock anything.
func New(cfg Config) (*App, error) {
	dir := cfg.DataDir
	if dir == "" {
		dir = os.Getenv(DataDirEnv)
	}
	if dir == "" {
		d, err := vault.DefaultDir()
		if err != nil {
			return nil, err
		}
		dir = d
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if cfg.CountdownInterval <= 0 {
		cfg.CountdownInterval = 5 * time.Second
	}
	secure.SetJournal(filepath.Join(dir, "pending-tmp.json"))
	secure.Sweep() // F-03: temp files left by a crashed or killed run
	a := &App{cfg: cfg, dataDir: dir, rt: nopRuntime{}}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	if a.settings, err = loadSettings(dir); err != nil {
		return nil, err
	}
	if a.contacts, err = recipients.LoadStore(recipients.StorePath(dir)); err != nil {
		return nil, err
	}
	if a.trust, err = plugins.LoadTrust(plugins.TrustPath(dir)); err != nil {
		return nil, err
	}
	a.vault = vault.Open(dir)
	a.clip = newClipboard(a.runtime, func() time.Duration {
		return time.Duration(a.settings.get().ClipboardClearSeconds) * time.Second
	})
	a.bridge = plugins.NewBridge(a.ctx, func(p plugins.Prompt) { a.runtime().Emit(EventPluginPrompt, p) })
	a.vault.OnLock(a.onLock)
	a.applyAutoLock()
	a.pending = pathArgs(cfg.Args)
	a.pendingMode = LaunchMode(cfg.Args)

	a.System = &SystemService{a}
	a.Vault = &VaultService{a}
	a.Keys = &KeysService{a}
	a.Contacts = &ContactsService{a}
	a.Settings = &SettingsService{a}
	a.Plugins = &PluginsService{a}
	a.Pass = &PassService{a}
	a.Clipboard = &ClipboardService{a}
	a.Crypto = &CryptoService{a: a}
	return a, nil
}

// Services returns the structs to pass to options.App.Bind.
func (a *App) Services() []any {
	return []any{a.System, a.Vault, a.Keys, a.Contacts, a.Settings, a.Plugins, a.Pass, a.Clipboard, a.Crypto}
}

// DataDir returns the data directory in use.
func (a *App) DataDir() string { return a.dataDir }

func (a *App) runtime() Runtime {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rt
}

// Startup installs the runtime (Wails OnStartup) and starts the countdown.
func (a *App) Startup(rt Runtime) {
	a.mu.Lock()
	a.rt = rt
	a.mu.Unlock()
	go a.countdownLoop()
}

// Shutdown locks the vault (flushing history), clears a pending secret from
// the clipboard and closes plugin prompts (Wails OnShutdown).
func (a *App) Shutdown() {
	a.vault.Lock()
	a.clip.clearNow()
	a.bridge.Close()
	a.cancel()
}

func (a *App) onLock() {
	a.clip.clearNow()
	a.bridge.CancelAll()
	a.runtime().Emit(EventVaultLocked)
}

func (a *App) applyAutoLock() {
	a.vault.SetAutoLock(time.Duration(a.settings.get().AutoLockMinutes) * time.Minute)
}

// Countdown is the payload of vault:countdown.
type Countdown struct {
	// DeadlineMs is the Unix time in ms when the vault locks (0 = no idle lock).
	DeadlineMs int64 `json:"deadlineMs"`
	// SecondsLeft is the remaining time, rounded up.
	SecondsLeft int `json:"secondsLeft"`
}

func (a *App) countdown() Countdown {
	d := a.vault.LockDeadline()
	if d.IsZero() {
		return Countdown{}
	}
	left := time.Until(d)
	if left < 0 {
		left = 0
	}
	return Countdown{DeadlineMs: d.UnixMilli(), SecondsLeft: int((left + time.Second - 1) / time.Second)}
}

func (a *App) countdownLoop() {
	t := time.NewTicker(a.cfg.CountdownInterval)
	defer t.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-t.C:
			a.vault.LockIfExpired()
			if a.vault.IsUnlocked() {
				a.runtime().Emit(EventVaultCountdown, a.countdown())
			}
		}
	}
}

// pathArgs keeps the arguments that look like file paths (not flags).
func pathArgs(args []string) []string {
	var out []string
	for _, s := range args {
		if s == "" || strings.HasPrefix(s, "-") {
			continue
		}
		if p, err := filepath.Abs(s); err == nil {
			out = append(out, p)
		}
	}
	return out
}

// LaunchMode returns "encrypt" or "decrypt" if the (last) of --encrypt /
// --decrypt appears in args (the open-with flags, D-058), else "".
func LaunchMode(args []string) string {
	mode := ""
	for _, s := range args {
		switch s {
		case "--encrypt":
			mode = "encrypt"
		case "--decrypt":
			mode = "decrypt"
		}
	}
	return mode
}

// OpenPaths queues paths from a second instance launch or a file drop and
// tells the UI (M4/M5 route them to Encrypt/Decrypt).
func (a *App) OpenPaths(paths []string, workDir string) {
	var abs []string
	for _, p := range paths {
		if p == "" || strings.HasPrefix(p, "-") {
			continue
		}
		if !filepath.IsAbs(p) && workDir != "" {
			p = filepath.Join(workDir, p)
		}
		abs = append(abs, filepath.Clean(p))
	}
	if len(abs) == 0 {
		return
	}
	a.mu.Lock()
	a.pending = append(a.pending, abs...)
	a.mu.Unlock()
	a.runtime().Emit(EventOpenPaths, abs)
}

// SecondInstance handles a launch while AgeDesk is already running
// (Wails SingleInstanceLock): show the window and pass on file paths.
func (a *App) SecondInstance(args []string, workDir string) {
	a.runtime().ShowWindow()
	if m := LaunchMode(args); m != "" {
		a.mu.Lock()
		a.pendingMode = m
		a.mu.Unlock()
	}
	a.OpenPaths(args, workDir)
}
