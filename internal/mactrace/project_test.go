package mactrace

import (
	"context"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"path/filepath"
	"testing"
	"time"
)

func TestAssetIPLookupAndCollision(t *testing.T) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "site.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	const ip = "192.0.2.229"
	for i, m := range []string{wanted, "02:00:00:00:01:22"} {
		_, e = db.Archive(context.Background(), []scanner.Host{{Address: ip, MAC: m, State: "up"}}, time.Now().UTC().Format(time.RFC3339))
		if e != nil {
			t.Fatal(e)
		}
		v, e := targetMAC(context.Background(), db, ip)
		if i == 0 && (e != nil || v != wanted) {
			t.Fatal(v, e)
		}
		if i == 1 && e == nil {
			t.Fatal("conflicting project MAC accepted")
		}
	}
}
