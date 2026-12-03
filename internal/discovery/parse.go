// Package discovery collects local-link inventory advertisements.
package discovery

import (
	"bytes"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
)

type Device struct {
	LinkIPv6           string   `json:"linkIPv6,omitempty"`
	Kind               string   `json:"kind,omitempty"`
	ConflictingSerials []string `json:"conflictingSerials,omitempty"`
	Serial             string   `json:"serial,omitempty"`
	Firmware           string   `json:"firmware,omitempty"`
	HTTPPort           string   `json:"httpPort,omitempty"`
	SDKPort            string   `json:"sdkPort,omitempty"`
	DefaultGateway     string   `json:"defaultGateway,omitempty"`
	DHCP               string   `json:"dhcp,omitempty"`
	BootTime           string   `json:"bootTime,omitempty"`
	ResetAbility       string   `json:"resetAbility,omitempty"`
	Gateway            bool     `json:"gateway,omitempty"`
	Hits               int      `json:"hits"`
	IP                 string   `json:"ip"`
	MAC                string   `json:"mac"`
	Vendor             string   `json:"vendor"`
	Model              string   `json:"model"`
	Mask               string   `json:"mask"`
	Activation         string   `json:"activation"`
	URLs               []string `json:"urls"`
	Protocols          []string `json:"protocols"`
	SameSubnet         bool     `json:"sameSubnet"`
	Interface          int      `json:"interface"`
	Port               string   `json:"port"`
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
	if protocol == "MNDP" || protocol == "UBNT" {
		if decodeLinkVendor(protocol, raw, &d) {
			return []Device{d}
		}
		return nil
	}
	switch protocol {
	case "ONVIF", "Uniview":
		return parseWSCameras(protocol, raw, source)
	case "SADP", "DHIP", "TDP", "Xiongmai":
		adapter, _ := CameraProtocol(protocol)
		device, err := adapter.DecodeReply("discovery", "", source, raw)
		if err != nil {
			return nil
		}
		device.Protocols = d.Protocols
		if badge := linkBadge(protocol); badge != "" {
			device.Protocols = append(device.Protocols, badge)
		}
		return []Device{device}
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
				d.Model = CleanDeviceName(textField(v))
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
		// Prefer an address-bearing hostname (including DNS-SD additional records).
		// A service enumeration PTR alone identifies a service type, not a device.
		for _, r := range append(m.Answers, m.Additionals...) {
			switch v := r.Body.(type) {
			case *dnsmessage.AResource:
				if net.IP(v.A[:]).String() == d.IP {
					name := CleanDeviceName(textField(r.Header.Name.String()))
					if name != "" {
						d.Model = name
						return []Device{d}
					}
				}
			case *dnsmessage.PTRResource:
				if name := CleanDeviceName(textField(v.PTR.String())); name != "" && d.Model == "" {
					d.Model = name
				}
			}
		}
		if d.Model == "" {
			return nil
		}
	default:
		return nil
	}
	if d.IP == "" {
		return nil
	}
	if badge := linkBadge(protocol); badge != "" {
		d.Protocols = append(d.Protocols, badge)
	}
	return []Device{d}
}
