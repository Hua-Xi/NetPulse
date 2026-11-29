package playbook

import (
	"context"
	"netpulse/internal/storage"
	"path/filepath"
	"testing"
)

func TestRecipeScopeOrderAndStop(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	b := Book{"我的验收", []string{"health", "blame"}}
	if e = Save(ctx, db, b); e != nil {
		t.Fatal(e)
	}
	v, e := List(ctx, db)
	if e != nil || len(v) != 4 {
		t.Fatal(e, v)
	}
	if Save(ctx, db, Book{"x", []string{"switch"}}) == nil || Save(ctx, db, Builtins()[0]) == nil {
		t.Fatal("invalid book")
	}
	for _, b := range Builtins() {
		if e = b.Validate(); e != nil {
			t.Fatal(e)
		}
	}
	c, stop := context.WithCancel(ctx)
	defer stop()
	r, e := Run(c, b, func(c context.Context, s string) (string, string) { return "green", s }, func(Row) { stop() })
	if e == nil || len(r.Rows) != 1 || r.Rows[0].Detail != "health" {
		t.Fatal(e, r)
	}
}

func TestRecordingOnlyStoresActions(t *testing.T) {
	var r Recorder
	r.Note("health")
	r.Set(true)
	r.Note("write")
	for i := 0; i < 13; i++ {
		r.Note("health")
	}
	v := r.View()
	if v.Active || len(v.Steps) != 12 {
		t.Fatal(v)
	}
	v.Steps[0] = "other"
	if r.View().Steps[0] != "health" {
		t.Fatal("aliased steps")
	}
	r.Set(true)
	r.Note("blame")
	if v := r.Set(false); len(v.Steps) != 1 || v.Steps[0] != "blame" {
		t.Fatal(v)
	}
}
