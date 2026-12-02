package discovery

import (
	"encoding/binary"
	"netpulse.mobile/internal/network"
	"testing"
)

func TestFullCameraFields(t *testing.T) {
	mac := "00:11:22:33:44:55"
	sadp := []byte("<ProbeMatch><IPv4Address>192.168.1.9</IPv4Address><DeviceDescription>DS-PRO</DeviceDescription><MAC>" + mac + "</MAC><DeviceSN>DS-PRO-123456789-EXACT</DeviceSN><SoftwareVersion>V5.7.10</SoftwareVersion><IPv4SubnetMask>255.255.255.0</IPv4SubnetMask><IPv4Gateway>192.168.1.1</IPv4Gateway><DHCP>false</DHCP><BootTime>2026-12-01 08:00</BootTime><Activated>true</Activated><PasswordResetAbility>XML</PasswordResetAbility><HttpPort>8080</HttpPort></ProbeMatch>")
	dhip := []byte(`{"params":{"deviceInfo":{"DeviceType":"IPC-test","SerialNo":"FULL-DH123456789","Version":"2.8","BootTime":"08:00","Activated":false,"PasswordResetAbility":"QR","HttpPort":8080,"IPv4Address":{"IPAddress":"192.168.1.9","SubnetMask":"255.255.255.0","DefaultGateway":"192.168.1.1","DhcpEnable":true}}}}`)
	frame := make([]byte, 32)
	copy(frame[4:8], "DHIP")
	binary.LittleEndian.PutUint32(frame[24:28], uint32(len(dhip)))
	records := map[string]network.Device{}
	for _, tc := range []struct {
		protocol                        string
		frame                           []byte
		serial, dhcp, reset, activation string
	}{
		{"SADP", sadp, "DS-PRO-123456789-EXACT", "false", "XML", "true"},
		{"DHIP", append(frame, dhip...), "FULL-DH123456789", "true", "QR", "false"},
	} {
		rows := Parse(tc.protocol, tc.frame, "192.168.1.9")
		if len(rows) != 1 {
			t.Fatal(tc.protocol, rows)
		}
		addRecord(records, rows[0])
		d := records["192.168.1.9"]
		if d.Serial != tc.serial || d.DHCP != tc.dhcp || d.ResetAbility != tc.reset || d.Activation != tc.activation ||
			d.HTTPPort != "8080" || d.Mask != "255.255.255.0" || d.DefaultGateway != "192.168.1.1" || d.Firmware == "" || d.BootTime == "" {
			t.Fatalf("%s: %+v", tc.protocol, d)
		}
	}
}
