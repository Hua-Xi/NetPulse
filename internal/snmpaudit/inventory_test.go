package snmpaudit

import "testing"

func TestParseRouteAndNeighborTables(t *testing.T) {
	cols := map[string]column{routeMask: {"10.1.0.0": {tag: 0x40, b: []byte{255, 255, 0, 0}}}, cidrRoute: {"10.1.2.0.255.255.255.0.0.10.1.2.1": {tag: 0x40, b: []byte{255, 255, 255, 0}}}, arpPhys: {"12.10.1.2.8": {tag: 4, b: []byte{2, 0, 0, 1, 2, 3}}}, ifDesc: {"12": {tag: 4, b: []byte("Vlan12")}, "24": {tag: 4, b: []byte("GE24")}}, fdbPort: {"2.0.0.1.2.3": {tag: 2, b: []byte{7}}}, bridgeIf: {"7": {tag: 2, b: []byte{24}}}, lldpLocalDesc: {"9": {tag: 4, b: []byte("GE24")}}, lldpRemoteName: {"1234.9.1": {tag: 4, b: []byte("edge-switch")}}}
	r := inventoryFromColumns(cols)
	if len(r.Routes) != 2 || len(r.Neighbors) != 1 {
		t.Fatal(r)
	}
	n := r.Neighbors[0]
	if n.Network != "10.1.2.0/24" || n.MAC != "02:00:00:01:02:03" || n.Interface != "Vlan12" || n.Port != "GE24 · LLDP edge-switch" {
		t.Fatal(n)
	}
}
