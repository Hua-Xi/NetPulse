package ai

import (
	"bytes"
	"context"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"path/filepath"
	"testing"
)

func TestLegacyKeyMigratesWithoutReentry(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	const key = "legacy-secret-42"
	cipher, e := vault.Seal([]byte(key))
	if e != nil {
		t.Fatal(e)
	}
	p := Preset{Name: "legacy", Protocol: "openai", BaseURL: "https://example.invalid", Model: "test", HasKey: true}
	if e = db.PutDocument(ctx, "ai-preset", p.Name, savedPreset{Config: p, Cipher: cipher}); e != nil {
		t.Fatal(e)
	}
	s := Presets{Store: db}
	if _, e = s.Settings(ctx); e != nil {
		t.Fatal(e)
	}
	var rec savedPreset
	if e = db.Document(ctx, "ai-preset", p.Name, &rec); e != nil || len(rec.Cipher) != 0 {
		t.Fatal("legacy copy retained", e)
	}
	got, e := slot(p.Name).Cipher(ctx, db)
	if e != nil || !bytes.Equal(cipher, got) || bytes.Contains(got, []byte(key)) {
		t.Fatal("encrypted slot missing")
	}
	_, recovered, e := s.load(ctx, p.Name)
	if e != nil || recovered != key {
		t.Fatal("key migration failed")
	}
}
