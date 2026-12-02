package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
	"strings"
)

type ScanRecord struct {
	ID       string `json:"id"`
	Time     string `json:"time"`
	Source   string `json:"source"`
	Hosts    int    `json:"hosts"`
	Services int    `json:"services"`
}

func (s *Store) SaveScan(ctx context.Context, r scanner.Report) error {
	return s.saveScan(ctx, r, nil)
}
func (s *Store) saveScan(ctx context.Context, r scanner.Report, extra func(*sql.Tx) error) error {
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
	r.Hosts = hosts
	if e = recordDiff(ctx, tx, r); e != nil {
		return e
	}
	if e = advanceArrivals(ctx, tx, r); e != nil {
		return e
	}
	if extra != nil {
		if e = extra(tx); e != nil {
			return e
		}
	}
	return tx.Commit()
}
func (s *Store) RecentScans(ctx context.Context, limit int) ([]ScanRecord, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	return s.ScanPage(ctx, limit, 0)
}
func (s *Store) ScanPage(ctx context.Context, limit, offset int) ([]ScanRecord, error) {
	if s == nil || offset < 0 {
		return nil, errors.New("快照分页参数无效")
	}
	rows, e := s.reader().QueryContext(ctx, "SELECT id,observed,source,hosts,services FROM scan_reports ORDER BY observed DESC,id DESC LIMIT ? OFFSET ?", min(100, max(1, limit)), offset)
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
	return scanFrom(ctx, s.reader(), id)
}

type scanReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func scanFrom(ctx context.Context, q scanReader, id string) (scanner.Report, error) {
	var r scanner.Report
	var b []byte
	e := q.QueryRowContext(ctx, "SELECT body FROM scan_reports WHERE id=?", id).Scan(&b)
	if e == nil {
		e = json.Unmarshal(b, &r)
	}
	if e == nil && r.Hosts != nil {
		cleaned := r.Hosts[:0]
		for _, h := range r.Hosts {
			if visibleHost(&h) {
				cleaned = append(cleaned, h)
			}
		}
		r.Hosts = cleaned
	}
	if e != nil || r.Hosts != nil {
		return r, e
	}
	rows, e := q.QueryContext(ctx, "SELECT body FROM scan_hosts WHERE report=? ORDER BY seq", id)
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
		if visibleHost(&h) {
			r.Hosts = append(r.Hosts, h)
		}
	}
	return r, rows.Err()
}

// Legacy discovery snapshots may contain a DNS-SD service enumeration as the only observation.
func visibleHost(h *scanner.Host) bool {
	if discovery.ServiceName(h.Name) && h.MAC == "" && strings.EqualFold(h.Kind, "mDNS") && len(h.Services) == 0 {
		return false
	}
	cleanLabels(h)
	return true
}
