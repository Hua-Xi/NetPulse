package envcheck

import "testing"

func TestWirelessBuffersAndBand(t *testing.T) {
	raw := make([]byte, 604)
	le.PutUint32(raw, 1)
	name := []byte("工程现场")
	le.PutUint32(raw[520:], uint32(len(name)))
	copy(raw[524:], name)
	bssid := []byte{1, 2, 3, 4, 5, 6}
	copy(raw[560:], bssid)
	le.PutUint32(raw[576:], 47)
	w, matched, e := connectionInfo(raw)
	if e != nil || w.SSID != string(name) || w.Signal != 47 || w.Advice(0) == "" {
		t.Fatal(w, e)
	}
	bss := make([]byte, 728)
	le.PutUint32(bss, uint32(len(bss)))
	le.PutUint32(bss[4:], 2)
	copy(bss[408:], bssid)
	for _, c := range []struct {
		khz  uint32
		band string
	}{{2412000, "2.4 GHz"}, {5180000, "5 GHz"}, {5975000, "6 GHz"}, {0, ""}} {
		le.PutUint32(bss[460:], c.khz)
		if got := bandFromBSS(bss, matched); got != c.band {
			t.Fatal(c, got)
		}
	}
	if bandFromBSS(bss[:720], matched) != "" {
		t.Fatal("truncated record")
	}
	le.PutUint32(raw[520:], 33)
	if _, _, err := connectionInfo(raw); err == nil {
		t.Fatal("SSID overflow")
	}
	le.PutUint32(raw[520:], 3)
	le.PutUint32(raw[576:], 101)
	if _, _, err := connectionInfo(raw); err == nil {
		t.Fatal("signal overflow")
	}
	if (WiFi{Band: "2.4 GHz", Signal: 60}).Advice(25) == "" || (WiFi{Band: "5 GHz", Signal: 60}).Advice(25) != "" {
		t.Fatal("band/jitter warning")
	}
}
func TestWinINetFlags(t *testing.T) {
	for _, c := range []struct {
		flags uint32
		saved bool
		want  ProxyState
	}{{1, false, ProxyState{}}, {1, true, ProxyState{SavedDisabled: true}}, {3, true, ProxyState{Manual: true}}, {13, false, ProxyState{PAC: true, AutoDetect: true}}} {
		if got := proxyState(c.flags, c.saved); got != c.want || got.Summary() == "" {
			t.Fatal(c, got)
		}
	}
}
