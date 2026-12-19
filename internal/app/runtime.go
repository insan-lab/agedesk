package app

// Runtime abstracts the Wails runtime so internal/app can be unit-tested
// without a webview. The production implementation is wailsRuntime
// (wails.go); tests use a fake.
type Runtime interface {
	// Emit sends an event to the frontend. data must never contain secrets.
	Emit(event string, data ...any)
	// ClipboardGet / ClipboardSet access the system clipboard.
	ClipboardGet() (string, error)
	ClipboardSet(text string) error
	// OpenFile / OpenFiles / OpenDir / SaveFile show native dialogs. They
	// return "" (or nil) when the user cancels.
	OpenFile(d FileDialog) (string, error)
	OpenFiles(d FileDialog) ([]string, error)
	OpenDir(d FileDialog) (string, error)
	SaveFile(d FileDialog) (string, error)
	// ShowWindow brings the window to the front (second instance launch).
	ShowWindow()
}

// FileDialog configures a native file dialog. Title is already translated
// by the frontend.
type FileDialog struct {
	Title       string       `json:"title"`
	DefaultDir  string       `json:"defaultDir,omitempty"`
	DefaultName string       `json:"defaultName,omitempty"`
	Filters     []FileFilter `json:"filters,omitempty"`
}

// FileFilter is one entry of a dialog's file type list, e.g.
// {"Text files", "*.txt"}.
type FileFilter struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
}

// Event names (the frontend listens with EventsOn).
const (
	EventVaultLocked    = "vault:locked"    // no data
	EventVaultUnlocked  = "vault:unlocked"  // no data
	EventVaultCountdown = "vault:countdown" // Countdown
	EventPluginPrompt   = "plugin:prompt"   // plugins.Prompt
	EventOpenPaths      = "app:open-paths"  // []string (second instance / file drop)
	EventClipboardClear = "clipboard:cleared"
	EventJobProgress    = "job:progress" // JobProgress
	EventJobDone        = "job:done"     // JobDone
	EventJobError       = "job:error"    // JobError
)

// nopRuntime is used before Startup and in tests that don't care.
type nopRuntime struct{}

func (nopRuntime) Emit(string, ...any)                    {}
func (nopRuntime) ClipboardGet() (string, error)          { return "", nil }
func (nopRuntime) ClipboardSet(string) error              { return nil }
func (nopRuntime) OpenFile(FileDialog) (string, error)    { return "", nil }
func (nopRuntime) OpenFiles(FileDialog) ([]string, error) { return nil, nil }
func (nopRuntime) OpenDir(FileDialog) (string, error)     { return "", nil }
func (nopRuntime) SaveFile(FileDialog) (string, error)    { return "", nil }
func (nopRuntime) ShowWindow()                            {}
