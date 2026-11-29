package storage

import (
	"context"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
	"path/filepath"
	"testing"
)

func TestNamesFollowCurrentSiteAndMAC(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	c := context.Background()
	d := discovery.Result{At: "2026", Devices: []discovery.Device{{IP: "10.0.0.1", MAC: "00:11:22:33:44:55", Model: "TL-XDR3010易展版"}}}
	if e = s.PutDocument(c, "discovery_totals", "x", d); e != nil {
		t.Fatal(e)
	}
	r := scanner.Report{Hosts: []scanner.Host{{Address: "10.0.0.1"}, {Address: "10.0.0.1", MAC: "00:11:22:33:44:99"}, {Address: "10.0.0.2", MAC: d.Devices[0].MAC}}}
	if e = s.MergeNames(c, &r); e != nil || r.Hosts[0].Name != d.Devices[0].Model || r.Hosts[1].Name != "" || r.Hosts[2].Name != d.Devices[0].Model {
		t.Fatal(e, r.Hosts)
	}
}
