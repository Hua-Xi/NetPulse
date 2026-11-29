package blackbox

import (
	"testing"
	"time"
)

func TestNightReportCountsIncidentStarts(t *testing.T) {
	r, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, loc)
	add := func(target, kind string, hours int) {
		at := now.Add(time.Duration(hours) * time.Hour).Unix()
		_, err := r.db.Exec("INSERT INTO spans(target,kind,first,last,rounds,loss,peak) VALUES (?,?,?,?,?,?,?)", target, kind, at, at, 12, 100, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("a", "断线", -18)
	add("a", "断线", -7)
	add("b", "丢包", -6)
	add("a", "丢包", -17)
	add("b", "断线", -26)
	add("c", "断线", 1)
	report, err := r.nightSince(24, now, loc)
	if err != nil || report.Night.Offline != 2 || report.Day.Loss != 1 || report.Night.Loss != 1 || report.NightPercent != 100 || report.Warning == "" {
		t.Fatal(report, err)
	}
	add("d", "断线", -6)
	report, _ = r.nightSince(24, now, loc)
	if report.Warning != "" || report.NightPercent != 66.67 {
		t.Fatal(report)
	}
	for _, h := range []int{0, 1, 25} {
		if _, e := r.NightAnalysis(h); e == nil {
			t.Fatal(h)
		}
	}
}
func TestMidnightSplitCountsOnce(t *testing.T) {
	r, e := Open(t.TempDir(), false)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	now := time.Date(2026, 11, 29, 0, 0, 1, 0, time.UTC)
	cfg := Config{Days: 7, Interval: 5}
	for _, at := range []int64{now.Unix() - 2, now.Unix()} {
		if e := r.record(at, cfg, []Event{{Target: "camera", Kind: "断线", Loss: 100}}); e != nil {
			t.Fatal(e)
		}
	}
	n, e := r.nightSince(24, now, time.UTC)
	if e != nil || n.Night.Offline != 1 || n.Warning != "" {
		t.Fatal(n, e)
	}
}
