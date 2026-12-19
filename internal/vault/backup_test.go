package vault

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rafidalhaque/agedesk/internal/keys"
)

func TestRecordBackupPersists(t *testing.T) {
	v, dir := newVault(t)
	k, err := keys.GeneratePQ("Work key")
	if err != nil {
		t.Fatal(err)
	}
	info, err := v.AddKey(k)
	if err != nil {
		t.Fatal(err)
	}
	if info.BackedUp || info.Backup != nil {
		t.Fatal("new key must not be backed up")
	}
	if err := v.RecordBackup(info.ID, BackupPaper, false); err != nil {
		t.Fatal(err)
	}
	ks, _ := v.Keys()
	if !ks[0].BackedUp || ks[0].Backup == nil || ks[0].Backup.Kind != BackupPaper || !ks[0].Backup.TestedAt.IsZero() {
		t.Fatalf("after RecordBackup: %+v", ks[0])
	}
	if err := v.RecordBackupTest(info.ID); err != nil {
		t.Fatal(err)
	}
	// Persisted across lock/unlock.
	v.Lock()
	v2 := Open(dir)
	if err := v2.Unlock(pass); err != nil {
		t.Fatal(err)
	}
	ks, _ = v2.Keys()
	b := ks[0].Backup
	if b == nil || b.Kind != BackupPaper || b.TestedAt.IsZero() || b.Time.IsZero() {
		t.Fatalf("after reopen: %+v", b)
	}
	// The returned info is a copy.
	b.Kind = "x"
	ks, _ = v2.Keys()
	if ks[0].Backup.Kind != BackupPaper {
		t.Fatal("KeyInfo.Backup aliases vault state")
	}
	// Unmarking clears the details; marking again records "confirmed".
	if err := v2.SetBackedUp(info.ID, false); err != nil {
		t.Fatal(err)
	}
	ks, _ = v2.Keys()
	if ks[0].BackedUp || ks[0].Backup != nil {
		t.Fatalf("after unmark: %+v", ks[0])
	}
	if err := v2.SetBackedUp(info.ID, true); err != nil {
		t.Fatal(err)
	}
	ks, _ = v2.Keys()
	if ks[0].Backup == nil || ks[0].Backup.Kind != BackupConfirmed {
		t.Fatalf("after mark: %+v", ks[0].Backup)
	}
	// A test without an earlier record counts as a file backup.
	v2.SetBackedUp(info.ID, false)
	v2.RecordBackupTest(info.ID)
	ks, _ = v2.Keys()
	if ks[0].Backup == nil || ks[0].Backup.Kind != BackupFile || ks[0].Backup.TestedAt.IsZero() {
		t.Fatalf("test only: %+v", ks[0].Backup)
	}
	if err := v2.RecordBackup("NOPE", BackupFile, true); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestBackupInfoSSH(t *testing.T) {
	v, dir := newVault(t)
	info, err := v.AddKey(sshKey(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.RecordBackup(info.ID, BackupFile, true); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	v2 := Open(dir)
	if err := v2.Unlock(pass); err != nil {
		t.Fatal(err)
	}
	ks, _ := v2.Keys()
	if ks[0].Backup == nil || ks[0].Backup.Kind != BackupFile || ks[0].Backup.TestedAt.IsZero() {
		t.Fatalf("ssh backup info lost: %+v", ks[0])
	}
}

func TestMoveAside(t *testing.T) {
	v, dir := newVault(t)
	if _, err := v.AddKey(sshKey(t, nil)); err != nil {
		t.Fatal(err)
	}
	k, _ := keys.GeneratePQ("k")
	if _, err := v.AddKey(k); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "contacts.json")
	os.WriteFile(other, []byte("{}"), 0o600)
	v.now = func() time.Time { return time.Date(2026, 5, 4, 3, 2, 1, 0, time.Local) }

	dest, err := v.MoveAside()
	if err != nil {
		t.Fatal(err)
	}
	if v.IsUnlocked() || v.Exists() {
		t.Fatal("vault still unlocked / present")
	}
	if filepath.Base(dest) != "old-vault-20260504-030201" {
		t.Fatalf("dest = %s", dest)
	}
	moved, _ := os.ReadDir(dest)
	var names []string
	for _, e := range moved {
		names = append(names, e.Name())
	}
	got := strings.Join(names, ",")
	for _, want := range []string{FileName, BackupName, IndexName, "ssh-"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s not moved (got %s)", want, got)
		}
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("contacts.json must stay")
	}
	// The moved vault still opens with the old passphrase.
	old := Open(dest)
	if err := old.Unlock(pass); err != nil {
		t.Fatalf("moved vault: %v", err)
	}
	if ks, _ := old.Keys(); len(ks) != 2 {
		t.Fatalf("moved vault has %d keys", len(ks))
	}
	old.Lock()
	// A new vault can be created; a second move gets a distinct folder.
	if err := v.Create([]byte("another passphrase two"), Options{WorkFactor: wf}); err != nil {
		t.Fatal(err)
	}
	dest2, err := v.MoveAside()
	if err != nil || dest2 == dest {
		t.Fatalf("second move: %v %s", err, dest2)
	}
	if _, err := v.MoveAside(); !errors.Is(err, ErrNoVault) {
		t.Fatalf("no vault: %v", err)
	}
}

func TestRecordBackupsAllOrNone(t *testing.T) {
	v, _ := newVault(t)
	var ids []string
	for _, l := range []string{"a", "b"} {
		k, _ := keys.GeneratePQ(l)
		info, err := v.AddKey(k)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, info.ID)
	}
	if err := v.RecordBackups([]string{ids[0], "NOPE"}, BackupFile); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("err = %v", err)
	}
	if ks, _ := v.Keys(); ks[0].BackedUp {
		t.Fatal("partial update")
	}
	if err := v.RecordBackups(ids, BackupFile); err != nil {
		t.Fatal(err)
	}
	if ks, _ := v.Keys(); !ks[0].BackedUp || !ks[1].BackedUp {
		t.Fatalf("not recorded: %+v", ks)
	}
}
