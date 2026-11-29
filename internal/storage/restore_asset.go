package storage

import (
	"context"
	"netpulse/internal/inventory"
)

func (s *Store) RestoreAsset(ctx context.Context, a inventory.Asset) error {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = writeAsset(ctx, tx, a); e != nil {
		return e
	}
	return tx.Commit()
}
