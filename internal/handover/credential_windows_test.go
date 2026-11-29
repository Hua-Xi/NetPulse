package handover

import (
	"bytes"
	"context"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultCannotEnterCustomerArchive(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, e := storage.Open(filepath.Join(dir, "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	const password = "only-test-fake-password-778899"
	if e := (vault.Slot{Namespace: "cctv", Name: "camera-test"}).Put(ctx, db, []byte(`{"user":"fixture","password":"`+password+`"}`)); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(dir, "handover.zip")
	if e = Archive(ctx, db, "测试", "", path); e != nil {
		t.Fatal(e)
	}
	original, _ := os.ReadFile(path)
	for k, v := range unzip(t, original) {
		if bytes.Contains(v, []byte(password)) {
			t.Fatal(k)
		}
	}
	if _, e = db.Archive(ctx, []scanner.Host{{Address: "192.0.2.33", State: "up", Name: password}}, "2026-01-01T00:00:00Z"); e != nil {
		t.Fatal(e)
	}
	if e = Archive(ctx, db, "测试", "", path); e == nil {
		t.Fatal("accepted credential pasted into asset name")
	}
	out, _ := os.ReadFile(path)
	if !bytes.Equal(out, original) {
		t.Fatal("failed export replaced a good archive")
	}
}
