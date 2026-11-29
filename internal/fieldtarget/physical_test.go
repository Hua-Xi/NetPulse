package fieldtarget

import (
	"netpulse/internal/envcheck"
	"testing"
)

func TestPhysicalSelection(t *testing.T) {
	candidates := []envcheck.Adapter{
		{Name: "TUN", Index: 1, Up: true, Addresses: []string{"198.18.0.1/15"}, Gateways: []string{"198.18.0.2"}},
		{Name: "offline", Index: 2, Addresses: []string{"192.168.3.5/24"}},
		{Name: "Ethernet", Index: 3, Up: true, Addresses: []string{"169.254.8.9/16", "192.168.10.44/23", "2001:db8:1234::2/64"}, Gateways: []string{"192.168.10.1"}},
		{Name: "other", Index: 4, Up: true, Addresses: []string{"10.0.0.1/8"}}}
	hw := func(i int) bool { return i != 1 }
	v, e := Select(candidates, false, hw)
	if e != nil || v.Source != "192.168.10.44" || v.CIDR != "192.168.10.0/23" {
		t.Fatalf("%+v %v", v, e)
	}
	v, e = Select(candidates, true, hw)
	if e != nil || v.Source != "2001:db8:1234::2" {
		t.Fatalf("%+v %v", v, e)
	}
	if _, e = Select(candidates[:2], false, func(int) bool { return true }); e == nil {
		t.Fatal("used tunnel or disconnected NIC")
	}
}
