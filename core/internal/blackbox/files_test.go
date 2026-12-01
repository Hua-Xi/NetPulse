package blackbox

import (
	"netpulse.mobile/internal/ghostloss"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveRestartBoundsAndRemoval(t *testing.T) {
	dir := t.TempDir()
	a := NewArchive(dir)
	report := ghostloss.Report{Config: ghostloss.Config{Targets: []string{"192.0.2.13", "service.example"}}, Frames: []ghostloss.Frame{
		{At: 1000, Points: []ghostloss.Point{{OK: true, RTT: 3, Method: "ICMP"}, {Unknown: true}}, Event: "discard-fixture"},
		{At: 1500, ElapsedMS: 500, Points: []ghostloss.Point{{}, {OK: true, RTT: 250}}},
	}}
	first, err := a.Save(report)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(a.dir, first.ID+".json"))
	if err != nil || strings.Contains(string(raw), "discard-fixture") {
		t.Fatal("unexpected stored report", err)
	}
	a = NewArchive(dir)
	back, err := a.Read(first.ID)
	if err != nil || len(back.Frames) != 2 || !back.Frames[0].Points[1].Unknown || back.Frames[1].Event == "" {
		t.Fatal(back, err)
	}
	for i := 1; i < maxRecords; i++ {
		if _, err := a.Save(report); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Save(report); err == nil {
		t.Fatal("archive should be full")
	}
	for _, id := range []string{"../site", "site.json", first.ID + "/../" + first.ID} {
		if err := a.Remove(id); err == nil {
			t.Fatal("accepted removal", id)
		}
		if _, err := a.Read(id); err == nil {
			t.Fatal("accepted read", id)
		}
	}
	if err := a.Remove(first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Read(first.ID); err == nil {
		t.Fatal("deleted report still opens")
	}
	entries, err := a.List()
	if err != nil || len(entries) != maxRecords-1 {
		t.Fatal(len(entries), err)
	}
	if _, err := a.Save(report); err != nil {
		t.Fatal(err)
	}
}
