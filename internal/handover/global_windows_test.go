package handover

import (
	"context"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"netpulse/internal/topology"
	"netpulse/internal/vault"
	"os"
	"path/filepath"
	"testing"
)

func TestGlobalCatalogSecretsBlockedInSite(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	open := func(n string) *storage.Store {
		db, e := storage.Open(filepath.Join(dir, n))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	site, catalog := open("onsite.db"), open("catalog.db")
	const key = "test-only-77global99"
	if e := (vault.Slot{Namespace: "ai", Name: "provider"}).Put(ctx, catalog, []byte(key)); e != nil {
		t.Fatal(e)
	}
	verify := func() {
		t.Helper()
		path := filepath.Join(dir, "rejected.zip")
		if e := Archive(ctx, site, "现场", "", path, site, nil, catalog, catalog); e == nil {
			t.Fatal("catalog credential escaped")
		}
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Fatal("unexpected output", e)
		}
	}
	m := topology.Map{CAD: &topology.Drawing{Shapes: []topology.Shape{{Kind: "text", Layer: "A", Text: key, Height: 5, Points: []topology.Vertex{{X: 1, Y: 2}}}}}}
	if e := site.PutDocument(ctx, "topology", "map", m); e != nil {
		t.Fatal(e)
	}
	verify()
	m.CAD.Shapes[0].Text = "合规文字"
	m.Pins = []topology.Pin{{IP: "192.0.2.9", Label: key}}
	if e := site.PutDocument(ctx, "topology", "map", m); e != nil {
		t.Fatal(e)
	}
	verify()
	m.Pins[0].Label = "入口"
	if e := site.PutDocument(ctx, "topology", "map", m); e != nil {
		t.Fatal(e)
	}
	if e := Archive(ctx, site, "现场", "", filepath.Join(dir, "clean.zip"), site, catalog); e != nil {
		t.Fatal(e)
	}
	if _, e := site.Archive(ctx, []scanner.Host{{State: "up", Address: "192.0.2.9", Name: key}}, "2026-01-01T00:00:00Z"); e != nil {
		t.Fatal(e)
	}
	if _, e := Collect(ctx, site, "现场", "", catalog); e == nil {
		t.Fatal("plain label leak")
	}
	verify()
}
