package discovery

import (
	"netpulse.mobile/internal/network"
	"testing"
)

func TestExplicitRolesFromDiscoveryPayloads(t *testing.T) {
	ip := "10.1.2.3"
	sadp := []byte("<ProbeMatch><IPv4Address>" + ip + "</IPv4Address><DeviceDescription>DS-7608NI-K2</DeviceDescription></ProbeMatch>")
	dh := []byte(`{"params":{"deviceInfo":{"DeviceType":"DH-IPC-HFW","IPAddress":"10.1.2.3"}}}`)
	onvif := func(scope string) []byte {
		return []byte("<Envelope><Body><ProbeMatches><ProbeMatch><XAddrs>http://" + ip + "/onvif</XAddrs><Scopes>" + scope + "</Scopes></ProbeMatch></ProbeMatches></Body></Envelope>")
	}
	for _, c := range []struct {
		protocol string
		raw      []byte
		want     string
	}{
		{"SADP", sadp, "录像机"}, {"DHIP", dh, "摄像机"}, {"ONVIF", onvif("onvif://www.onvif.org/name/NVR"), ""}, {"ONVIF", onvif("onvif://www.onvif.org/hardware/SWITCH"), "交换机"}, {"ONVIF", onvif(""), ""},
	} {
		v := Parse(c.protocol, c.raw, ip)
		if len(v) != 1 {
			t.Fatal(c.protocol, v)
		}
		m := map[string]network.Device{}
		addRecord(m, v[0])
		if m[ip].Kind != c.want {
			t.Fatal(c.protocol, m[ip])
		}
	}
}
