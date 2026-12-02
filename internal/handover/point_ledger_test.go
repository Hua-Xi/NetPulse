package handover

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"netpulse/internal/cctv"
	"netpulse/internal/ipam"
	"netpulse/internal/roster"
	"netpulse/internal/storage"
)

func TestPointLedgerConflictsAndExports(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(filepath.Join(t.TempDir(), "site.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	at := time.Now().UTC().Format(time.RFC3339Nano)
	const address = "192.0.2.64"
	a := storage.PointEntry{Device: roster.Device{IP: address, MAC: "02-00-00-00-00-01", Serial: "FULL-SERIAL-A", Model: "IPC-A"}, Spot: "北门"}
	b := storage.PointEntry{Device: roster.Device{IP: address, MAC: "02-00-00-00-00-02", Serial: "FULL-SERIAL-B", Model: "IPC-B"}, Spot: "南门"}
	if err = ipam.Save(ctx, db, ipam.Note{IP: address, Reserved: true, Note: "端口 8"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = db.SavePointLedger(ctx, []storage.PointEntry{a, b}, at); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Collect(ctx, db, "test", "192.0.2.0/24")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Assets) != 2 || len(r.IPAM[63].Ledger) != 2 || !r.IPAM[63].Reserved || r.IPAM[63].Note.Note != "端口 8" || r.IPAM[63].Status != "conflict" {
		t.Fatal(r.Assets, r.IPAM[63])
	}
	bad := a
	bad.Serial = b.Serial
	edited := b
	edited.Spot = "错误备注"
	if err = db.SavePointLedger(ctx, []storage.PointEntry{edited, bad}, at); err == nil {
		t.Fatal("mixed identity accepted")
	}
	r, err = Collect(ctx, db, "test", "192.0.2.0/24")
	if err != nil {
		t.Fatal(err)
	}
	labels, err := Labels(r)
	if err != nil {
		t.Fatal(err)
	}
	html := acceptance(r)
	wb, err := workbook(sheets(r))
	if err != nil {
		t.Fatal(err)
	}
	parts := unzip(t, wb)
	for i, data := range [][]byte{labels, html, parts["xl/sharedStrings.xml"]} {
		for _, word := range []string{"北门", "南门", "IPC-A", "IPC-B", "FULL-SERIAL-A", "FULL-SERIAL-B", "192.0.2.64", "端口 8"} {
			if !bytes.Contains(data, []byte(word)) {
				t.Fatal(i, "missing", word)
			}
		}
		if bytes.Contains(data, []byte("错误备注")) {
			t.Fatal("partial write", i)
		}
	}
}

func TestMediaRequiresRecentFrameAfterObservation(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "site.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	at := time.Now().Add(-time.Second)
	if e = SaveCameras(ctx, db, []cctv.Result{{Endpoint: "rtsp://192.0.2.2/video", Metrics: cctv.Metrics{Packets: 4}}, {Endpoint: "rtsp://192.0.2.3/video", Metrics: cctv.Metrics{Packets: 4, Keyframes: 1}}}); e != nil {
		t.Fatal(e)
	}
	m, e := RosterMedia(ctx, db, at)
	if e != nil || m["192.0.2.2"] || !m["192.0.2.3"] {
		t.Fatal(m, e)
	}
	m, e = RosterMedia(ctx, db, time.Now().Add(time.Second))
	if e != nil || len(m) != 0 {
		t.Fatal(m, e)
	}
}
