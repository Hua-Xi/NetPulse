package storage

import (
	"context"
	"encoding/json"
	"errors"
)

type DocumentChange struct {
	Kind, Name string
	Value      any
}

func (s *Store) UpdateDocuments(ctx context.Context, changes ...DocumentChange) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	for _, c := range changes {
		if c.Value == nil {
			_, e = tx.ExecContext(ctx, "DELETE FROM documents WHERE kind=? AND name=?", c.Kind, c.Name)
		} else {
			var b []byte
			b, e = json.Marshal(c.Value)
			if e == nil {
				_, e = tx.ExecContext(ctx, "INSERT INTO documents(kind,name,body) VALUES(?,?,?) ON CONFLICT(kind,name) DO UPDATE SET body=excluded.body", c.Kind, c.Name, b)
			}
		}
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}
