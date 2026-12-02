package discovery

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"hash/crc32"
	"net"
	"net/url"
	"strconv"
	"strings"
)

const wsDiscovery = "http://schemas.xmlsoap.org/ws/2005/04/discovery"

// The SDK's local-search mode sends the standard WS-Discovery Probe by multicast
// and its vendor-specific UniviewProbe by broadcast on the same UDP port.
func vendorProbes(uuid string) []probe {
	unv := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="` + wsDiscovery + `" xmlns:dn="http://www.onvif.org/ver10/network/wsdl"><s:Header><a:MessageID>urn:uuid:` + uuid + `</a:MessageID><a:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</a:To><a:Action>` + wsDiscovery + `/Probe</a:Action></s:Header><s:Body><d:UniviewProbe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:UniviewProbe></s:Body></s:Envelope>`
	tdp := []byte{2, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0x46, 0x3c, 0xb5, 0xd3}
	xm := make([]byte, 20)
	xm[0] = 0xff
	binary.LittleEndian.PutUint16(xm[14:16], 1530) // IPSEARCH_REQ, no body.
	return []probe{
		{"TDP", "255.255.255.255", 20002, false, tdp},
		{"Uniview", "255.255.255.255", 3702, false, []byte(unv)},
		{"Xiongmai", "255.255.255.255", 34569, false, xm},
	}
}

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
	kind := strings.ToUpper(v.Type)
	model := strings.ToUpper(v.Model)
	if !strings.Contains(kind, "CAMERA") && !strings.Contains(kind, "IPCAM") && kind != "IPC" && !strings.Contains(kind, "NVR") && !strings.HasPrefix(model, "TL-IPC") && !strings.HasPrefix(model, "MIPC") && !strings.HasPrefix(model, "MNVR") {
		return false
	}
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
	if strings.HasPrefix(model, "MIPC") || strings.HasPrefix(model, "MNVR") {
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

// NetCommon stores dotted IPv4 in least-significant-octet-first hex.
func xmIPv4(s string) string {
	if len(s) != 10 || !strings.EqualFold(s[:2], "0x") {
		return ""
	}
	n, err := strconv.ParseUint(s[2:], 16, 32)
	if err != nil {
		return ""
	}
	return net.IPv4(byte(n), byte(n>>8), byte(n>>16), byte(n>>24)).String()
}

func decodeXiongmai(raw []byte, d *Device) bool {
	if len(raw) <= 20 || raw[0] != 0xff || binary.LittleEndian.Uint16(raw[14:16]) != 1531 || int(binary.LittleEndian.Uint32(raw[16:20])) != len(raw)-20 {
		return false
	}
	var msg struct {
		Ret  int
		Info *struct {
			HostIP, Submask, GateWay, MAC, SN string
			HttpPort, TCPPort, DeviceType     json.RawMessage
		} `json:"NetWork.NetCommon"`
	}
	if json.Unmarshal(bytes.TrimRight(raw[20:], "\x00\n\r"), &msg) != nil || msg.Ret != 100 || msg.Info == nil {
		return false
	}
	v := msg.Info
	if d.IP == "" || address(xmIPv4(v.HostIP)) != d.IP {
		return false
	}
	d.Mask, d.DefaultGateway = validMask(xmIPv4(v.Submask)), address(xmIPv4(v.GateWay))
	d.MAC, d.Serial = mac(v.MAC), textField(v.SN)
	var model string
	if json.Unmarshal(v.DeviceType, &model) == nil {
		d.Model = textField(model)
	}
	d.HTTPPort, d.SDKPort = portText(scalar(v.HttpPort)), portText(scalar(v.TCPPort))
	d.Vendor = "雄迈"
	return d.IP != ""
}

type wsCameraMatch struct {
	XAddrs string
	Scopes string
}

func scopesToCamera(scopes string, d *Device) {
	for _, s := range strings.Fields(scopes) {
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "onvif" || !strings.EqualFold(u.Host, "www.onvif.org") {
			continue
		}
		key, val, ok := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
		if !ok {
			continue
		}
		switch strings.ToLower(key) {
		case "hardware":
			d.Model = textField(val)
		case "name":
			if d.Model == "" {
				d.Model = textField(val)
			}
		case "version":
			d.Firmware = textField(val)
		case "serial":
			d.Serial = textField(val)
		case "macaddr":
			if len(val) == 12 {
				val = val[:2] + ":" + val[2:4] + ":" + val[4:6] + ":" + val[6:8] + ":" + val[8:10] + ":" + val[10:]
			}
			d.MAC = mac(val)
		case "manufacturer":
			if !strings.EqualFold(val, "NONE") {
				d.Vendor = textField(val)
			}
		}
	}
}

func parseWSCameras(protocol string, raw []byte, source string) []Device {
	var m struct {
		Standard []wsCameraMatch `xml:"Body>ProbeMatches>ProbeMatch"`
		Uniview  []wsCameraMatch `xml:"Body>UniviewProbeMatches>ProbeMatch"`
	}
	if xml.Unmarshal(raw, &m) != nil {
		return nil
	}
	matches := m.Standard
	if protocol == "Uniview" {
		matches = m.Uniview
	}
	var out []Device
	for _, match := range matches {
		d := Device{IP: address(source), Protocols: []string{protocol}}
		for _, endpoint := range strings.Fields(match.XAddrs) {
			valid := management(endpoint)
			if valid == "" || len(d.URLs) >= 8 {
				continue
			}
			u, _ := url.Parse(valid)
			if protocol == "Uniview" && (d.IP == "" || address(u.Hostname()) != d.IP) {
				continue
			}
			if len(d.URLs) == 0 && address(u.Hostname()) != "" {
				d.IP = address(u.Hostname())
				if u.Scheme == "http" {
					d.HTTPPort = portText(u.Port())
					if u.Port() == "" {
						d.HTTPPort = "80"
					}
				}
			}
			d.URLs = append(d.URLs, valid)
		}
		scopesToCamera(match.Scopes, &d)
		if protocol == "Uniview" && d.Vendor == "" {
			d.Vendor = "宇视"
		}
		if d.IP != "" && len(d.URLs) > 0 {
			out = append(out, d)
		}
	}
	return out
}
