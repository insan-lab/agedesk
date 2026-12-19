package plugins

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"
	"filippo.io/age/plugin"
)

// The test binary doubles as a fake plugin "age-plugin-uitest" (as in M1's
// /tmp/m1/probe/uiplug): when AGEDESK_FAKE_PLUGIN=1 it runs the plugin
// protocol instead of the tests.
func TestMain(m *testing.M) {
	if os.Getenv("AGEDESK_FAKE_PLUGIN") == "1" {
		os.Exit(fakePluginMain())
	}
	os.Exit(m.Run())
}

var fp *plugin.Plugin

type fakeIdentity struct{ inner age.Identity }

func (i fakeIdentity) Unwrap(s []*age.Stanza) ([]byte, error) {
	pin, err := fp.RequestValue("enter PIN for test token", true)
	if err != nil {
		return nil, err
	}
	if pin != "1234" {
		return nil, fmt.Errorf("wrong PIN")
	}
	ok, err := fp.Confirm("really use the token?", "yes", "no")
	if err != nil || !ok {
		return nil, fmt.Errorf("not confirmed")
	}
	fp.DisplayMessage("touch your token now")
	if os.Getenv("AGEDESK_FAKE_SLEEP") == "1" {
		time.Sleep(5500 * time.Millisecond)
	}
	return i.inner.Unwrap(s)
}

func fakePluginMain() int {
	var err error
	fp, err = plugin.New("uitest")
	if err != nil {
		return 1
	}
	fp.HandleIdentity(func(data []byte) (age.Identity, error) {
		k, err := age.ParseHybridIdentity(string(data))
		if err != nil {
			return nil, err
		}
		return fakeIdentity{k}, nil
	})
	return fp.Main()
}

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

// installFakePlugin copies the test binary into a temp dir as
// age-plugin-uitest and puts only that dir on PATH.
func installFakePlugin(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dst := filepath.Join(dir, exeName("age-plugin-uitest"))
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
	t.Setenv("PATH", dir)
	t.Setenv("AGEDESK_FAKE_PLUGIN", "1")
	return dst
}

func TestSanitizeEnv(t *testing.T) {
	t.Setenv("AGEDEBUG", "plugin")
	if !SanitizeEnv() {
		t.Error("expected true")
	}
	if _, ok := os.LookupEnv("AGEDEBUG"); ok {
		t.Error("AGEDEBUG still set")
	}
	if SanitizeEnv() {
		t.Error("expected false")
	}
}

func TestValidNameAndPluginName(t *testing.T) {
	for n, ok := range map[string]bool{"yubikey": true, "a.b_c+d-1": true, "": false, "a/b": false, "a b": false, "é": false} {
		if ValidName(n) != ok {
			t.Errorf("ValidName(%q)", n)
		}
	}
	if pluginName(exeName("age-plugin-Foo")) != "foo" {
		t.Error("lowercase name")
	}
	if pluginName("age-plugin-") != "" || pluginName("other") != "" || pluginName(exeName("age-plugin-a b")) != "" {
		t.Error("bad names accepted")
	}
	if runtime.GOOS == "windows" && pluginName("age-plugin-x.txt") != "" {
		t.Error("non-exe accepted on windows")
	}
}

