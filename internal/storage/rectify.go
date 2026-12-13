// SPDX-License-Identifier: GPL-3.0-only
package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"netpulse/internal/rectify"
)

const issuesKind = "field-rectify"

func (s *Store) Rectifications(ctx context.Context) (rectify.Board, error) {
	var items []rectify.Item
	if e := s.Document(ctx, issuesKind, "board", &items); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return rectify.Board{}, e
	}
	return rectify.New(s.projectID, items), nil
}

// ChangeRectifications checks the revision and writes in one transaction so
// overlapping saves from two windows can never silently overwrite each other.
func (s *Store) ChangeRectifications(ctx context.Context, edit rectify.Edit) (rectify.Board, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return rectify.Board{}, e
	}
	defer tx.Rollback()
	view := *s
	view.snapshot = tx
	previous, e := view.Rectifications(ctx)
	if e != nil {
		return rectify.Board{}, e
	}
	items, e := previous.Apply(edit)
	if e != nil {
		return rectify.Board{}, e
	}
	data, e := json.Marshal(items)
	if e != nil {
		return rectify.Board{}, e
	}
	if len(data) > MaxPayloadBytes {
		return rectify.Board{}, errors.New("整改清单过大，请先整理已完成事项")
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO documents(kind,name,body) VALUES(?,?,?) ON CONFLICT(kind,name) DO UPDATE SET body=excluded.body", issuesKind, "board", data); e != nil {
		return rectify.Board{}, e
	}
	if e = tx.Commit(); e != nil {
		return rectify.Board{}, e
	}
	return rectify.New(s.projectID, items), nil
}
