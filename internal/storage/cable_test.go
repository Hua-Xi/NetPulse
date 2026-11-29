package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestCableNotePreservesReservation(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	ip := "192.0.2.8"
	if e = s.PutDocument(ctx, "ipam", ip, map[string]any{"ip": ip, "reserved": true, "note": "old"}); e != nil {
		t.Fatal(e)
	}
	if e = SaveCableNote(ctx, s, ip, "七号光口"); e != nil {
		t.Fatal(e)
	}
	var v struct {
		Reserved bool
		Note     string
	}
	if e = s.Document(ctx, "ipam", ip, &v); e != nil || !v.Reserved || v.Note != "七号光口" {
		t.Fatal(v, e)
	}
	if SaveCableNote(ctx, s, "192.0.2.255", "bad") == nil {
		t.Fatal("broadcast address accepted")
	}
}
