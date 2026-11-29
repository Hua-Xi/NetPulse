package storage

import (
	"context"
	"database/sql"
	"errors"
)

func (s *Store) reader() scanReader {
	if s.snapshot != nil {
		return s.snapshot
	}
	return s.db
}
func (s *Store) ReadSnapshot(ctx context.Context, fn func(*Store) error) error {
	if s == nil {
		return errors.New("现场数据库不可用")
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return e
	}
	defer tx.Rollback()
	view := *s
	view.snapshot = tx
	return fn(&view)
}
