package nvr

import (
	"bytes"
	"context"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"path/filepath"
	"testing"
)

func TestNVRSecretsExcludedFromHandoff(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	slot := vault.Slot{Namespace: "cctv", Name: "nvr-test:local"}
	secret := []byte("nvr-only-mock-secret-42")
	if e = slot.Put(ctx, db, []byte(`{"user":"field-tech","password":"nvr-only-mock-secret-42"}`)); e != nil {
		t.Fatal(e)
	}
	cipher, e := slot.Cipher(ctx, db)
	if e != nil || bytes.Contains(cipher, secret) || len(cipher) == 0 {
		t.Fatal("vault plaintext")
	}
	b, e := projectio.Export(ctx, db, storage.Project{ID: "default", Name: "测试现场"})
	if e != nil || bytes.Contains(b, secret) || bytes.Contains(b, []byte("vault-cctv")) || bytes.Contains(b, []byte("nvr-test:local")) {
		t.Fatal("unsafe project handoff", e)
	}
}