func TestDiscover(t *testing.T) {
	d1, d2 := t.TempDir(), t.TempDir()
	write := func(dir, name string, mode os.FileMode, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	foo := write(d1, exeName("age-plugin-foo"), 0o755, "foo1")
	write(d2, exeName("age-plugin-foo"), 0o755, "foo2")
	write(d2, exeName("age-plugin-bar"), 0o755, "bar")
	write(d1, "age-plugin-bad name", 0o755, "x")
	write(d1, "not-a-plugin", 0o755, "x")
	if runtime.GOOS != "windows" {
		write(d1, "age-plugin-noexec", 0o644, "x")
	}
	os.Mkdir(filepath.Join(d1, exeName("age-plugin-dir")), 0o755)

	ps, err := DiscoverIn([]string{"relative/dir", d1, "", d2, filepath.Join(d1, "missing")})
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].Name != "bar" || ps[1].Name != "foo" {
		t.Fatalf("got %+v", ps)
	}
	if ps[1].Path != foo || len(ps[1].Shadowed) != 1 {
		t.Errorf("foo: %+v", ps[1])
	}
	want, _ := HashFile(foo)
	if ps[1].SHA256 != want || len(want) != 64 {
		t.Error("hash")
	}
	if _, err := HashFile(filepath.Join(d1, "missing")); err == nil {
		t.Error("hash of missing file")
	}

	t.Setenv("PATH", d2+string(os.PathListSeparator)+d1)
	ps, _ = Discover()
	if len(ps) != 2 || ps[1].Path != filepath.Join(d2, exeName("age-plugin-foo")) {
		t.Errorf("Discover: %+v", ps)
	}
	p, err := Resolve("foo")
	if err != nil || p.Path != filepath.Join(d2, exeName("age-plugin-foo")) {
		t.Errorf("Resolve: %v %+v", err, p)
	}
	if _, err := Resolve("nope"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	if _, err := Resolve("a/b"); !errors.Is(err, ErrInvalidName) {
		t.Error(err)
	}
}

func TestTrustStore(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	os.Mkdir(bin, 0o755)
	pp := filepath.Join(bin, exeName("age-plugin-foo"))
	os.WriteFile(pp, []byte("v1"), 0o755)
	t.Setenv("PATH", bin)

	path := TrustPath(filepath.Join(dir, "data"))
	ts, err := LoadTrust(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ts.Require("foo")
	var te *PluginTrustError
	if !errors.Is(err, ErrNotTrusted) || !errors.As(err, &te) || te.Plugin.Path != pp {
		t.Fatalf("first use: %v", err)
	}
	if !strings.Contains(err.Error(), "foo") {
		t.Error(err.Error())
	}
	if err := ts.Approve(te.Plugin); err != nil {
		t.Fatal(err)
	}
	if p, err := ts.Require("foo"); err != nil || p.Name != "foo" {
		t.Fatalf("approved: %v", err)
	}
	if e, ok := ts.Entry("foo"); !ok || e.Path != pp || e.ApprovedAt.IsZero() {
		t.Error("Entry")
	}
	if len(ts.Entries()) != 1 {
		t.Error("Entries")
	}
	// Reload from disk.
	ts2, err := LoadTrust(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts2.Require("foo"); err != nil {
		t.Errorf("reloaded: %v", err)
	}
	// Binary changes → re-prompt.
	os.WriteFile(pp, []byte("v2"), 0o755)
	if _, err := ts2.Require("foo"); !errors.Is(err, ErrTrustChanged) {
		t.Errorf("changed: %v", err)
	}
	if _, err := ts2.Require("missing"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	if err := ts2.Approve(Plugin{Name: "x"}); !errors.Is(err, ErrInvalidName) {
		t.Error(err)
	}
	if err := ts2.Revoke("foo"); err != nil {
		t.Fatal(err)
	}
	if err := ts2.Revoke("foo"); err != nil {
		t.Fatal(err)
	}
	if ts2.Status(Plugin{Name: "foo"}) != TrustUnknown {
		t.Error("revoked")
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Errorf("perm %v", fi.Mode())
		}
	}
	os.WriteFile(path, []byte("nonsense"), 0o600)
	if _, err := LoadTrust(path); !errors.Is(err, ErrTrustCorrupt) {
		t.Error(err)
	}
}

// promptLog collects prompts and answers them with a script.
type promptLog struct {
	mu      sync.Mutex
	prompts []Prompt
	ch      chan Prompt
}

func newPromptLog() *promptLog { return &promptLog{ch: make(chan Prompt, 32)} }

func (l *promptLog) emit(p Prompt) {
	l.mu.Lock()
	l.prompts = append(l.prompts, p)
	l.mu.Unlock()
	l.ch <- p
}

func (l *promptLog) kinds() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []string
	for _, p := range l.prompts {
		out = append(out, string(p.Kind))
	}
	return out
}

func encryptPQ(t *testing.T) (*age.HybridIdentity, []byte) {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	w, _ := age.Encrypt(&b, id.Recipient())
	io.WriteString(w, "secret message")
	w.Close()
	return id, b.Bytes()
}

func TestBridgeWithFakePlugin(t *testing.T) {
	installFakePlugin(t)
	t.Setenv("AGEDESK_FAKE_SLEEP", "1")
	nat, ct := encryptPQ(t)

	l := newPromptLog()
	b := NewBridge(context.Background(), l.emit)
	go func() {
		for p := range l.ch {
			switch p.Kind {
			case KindSecret:
				if p.Plugin != "uitest" || p.Text != "enter PIN for test token" {
					t.Errorf("prompt: %+v", p)
				}
				b.Respond(p.ID, Response{Value: "1234"})
			case KindConfirm:
				if p.Yes != "yes" || p.No != "no" {
					t.Errorf("confirm: %+v", p)
				}
				b.Respond(p.ID, Response{Yes: true})
			}
		}
	}()
	pid, err := plugin.NewIdentity(plugin.EncodeIdentity("uitest", []byte(nat.String())), b.ClientUI())
	if err != nil {
		t.Fatal(err)
	}
	r, err := age.Decrypt(bytes.NewReader(ct), pid)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(r)
	if string(got) != "secret message" {
		t.Fatal("bad plaintext")
	}
	time.Sleep(50 * time.Millisecond)
	k := strings.Join(l.kinds(), ",")
	if k != "secret,confirm,message,waiting" {
		t.Errorf("prompt order: %s", k)
	}
	if b.Pending() != 0 {
		t.Error("pending left")
	}
}

func TestBridgeCancel(t *testing.T) {
	installFakePlugin(t)
	nat, ct := encryptPQ(t)
	l := newPromptLog()
	b := NewBridge(nil, l.emit)
	go func() {
		for p := range l.ch {
			if p.Kind == KindSecret {
				if err := b.Cancel(p.ID); err != nil {
					t.Error(err)
				}
			}
		}
	}()
	pid, _ := plugin.NewIdentity(plugin.EncodeIdentity("uitest", []byte(nat.String())), b.ClientUI())
	if _, err := age.Decrypt(bytes.NewReader(ct), pid); err == nil {
		t.Fatal("expected failure after cancel")
	}
	time.Sleep(20 * time.Millisecond)
	if k := strings.Join(l.kinds(), ","); k != "secret,error" {
		t.Errorf("kinds: %s", k)
	}
	l.mu.Lock()
	last := l.prompts[len(l.prompts)-1]
	l.mu.Unlock()
	if last.Ref != l.prompts[0].ID || !strings.Contains(last.Text, "cancelled") {
		t.Errorf("error prompt: %+v", last)
	}
}

func TestBridgeWrongPIN(t *testing.T) {
	installFakePlugin(t)
	nat, ct := encryptPQ(t)
	l := newPromptLog()
	b := NewBridge(context.Background(), l.emit)
	go func() {
		for p := range l.ch {
			if p.Kind == KindSecret {
				b.Respond(p.ID, Response{Value: "0000"})
			}
		}
	}()
	pid, _ := plugin.NewIdentity(plugin.EncodeIdentity("uitest", []byte(nat.String())), b.ClientUI())
	_, err := age.Decrypt(bytes.NewReader(ct), pid)
	if err == nil || !strings.Contains(err.Error(), "wrong PIN") {
		t.Errorf("wrong PIN: %v", err)
	}
}

func TestBridgeUnit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	l := newPromptLog()
	b := NewBridge(ctx, l.emit)
	ui := b.ClientUI()

	if err := b.Respond(99, Response{}); !errors.Is(err, ErrUnknownPrompt) {
		t.Error(err)
	}
	// Public value.
	go func() { p := <-l.ch; b.Respond(p.ID, Response{Value: "v"}) }()
	if v, err := ui.RequestValue("x", "name?", false); err != nil || v != "v" {
		t.Error(v, err)
	}
	// Confirm no.
	go func() { p := <-l.ch; b.Respond(p.ID, Response{Yes: false}) }()
	if y, err := ui.Confirm("x", "ok?", "yes", ""); err != nil || y {
		t.Error(y, err)
	}
	// Confirm cancelled.
	go func() { p := <-l.ch; b.Cancel(p.ID); <-l.ch }()
	if _, err := ui.Confirm("x", "ok?", "yes", "no"); !errors.Is(err, ErrCancelled) {
		t.Error(err)
	}
	// CancelAll.
	done := make(chan error)
	go func() { _, err := ui.RequestValue("x", "pin", true); done <- err }()
	<-l.ch
	for b.Pending() == 0 {
		time.Sleep(time.Millisecond)
	}
	b.CancelAll()
	if err := <-done; !errors.Is(err, ErrCancelled) {
		t.Error(err)
	}
	<-l.ch // error prompt
	// Context cancellation.
	go func() { _, err := ui.RequestValue("x", "pin", true); done <- err }()
	<-l.ch
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	<-l.ch
	// Message and wait timer don't block.
	if err := ui.DisplayMessage("x", "hello"); err != nil {
		t.Error(err)
	}
	ui.WaitTimer("x")
	if p := <-l.ch; p.Kind != KindMessage || p.Text != "hello" {
		t.Error(p)
	}
	if p := <-l.ch; p.Kind != KindWaiting {
		t.Error(p)
	}
	// Closed bridge.
	b2 := NewBridge(context.Background(), nil)
	b2.Close()
	if _, err := b2.ClientUI().RequestValue("x", "y", true); !errors.Is(err, ErrBridgeClosed) {
		t.Error(err)
	}
}
