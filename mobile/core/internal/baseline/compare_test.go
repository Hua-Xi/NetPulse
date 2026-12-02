package baseline

import (
	"netpulse.mobile/internal/site"
	"reflect"
	"testing"
)

func TestDiffIdentityAndIncompleteCoverage(t *testing.T) {
	type host = site.Device
	mac := "02:00:00:00:00:"
	old := site.Scan{Devices: []host{{IP: "10.0.0.1", MAC: mac + "01", State: "up"}, {IP: "10.0.0.2", MAC: mac + "02", State: "up"}, {IP: "10.0.0.3", State: "up"}, {IP: "10.0.0.4", State: "up"}, {IP: "10.0.0.5", State: "up"}}}
	new := site.Scan{Devices: []host{{IP: "10.0.0.10", MAC: mac + "01", State: "up"}, {IP: "10.0.0.2", MAC: mac + "12", State: "up"}, {IP: "10.0.0.3", State: "down"}, {IP: "10.0.0.4", State: "unknown"}, {IP: "10.0.0.6", State: "up"}}}
	d := Compare(old, new)
	got := map[string]int{}
	for _, v := range d {
		got[v.Kind]++
	}
	expected := map[string]int{"IP 变更": 1, "MAC 变更": 1, "离线": 1, "本次未响应": 1, "本次未观测": 1, "新增": 1}
	if !reflect.DeepEqual(got, expected) {
		t.Fatal(d)
	}
	if len(Compare(old, old)) != 0 {
		t.Fatal("unchanged sample has differences")
	}
}

func TestDiffDistinguishesFlappingFromConfirmedOffline(t *testing.T) {
	before := site.Scan{Devices: []site.Device{
		{IP: "192.0.2.2", State: "up"},
		{IP: "192.0.2.3", State: "up"},
		{IP: "192.0.2.4", State: "flapping"},
		{IP: "192.0.2.5", State: "flapping"},
	}}
	after := site.Scan{Devices: []site.Device{
		{IP: "192.0.2.2", State: "flapping"},
		{IP: "192.0.2.3", State: "offline"},
		{IP: "192.0.2.4", State: "online"},
		{IP: "192.0.2.5", State: "flapping"},
		{IP: "192.0.2.6", State: "flapping"},
	}}
	got := map[string]int{}
	for _, d := range Compare(before, after) {
		got[d.Kind]++
		if d.Kind == flappingDifference && d.IP != "192.0.2.2" && d.IP != "192.0.2.6" {
			t.Errorf("wrong address for targeted retest: %+v", d)
		}
	}
	want := map[string]int{flappingDifference: 2, "离线": 1, "恢复在线": 1}
	if !reflect.DeepEqual(got, want) || len(Compare(after, after)) != 0 {
		t.Fatalf("wrong changes: %v", Compare(before, after))
	}
}
