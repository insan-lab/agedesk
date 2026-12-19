package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/plugins"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/internal/vault"
)

// fakeRuntime records events and holds a clipboard.
type fakeRuntime struct {
	mu        sync.Mutex
	events    []string
	data      map[string][]any
	clip      string
	saveTo    string
	openFrom  string
	shown     int
	clipError error
	log       []emitted
}

type emitted struct {
	event string
	data  []any
}

func newFake() *fakeRuntime { return &fakeRuntime{data: map[string][]any{}} }

func (f *fakeRuntime) Emit(e string, d ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	f.log = append(f.log, emitted{e, d})
	f.data[e] = d
}
func (f *fakeRuntime) ClipboardGet() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clip, f.clipError
}
func (f *fakeRuntime) ClipboardSet(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.clipError != nil {
		return f.clipError
	}
	f.clip = s
	return nil
}
func (f *fakeRuntime) OpenFile(FileDialog) (string, error)    { return f.openFrom, nil }
func (f *fakeRuntime) OpenFiles(FileDialog) ([]string, error) { return []string{f.openFrom}, nil }
func (f *fakeRuntime) OpenDir(FileDialog) (string, error)     { return filepath.Dir(f.openFrom), nil }
func (f *fakeRuntime) SaveFile(d FileDialog) (string, error) {
	return f.saveTo, nil
}
func (f *fakeRuntime) ShowWindow() { f.mu.Lock(); f.shown++; f.mu.Unlock() }

func (f *fakeRuntime) count(e string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, x := range f.events {
		if x == e {
			n++
		}
	}
	return n
}

func (f *fakeRuntime) clipboard() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clip
}

const (
	vaultPass = "correct-horse-battery-staple-orbit"
	backPass  = "abandon-ability-able-about-above-absent-absorb"
	weakPass  = "password1"
)

