package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func record(id string) Record {
	return Record{ID: id, Kind: "ping", Target: "127.0.0.1", State: "completed", StartedAt: "2026-11-28T12:00:00Z", FinishedAt: "2026-11-28T12:00:01Z", Payload: `{"stats":{"sent":1,"received":1}}`}
}

func TestPersistenceAndLiteralFilename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "本地 history #%.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := record("a'b;--")
	if err = s.SaveSession(want); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.GetSession(want.ID)
	if err != nil || got != want {
		t.Fatalf("got %#v, %v", got, err)
	}
	items, err := s.ListSessions(10)
	if err != nil || len(items) != 1 || items[0].Payload != "" {
		t.Fatalf("metadata %#v, %v", items, err)
	}
}

func TestInvalidAndCorruptPayload(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, payload := range []string{"{", `[]`, `null`, strings.Repeat(" ", MaxPayloadBytes+1)} {
		r := record("invalid")
		r.Payload = payload
		if err = s.SaveSession(r); err == nil {
			t.Fatal("accepted invalid payload")
		}
	}
	r := record("valid")
	if err = s.SaveSession(r); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE sessions SET payload=? WHERE id=?", "{broken", r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetSession(r.ID); !errors.Is(err, ErrCorruptPayload) {
		t.Fatalf("expected safe corruption error: %v", err)
	}
	items, err := s.ListSessions(10)
	if err != nil || len(items) != 1 {
		t.Fatal("corrupt snapshot must not break metadata list", err)
	}
}

func TestCorruptDatabaseIsPreserved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.db")
	content := []byte("not a SQLite database; preserve me")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Fatal("accepted corrupt database")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(content) {
		t.Fatal("corrupt database was altered")
	}
}

func TestConcurrentSaveAndUpsert(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.SaveSession(record("same")); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	items, err := s.ListSessions(100)
	if err != nil || len(items) != 1 {
		t.Fatalf("upsert failed %#v %v", items, err)
	}
}
