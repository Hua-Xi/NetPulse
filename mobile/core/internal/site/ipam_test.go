// SPDX-License-Identifier: GPL-3.0-only
package site

import (
	"netpulse.mobile/internal/network"
	"testing"
)

func TestInterfaceEvidenceDoesNotPolluteSite(t *testing.T) {
	p := Package{Reservations: []Reservation{{IP: "192.0.2.1", Reserved: true, Note: "网关保留"}}, Scans: []Scan{{Devices: []Device{{IP: "192.0.2.5", State: "flapping"}}}}}
	link := network.Interface{IP: "192.0.2.100", Gateway: "192.0.2.1"}
	m, err := p.IPAM("192.0.2.0/24", link, link, network.Interface{IP: "198.51.100.81"})
	if err != nil || m.Used != 3 || m.Cells[0].Role != "gateway" || m.Cells[0].Note != "网关保留" || !m.Cells[4].Occupied || m.Cells[99].Role != "local" || !m.Cells[99].Occupied {
		t.Fatal(err, m.Used, m.Cells[0], m.Cells[99])
	}
	old, err := p.IPAM("192.0.2.0/24")
	if err != nil || old.Used != 2 || old.Cells[99].Occupied || old.Cells[0].Role != "" {
		t.Fatal("旧接口不能作为持久记录保留")
	}
}
