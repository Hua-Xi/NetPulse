package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"netpulse/internal/topology"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReleaseDesktopFlows(t *testing.T) {
	ctx := context.Background()
	s, e := storage.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a := &App{ctx: ctx, store: s}
	mac := "00:01:02:03:04:05"
	d := discovery.Result{At: "2026-01-01T02:03:04Z", Rounds: 1, Index: 9907, Devices: []discovery.Device{{IP: "192.0.2.10", Model: "工位", MAC: mac, Hits: 1}}}
	v, e := s.SaveDiscovery(ctx, d)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.ArchiveDiscoveryFor(d.Index, v.At); e != nil {
		t.Fatal(e)
	}
	rep := scanner.Report{Source: "测试端口扫描", Scope: "site", Time: "2026-01-02T02:03:04Z", ID: "two", Hosts: []scanner.Host{{Address: "192.0.2.10", MAC: mac, State: "up", Services: []scanner.Service{{Protocol: "tcp", Port: 80, State: "open"}}}}}
	if e = s.SaveScan(ctx, rep); e != nil {
		t.Fatal(e)
	}
	h, e := a.ScanHistoryPage(0)
	if e != nil || len(h) != 2 {
		t.Fatal(h, e)
	}
	m, e := a.Attendance([]string{h[0].ID, h[1].ID})
	if e != nil || len(m.Rows) != 1 || m.Counts["变更"] != 0 {
		t.Fatal(m, e)
	}
	packet, e := a.AIPacket("matrix", "", 0)
	if e != nil || !strings.Contains(packet, "columns") {
		t.Fatal(packet, e)
	}
	g, e := a.Topology()
	key := "ip/192.0.2.10"
	if e != nil || g.Nodes[key].ID != key || g.Cursor < 2 {
		t.Fatal(g, e)
	}
	if e = a.MountNode(key, key); e == nil {
		t.Fatal("cycle accepted")
	}
	if _, e = a.Topology(); e != nil {
		t.Fatal(e)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	photo := topology.Map{Photo: "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), Pins: []topology.Pin{{IP: "127.0.0.1", X: .5, Y: .3}}}
	if e = a.SavePhotoMap(photo); e != nil {
		t.Fatal(e)
	}
	p, e := a.PhotoMap()
	if e != nil || len(p.Pins) != 1 || p.Photo != photo.Photo {
		t.Fatal(e)
	}
	results, e := a.PinStatus()
	if e != nil || len(results) != 1 || results[0].IP != "127.0.0.1" {
		t.Fatal(results, e)
	}
	if e = a.WakeDevice(mac, false); e == nil {
		t.Fatal("confirmation bypass")
	}
}
func TestWindowsBaselineRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows route and neighbor APIs")
	}
	ctx := context.Background()
	s, e := storage.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a := &App{ctx: ctx, store: s}
	v, e := a.SaveHealth([]string{"127.0.0.1"})
	if e != nil || len(v.Latency) != 1 || len(v.Facts) == 0 {
		t.Fatal(e, v)
	}
	d, e := a.CompareHealth()
	if e != nil || d.Before != v.Time || d.After == "" {
		t.Fatal(e, d)
	}
}
