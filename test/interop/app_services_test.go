package interop_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rafidalhaque/agedesk/internal/app"
	"github.com/rafidalhaque/agedesk/test/testutil"
)

// evRuntime is a minimal app.Runtime that keeps job events.
type evRuntime struct {
	mu   sync.Mutex
	done map[string]any
}

func (r *evRuntime) Emit(event string, data ...any) {
	if (event == app.EventJobDone || event == app.EventJobError) && len(data) > 0 {
		r.mu.Lock()
		defer r.mu.Unlock()
		switch d := data[0].(type) {
		case app.JobDone:
			r.done[d.ID] = d
		case app.JobError:
			r.done[d.ID] = d
		}
	}
}
func (*evRuntime) ClipboardGet() (string, error)              { return "", nil }
func (*evRuntime) ClipboardSet(string) error                  { return nil }
func (*evRuntime) OpenFile(app.FileDialog) (string, error)    { return "", nil }
func (*evRuntime) OpenFiles(app.FileDialog) ([]string, error) { return nil, nil }
func (*evRuntime) OpenDir(app.FileDialog) (string, error)     { return "", nil }
func (*evRuntime) SaveFile(app.FileDialog) (string, error)    { return "", nil }
func (*evRuntime) ShowWindow()                                {}

func (r *evRuntime) wait(t *testing.T, id string) app.JobDone {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		r.mu.Lock()
		d, ok := r.done[id]
		r.mu.Unlock()
		if ok {
			if done, ok := d.(app.JobDone); ok {
				return done
			}
			t.Fatalf("job failed: %+v", d)
		}
	}
	t.Fatal("job timed out")
	return app.JobDone{}
}

// TestAppServicesToCLI: files made by the app's Crypto service (the code the
// Encrypt screen calls) open with the official age CLI.
func TestAppServicesToCLI(t *testing.T) {
	bin := testutil.NeedCLI(t, "age")
	const vaultPass = "correct-horse-battery-staple-orbit"
	dir := t.TempDir()
	a, err := app.New(app.Config{DataDir: filepath.Join(dir, "data"), WorkFactor: 15})
	if err != nil {
		t.Fatal(err)
	}
	rt := &evRuntime{done: map[string]any{}}
	a.Startup(rt)
	defer a.Shutdown()
	if _, err := a.Vault.Create(vaultPass, vaultPass); err != nil {
		t.Fatal(err)
	}
	k, err := a.Keys.Generate("Work", "pq")
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(dir, "keys.txt")
	if err := a.Keys.ExportPlain([]string{k.ID}, vaultPass, keyFile); err != nil {
		t.Fatal(err)
	}

	plain := testutil.Payload(3 << 20)
	file := testutil.WriteFile(t, dir, "report.bin", plain)
	folder := filepath.Join(dir, "contracts")
	os.MkdirAll(filepath.Join(folder, "sub"), 0o755)
	testutil.WriteFile(t, folder, "a.txt", []byte("alpha"))
	testutil.WriteFile(t, filepath.Join(folder, "sub"), "b.txt", []byte("bravo"))
	me := app.RecipientSel{IncludeMyself: true}

	for _, armor := range []bool{false, true} {
		out := filepath.Join(dir, map[bool]string{false: "bin", true: "arm"}[armor])
		os.Mkdir(out, 0o755)
		id, err := a.Crypto.StartEncrypt(app.EncryptRequest{Paths: []string{file, folder}, Recipients: me, Armor: armor, OutDir: out})
		if err != nil {
			t.Fatal(err)
		}
		done := rt.wait(t, id)
		if done.OK != 2 {
			t.Fatalf("%+v", done)
		}
		// File: CLI decrypts to the same bytes.
		enc := filepath.Join(out, "report.bin.age")
		if got := strings.HasPrefix(string(testutil.ReadFile(t, enc)[:12]), "-----BEGIN"); got != armor {
			t.Fatalf("armor=%v but output is armored=%v", armor, got)
		}
		got := testutil.MustRun(t, nil, nil, bin["age"], "-d", "-i", keyFile, enc)
		if !bytes.Equal(got, plain) {
			t.Fatal("CLI plaintext differs")
		}
		// Folder: `age -d | tar -t` lists the files.
		tarOut := testutil.MustRun(t, nil, nil, bin["age"], "-d", "-i", keyFile, filepath.Join(out, "contracts.tar.age"))
		list := testutil.MustRun(t, nil, tarOut, "tar", "-t")
		for _, want := range []string{"contracts/a.txt", "contracts/sub/b.txt"} {
			if !strings.Contains(string(list), want) {
				t.Fatalf("tar -t lacks %s:\n%s", want, list)
			}
		}
	}

	// Passphrase mode: `age -d` asks for it on the terminal.
	pw, err := a.Pass.Generate(10)
	if err != nil {
		t.Fatal(err)
	}
	pdir := filepath.Join(dir, "pw")
	os.Mkdir(pdir, 0o755)
	id, err := a.Crypto.StartEncrypt(app.EncryptRequest{Paths: []string{file}, Passphrase: pw, OutDir: pdir})
	if err != nil {
		t.Fatal(err)
	}
	rt.wait(t, id)
	res := testutil.RunPTY(t, pw, bin["age"], "-d", "-o", filepath.Join(dir, "pw.out"), filepath.Join(pdir, "report.bin.age"))
	if res.Err != nil {
		t.Fatalf("age -d (passphrase): %v %s", res.Err, res.Stderr)
	}
	if !bytes.Equal(testutil.ReadFile(t, filepath.Join(dir, "pw.out")), plain) {
		t.Fatal("passphrase plaintext differs")
	}

	// Text: armored message decrypts with the CLI.
	txt, err := a.Crypto.EncryptText(app.TextRequest{Text: "hello from AgeDesk\n", Recipients: me})
	if err != nil {
		t.Fatal(err)
	}
	got := testutil.MustRun(t, nil, []byte(txt.Armored), bin["age"], "-d", "-i", keyFile)
	if string(got) != "hello from AgeDesk\n" {
		t.Fatalf("text: %q", got)
	}
}
