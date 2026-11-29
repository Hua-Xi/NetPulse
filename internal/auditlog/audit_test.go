package auditlog

import (
	"context"
	"encoding/json"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowListedAudit(t *testing.T) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	if Record(ctx, db, "secret-value", true) == nil {
		t.Fatal("free text accepted")
	}
	for _, k := range []string{"nic", "switch", "poe", "camera", "heal", "nic-rollback"} {
		if e := Record(ctx, db, k, false); e != nil {
			t.Fatal(e)
		}
	}
	v, e := List(ctx, db)
	b, _ := json.Marshal(v)
	if e != nil || len(v) != 6 || v[0].OK || v[0].At == "" || strings.Contains(string(b), "secret-value") {
		t.Fatal(v, e)
	}
}
