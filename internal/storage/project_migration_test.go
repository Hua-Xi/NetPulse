package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestV1DataMigratesIntoDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	old, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = old.Exec(`CREATE TABLE documents(kind TEXT NOT NULL,name TEXT NOT NULL,body BLOB NOT NULL,PRIMARY KEY(kind,name)); INSERT INTO documents VALUES('topology','graph','{"tag":"原图"}'); PRAGMA user_version=1`)
	old.Close()
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		db, e := Open(path)
		if e != nil {
			t.Fatal(e)
		}
		var id string
		var graph struct{ Tag string }
		if e = db.db.QueryRow("SELECT project_id FROM documents WHERE kind='topology'").Scan(&id); e != nil || id != "default" {
			t.Fatal(id, e)
		}
		if e = db.Document(context.Background(), "topology", "graph", &graph); e != nil || graph.Tag != "原图" {
			t.Fatal(graph, e)
		}
		db.Close()
	}
}
