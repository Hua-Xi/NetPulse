package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestWorkspaceCompatibilityAndKinds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveSession(record("legacy")); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("DROP TABLE documents"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.GetSession("legacy"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, kind := range []string{"workspace", "profile", "netcard-backup"} {
		if err = s.PutDocument(ctx, kind, "同名", map[string]string{"kind": kind}); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"workspace", "profile", "netcard-backup"} {
		var data map[string]string
		if err = s.Document(ctx, kind, "同名", &data); err != nil || data["kind"] != kind {
			t.Fatal(data, err)
		}
	}
	names, err := s.DocumentNames(ctx, "workspace")
	if err != nil || len(names) != 1 || names[0] != "同名" {
		t.Fatal(names, err)
	}
}
