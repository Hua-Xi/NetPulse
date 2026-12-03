// Package discovery collects local-link inventory advertisements.
package discovery

import (
	"bytes"
	"encoding/xml"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

type Device struct {
	LinkIPv6       string `json:"linkIPv6,omitempty"`
	Kind           string `json:"kind,omitempty"`
	Gateway        bool   `json:"gateway,omitempty"`
	Hits           int    `json:"hits"`
	IP             string `json:"ip"`
	MAC            string `json:"mac"`
	Vendor         string `json:"vendor"`
	Model          string `json:"model"`
	Mask           string `json:"mask"`
	Activation     string `json:"activation"`
	ResetAbility   string
	BootTime       string
	DHCP           string
	DefaultGateway string
	SDKPort        string
	HTTPPort       string
	Firmware       string
	Serial         string
	URLs           []string `json:"urls"`
	ManagementURL  string   `json:"managementUrl,omitempty"`
	Protocols      []string `json:"protocols"`
	SameSubnet     bool     `json:"sameSubnet"`
	Interface      int      `json:"interface"`
	Port           string   `json:"port"`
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

// Only a service on the replying camera may become a management target.
func onvifOrigin(raw string, source netip.Addr) string {
	if !source.Is4() || !(source.IsPrivate() || source.IsLinkLocalUnicast()) || len(raw) > 512 || strings.Contains(raw, `\`) {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := source.String()
	if u.Host != host {
		port, found := strings.CutPrefix(u.Host, host+":")
		number, err := strconv.ParseUint(port, 10, 16)
		if !found || err != nil || number == 0 {
			return ""
		}
		host = net.JoinHostPort(host, strconv.FormatUint(number, 10))
	}
	return u.Scheme + "://" + host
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
	case "ONVIF":
		var m struct {
			Matches []struct{ XAddrs, Scopes string } `xml:"Body>ProbeMatches>ProbeMatch"`
		}
		if xml.Unmarshal(raw, &m) != nil {
			return nil
		}
		var out []Device
		peer, _ := netip.ParseAddr(d.IP)
		for _, match := range m.Matches {
			v := d
			for _, advertised := range strings.Fields(match.XAddrs) {
				if origin := onvifOrigin(advertised, peer); origin != "" {
					if v.ManagementURL == "" {
						v.ManagementURL = origin
					}
					v.URLs = append(v.URLs, origin)
					if len(v.URLs) == 8 {
						break
					}
				}
			}
			for _, s := range strings.Fields(match.Scopes) {
				u, e := url.Parse(s)
				if e == nil && (strings.HasPrefix(u.Path, "/hardware/") || v.Model == "" && strings.HasPrefix(u.Path, "/name/")) {
					v.Model = textField(strings.SplitN(u.Path, "/", 3)[2])
					if strings.HasPrefix(u.Path, "/hardware/") {
						v.Kind = advertisedKind(v.Model)
					}
				}
			}
			if v.IP != "" && len(v.URLs) > 0 {
				out = append(out, v)
			}
		}
		return out
	case "TDP":
		if !decodeTDP(raw, &d) {
			return nil
		}
		d.Kind = advertisedKind(d.Model)
	case "SADP", "DHIP":
		adapter, _ := CameraProtocol(protocol)
		parsed, err := adapter.DecodeReply("discovery", "", source, raw)
		if err != nil {
			return nil
		}
		d = parsed
		d.Protocols = []string{protocol}
		d.Kind = advertisedKind(d.Model)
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
	if badge := linkBadge(protocol); badge != "" {
		d.Protocols = append(d.Protocols, badge)
	}
	return []Device{d}
}
