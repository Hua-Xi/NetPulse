// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"testing"

	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
)

func TestScanIdentityPatch(t *testing.T) {
	ip := "192.168.50.31"
	mac := "02:03:04:05:06:07"
	report := scanner.Report{Hosts: []scanner.Host{{Address: ip, MAC: mac, State: "up", Kind: "视频设备"}}}
	rows := []discovery.Device{{IP: ip, MAC: mac, Model: "DS-7608", Serial: "ORIGINAL", Kind: "录像机", Vendor: "海康威视"}}
	mergeLiveCameras(&report, rows)
	got := report.Hosts[0]
	if got.Model != "DS-7608" || got.Kind != "录像机" || got.Serial != "ORIGINAL" || got.MAC != mac || got.Vendor != "海康威视" {
		t.Fatalf("%+v", got)
	}
	report.Hosts[0] = scanner.Host{Address: ip, MAC: "02:03:04:05:06:08", State: "up"}
	mergeLiveCameras(&report, rows)
	got = report.Hosts[0]
	if !got.CameraConflict || got.Model != "" || got.Serial != "" {
		t.Fatalf("不同 MAC 不应合并：%+v", got)
	}
}
