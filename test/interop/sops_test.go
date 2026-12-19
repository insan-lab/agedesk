package interop_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rafidalhaque/agedesk/internal/keys"
	"github.com/rafidalhaque/agedesk/internal/recipients"
	"github.com/rafidalhaque/agedesk/test/testutil"
)

// TestSOPSCommaList checks OQ-35: the comma list from recipients.CommaList,
// including SSH keys, is accepted by sops (--age) and every recipient can
// decrypt (a PQ key from a keys.txt written by keys.AppendToSOPS, an
// ssh-ed25519 and an ssh-rsa key via SOPS_AGE_SSH_PRIVATE_KEY_FILE).
func TestSOPSCommaList(t *testing.T) {
	bins := testutil.NeedCLI(t, "sops")
	dir := t.TempDir()

	pq, err := keys.GeneratePQ("sops pq")
	if err != nil {
		t.Fatal(err)
	}
	ed := testutil.SSHEd25519(t, "ed@test")
	rsa := testutil.SSHRSA(t, 2048, "rsa@test")

	var rs []*recipients.Recipient
	for _, s := range []string{pq.Public, ed.Pub, rsa.Pub} {
		r, err := recipients.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		rs = append(rs, r)
	}
	list := recipients.CommaList(rs)
	if strings.Count(list, ",") != 2 {
		t.Fatalf("comma list: %q", list)
	}

	plain := testutil.WriteFile(t, dir, "a.yaml", []byte("secret: hello\n"))
	enc := testutil.MustRun(t, nil, nil, bins["sops"], "encrypt", "--age", list, plain)
	encPath := testutil.WriteFile(t, dir, "a.enc.yaml", enc)
	if got := strings.Count(string(enc), "recipient:"); got != 3 {
		t.Fatalf("sops wrapped for %d recipients, want 3", got)
	}

	keysPath := filepath.Join(dir, "keys.txt")
	if _, err := keys.AppendToSOPS(keysPath, []*keys.Key{pq}); err != nil {
		t.Fatal(err)
	}
	none := filepath.Join(dir, "none.txt")
	cases := map[string][]string{
		"pq keys.txt": {"SOPS_AGE_KEY_FILE=" + keysPath, "SOPS_AGE_SSH_PRIVATE_KEY_FILE=" + none},
		"ssh-ed25519": {"SOPS_AGE_KEY_FILE=" + none, "SOPS_AGE_SSH_PRIVATE_KEY_FILE=" + testutil.WriteFile(t, dir, "id_ed", ed.PEM)},
		"ssh-rsa":     {"SOPS_AGE_KEY_FILE=" + none, "SOPS_AGE_SSH_PRIVATE_KEY_FILE=" + testutil.WriteFile(t, dir, "id_rsa", rsa.PEM)},
	}
	for name, env := range cases {
		out := testutil.MustRun(t, append(env, "HOME="+dir), nil, bins["sops"], "decrypt", encPath)
		if !strings.Contains(string(out), "secret: hello") {
			t.Errorf("%s: decrypt output %q", name, out)
		}
	}
}
