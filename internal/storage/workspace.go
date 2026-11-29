package storage

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

func (s *Store) PutDocument(ctx context.Context, kind, name string, value any) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	if strings.TrimSpace(name) == "" || len(name) > 128 {
		return errors.New("名称须为 1–128 字节")
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > MaxPayloadBytes {
		return errors.New("记录超过容量上限")
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO documents(kind,name,body) VALUES(?,?,?) ON CONFLICT(kind,name) DO UPDATE SET body=excluded.body", kind, name, data)
	return err
}

func (s *Store) Document(ctx context.Context, kind, name string, value any) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	var data []byte
	if err := s.db.QueryRowContext(ctx, "SELECT body FROM documents WHERE kind=? AND name=?", kind, name).Scan(&data); err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func (s *Store) DocumentNames(ctx context.Context, kind string) ([]string, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	rows, err := s.db.QueryContext(ctx, "SELECT name FROM documents WHERE kind=? ORDER BY name", kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (s *Store) DeleteDocument(ctx context.Context, kind, name string) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM documents WHERE kind=? AND name=?", kind, name)
	return err
}
