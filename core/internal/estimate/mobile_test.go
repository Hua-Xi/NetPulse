package handover

import "testing"

func TestRAIDRetention(t *testing.T) {
	v := Installation{Input: Input{Cameras: 10, Mbps: 4, Days: 30, BudgetW: 120, Bullets: 10}, DiskCount: 4, DiskTB: 8}
	for _, c := range []struct {
		raid string
		days float64
	}{{"none", 74.07}, {"raid1", 37.04}, {"raid5", 55.56}} {
		v.RAID = c.raid
		r, e := Size(v)
		if e != nil || r.RetentionDays != c.days || !r.PoEWarning || r.VideoMbps != 40 || r.StorageTB != 12.96 {
			t.Fatal(r, e)
		}
	}
	v.DiskCount = 1
	if _, e := Size(v); e == nil {
		t.Fatal("RAID5 accepted")
	}
}
