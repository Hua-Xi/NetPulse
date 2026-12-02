package discovery

import (
	"fmt"
	"strings"
	"testing"

	"netpulse.mobile/internal/network"
)

func TestConflictingIPDiscoveryKeepsBothCamerasAndUnidentifiedReplies(t *testing.T) {
	const ip = "192.168.0.16"
	frame := func(mac, serial, model string) string {
		return fmt.Sprintf("<ProbeMatch><IPv4Address>%s</IPv4Address><DeviceDescription>%s</DeviceDescription><MAC>%s</MAC><DeviceSN>%s</DeviceSN></ProbeMatch>", ip, model, mac, serial)
	}
	knownA := frame("00-AA-11-33-44-55", "CAMERA-A-FULL", "Model A")
	repeatedA := frame("00:aa:11:33:44:55", "CAMERA-A-FULL", "Model A")
	knownB := frame("02-BB-11-33-44-55", "CAMERA-B-FULL", "Model B")
	unknown := "<Envelope><Body><ProbeMatches><ProbeMatch><XAddrs>http://" + ip + "/onvif</XAddrs></ProbeMatch></ProbeMatches></Body></Envelope>"
	for _, fixtures := range [][]string{{unknown, knownA, repeatedA, knownB}, {knownB, knownA, unknown, repeatedA}} {
		records := observations{}
		for _, wire := range fixtures {
			protocol := "SADP"
			if wire == unknown {
				protocol = "ONVIF"
			}
			rows := Parse(protocol, []byte(wire), ip)
			if len(rows) != 1 {
				t.Fatalf("unexpected %s fixture parse: %+v", protocol, rows)
			}
			addRecord(records, rows[0])
		}
		rows := records.devices([]network.ARPNeighbor{{IP: ip, MAC: "02:bb:11:33:44:55", Interface: "eth0"}}, "eth0")
		if len(rows) != 3 {
			t.Fatalf("wanted two cameras and an unidentified reply, got %+v", rows)
		}
		unknownRow, a, b := rows[0], rows[1], rows[2]
		if !a.IPConflict || !b.IPConflict || a.IdentityAmbiguous || b.IdentityAmbiguous ||
			a.MAC != "00:aa:11:33:44:55" || a.Serial != "CAMERA-A-FULL" || a.Name != "Model A" ||
			b.MAC != "02:bb:11:33:44:55" || b.Serial != "CAMERA-B-FULL" || b.Name != "Model B" {
			t.Fatalf("identities or evidence mixed: %+v", rows)
		}
		if unknownRow.MAC != "" || unknownRow.Serial != "" || !unknownRow.IdentityAmbiguous || !unknownRow.IPConflict ||
			unknownRow.ManagementURL == "" || a.ManagementURL != "" || b.ManagementURL != "" {
			t.Fatalf("generic reply was assigned to hardware: %+v", rows)
		}
	}
}

func TestReplyWithoutMACRequiresEnoughEvidenceToAttach(t *testing.T) {
	const ip, hw = "192.168.11.7", "02:ab:00:00:00:07"
	records := observations{}
	addRecord(records, Device{IP: ip, MAC: hw, Serial: "old-000001", Protocols: []string{"SADP"}})
	addRecord(records, Device{IP: ip, Serial: "new-000001", Vendor: "Second", Protocols: []string{"DHIP"}})
	addRecord(records, Device{IP: ip, Serial: "old-000001", Firmware: "firmware-A", Protocols: []string{"fixture"}})
	rows := records.devices(nil, "")
	if len(rows) != 2 || !rows[0].IdentityAmbiguous || rows[0].Serial != "new-000001" ||
		rows[1].Serial != "old-000001" || rows[1].Vendor == "Second" || rows[1].Firmware != "firmware-A" ||
		!strings.Contains(rows[1].Method, "fixture") {
		t.Fatalf("full serial matching failed: %+v", rows)
	}
	addRecord(records, Device{IP: ip, MAC: hw, Serial: "contradiction"})
	rows = records.devices(nil, "")
	if len(rows) < 2 || !rows[len(rows)-1].IdentityAmbiguous {
		t.Fatalf("contradictory serials lost their warning: %+v", rows)
	}
}

func TestScopedNeighborIsOnlyAHint(t *testing.T) {
	const ip = "192.168.0.10"
	r := observations{}
	addRecord(r, Device{IP: ip, Model: "generic", Protocols: []string{"ONVIF"}})
	neighbors := []network.ARPNeighbor{{IP: ip, MAC: "00:11:22:33:44:55", Interface: "eth0"}, {IP: ip, MAC: "02:22:33:44:55:66", Interface: "wlan0"}}
	d := r.devices(neighbors, "eth0")[0]
	if d.MAC != neighbors[0].MAC || !d.IdentityAmbiguous || d.IPConflict {
		t.Fatalf("unexpected neighbor attribution: %+v", d)
	}
	if d := r.devices(neighbors, "usb0")[0]; d.MAC != "" || !d.IdentityAmbiguous {
		t.Fatal(d)
	}
}

func TestClonedMACAcrossIPsNeedsAConsistentSerial(t *testing.T) {
	const hw = "02:00:00:00:00:11"
	for _, serial := range []string{"", "other", "full-serial"} {
		records := observations{}
		addRecord(records, Device{IP: "192.168.0.10", MAC: hw, Serial: "full-serial"})
		addRecord(records, Device{IP: "192.168.0.20", MAC: hw, Serial: serial})
		for _, d := range records.devices(nil, "") {
			if d.IdentityAmbiguous != (serial != "full-serial") {
				t.Fatalf("%q: %+v", serial, d)
			}
		}
	}
}