// newApp returns an app with a fresh data dir and the fake runtime.
func newApp(t *testing.T) (*App, *fakeRuntime) {
	t.Helper()
	a, err := New(Config{DataDir: filepath.Join(t.TempDir(), "AgeDesk"), WorkFactor: 15, Version: "test",
		CountdownInterval: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	rt := newFake()
	a.Startup(rt)
	t.Cleanup(a.Shutdown)
	return a, rt
}

// newUnlocked returns an app with a created (unlocked) vault.
func newUnlocked(t *testing.T) (*App, *fakeRuntime) {
	t.Helper()
	a, rt := newApp(t)
	if _, err := a.Vault.Create(vaultPass, vaultPass); err != nil {
		t.Fatal(err)
	}
	return a, rt
}

func kindOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return fmt.Sprintf("not an *Error: %v", err)
}

func TestErrors(t *testing.T) {
	cases := map[error]string{
		vault.ErrWrongPassphrase:                           KindWrongVaultPass,
		fmt.Errorf("x: %w", vault.ErrLocked):               KindVaultLocked,
		keys.ErrWrongPassphrase:                            "wrong-passphrase",
		recipients.ErrMixedPQClassic:                       "mixed-pq-classic",
		&crypt.ExistsError{Path: "/a", Suggestion: "/b"}:   "exists",
		errors.New("parsing age header: unexpected intro"): "not-age-file",
		errors.New("something odd"):                        "unknown",
		errWeakPassphrase:                                  KindWeakPassphrase,
	}
	for err, want := range cases {
		e := ToError(err)
		if e.Kind != want {
			t.Errorf("%v: kind %q want %q", err, e.Kind, want)
		}
		if e.Message != "errors."+want+".message" || e.Next != "errors."+want+".next" {
			t.Errorf("%v: keys %q %q", err, e.Message, e.Next)
		}
		if e.Technical != err.Error() {
			t.Errorf("technical %q", e.Technical)
		}
	}
	if ToError(nil) != nil || wrap(nil) != nil {
		t.Fatal("nil")
	}
	e := ToError(&crypt.ExistsError{Path: "/a", Suggestion: "/b"})
	if e.Params["suggestion"] != "/b" {
		t.Fatalf("params %v", e.Params)
	}
	pe := ToError(&plugins.PluginTrustError{Plugin: plugins.Plugin{Name: "yubikey", Path: "/p", SHA256: "ab"}, Status: plugins.TrustUnknown})
	if pe.Kind != KindPluginNotTrusted || pe.Params["sha256"] != "ab" || pe.Params["plugin"] != "yubikey" {
		t.Fatalf("trust error %+v", pe)
	}
	le := ToError(&keys.LineError{Line: 7, Err: keys.ErrMalformedIdentity})
	if le.Kind != "malformed-identity" || le.Params["line"] != 7 {
		t.Fatalf("line error %+v", le)
	}
	// The JSON shape (what Error() returns and FormatError hands to Wails).
	var back Error
	if err := json.Unmarshal([]byte(wrap(vault.ErrNoVault).Error()), &back); err != nil || back.Kind != KindNoVault {
		t.Fatalf("json %v %+v", err, back)
	}
	var viaFormatter Error
	if err := json.Unmarshal([]byte(FormatError(vault.ErrNoVault).(string)), &viaFormatter); err != nil || viaFormatter.Kind != KindNoVault {
		t.Fatal("formatter", err)
	}
	// Re-wrapping keeps the kind.
	if ToError(wrap(vault.ErrCorrupt)).Kind != KindVaultCorrupt {
		t.Fatal("rewrap")
	}
}

func TestSettings(t *testing.T) {
	a, _ := newApp(t)
	s := a.Settings.Get()
	if s != DefaultSettings() {
		t.Fatalf("defaults %+v", s)
	}
	if s.PrivateOutput != (runtime.GOOS != "windows") {
		t.Fatal("D-039 default")
	}
	for _, bad := range []func(*Settings){
		func(x *Settings) { x.Theme = "pink" },
		func(x *Settings) { x.Language = "fr" },
		func(x *Settings) { x.Mode = "expert" },
		func(x *Settings) { x.AutoLockMinutes = 7 },
		func(x *Settings) { x.ClipboardClearSeconds = 10 },
		func(x *Settings) { x.PQPolicy = "maybe" },
	} {
		n := DefaultSettings()
		bad(&n)
		if _, err := a.Settings.Save(n); kindOf(err) != KindInvalidSetting {
			t.Errorf("accepted %+v: %v", n, err)
		}
	}
	if _, err := a.Settings.SetMode("advanced"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Settings.SetTheme("dark"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Settings.SetLanguage("bn"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Settings.SetAutoLock(0); err != nil {
		t.Fatal(err)
	}
	if a.vault.AutoLock() != 0 {
		t.Fatal("auto-lock not applied")
	}
	if _, err := a.Settings.SetAutoLock(30); err != nil || a.vault.AutoLock() != 30*time.Minute {
		t.Fatal("auto-lock 30", err)
	}
	a.Settings.MarkPublicShared()
	a.Settings.DismissSetup()

	// Persisted, owner-only, reloaded by a new App.
	p := filepath.Join(a.DataDir(), SettingsFileName)
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("perms %v %v", fi.Mode(), err)
		}
	}
	b, err := New(Config{DataDir: a.DataDir()})
	if err != nil {
		t.Fatal(err)
	}
	got := b.Settings.Get()
	if got.Mode != "advanced" || got.Theme != "dark" || got.Language != "bn" || got.AutoLockMinutes != 30 ||
		!got.Setup.PublicShared || !got.Setup.Dismissed {
		t.Fatalf("reloaded %+v", got)
	}
	// A damaged file falls back to defaults.
	os.WriteFile(p, []byte("{nope"), 0o600)
	c, err := New(Config{DataDir: a.DataDir()})
	if err != nil || c.Settings.Get() != DefaultSettings() {
		t.Fatalf("corrupt fallback %v", err)
	}
}

func TestDataDirEnv(t *testing.T) {
	d := filepath.Join(t.TempDir(), "x")
	t.Setenv(DataDirEnv, d)
	a, err := New(Config{})
	if err != nil || a.DataDir() != d {
		t.Fatalf("%v %q", err, a.DataDir())
	}
}

func TestVaultLifecycle(t *testing.T) {
	a, rt := newApp(t)
	st := a.Vault.Status()
	if st.Exists || st.Unlocked || st.AutoLockMinutes != 10 {
		t.Fatalf("fresh %+v", st)
	}
	if _, err := a.Vault.Unlock(vaultPass); kindOf(err) != KindNoVault {
		t.Fatal(err)
	}
	if _, err := a.Vault.Create(weakPass, weakPass); kindOf(err) != KindWeakPassphrase {
		t.Fatal("weak accepted", err)
	}
	if _, err := a.Vault.Create(vaultPass, vaultPass+"x"); kindOf(err) != KindConfirmMismatch {
		t.Fatal("mismatch accepted", err)
	}
	if _, err := a.Vault.Create("", ""); kindOf(err) != "empty-passphrase" {
		t.Fatal(err)
	}
	st, err := a.Vault.Create(vaultPass, vaultPass)
	if err != nil || !st.Exists || !st.Unlocked || st.WorkFactor != 15 {
		t.Fatalf("create %+v %v", st, err)
	}
	if st.Countdown.SecondsLeft < 590 || st.Countdown.SecondsLeft > 600 {
		t.Fatalf("countdown %+v", st.Countdown)
	}
	if rt.count(EventVaultUnlocked) != 1 {
		t.Fatal("no unlocked event")
	}
	if _, err := a.Vault.Create(vaultPass, vaultPass); kindOf(err) != KindVaultExists {
		t.Fatal(err)
	}
	if _, err := a.Keys.Generate("Work key", "pq"); err != nil {
		t.Fatal(err)
	}
	// Countdown events while unlocked.
	deadline := time.Now().Add(2 * time.Second)
	for rt.count(EventVaultCountdown) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if rt.count(EventVaultCountdown) == 0 {
		t.Fatal("no countdown event")
	}
	if c := a.Vault.Touch(); c.DeadlineMs == 0 {
		t.Fatal("touch")
	}

	// Lock: event, clipboard secret cleared.
	a.Clipboard.CopySecret("some secret words")
	if err := a.Vault.Lock(); err != nil {
		t.Fatal(err)
	}
	if rt.count(EventVaultLocked) != 1 || rt.clipboard() != "" {
		t.Fatalf("lock: events %v clip %q", rt.events, rt.clipboard())
	}
	st = a.Vault.Status()
	if st.Unlocked || st.KeyCount != 1 || st.Countdown.DeadlineMs != 0 {
		t.Fatalf("locked %+v", st)
	}
	if _, err := a.Vault.Unlock("wrong"); kindOf(err) != KindWrongVaultPass {
		t.Fatal(err)
	}
	if _, err := a.Keys.List(); kindOf(err) != KindVaultLocked {
		t.Fatal(err)
	}
	if h, err := a.Vault.History(); err != nil || len(h) != 0 {
		t.Fatal("history while locked", h, err)
	}
	st, err = a.Vault.Unlock(vaultPass)
	if err != nil || !st.Unlocked || st.KeyCount != 1 {
		t.Fatalf("unlock %+v %v", st, err)
	}

	// Change passphrase.
	const newPass = "zoo-zone-youth-young-wrist-write"
	if err := a.Vault.ChangePassphrase("bad", newPass, newPass); kindOf(err) != KindWrongVaultPass {
		t.Fatal(err)
	}
	if err := a.Vault.ChangePassphrase(vaultPass, weakPass, weakPass); kindOf(err) != KindWeakPassphrase {
		t.Fatal(err)
	}
	if err := a.Vault.ChangePassphrase(vaultPass, newPass, newPass); err != nil {
		t.Fatal(err)
	}
	a.Vault.Lock()
	if _, err := a.Vault.Unlock(newPass); err != nil {
		t.Fatal(err)
	}
}

func TestAutoLockEmitsLocked(t *testing.T) {
	a, rt := newUnlocked(t)
	a.vault.SetAutoLock(30 * time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for a.vault.IsUnlocked() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if a.vault.IsUnlocked() || rt.count(EventVaultLocked) != 1 {
		t.Fatal("auto-lock didn't fire / emit")
	}
}

func TestHistory(t *testing.T) {
	a, _ := newUnlocked(t)
	now := time.Now()
	a.vault.AddHistory(vault.HistoryEntry{Time: now.Add(-time.Hour), Action: "encrypt", Name: "a.txt.age", Protection: "pq"})
	a.vault.AddHistory(vault.HistoryEntry{Time: now, Action: "decrypt", Name: "b.age", Protection: "passphrase"})
	h, err := a.Vault.History()
	if err != nil || len(h) != 2 || h[0].Name != "b.age" || h[0].TimeMs != now.UnixMilli() {
		t.Fatalf("history %+v %v", h, err)
	}
	if err := a.Vault.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	if h, _ := a.Vault.History(); len(h) != 0 {
		t.Fatal("not cleared")
	}
	if err := a.Vault.SetHistoryEnabled(false); err != nil || a.Vault.Status().HistoryEnabled {
		t.Fatal("disable", err)
	}
}

func TestCSPMiddleware(t *testing.T) {
	h := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	for _, must := range []string{"default-src 'self'", "script-src 'self'", "object-src 'none'", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, must) {
			t.Errorf("CSP lacks %q: %s", must, csp)
		}
	}
	for _, never := range []string{"unsafe-eval", "http:", "https:", "*"} {
		if strings.Contains(csp, never) {
			t.Errorf("CSP contains %q", never)
		}
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Body.String() != "ok" {
		t.Fatal("headers/body")
	}
}

func TestSystem(t *testing.T) {
	a, rt := newApp(t)
	info := a.System.Info()
	if info.Version != "test" || !strings.HasPrefix(info.AgeVersion, "v1.") || info.Network != "none" {
		t.Fatalf("info %+v", info)
	}
	dir := t.TempDir()
	plain := filepath.Join(dir, "notes.txt")
	os.WriteFile(plain, []byte("hello"), 0o600)
	enc := filepath.Join(dir, "x.bin")
	os.WriteFile(enc, []byte("age-encryption.org/v1\n-> X25519 abc\n"), 0o600)
	ps := a.System.ClassifyPaths([]string{plain, enc, dir, filepath.Join(dir, "missing")})
	if ps[0].IsAge || !ps[1].IsAge || !ps[2].IsDir || ps[3].Error != "not-found" {
		t.Fatalf("classify %+v", ps)
	}
	a.SecondInstance([]string{"--flag", plain}, "")
	if rt.shown != 1 || rt.count(EventOpenPaths) != 1 {
		t.Fatal("second instance")
	}
	a.OpenPaths([]string{"rel.txt"}, dir)
	got := a.System.TakeOpenPaths()
	if len(got) != 2 || got[0] != plain || got[1] != filepath.Join(dir, "rel.txt") {
		t.Fatalf("paths %v", got)
	}
	if len(a.System.TakeOpenPaths()) != 0 {
		t.Fatal("not taken")
	}
	b, _ := New(Config{DataDir: t.TempDir(), Args: []string{"-v", "", "file.age"}})
	if p := b.System.TakeOpenPaths(); len(p) != 1 || !filepath.IsAbs(p[0]) {
		t.Fatalf("args %v", p)
	}
	c, _ := New(Config{DataDir: t.TempDir(), Args: []string{"--decrypt", "a.txt"}})
	if m := c.System.TakeOpenMode(); m != "decrypt" || c.System.TakeOpenMode() != "" {
		t.Fatalf("mode %q", m)
	}
	a.SecondInstance([]string{"--encrypt", plain}, "")
	if a.System.TakeOpenMode() != "encrypt" {
		t.Fatal("second instance mode")
	}
	rt.saveTo = "/chosen"
	if p, err := a.System.SaveFileDialog(FileDialog{Title: "t"}); p != "/chosen" || err != nil {
		t.Fatal(p, err)
	}
	if DesktopDir() == "" {
		t.Fatal("desktop dir")
	}
}

func TestPass(t *testing.T) {
	a, _ := newApp(t)
	pol := a.Pass.Policy()
	if pol.VaultWords != 8 || pol.BackupWords != 10 || pol.MinScore != 3 {
		t.Fatalf("policy %+v", pol)
	}
	p, err := a.Pass.Generate(8)
	if err != nil || strings.Count(p, "-") != 7 {
		t.Fatal(p, err)
	}
	if _, err := a.Pass.Generate(0); err == nil {
		t.Fatal("0 words")
	}
	if s := a.Pass.Estimate(p); !s.OK || s.Score != 4 {
		t.Fatalf("generated %+v", s)
	}
	if s := a.Pass.Estimate(weakPass); s.OK || s.Feedback == nil {
		t.Fatalf("weak %+v", s)
	}
	if s := a.Pass.Estimate(""); s.OK {
		t.Fatal("empty ok")
	}
}
