// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"net"
	"strings"
)

func decodeTDP(raw []byte, d *Device) bool {
	if len(raw) <= 16 || raw[0] != 2 || raw[1] != 0 || binary.BigEndian.Uint16(raw[2:4]) != 1 || int(binary.BigEndian.Uint16(raw[4:6])) != len(raw)-16 {
		return false
	}
	// TDP calculates CRC-32 over its complete frame, seeding the checksum field.
	sum := crc32.NewIEEE()
	sum.Write(raw[:12])
	sum.Write([]byte{0x5a, 0x6b, 0x7c, 0x8d})
	sum.Write(raw[16:])
	if binary.BigEndian.Uint32(raw[12:16]) != sum.Sum32() {
		return false
	}
	var msg struct {
		Error  *int `json:"error_code"`
		Result struct {
			Type       string `json:"device_type"`
			Model      string `json:"device_model"`
			IP         string `json:"ip"`
			MAC        string `json:"mac"`
			Brand      string `json:"device_brand"`
			Firmware   string `json:"firmware_version"`
			Management struct {
				HTTPPort json.RawMessage `json:"http_port"`
				HTTPS    bool            `json:"is_support_https"`
			} `json:"mgt_encrypt_schm"`
		} `json:"result"`
	}
	if json.Unmarshal(raw[16:], &msg) != nil || msg.Error == nil || *msg.Error != 0 {
		return false
	}
	v := msg.Result
	model := strings.ToUpper(v.Model)
	d.MAC, d.Model, d.Firmware = mac(v.MAC), textField(v.Model), textField(v.Firmware)
	// Only the datagram sender can be attributed a direct response. A stale or
	// foreign address in a broadcast must not promote another scan target.
	if v.IP != "" && address(v.IP) != d.IP {
		return false
	}
	if d.Model == "" || d.IP == "" {
		return false
	}
	d.Vendor = "TP-LINK"
	if strings.HasPrefix(model, "MIPC") || strings.HasPrefix(model, "MNVR") || strings.HasPrefix(model, "MERCURY") || strings.EqualFold(v.Brand, "MERCURY") {
		d.Vendor = "水星"
	}
	if port := portText(scalar(v.Management.HTTPPort)); port != "" {
		scheme := "http"
		if v.Management.HTTPS {
			scheme = "https"
		} else {
			d.HTTPPort = port
		}
		d.URLs = []string{scheme + "://" + net.JoinHostPort(d.IP, port)}
	}
	return true
}
