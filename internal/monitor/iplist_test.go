package monitor

import "testing"

func TestParsePureIPs(t *testing.T) {
	list, err := ParseIPs("192.168.2.10-30,192.168.2.10\n ::1，10.0.0.1")
	if err != nil || len(list) != 23 || list[20].IP != "192.168.2.30" {
		t.Fatalf("%+v %v", list, err)
	}
	for _, v := range list {
		if v.Name != v.IP || v.Protocol != "icmp" || v.Port != 0 {
			t.Fatal(v)
		}
	}
	for _, s := range []string{"", "0.0.0.0", "224.0.0.1", "192.168.2.30-10", "192.168.2.10-34", "192.168.2.10-33,::1", "192.168.2.10-999999", "host", "10.0.0.1/24"} {
		if _, err := ParseIPs(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	if got, err := ParseIPs("192.168.2.10-33"); err != nil || len(got) != 24 {
		t.Fatal(got, err)
	}
}
func TestLongPingTotals(t *testing.T) {
	totals := make([]TargetTotals, 1)
	put := func(at int64, values ...float64) {
		accumulate(totals, Frame{Time: at, Readings: []Reading{{Target: 0, Label: "主探测", values: values}, {Target: 0, Label: "64B", values: []float64{800}}}})
	}
	put(10, 0.01, 0.03, -1)
	put(11, -1)
	put(12, 0.05)
	row := totals[0]
	if row.Sent != 5 || row.Lost != 2 || row.AverageMs != 0.03 || row.LossPercent != 40 || row.CurrentMs != 0.05 || row.LastDown != 10 || row.RecentLoss {
		t.Fatal(row)
	}
	put(13, -1)
	if !totals[0].RecentLoss || totals[0].LastDown != 13 {
		t.Fatal(totals)
	}
}
