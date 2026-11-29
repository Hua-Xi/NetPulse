package storage

import (
	"context"
	"errors"
)

type ScanSequence struct {
	Ordinal int64
	ID      string
}

func (s *Store) ScanSequence(ctx context.Context, after int64) ([]ScanSequence, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	rows, e := s.reader().QueryContext(ctx, "SELECT rowid,id FROM scan_reports WHERE rowid>? ORDER BY rowid LIMIT 50", after)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []ScanSequence
	for rows.Next() {
		var v ScanSequence
		if e = rows.Scan(&v.Ordinal, &v.ID); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
