package main

import (
	"netpulse/internal/cctvprov"
	"netpulse/internal/discovery"
	"testing"
)

func TestCameraChangeUsesLatestDeviceIdentity(t *testing.T) {
	a := NewApp()
	dev := cctvprov.Device{IP: "192.0.2.64", MAC: "00:11:22:33:44:55"}
	a.lastDiscovery = discovery.Result{Devices: []discovery.Device{{IP: dev.IP, MAC: dev.MAC, Activation: "false"}}}
	if err := a.cameraDesk.CheckDevice(dev); err == nil {
		t.Fatal("accepted an inactive camera")
	}
	a.lastDiscovery.Devices[0].Activation = "true"
	a.lastDiscovery.Devices[0].MAC = "00:11:22:33:44:66"
	if err := a.cameraDesk.CheckDevice(dev); err == nil {
		t.Fatal("accepted a different device")
	}
	a.lastDiscovery.Devices[0].MAC = "00-11-22-33-44-55"
	if err := a.cameraDesk.CheckDevice(dev); err != nil {
		t.Fatal(err)
	}
	dev.MAC = ""
	a.lastDiscovery.Devices = append(a.lastDiscovery.Devices, discovery.Device{IP: dev.IP, MAC: "00:11:22:33:44:66"})
	if err := a.cameraDesk.CheckDevice(dev); err == nil {
		t.Fatal("accepted ambiguous IP-only target")
	}
}
