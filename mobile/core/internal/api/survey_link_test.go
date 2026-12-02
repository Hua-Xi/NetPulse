package api

import (
	"testing"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestSurveyUsesRequestedInterfaceAndNetworkHistory(t *testing.T) {
	wifi := network.Interface{Name: "wlan0", IP: "192.0.2.10", Prefix: 24, Index: 3, NetworkID: "24", Transport: "wifi"}
	usb := network.Interface{Name: "eth1", IP: "192.0.2.11", Prefix: 24, Index: 7, NetworkID: "36", Transport: "ethernet"}
	links := network.Links{Interfaces: []network.Interface{wifi, usb}}
	got, err := surveyLink(links, "scan", usb.Name, usb.IP)
	if err != nil || got.Name != usb.Name || surveyNetworkKey(links, got) == surveyNetworkKey(links, wifi) {
		t.Fatal(got, err)
	}
	if _, err := surveyLink(links, "discover", wifi.Name, usb.IP); err == nil {
		t.Fatal("used address on other interface")
	}
	links.Interfaces[0].IP = usb.IP
	if _, err := surveyLink(links, "scan", usb.Name, usb.IP); err == nil {
		t.Fatal("same source on two interfaces is ambiguous")
	}
}

func TestChangesRequireCompleteComparableSnapshots(t *testing.T) {
	const key = "192.0.2.0/24@36"
	first := site.Device{IP: "192.0.2.30", MAC: "02:00:00:00:00:01", State: "up"}
	snap := site.Scan{NetworkKey: key, Adapter: "eth1", LocalIP: "192.0.2.11", Scope: "192.0.2.11", Source: "设备发现", Complete: true, Devices: []site.Device{first}}
	report := network.Report{Adapter: snap.Adapter, IP: snap.LocalIP, Scope: snap.Scope, Completed: true, Devices: []network.Device{
		{IP: first.IP, MAC: "02-00-00-00-00-01", State: "online"},
		{IP: first.IP, MAC: "02-00-00-00-00-02", State: "online"},
	}}
	if got := surveyChanges([]site.Scan{snap}, report, "discover", key); got == nil || got.Added != 1 || got.Missing != 0 {
		t.Fatal(got)
	}
	report.Devices = nil
	if got := surveyChanges([]site.Scan{snap}, report, "discover", key); got == nil || got.Missing != 1 {
		t.Fatal(got)
	}
	for _, alter := range []func(*site.Scan){func(s *site.Scan) { s.Complete = false }, func(s *site.Scan) { s.Adapter = "wlan0" }, func(s *site.Scan) { s.LocalIP = "192.0.2.17" }, func(s *site.Scan) { s.Source = "网段扫描" }, func(s *site.Scan) { s.NetworkKey = "" }} {
		other := snap
		alter(&other)
		if got := surveyChanges([]site.Scan{other}, report, "discover", key); got != nil {
			t.Fatal(other, got)
		}
	}
	report.Completed = false
	if got := surveyChanges([]site.Scan{snap}, report, "discover", key); got != nil {
		t.Fatal("partial scan presented as completed", got)
	}
}

func TestSummaryNeverCountsAddressChangeAsNewDevice(t *testing.T) {
	const mac = "02:00:00:00:00:01"
	prev := site.Scan{Complete: true, Source: "设备发现", Adapter: "wlan0", LocalIP: "192.0.2.5", Scope: "192.0.2.5", NetworkKey: "wifi",
		Devices: []site.Device{{IP: "192.0.2.64", MAC: mac, State: "up"}}}
	now := network.Report{Completed: true, Adapter: prev.Adapter, IP: prev.LocalIP, Scope: prev.Scope, Devices: []network.Device{{IP: "192.0.2.80", MAC: "02-00-00-00-00-01", State: "online"}}}
	if c := surveyChanges([]site.Scan{prev}, now, "discover", "wifi"); c == nil || c.Added != 0 || c.Missing != 0 {
		t.Fatal(c)
	}
}
