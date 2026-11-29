package storage

import (
	"context"
	"database/sql"
	"errors"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
)

// Timeline pages the current site's history. Find the predecessor before paging,
// so the first snapshot on page two still has its actual comparison partner.
func (s *Store) Timeline(ctx context.Context, limit, offset int) ([]inventory.TimelineEntry, error) {
	if limit < 1 || limit > 50 || offset < 0 {
		return nil, errors.New("每页可读 1–50 次扫描，起点不能小于零")
	}
	out := []inventory.TimelineEntry{}
	if s == nil {
		return out, nil
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	exists, e := hasTable(ctx, tx, "scan_reports")
	if e != nil || !exists {
		return out, e
	}
	trusted := map[string]bool{}
	has, e := hasTable(ctx, tx, "inventory_assets")
	if e != nil {
		return nil, e
	}
	if has {
		assets, e := assets(ctx, tx)
		if e != nil {
			return nil, e
		}
		for _, a := range assets {
			if a.Trusted {
				trusted[a.Key] = true
			}
		}
	}
	// An XML import without a scope cannot establish that missing devices were
	// actually surveyed. A single-host import can be paired by its exact address.
	const q = `WITH scopes AS (
 SELECT id,observed,source,CASE
 WHEN coalesce(json_extract(CAST(body AS TEXT),'$.scope'),'')<>'' THEN 'scope:'||json_extract(CAST(body AS TEXT),'$.scope')
 WHEN hosts=1 THEN 'host:'||coalesce((SELECT json_extract(CAST(h.body AS TEXT),'$.address') FROM scan_hosts h WHERE h.report=r.id LIMIT 1),json_extract(CAST(body AS TEXT),'$.hosts[0].address'),id)
 ELSE 'unknown:'||id END AS scan_scope
 FROM scan_reports r
 ), ordered AS (
 SELECT id,observed,lag(id) OVER (PARTITION BY source,scan_scope ORDER BY julianday(observed),observed,id) AS previous FROM scopes
 )
 SELECT id,coalesce(previous,'') FROM ordered ORDER BY julianday(observed) DESC,observed DESC,id DESC LIMIT ? OFFSET ?`
	rows, e := tx.QueryContext(ctx, q, limit, offset)
	if e != nil {
		return nil, e
	}
	type pair struct{ now, old string }
	var ids []pair
	for rows.Next() {
		var p pair
		if e = rows.Scan(&p.now, &p.old); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, p)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return nil, e
	}
	rows.Close()
	for _, p := range ids {
		current, e := scanFrom(ctx, tx, p.now)
		if e != nil {
			return nil, e
		}
		var previous scanner.Report
		if p.old != "" {
			previous, e = scanFrom(ctx, tx, p.old)
			if e != nil {
				return nil, e
			}
		}
		out = append(out, inventory.TimelinePair(previous, current, trusted))
	}
	return out, nil
}
