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

// TestCLIToAppServices: files made by the official age CLI (keys, armor,
// `age -p`, a folder piped through tar) open through the Decrypt services
// (the code the Decrypt screen calls), and so does text.
func TestCLIToAppServices(t *testing.T) {
	bin := testutil.NeedCLI(t, "age", "age-keygen")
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
	// A key made by age-keygen (classic), imported like a user would.
	keyFile := filepath.Join(dir, "cli-keys.txt")
	gen := testutil.MustRun(t, nil, nil, bin["age-keygen"], "-o", keyFile)
	_ = gen
	pub := strings.TrimSpace(string(testutil.MustRun(t, nil, nil, bin["age-keygen"], "-y", keyFile)))
	if _, err := a.Keys.ImportFile(keyFile, app.ImportOptions{}); err != nil {
		t.Fatal(err)
	}

	plain := testutil.Payload(2 << 20)
	src := testutil.WriteFile(t, dir, "report.bin", plain)
	decrypt := func(req app.DecryptRequest) app.JobDone {
		t.Helper()
		id, err := a.Crypto.StartDecrypt(req)
		if err != nil {
			t.Fatal(err)
		}
		d := rt.wait(t, id)
		if d.Failed != 0 {
			t.Fatalf("%+v", d)
		}
		return d
	}

	for _, armor := range []bool{false, true} {
		args := []string{"-r", pub, "-o", filepath.Join(dir, "cli.age"), src}
		if armor {
			args = append([]string{"-a"}, args...)
		}
		testutil.MustRun(t, nil, nil, bin["age"], args...)
		os.Remove(filepath.Join(dir, "cli.out"))
		out := filepath.Join(dir, "o"+map[bool]string{false: "b", true: "a"}[armor])
		os.Mkdir(out, 0o755)
		d := decrypt(app.DecryptRequest{Paths: []string{filepath.Join(dir, "cli.age")}, OutDir: out})
		if got := testutil.ReadFile(t, filepath.Join(out, "cli")); !bytes.Equal(got, plain) {
			t.Fatalf("armor=%v: plaintext differs", armor)
		}
		if r := d.Results[0]; r.OpenedWith == "" || r.OpenedClass == "unknown" {
			t.Fatalf("%+v", r)
		}
	}

	// age -p: the services ask for the passphrase (no key needed).
	pass := "correct horse battery staple two"
	res := testutil.RunPTY(t, pass, bin["age"], "-p", "-o", filepath.Join(dir, "pw.age"), src)
	if res.Err != nil {
		t.Fatalf("age -p: %v %s", res.Err, res.Stderr)
	}
	pw := filepath.Join(dir, "pw.age")
	if _, err := a.Crypto.StartDecrypt(app.DecryptRequest{Paths: []string{pw}}); err == nil || !strings.Contains(err.Error(), "passphrase-required") {
		t.Fatalf("want passphrase-required: %v", err)
	}
	d := decrypt(app.DecryptRequest{Paths: []string{pw}, Passphrase: pass})
	if got := testutil.ReadFile(t, filepath.Join(dir, "pw")); !bytes.Equal(got, plain) {
		t.Fatal("age -p plaintext differs")
	}
	if d.Results[0].OpenedClass != "passphrase" {
		t.Fatalf("%+v", d.Results[0])
	}
	if got, err := a.Crypto.Preview(pw, pass); err == nil {
		t.Fatalf("binary data was previewed: %+v", got)
	}

	// A folder: tar | age, then "Extract folder".
	folder := filepath.Join(dir, "contracts")
	os.MkdirAll(filepath.Join(folder, "sub"), 0o755)
	testutil.WriteFile(t, folder, "a.txt", []byte("alpha"))
	testutil.WriteFile(t, filepath.Join(folder, "sub"), "b.txt", []byte("bravo"))
	tarball := testutil.MustRun(t, nil, nil, "tar", "-C", dir, "-c", "contracts")
	testutil.MustRun(t, nil, tarball, bin["age"], "-r", pub, "-o", filepath.Join(dir, "contracts.tar.age"))
	os.RemoveAll(folder)
	d = decrypt(app.DecryptRequest{Paths: []string{filepath.Join(dir, "contracts.tar.age")}, Extract: true})
	if r := d.Results[0]; r.Kind != "folder" || r.Files != 2 || string(testutil.ReadFile(t, filepath.Join(folder, "sub", "b.txt"))) != "bravo" {
		t.Fatalf("%+v", r)
	}

	// Text: `age -a` output pasted into the text tab.
	armored := testutil.MustRun(t, nil, []byte("pasted message\n"), bin["age"], "-a", "-r", pub)
	got, err := a.Crypto.DecryptText(app.DecryptTextRequest{Text: string(armored)})
	if err != nil || got.Text != "pasted message\n" {
		t.Fatalf("%+v %v", got, err)
	}
	// Inspect agrees with the CLI's recipient count and finds my key.
	r, err := a.Crypto.Inspect(filepath.Join(dir, "cli.age"))
	if err != nil || r.Recipients != 1 || len(r.Matches) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}
