package wifi

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestChannels(t *testing.T) {
	for f, c := range map[uint32]int{2412000: 1, 2472000: 13, 2484000: 14, 5180000: 36, 5745000: 149, 5955000: 1, 500000: 0} {
		_, v := frequency(f)
		if v != c {
			t.Fatal(f, v)
		}
	}
	r := Report{APs: []AP{{Band: "2.4GHz", Channel: 2, BSSID: "a", RSSI: -50, Quality: 80}, {Band: "2.4GHz", Channel: 2, BSSID: "a", RSSI: -90, Quality: 20}, {Band: "5GHz", Channel: 36, BSSID: "b", RSSI: -40, Quality: 90}}}
	summarize(&r)
	if r.Recommended24 != 11 || r.Recommended5 != 40 || r.Channels[1].Count != 1 || r.Channels[0].Load != 64 {
		t.Fatal(r)
	}
	z := Report{}
	summarize(&z)
	if z.Recommended24 != 0 || z.Recommended5 != 0 {
		t.Fatal(z)
	}
}
func TestRoaming(t *testing.T) {
	a := Connection{Connected: true, SSID: "site", BSSID: "01", Quality: 80}
	b := a
	b.Quality = 40
	b.BSSID = "02"
	events := transition(&a, b, time.Now())
	if len(events) != 2 || events[0].Kind != "roam" || events[1].Kind != "drop" || events[0].PreviousBSSID != "01" {
		t.Fatal(events)
	}
	if len(transition(&b, b, time.Now())) != 0 {
		t.Fatal("repeated signal warning")
	}
	b.SSID = "other"
	if transition(&a, b, time.Now())[0].Kind == "roam" {
		t.Fatal("changed network counted as roaming")
	}
}
func TestTrackerCancellationAndDenied(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	n := 0
	e := track(ctx, time.Second, func(RoamEvent) { n++; stop() }, func(context.Context) (Connection, error) { return Connection{Connected: true, Quality: 80}, nil })
	if !errors.Is(e, context.Canceled) || n != 1 {
		t.Fatal(n, e)
	}
	e = track(context.Background(), time.Second, func(RoamEvent) { t.Fatal("unexpected event") }, func(context.Context) (Connection, error) {
		return Connection{LocationDenied: true, Note: locationNote}, nil
	})
	if e == nil || e.Error() != locationNote {
		t.Fatal(e)
	}
}
