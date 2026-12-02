package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
	"strings"
)

func discoveryKey(index int) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(index, "/", discovery.Scope(index)))))
}
func (s *Store) DiscoveryFor(ctx context.Context, index int) (discovery.Result, error) {
	var r discovery.Result
	e := s.Document(ctx, "discovery_totals", discoveryKey(index), &r)
	if errors.Is(e, sql.ErrNoRows) {
		e = nil
	}
	if e == nil {
		r = discovery.Merge(discovery.Result{}, r)
	}
	return r, e
}
func (s *Store) SaveDiscovery(ctx context.Context, r discovery.Result) (discovery.Result, error) {
	r = discovery.Merge(discovery.Result{}, r)
	k := discoveryKey(r.Index)
	var total discovery.Result
	report := scanner.Report{ID: fmt.Sprintf("l2-%x", sha256.Sum256([]byte(k+r.At))), Scope: k, Time: r.At, Source: "工程宝二层发现", Hosts: []scanner.Host{}}
	report.ArrivalScope = r.BatchScope
	if r.BatchScope != "" {
		r.BatchID = report.ID
		r.CurrentDevices = append([]discovery.Device{}, r.Devices...)
	}
	for _, d := range r.Devices {
		if len(d.Protocols) != 1 || d.Protocols[0] != "ARP" {
			report.ArrivalRows = append(report.ArrivalRows, discovery.DeviceIdentity(d))
		}
		report.Hosts = append(report.Hosts, scanner.Host{Address: d.IP, MAC: d.MAC, Name: d.Model, Vendor: d.Vendor, State: "up", Kind: strings.Join(d.Protocols, " / "), Discovery: d.Port, Camera: &d, Services: []scanner.Service{}})
	}
	err := s.saveScan(ctx, report, func(tx *sql.Tx) error {
		var b []byte
		var old discovery.Result
		e := tx.QueryRowContext(ctx, "SELECT body FROM documents WHERE kind='discovery_totals' AND name=?", k).Scan(&b)
		if e == nil {
			if e = json.Unmarshal(b, &old); e != nil {
				return e
			}
		} else if !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		total = discovery.Merge(old, r)
		b, e = json.Marshal(total)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO documents(kind,name,body) VALUES('discovery_totals',?,?) ON CONFLICT(kind,name) DO UPDATE SET body=excluded.body", k, b)
		return e
	})
	return total, err
}
