// Package discovery collects local-link inventory advertisements.
package discovery

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
)

type Device struct {
	Gateway    bool     `json:"gateway,omitempty"`
	Hits       int      `json:"hits"`
	IP         string   `json:"ip"`
	MAC        string   `json:"mac"`
	Vendor     string   `json:"vendor"`
	Model      string   `json:"model"`
	Mask       string   `json:"mask"`
	Activation string   `json:"activation"`
	URLs       []string `json:"urls"`
	Protocols  []string `json:"protocols"`
	SameSubnet bool     `json:"sameSubnet"`
	Interface  int      `json:"interface"`
	Port       string   `json:"port"`
}

func textField(s string) string {
	r := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)))
	if len(r) > 240 {
		r = r[:240]
	}
	return string(r)
}
func address(s string) string {
	ip, e := netip.ParseAddr(s)
	if e != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() || ip == netip.MustParseAddr("255.255.255.255") {
		return ""
	}
	return ip.String()
}
func mac(s string) string {
	m, e := net.ParseMAC(strings.ReplaceAll(s, "-", ":"))
	if e != nil || len(m) != 6 || m[0]&1 != 0 || bytes.Equal(m, make([]byte, 6)) {
		return ""
	}
	return m.String()
}
func management(s string) string {
	u, e := url.Parse(s)
	if e != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || len(s) > 512 {
		return ""
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
func validMask(s string) string {
	ip := net.ParseIP(s).To4()
	if ip != nil {
		if ones, bits := net.IPMask(ip).Size(); bits == 32 && ones > 0 {
			return s
		}
	}
	return ""
}
func Parse(protocol string, raw []byte, source string) []Device {
	if len(raw) == 0 || len(raw) > 32768 {
		return nil
	}
	d := Device{IP: address(source), Protocols: []string{protocol}}
	switch protocol {
	case "ONVIF":
		var m struct {
			Matches []struct{ XAddrs, Scopes string } `xml:"Body>ProbeMatches>ProbeMatch"`
		}
		if xml.Unmarshal(raw, &m) != nil {
			return nil
		}
		var out []Device
		for _, match := range m.Matches {
			v := d
			for _, s := range strings.Fields(match.XAddrs) {
				if u := management(s); u != "" && len(v.URLs) < 8 {
					v.URLs = append(v.URLs, u)
					parsed, _ := url.Parse(u)
					if len(v.URLs) == 1 && address(parsed.Hostname()) != "" {
						v.IP = address(parsed.Hostname())
					}
				}
			}
			for _, s := range strings.Fields(match.Scopes) {
				u, e := url.Parse(s)
				if e == nil && (strings.HasPrefix(u.Path, "/hardware/") || v.Model == "" && strings.HasPrefix(u.Path, "/name/")) {
					v.Model = textField(strings.SplitN(u.Path, "/", 3)[2])
				}
			}
			if v.IP != "" && len(v.URLs) > 0 {
				out = append(out, v)
			}
		}
		return out
	case "SADP":
		var m struct {
			XMLName                           xml.Name `xml:"ProbeMatch"`
			IP                                string   `xml:"IPv4Address"`
			Mask                              string   `xml:"IPv4SubnetMask"`
			DeviceDescription, MAC, Activated string
		}
		if xml.Unmarshal(raw, &m) != nil || address(m.IP) == "" {
			return nil
		}
		d.IP = address(m.IP)
		d.Mask = validMask(m.Mask)
		d.MAC = mac(m.MAC)
		d.Model = textField(m.DeviceDescription)
		d.Vendor = "海康威视"
		d.Activation = textField(m.Activated)
	case "DHIP":
		if len(raw) >= 32 && string(raw[4:8]) == "DHIP" {
			n := int(binary.LittleEndian.Uint32(raw[24:28]))
			if n < 1 || n > len(raw)-32 {
				return nil
			}
			raw = raw[32 : 32+n]
		}
		type info struct {
			DeviceType, Mac, IPAddress, SubnetMask string
			IPv4Address                            json.RawMessage
		}
		var outer struct{ Params json.RawMessage }
		if json.Unmarshal(bytes.TrimRight(raw, "\x00\r\n"), &outer) != nil {
			return nil
		}
		var params struct{ DeviceInfo json.RawMessage }
		if json.Unmarshal(outer.Params, &params) != nil {
			return nil
		}
		obj := params.DeviceInfo
		if len(obj) == 0 {
			obj = outer.Params
		}
		var v info
		if json.Unmarshal(obj, &v) != nil {
			return nil
		}
		var ipv4 struct{ IPAddress, SubnetMask string }
		if len(v.IPv4Address) > 0 {
			if json.Unmarshal(v.IPv4Address, &ipv4) != nil {
				_ = json.Unmarshal(v.IPv4Address, &ipv4.IPAddress)
			}
		}
		if v.DeviceType == "" && mac(v.Mac) == "" && address(ipv4.IPAddress) == "" && address(v.IPAddress) == "" {
			return nil
		}
		ip, mask := ipv4.IPAddress, ipv4.SubnetMask
		if ip == "" {
			ip = v.IPAddress
		}
		if mask == "" {
			mask = v.SubnetMask
		}
		if address(ip) != "" {
			d.IP = address(ip)
		}
		d.Mask = validMask(mask)
		d.MAC = mac(v.Mac)
		d.Model = textField(v.DeviceType)
		d.Vendor = "大华"
	case "SSDP":
		lines := strings.Split(string(raw), "\n")
		if !strings.HasPrefix(strings.TrimSpace(lines[0]), "HTTP/1.1 200 ") {
			return nil
		}
		for _, l := range lines[1:] {
			k, v, ok := strings.Cut(l, ":")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "location":
				if u := management(strings.TrimSpace(v)); u != "" {
					d.URLs = []string{u}
				}
			case "server":
				d.Model = textField(v)
			}
		}
		if len(d.URLs) == 0 && d.Model == "" {
			return nil
		}
	case "mDNS":
		var m dnsmessage.Message
		if m.Unpack(raw) != nil || !m.Response || len(m.Answers) == 0 {
			return nil
		}
		for _, r := range m.Answers {
			switch v := r.Body.(type) {
			case *dnsmessage.PTRResource:
				d.Model = textField(v.PTR.String())
			case *dnsmessage.AResource:
				if net.IP(v.A[:]).String() == d.IP {
					d.Model = textField(r.Header.Name.String())
				}
			}
			if d.Model != "" {
				break
			}
		}
	default:
		return nil
	}
	if d.IP == "" {
		return nil
	}
	return []Device{d}
}
