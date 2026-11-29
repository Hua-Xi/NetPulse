package vault

import (
	"context"
	"database/sql"
	"errors"
	"netpulse/internal/storage"
)

type Slot struct{ Namespace, Name string }

func (s Slot) valid() bool {
	return (s.Namespace == "cctv" || s.Namespace == "ai" || s.Namespace == "ssh" || s.Namespace == "snmp") && s.Name != "" && len(s.Name) <= 128
}
func (s Slot) Cipher(ctx context.Context, db *storage.Store) ([]byte, error) {
	if !s.valid() {
		return nil, errors.New("凭据槽无效")
	}
	var b []byte
	e := db.Document(ctx, "vault-"+s.Namespace, s.Name, &b)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, nil
	}
	return b, e
}
func (s Slot) Commit(ctx context.Context, db *storage.Store, b []byte, with ...storage.DocumentChange) error {
	if !s.valid() {
		return errors.New("凭据槽无效")
	}
	c := storage.DocumentChange{Kind: "vault-" + s.Namespace, Name: s.Name}
	if len(b) > 0 {
		c.Value = b
	}
	return db.UpdateDocuments(ctx, append(with, c)...)
}
func (s Slot) Put(ctx context.Context, db *storage.Store, v []byte) error {
	b, e := Seal(v)
	if e != nil {
		return e
	}
	return s.Commit(ctx, db, b)
}
func (s Slot) Get(ctx context.Context, db *storage.Store) ([]byte, error) {
	b, e := s.Cipher(ctx, db)
	if e != nil || len(b) == 0 {
		return nil, e
	}
	return Open(b)
}
