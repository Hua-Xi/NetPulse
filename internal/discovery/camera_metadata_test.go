package discovery

import (
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
)

func TestCameraFieldsOnWireAndAfterMerge(t *testing.T) {
	const ip = "192.0.2.17"
	const mac = "00:11:22:33:44:55"
	s := []byte(`<ProbeMatch><IPv4Address>192.0.2.17</IPv4Address><MAC>00-11-22-33-44-55</MAC><DeviceDescription>sample</DeviceDescription><DeviceSN>SN-01234</DeviceSN><SoftwareVersion>v1</SoftwareVersion><IPv4SubnetMask>255.255.255.0</IPv4SubnetMask><IPv4Gateway>192.0.2.1</IPv4Gateway><HttpPort>8080</HttpPort><CommandPort>8000</CommandPort><DHCP>false</DHCP><BootTime>2026-01-02</BootTime><Activated>true</Activated><PasswordResetAbility>true</PasswordResetAbility></ProbeMatch>`)
	body := []byte(`{"mac":"00:11:22:33:44:55","params":{"deviceInfo":{"DeviceType":"sample","SerialNo":"SN-01234","Version":"v1","HttpPort":8080,"Port":8000,"BootTime":"2026-01-02","Activated":true,"PasswordResetAbility":true,"IPv4Address":{"IPAddress":"192.0.2.17","DefaultGateway":"192.0.2.1","SubnetMask":"255.255.255.0","DhcpEnable":false}}}}`)
	header := make([]byte, 32)
	header[0] = 32
	copy(header[4:], "DHIP")
	binary.LittleEndian.PutUint32(header[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(header[24:], uint32(len(body)))
	for p, b := range map[string][]byte{"SADP": s, "DHIP": append(header, body...)} {
		devs := Parse(p, b, ip)
		if len(devs) != 1 {
			t.Fatal(p, devs)
		}
		before := devs[0]
		after := Merge(Result{Devices: devs}, Result{Devices: []Device{{IP: ip, MAC: mac}}}).Devices[0]
		for _, d := range []Device{before, after} {
			if d.IP != ip || d.MAC != mac || d.Model != "sample" || d.Serial != "SN-01234" || d.Firmware != "v1" || d.Mask != "255.255.255.0" || d.DefaultGateway != "192.0.2.1" || d.DHCP != "false" || d.Activation != "true" || d.ResetAbility != "true" || d.HTTPPort != "8080" || d.SDKPort != "8000" || d.BootTime != "2026-01-02" {
				t.Fatalf("%s: %+v", p, d)
			}
		}
		encoded, _ := json.Marshal(after)
		if !strings.Contains(string(encoded), "SN-01234") {
			t.Fatal("serial lost in snapshot")
		}
	}
}
