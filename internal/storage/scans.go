package storage

import (
	"context"
	"encoding/json"
	"errors"
	"netpulse/internal/scanner"
)

type ScanRecord struct {
	ID       string `json:"id"`
	Time     string `json:"time"`
	Source   string `json:"source"`
	Hosts    int    `json:"hosts"`
	Services int    `json:"services"`
}

func (s *Store) SaveScan(ctx context.Context, r scanner.Report) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	hosts := r.Hosts
	r.Hosts = nil
	body, e := json.Marshal(r)
	if e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	n := 0
	stmt, e := tx.PrepareContext(ctx, "INSERT INTO scan_hosts(report,seq,body) VALUES(?,?,?)")
	if e != nil {
		return e
	}
	defer stmt.Close()
	for i, h := range hosts {
		n += len(h.Services)
		for _, g := range h.Groups {
			n += g.Count
		}
		b, err := json.Marshal(h)
		if err != nil {
			return err
		}
		if _, err = stmt.ExecContext(ctx, r.ID, i, b); err != nil {
			return err
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO scan_reports(id,observed,source,hosts,services,body) VALUES(?,?,?,?,?,?)", r.ID, r.Time, r.Source, len(hosts), n, body)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) RecentScans(ctx context.Context, limit int) ([]ScanRecord, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	rows, e := s.db.QueryContext(ctx, "SELECT id,observed,source,hosts,services FROM scan_reports ORDER BY observed DESC,id DESC LIMIT ?", min(100, max(1, limit)))
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []ScanRecord{}
	for rows.Next() {
		var r ScanRecord
		if e := rows.Scan(&r.ID, &r.Time, &r.Source, &r.Hosts, &r.Services); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func (s *Store) Scan(ctx context.Context, id string) (scanner.Report, error) {
	var r scanner.Report
	if s == nil {
		return r, errors.New("SQLite 不可用")
	}
	var b []byte
	e := s.db.QueryRowContext(ctx, "SELECT body FROM scan_reports WHERE id=?", id).Scan(&b)
	if e == nil {
		e = json.Unmarshal(b, &r)
	}
	if e != nil || r.Hosts != nil {
		return r, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT body FROM scan_hosts WHERE report=? ORDER BY seq", id)
	if e != nil {
		return r, e
	}
	defer rows.Close()
	r.Hosts = []scanner.Host{}
	for rows.Next() {
		var h scanner.Host
		if e = rows.Scan(&b); e != nil {
			return r, e
		}
		if e = json.Unmarshal(b, &h); e != nil {
			return r, e
		}
		r.Hosts = append(r.Hosts, h)
	}
	return r, rows.Err()
}
