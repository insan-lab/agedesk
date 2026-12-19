package app

import (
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
	"github.com/rafidalhaque/agedesk/internal/crypt"
	"github.com/rafidalhaque/agedesk/internal/plugins"
)

// The test binary doubles as a fake plugin "age-plugin-uitest" (like the
// one in internal/plugins): with AGEDESK_FAKE_PLUGIN=1 it speaks the plugin
// protocol, asks for a PIN ("1234"), asks to confirm and shows a message.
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
		return nil, errWrongPIN
	}
	ok, err := fp.Confirm("really use the token?", "yes", "no")
	if err != nil || !ok {
		return nil, errNotConfirmed
	}
	fp.DisplayMessage("touch your token now")
	return i.inner.Unwrap(s)
}

type constErr string

func (e constErr) Error() string { return string(e) }

const (
	errWrongPIN     = constErr("wrong PIN")
	errNotConfirmed = constErr("not confirmed")
)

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

// installFakePlugin puts a copy of the test binary on PATH as age-plugin-uitest.
func installFakePlugin(t *testing.T) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "age-plugin-uitest"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := t.TempDir()
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
	t.Setenv("PATH", dir)
	t.Setenv("AGEDESK_FAKE_PLUGIN", "1")
}

// answerPrompts plays the dialog: it answers plugin:prompt events as the
// UI would, through Plugins.Respond / Cancel, and records what it saw.
type answerPrompts struct {
	mu   sync.Mutex
	seen []plugins.Prompt
	stop chan struct{}
}

func (p *answerPrompts) kinds() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var k []string
	for _, x := range p.seen {
		k = append(k, string(x.Kind))
	}
	return strings.Join(k, ",")
}

