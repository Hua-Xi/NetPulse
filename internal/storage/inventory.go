package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
	"strings"
	"time"
)

func assets(ctx context.Context, q scanReader) ([]inventory.Asset, error) {
	rows, e := q.QueryContext(ctx, "SELECT body FROM inventory_assets ORDER BY ip,k")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []inventory.Asset{}
	for rows.Next() {
		var b []byte
		var v inventory.Asset
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &v); e != nil {
			return nil, e
		}
		cleanLabels(&v.Last)
		cleanLabels(v.Baseline)
		out = append(out, v)
	}
	return out, rows.Err()
}
func hasTable(ctx context.Context, q scanReader, name string) (bool, error) {
	var n int
	e := q.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", name).Scan(&n)
	return n == 1, e
}
func (s *Store) Assets(ctx context.Context) ([]inventory.Asset, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	if s.readonly {
		if ok, e := hasTable(ctx, s.reader(), "inventory_assets"); e != nil || !ok {
			return []inventory.Asset{}, e
		}
	}
	return assets(ctx, s.reader())
}
func writeAsset(ctx context.Context, tx *sql.Tx, a inventory.Asset) error {
	b, e := json.Marshal(a)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO inventory_assets(k,ip,body) VALUES(?,?,?) ON CONFLICT(k) DO UPDATE SET ip=excluded.ip,body=excluded.body", a.Key, a.Last.Address, b)
	return e
}
func (s *Store) Archive(ctx context.Context, hosts []scanner.Host, at string) (int, error) {
	if s == nil {
		return 0, errors.New("SQLite 不可用")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	count, e := archiveHosts(ctx, tx, hosts, at, false)
	if e != nil {
		return 0, e
	}
	return count, tx.Commit()
}

// SaveInventoryScan commits the snapshot and its asset evidence together.
func (s *Store) SaveInventoryScan(ctx context.Context, r scanner.Report) error {
	return s.saveScan(ctx, r, func(tx *sql.Tx) error { _, err := archiveHosts(ctx, tx, r.Hosts, r.Time, true); return err })
}
func archiveHosts(ctx context.Context, tx *sql.Tx, hosts []scanner.Host, at string, allowNeighbors bool) (int, error) {
	count := 0
	for _, h := range hosts {
		k := inventory.Key(h)
		if k == "" || (h.State != "up" && !(allowNeighbors && h.State == "neighbor" && h.MAC != "" && h.Discovery == "L3-SNMP")) {
			continue
		}
		var a inventory.Asset
		var b []byte
		e := tx.QueryRowContext(ctx, "SELECT body FROM inventory_assets WHERE k=?", k).Scan(&b)
		if errors.Is(e, sql.ErrNoRows) && strings.HasPrefix(k, "mac/") && h.Address != "" {
			old := "ip/" + h.Address
			e = tx.QueryRowContext(ctx, "SELECT body FROM inventory_assets WHERE k=?", old).Scan(&b)
			if e == nil {
				if _, e = tx.ExecContext(ctx, "DELETE FROM inventory_assets WHERE k=?", old); e != nil {
					return 0, e
				}
			}
		}
		if errors.Is(e, sql.ErrNoRows) && strings.HasPrefix(k, "ip/") {
			var hits int
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM inventory_assets WHERE ip=?", h.Address).Scan(&hits); e != nil {
				return 0, e
			}
			if hits == 1 {
				e = tx.QueryRowContext(ctx, "SELECT body FROM inventory_assets WHERE ip=?", h.Address).Scan(&b)
			} else {
				e = sql.ErrNoRows
			}
		}
		if e == nil {
			if e = json.Unmarshal(b, &a); e != nil {
				return 0, e
			}
			if a.Last.MAC != "" && h.MAC == "" {
				h.MAC = a.Last.MAC
				k = a.Key
			}
			if h.Vendor == "" {
				h.Vendor = a.Last.Vendor
			}
			if h.OS == "" {
				h.OS = a.Last.OS
			}
			if h.Discovery == "" {
				h.Discovery = a.Last.Discovery
			}
			if (h.Name == "" || h.Name == h.Address) && a.Last.Name != "" {
				h.Name = a.Last.Name
			}
			if (h.Kind == "" || h.Kind == "类型待核实") && a.Last.Kind != "" {
				h.Kind = a.Last.Kind
			}
			if len(h.Services) == 0 && len(h.Groups) == 0 {
				h.Services = a.Last.Services
				h.Groups = a.Last.Groups
			}
		} else if !errors.Is(e, sql.ErrNoRows) {
			return 0, e
		}
		previous, _ := time.Parse(time.RFC3339Nano, a.Seen)
		incoming, te := time.Parse(time.RFC3339Nano, at)
		if te == nil && previous.After(incoming) {
			continue
		}
		a.Key = k
		a.Last = h
		a.Seen = at
		if e = writeAsset(ctx, tx, a); e != nil {
			return 0, e
		}
		count++
	}
	return count, nil
}
func (s *Store) EditAsset(ctx context.Context, v inventory.Edit) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	if len(v.Name) > 240 || len(v.Area) > 128 || len(v.Tags) > 512 {
		return errors.New("资产备注、区域或标签过长")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var a inventory.Asset
	var b []byte
	if e = tx.QueryRowContext(ctx, "SELECT body FROM inventory_assets WHERE k=?", v.Key).Scan(&b); e != nil {
		return e
	}
	if e = json.Unmarshal(b, &a); e != nil {
		return e
	}
	if v.Trusted && (!a.Trusted || v.Rebaseline) {
		h := a.Last
		a.Baseline = &h
	}
	if !v.Trusted {
		a.Baseline = nil
	}
	a.Name = v.Name
	a.Area = v.Area
	a.Tags = v.Tags
	a.Trusted = v.Trusted
	if e = writeAsset(ctx, tx, a); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) DeleteAsset(ctx context.Context, key string) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	_, e := s.db.ExecContext(ctx, "DELETE FROM inventory_assets WHERE k=?", key)
	return e
}
func baseline(ctx context.Context, q scanReader) (scanner.Report, map[string]bool, error) {
	if ok, e := hasTable(ctx, q, "inventory_assets"); e != nil || !ok {
		return scanner.Report{ID: "trusted"}, map[string]bool{}, e
	}
	aa, e := assets(ctx, q)
	r := scanner.Report{ID: "trusted"}
	trust := map[string]bool{}
	for _, a := range aa {
		if a.Trusted && a.Baseline != nil {
			r.Hosts = append(r.Hosts, *a.Baseline)
			trust[a.Key] = true
		}
	}
	return r, trust, e
}
func recordDiff(ctx context.Context, tx *sql.Tx, r scanner.Report) error {
	scope := r.Source + "/" + r.Scope
	if r.Scope == "" && len(r.Hosts) == 1 {
		scope += "/" + r.Hosts[0].Address
	}
	var prev string
	e := tx.QueryRowContext(ctx, "SELECT id FROM inventory_heads WHERE scope=?", scope).Scan(&prev)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	old, trust, e := baseline(ctx, tx)
	if e != nil {
		return e
	}
	if prev != "" {
		old, e = scanFrom(ctx, tx, prev)
		if e != nil {
			return e
		}
	}
	d := inventory.Changes(old, r, trust)
	if prev == "" && len(old.Hosts) == 0 {
		d.Before = ""
		d.Changes = []inventory.Change{}
	}
	b, e := json.Marshal(d)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO inventory_diffs(report,body) VALUES(?,?)", r.ID, b); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO inventory_heads(scope,id) VALUES(?,?) ON CONFLICT(scope) DO UPDATE SET id=excluded.id", scope, r.ID)
	return e
}

