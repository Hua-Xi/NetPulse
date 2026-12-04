// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"netpulse.mobile/internal/l3inventory"
	"netpulse.mobile/internal/network"
	"testing"
)

func TestScanIdentityPatch(t *testing.T) {
	ip := "192.168.50.31"
	mac := "02:03:04:05:06:07"
	report := network.Report{Devices: []network.Device{{IP: ip, MAC: mac, MACFromNeighbor: true, IdentityAmbiguous: true, State: "online"}}}
	lan := []network.Device{{IP: ip, MAC: mac, Kind: "录像机", Model: "DS-7608", Serial: "ORIGINAL", Vendor: "海康威视"}}
	hints := map[string]l3inventory.Device{ip: {Name: "NVR-TEST", MAC: mac}}
	mergeScanIdentity(&report, lan, hints)
	got := report.Devices[0]
	if got.Model != "DS-7608" || got.Kind != "录像机" || got.Serial != "ORIGINAL" || got.MAC != mac || got.Name != "NVR-TEST" || got.IdentityAmbiguous || got.MACFromNeighbor {
		t.Fatalf("%+v", got)
	}

	report.Devices[0] = network.Device{IP: ip, MAC: "02:03:04:05:06:08"}
	mergeScanIdentity(&report, lan, hints)
	got = report.Devices[0]
	if !got.IPConflict || got.Model != "" || got.Serial != "" {
		t.Fatalf("不同 MAC 不应合并：%+v", got)
	}
}
