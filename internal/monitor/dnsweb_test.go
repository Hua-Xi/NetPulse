package monitor

import (
	"netpulse/internal/netcard"
	"testing"
)

func TestDNSWebPresetPlans(t *testing.T) {
	inv := netcard.Inventory{Adapters: []netcard.Adapter{{Index: 2, Status: "Up", DNS: []string{"10.1.2.3"}}}, Routes: []netcard.Route{{Index: 2, Destination: "0.0.0.0/0", NextHop: "10.1.2.1"}}}
	w, err := DNSWeb(inv)
	if err != nil || len(w.Targets) != 5 {
		t.Fatal(w, err)
	}
	list := plans(w)
	for i := 1; i < 4; i++ {
		c := list[i].config
		if c.Protocol != "dns" || c.DNSName != "www.baidu.com" || c.Port != 53 {
			t.Fatal(c)
		}
	}
	c := list[4].config
	if c.Protocol != "http" || c.Target != "https://www.baidu.com:443/" || c.Address != "" {
		t.Fatal(c)
	}
	inv.Adapters[0].DNS = []string{"223.5.5.5"}
	w, err = DNSWeb(inv)
	if err != nil || len(w.Targets) != 4 {
		t.Fatal(w, err)
	}
	w.Targets[3].IP = "www.baidu.com/@elsewhere"
	if _, e := w.Normalize(); e == nil {
		t.Fatal("invalid HTTPS host")
	}
}
