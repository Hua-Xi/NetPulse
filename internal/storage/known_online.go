package storage

import (
	"context"
	"encoding/json"
)

// KnownOnline considers only addresses in the caller's resolved selection. Historical
// sightings can select a target for review but cannot establish current reachability.
func (s *Store) KnownOnline(ctx context.Context, targets []string) (map[string]bool, error) {
	known := map[string]bool{}
	if s == nil || len(targets) == 0 {
		return known, nil
	}
	selected, err := json.Marshal(targets)
	if err != nil {
		return nil, err
	}
	// V1.0.x projects may have host arrays embedded in the report body, separate
	// scan_hosts rows, or both formats across the history of the same project.
	// flapping carries the preceding verdict forward: it cannot establish a
	// new online identity or reverse a more recent explicit down observation.
	const query = `WITH selected(ip) AS (SELECT value FROM json_each(?)),
    reports AS (
      SELECT id, rowid AS seq, CAST(body AS TEXT) AS body,
             coalesce(nullif(json_extract(CAST(body AS TEXT),'$.observedAt'),''),observed) AS at
        FROM scan_reports
    ),
    observations(ip,state,at,source,seq) AS (
      SELECT json_extract(CAST(h.body AS TEXT),'$.address'), lower(json_extract(CAST(h.body AS TEXT),'$.state')),r.at,1,r.seq
        FROM scan_hosts h JOIN reports r ON r.id=h.report
      UNION ALL
      SELECT json_extract(h.value,'$.address'),lower(json_extract(h.value,'$.state')),r.at,1,r.seq
        FROM reports r,json_each(r.body,'$.hosts') h WHERE h.type='object'
      UNION ALL
      SELECT ip,lower(json_extract(CAST(body AS TEXT),'$.last.state')),json_extract(CAST(body AS TEXT),'$.seen'),0,rowid
        FROM inventory_assets
    ),
    ranked AS (
      SELECT ip,state,row_number() OVER (PARTITION BY ip ORDER BY julianday(at) DESC,at DESC,source DESC,seq DESC) AS position
        FROM observations
       WHERE ip IN (SELECT ip FROM selected) AND state IN ('up','online','在线','down','offline','离线','neighbor','unknown')
    )
    SELECT ip FROM ranked WHERE position=1 AND state IN ('up','online','在线')`
	rows, err := s.reader().QueryContext(ctx, query, string(selected))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ip string
		if err = rows.Scan(&ip); err != nil {
			return nil, err
		}
		known[ip] = true
	}
	return known, rows.Err()
}
