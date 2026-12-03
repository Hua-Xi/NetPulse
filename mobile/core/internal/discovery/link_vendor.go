// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"bytes"
	"encoding/binary"
	"net"
	"strings"
)

const localBroadcast = "255.255.255.255"

// MNDP's empty advertisement header requests discovery. UBNT v1 uses the
// four-byte discovery request, never the authenticated management protocol.
func linkVendorProbes() []probe {
	return []probe{
		{name: "MNDP", group: localBroadcast, port: 5678, data: []byte{0, 0, 0, 0}},
		{name: "UBNT", group: localBroadcast, port: 10001, data: []byte{1, 0, 0, 0}},
	}
}

func decodeLinkVendor(name string, raw []byte, d *Device) bool {
	if len(raw) <= 4 || len(raw) > 8192 || d.IP == "" {
		return false
	}
	switch name {
	case "MNDP":
		if raw[0] != 0 || raw[1] != 0 {
			return false
		}
		var identity, platform, board string
		for data := raw[4:]; len(data) > 0; {
			if len(data) < 4 {
				return false
			}
			field := binary.BigEndian.Uint16(data)
			n := int(binary.BigEndian.Uint16(data[2:]))
			if n > len(data)-4 {
				return false
			}
			value := data[4 : 4+n]
			switch field {
			case 1:
				if n == 6 {
					d.MAC = mac(net.HardwareAddr(value).String())
				}
			case 5:
				identity = textField(string(value))
			case 7:
				d.Firmware = textField(string(value))
			case 8:
				platform = textField(string(value))
			case 12:
				board = textField(string(value))
			case 16:
				d.Port = textField(string(value))
			}
			data = data[4+n:]
		}
		if d.MAC == "" || (identity == "" && platform == "" && board == "") {
			return false
		}
		d.Model = strings.Join(nonempty(identity, board, platform), " · ")
		d.Vendor = "MikroTik"
	case "UBNT":
		if raw[0] != 1 || raw[1] != 0 || int(binary.BigEndian.Uint16(raw[2:])) != len(raw)-4 {
			return false
		}
		var host, model, platform, identityMAC, reportedMAC string
		sender := net.ParseIP(d.IP).To4()
		for data := raw[4:]; len(data) > 0; {
			if len(data) < 3 {
				return false
			}
			n := int(binary.BigEndian.Uint16(data[1:]))
			if n > len(data)-3 {
				return false
			}
			value := data[3 : 3+n]
			switch data[0] {
			case 1:
				if n == 6 {
					identityMAC = mac(net.HardwareAddr(value).String())
				}
			case 2:
				if n == 10 && bytes.Equal(sender, value[6:]) {
					reportedMAC = mac(net.HardwareAddr(value[:6]).String())
				}
			case 3:
				d.Firmware = textField(string(value))
			case 11:
				host = textField(string(value))
			case 12:
				platform = textField(string(value))
			case 20, 21:
				if model == "" {
					model = textField(string(value))
				}
			}
			data = data[3+n:]
		}
		d.MAC = reportedMAC
		if d.MAC == "" {
			d.MAC = identityMAC
		}
		if d.MAC == "" || (host == "" && platform == "" && model == "") {
			return false
		}
		d.Model = strings.Join(nonempty(host, model, platform), " · ")
		d.Vendor = "Ubiquiti"
	default:
		return false
	}
	d.Kind = "网络设备"
	d.Protocols = []string{"L2-" + name}
	return true
}

func nonempty(fields ...string) []string {
	result := fields[:0]
	for _, field := range fields {
		if field != "" && (len(result) == 0 || result[len(result)-1] != field) {
			result = append(result, field)
		}
	}
	return result
}

func linkBadge(protocol string) string {
	switch protocol {
	case "DHIP":
		return "L2-Dahua"
	case "TDP":
		return "L2-TDP"
	default:
		return ""
	}
}