func playDialogs(a *App, rt *fakeRuntime, answer func(plugins.Prompt) (PromptAnswer, bool)) *answerPrompts {
	p := &answerPrompts{stop: make(chan struct{})}
	go func() {
		done := 0
		for {
			select {
			case <-p.stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
			rt.mu.Lock()
			var batch []plugins.Prompt
			for _, e := range rt.log[done:] {
				if e.event != EventPluginPrompt || len(e.data) == 0 {
					continue
				}
				if pr, ok := e.data[0].(plugins.Prompt); ok {
					batch = append(batch, pr)
				}
			}
			done = len(rt.log)
			rt.mu.Unlock()
			for _, pr := range batch {
				p.mu.Lock()
				p.seen = append(p.seen, pr)
				p.mu.Unlock()
				if ans, ok := answer(pr); ok {
					if ans.Cancel {
						a.Plugins.Cancel(pr.ID)
					} else {
						a.Plugins.Respond(pr.ID, ans)
					}
				}
			}
		}
	}()
	return p
}

// pluginSetup makes a vault whose only key is a plugin key wrapping a
// hybrid key, and a file locked for that key.
func pluginSetup(t *testing.T, approve bool) (a *App, rt *fakeRuntime, enc, plain string) {
	t.Helper()
	installFakePlugin(t)
	a, rt = newUnlocked(t)
	h, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Keys.ImportText(plugin.EncodeIdentity("uitest", []byte(h.String())), ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if approve {
		ps, err := a.Plugins.List()
		if err != nil || len(ps) != 1 {
			t.Fatalf("plugins %v %v", ps, err)
		}
		if err := a.Plugins.Approve("uitest", ps[0].SHA256); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	plain = write(t, dir, "token.txt", "opened by the token")
	enc, err = crypt.EncryptFile(nil, plain, "", []age.Recipient{h.Recipient()}, crypt.FileOptions{})
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(plain)
	return a, rt, enc, plain
}

func TestPluginPromptRoundTrip(t *testing.T) {
	a, rt, enc, plain := pluginSetup(t, true)
	pd := playDialogs(a, rt, func(p plugins.Prompt) (PromptAnswer, bool) {
		switch p.Kind {
		case plugins.KindSecret:
			return PromptAnswer{Value: "1234"}, true
		case plugins.KindConfirm:
			return PromptAnswer{Yes: true}, true
		}
		return PromptAnswer{}, false
	})
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	if e != nil || d.OK != 1 {
		t.Fatalf("%+v %+v", d, e)
	}
	if mustRead(t, plain) != "opened by the token" || d.Results[0].OpenedClass != "unknown" {
		t.Fatalf("%+v", d.Results[0])
	}
	time.Sleep(50 * time.Millisecond)
	if k := pd.kinds(); k != "secret,confirm,message" {
		t.Fatalf("prompts: %s", k)
	}
	pd.mu.Lock()
	first := pd.seen[0]
	pd.mu.Unlock()
	if first.Plugin != "uitest" || first.Text != "enter PIN for test token" {
		t.Fatalf("%+v", first)
	}
	if a.bridge.Pending() != 0 {
		t.Fatal("prompt left pending")
	}
	close(pd.stop)
	// The same PIN, entered wrong: the plugin fails and the UI says so.
	os.Remove(plain)
	pd2 := playDialogs(a, rt, func(p plugins.Prompt) (PromptAnswer, bool) {
		if p.Kind == plugins.KindSecret {
			return PromptAnswer{Value: "0000"}, true
		}
		return PromptAnswer{}, false
	})
	defer close(pd2.stop)
	d, e = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	if k := firstError(t, d, e); k.Kind != "plugin-failed" || k.Params["plugin"] != "uitest" {
		t.Fatalf("wrong PIN: %+v", k)
	}
}

func TestPluginPromptCancelled(t *testing.T) {
	a, rt, enc, plain := pluginSetup(t, true)
	pd := playDialogs(a, rt, func(p plugins.Prompt) (PromptAnswer, bool) {
		if p.Kind == plugins.KindSecret {
			return PromptAnswer{Cancel: true}, true // the dialog's Cancel
		}
		return PromptAnswer{}, false
	})
	defer close(pd.stop)
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	if k := firstError(t, d, e); k.Kind != "plugin-failed" && k.Kind != "canceled" {
		t.Fatalf("%+v", k)
	}
	if _, err := os.Stat(plain); err == nil {
		t.Fatal("output left")
	}
	if a.bridge.Pending() != 0 {
		t.Fatal("pending")
	}
}

// Cancel on the progress dialog while a PIN is being asked ends the job
// and closes the prompt.
func TestPluginJobCancelWhileAsking(t *testing.T) {
	a, rt, enc, _ := pluginSetup(t, true)
	pd := playDialogs(a, rt, func(plugins.Prompt) (PromptAnswer, bool) { return PromptAnswer{}, false })
	defer close(pd.stop)
	id, err := a.Crypto.StartDecrypt(DecryptRequest{Paths: []string{enc}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400 && a.bridge.Pending() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if a.bridge.Pending() != 1 {
		t.Fatal("no PIN prompt")
	}
	a.Crypto.Cancel(id)
	d, e := waitJob(t, rt, id)
	if e == nil || e.Error.Kind != "canceled" {
		t.Fatalf("%+v %+v", d, e)
	}
	if a.bridge.Pending() != 0 {
		t.Fatal("pending")
	}
}

func TestPluginNotApprovedOrMissing(t *testing.T) {
	a, rt, enc, _ := pluginSetup(t, false)
	d, e := runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	k := firstError(t, d, e)
	if k.Kind != "plugin-not-trusted" || k.Params["plugin"] != "uitest" || k.Params["sha256"] == "" {
		t.Fatalf("not approved: %+v", k)
	}
	if a.bridge.Pending() != 0 || rt.count(EventPluginPrompt) != 0 {
		t.Fatal("an unapproved plugin was run")
	}
	// The plugin disappears: "needs your hardware key".
	t.Setenv("PATH", t.TempDir())
	d, e = runDecrypt(t, a, rt, DecryptRequest{Paths: []string{enc}})
	if k := firstError(t, d, e); k.Kind != "needs-plugin" || k.Params["plugin"] != "uitest" {
		t.Fatalf("missing: %+v", k)
	}
}