// Empty after selects the latest saved comparison. Empty before returns that
// scan's automatic comparison. "trusted" explicitly selects the pinned baseline.
func (s *Store) Compare(ctx context.Context, before, after string) (inventory.Diff, error) {
	var d inventory.Diff
	if s == nil {
		return d, errors.New("SQLite 不可用")
	}
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return d, e
	}
	defer tx.Rollback()
	if s.readonly {
		if ok, e := hasTable(ctx, tx, "scan_reports"); e != nil || !ok {
			return d, e
		}
		if before == "" {
			ok, e := hasTable(ctx, tx, "inventory_diffs")
			if e != nil {
				return d, e
			}
			if !ok {
				before = "trusted"
			}
		}
	}
	if after == "" {
		if e = tx.QueryRowContext(ctx, "SELECT id FROM scan_reports ORDER BY observed DESC,id DESC LIMIT 1").Scan(&after); errors.Is(e, sql.ErrNoRows) {
			return d, nil
		} else if e != nil {
			return d, e
		}
	}
	if before == "" {
		var b []byte
		e = tx.QueryRowContext(ctx, "SELECT body FROM inventory_diffs WHERE report=?", after).Scan(&b)
		if e == nil {
			e = json.Unmarshal(b, &d)
			return d, e
		}
		if !errors.Is(e, sql.ErrNoRows) {
			return d, e
		}
		before = "trusted"
	}
	r, e := scanFrom(ctx, tx, after)
	if e != nil {
		return d, e
	}
	old, t, e := baseline(ctx, tx)
	if e != nil {
		return d, e
	}
	if before != "trusted" {
		old, e = scanFrom(ctx, tx, before)
		if e != nil {
			return d, e
		}
	} else if len(old.Hosts) == 0 {
		return inventory.Diff{After: after, At: r.Time, Changes: []inventory.Change{}}, nil
	}
	return inventory.Changes(old, r, t), nil
}

type InspectionLog struct {
	At      string `json:"at"`
	Plan    string `json:"plan"`
	Report  string `json:"report"`
	Message string `json:"message"`
}

func (s *Store) LogInspection(ctx context.Context, plan, id, msg string) error {
	if s == nil {
		return errors.New("SQLite 不可用")
	}
	_, e := s.db.ExecContext(ctx, "INSERT INTO inspection_log(created,plan,report,message) VALUES(?,?,?,?)", time.Now().UTC().Format(time.RFC3339Nano), plan, id, msg)
	return e
}
func (s *Store) InspectionLogs(ctx context.Context) ([]InspectionLog, error) {
	if s == nil {
		return nil, errors.New("SQLite 不可用")
	}
	if s.readonly {
		if ok, e := hasTable(ctx, s.reader(), "inspection_log"); e != nil || !ok {
			return []InspectionLog{}, e
		}
	}
	rows, e := s.reader().QueryContext(ctx, "SELECT created,plan,report,message FROM inspection_log ORDER BY seq DESC LIMIT 100")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []InspectionLog{}
	for rows.Next() {
		var l InspectionLog
		if e = rows.Scan(&l.At, &l.Plan, &l.Report, &l.Message); e != nil {
			return nil, e
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
