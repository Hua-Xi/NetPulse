package scanner

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/netip"
	"netpulse/internal/discovery"
	"strconv"
	"strings"
	"time"
)

type xmlState struct {
	State  string `xml:"state,attr"`
	Reason string `xml:"reason,attr"`
	TTL    int    `xml:"reason_ttl,attr"`
}
type xmlAddress struct {
	Addr   string `xml:"addr,attr"`
	Type   string `xml:"addrtype,attr"`
	Vendor string `xml:"vendor,attr,omitempty"`
}
type xmlName struct {
	Name string `xml:"name,attr"`
	Type string `xml:"type,attr"`
}
type xmlScript struct {
	ID     string `xml:"id,attr"`
	Output string `xml:"output,attr"`
}
type xmlService struct {
	Version    string `xml:"version,attr,omitempty"`
	Name       string `xml:"name,attr"`
	Product    string `xml:"product,attr,omitempty"`
	Method     string `xml:"method,attr"`
	Confidence int    `xml:"conf,attr"`
}
type xmlPort struct {
	Protocol string      `xml:"protocol,attr"`
	ID       int         `xml:"portid,attr"`
	State    xmlState    `xml:"state"`
	Service  *xmlService `xml:"service,omitempty"`
	Scripts  []xmlScript `xml:"script"`
}
type xmlOS struct {
	Name     string `xml:"name,attr"`
	Accuracy int    `xml:"accuracy,attr"`
	Line     int    `xml:"line,attr"`
}
type extraReason struct {
	Reason string `xml:"reason,attr"`
	Count  int    `xml:"count,attr"`
	Proto  string `xml:"proto,attr"`
	Ports  string `xml:"ports,attr,omitempty"`
}
type extra struct {
	State   string        `xml:"state,attr"`
	Count   int           `xml:"count,attr"`
	Reasons []extraReason `xml:"extrareasons"`
}
type xmlHostScripts struct {
	Items []Evidence `xml:"script"`
}
type xmlTrace struct {
	Hops []Hop `xml:"hop"`
}
type xmlHost struct {
	Status    xmlState        `xml:"status"`
	Addresses []xmlAddress    `xml:"address"`
	Names     []xmlName       `xml:"hostnames>hostname"`
	Extras    []extra         `xml:"ports>extraports"`
	Ports     []xmlPort       `xml:"ports>port"`
	OS        []xmlOS         `xml:"os>osmatch"`
	Scripts   *xmlHostScripts `xml:"hostscript,omitempty"`
	Trace     *xmlTrace       `xml:"trace,omitempty"`
}
type finish struct {
	Time    int64  `xml:"time,attr"`
	Exit    string `xml:"exit,attr"`
	Summary string `xml:"summary,attr"`
	Elapsed string `xml:"elapsed,attr,omitempty"`
}
type counts struct {
	Up    int `xml:"up,attr"`
	Down  int `xml:"down,attr"`
	Total int `xml:"total,attr"`
}
type runStats struct {
	Finished finish `xml:"finished"`
	Hosts    counts `xml:"hosts"`
}
type level struct {
	Level int `xml:"level,attr"`
}
type xmlRun struct {
	XMLName xml.Name  `xml:"nmaprun"`
	Scanner string    `xml:"scanner,attr"`
	Version string    `xml:"version,attr"`
	Format  string    `xml:"xmloutputversion,attr"`
	Start   int64     `xml:"start,attr"`
	Verbose level     `xml:"verbose"`
	Debug   level     `xml:"debugging"`
	Hosts   []xmlHost `xml:"host"`
	Stats   runStats  `xml:"runstats"`
}

func ImportXML(ctx context.Context, input string) (Report, error) {
	r, e := newReport("导入 Nmap XML")
	if e != nil {
		return r, e
	}
	if len(input) > MaxBytes {
		return r, errors.New("XML 文件超过 6 MiB")
	}
	d := xml.NewDecoder(strings.NewReader(strings.TrimPrefix(input, "\ufeff")))
	depth, seen, services := 0, false, 0
	grouped := 0
	for {
		if e := ctx.Err(); e != nil {
			return Report{}, e
		}
		t, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return Report{}, errors.New("XML 内容损坏或实体无效")
		}
		switch v := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				if seen || v.Name.Local != "nmaprun" {
					return Report{}, errors.New("需要单一 nmaprun 根节点")
				}
				seen = true
				for _, a := range v.Attr {
					if a.Name.Local == "start" {
						if n, e := strconv.ParseInt(a.Value, 10, 64); e == nil && n > 0 && n < 253402300800 {
							r.ObservedAt = time.Unix(n, 0).UTC().Format(time.RFC3339)
						}
					}
				}
			}
			if depth == 2 && v.Name.Local == "finished" {
				for _, a := range v.Attr {
					if a.Name.Local == "elapsed" {
						if n, e := strconv.ParseFloat(a.Value, 64); e == nil && n >= 0 && n <= 2147483647 && !math.IsInf(n, 0) && !math.IsNaN(n) {
							r.ElapsedSeconds = n
						}
					}
				}
			}
			if depth == 1 && v.Name.Local == "host" {
				if len(r.Hosts) >= 4096 {
					return Report{}, errors.New("报告超过 4096 台主机")
				}
				var h xmlHost
				if e := d.DecodeElement(&h, &v); e != nil {
					return Report{}, e
				}
				for _, g := range h.Extras {
					for _, rr := range g.Reasons {
						if rr.Ports == "" {
							continue
						}
						if rr.Count < 1 || rr.Count > 65535 || rr.Count > 4194304-grouped {
							return Report{}, errors.New("报告分组端口总数过大")
						}
						grouped += rr.Count
					}
				}
				services += len(h.Ports)
				if services > 20000 {
					return Report{}, errors.New("报告超过 20000 条端口记录")
				}
				out, e := readHost(h)
				if e != nil {
					return Report{}, e
				}
				r.Hosts = append(r.Hosts, out)
				continue
			}
			depth++
			if depth > 40 {
				return Report{}, errors.New("XML 嵌套过深")
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(v)) != "" {
				return Report{}, errors.New("根节点外含有多余内容")
			}
		case xml.Directive:
			if strings.Contains(string(v), "[") {
				return Report{}, errors.New("报告不能声明自定义实体")
			}
		}
	}
	if !seen || depth != 0 {
		return Report{}, errors.New("报告为空或未完整结束")
	}
	return r, nil
}
func readHost(h xmlHost) (Host, error) {
	out := Host{State: h.Status.State, Services: []Service{}}
	if out.State != "up" && out.State != "down" && out.State != "skipped" && out.State != "flapping" && out.State != "neighbor" {
		out.State = "unknown"
	}
	if out.State == "unknown" && (h.Status.Reason == "netpulse-flapping" || h.Status.Reason == "netpulse-neighbor") {
		out.State = strings.TrimPrefix(h.Status.Reason, "netpulse-")
	}
	if h.Scripts != nil {
		out.Evidence = safeEvidence(h.Scripts.Items)
	}
	if h.Trace != nil {
		for _, v := range h.Trace.Hops {
			if _, e := netip.ParseAddr(v.IP); e == nil && v.TTL > 0 && v.TTL <= 255 && len(out.Route) < 255 {
				v.RTT = clean(v.RTT)
				out.Route = append(out.Route, v)
			}
		}
	}
	for _, a := range h.Addresses {
		if a.Type == "mac" {
			out.MAC = clean(a.Addr)
			out.Vendor = clean(a.Vendor)
		} else if ip, e := netip.ParseAddr(a.Addr); e == nil && out.Address == "" {
			out.Address = ip.Unmap().String()
		}
	}
	if out.Address == "" {
		return out, errors.New("报告主机缺少有效 IP")
	}
	if len(h.Names) > 0 {
		out.Name = discovery.CleanDeviceName(clean(h.Names[0].Name))
	}
	if len(h.OS) > 0 {
		out.OS = clean(h.OS[0].Name)
	}
	for _, g := range h.Extras {
		for _, rr := range g.Reasons {
			if rr.Ports == "" || (rr.Proto != "tcp" && rr.Proto != "udp") {
				continue
			}
			if len(rr.Ports) > 400000 || rr.Count < 1 || rr.Count > 65535 {
				return out, errors.New("分组端口范围无效")
			}
			ns, err := decodeGroup(rr.Ports, rr.Count)
			if err != nil || len(ns) != rr.Count {
				return out, errors.New("分组端口数与数据不一致")
			}
			out.Groups = append(out.Groups, PortGroup{State: clean(g.State), Reason: clean(rr.Reason), Protocol: rr.Proto, Ports: portRanges(ns), Count: len(ns)})
		}
	}
	for _, p := range h.Ports {
		if p.Protocol != "tcp" && p.Protocol != "udp" {
			continue
		}
		if p.ID < 1 || p.ID > 65535 {
			return out, errors.New("XML 包含无效端口")
		}
		s := Service{Port: p.ID, Protocol: p.Protocol, State: clean(p.State.State), Reason: clean(p.State.Reason)}
		if p.Service != nil {
			s.Name = clean(p.Service.Name)
			s.Product = clean(p.Service.Product)
			s.Version = clean(p.Service.Version)
		}
		for _, v := range p.Scripts {
			switch v.ID {
			case "ssl-cert", "snmp-info", "smb-os-discovery":
				s.Evidence = append(s.Evidence, Evidence{v.ID, clean(v.Output)})
			case "http-title":
				s.Title = clean(v.Output)
			case "netpulse-cert-issuer":
				s.Issuer = clean(v.Output)
			case "netpulse-cert-days":
				if n, e := strconv.Atoi(v.Output); e == nil {
					s.CertDays = &n
				}
			}
		}
		out.Services = append(out.Services, s)
	}
	enrich(&out)
	return out, nil
}
func exportXML(r Report) ([]byte, error) {
	stamp := r.ObservedAt
	if stamp == "" {
		stamp = r.Time
	}
	at, e := time.Parse(time.RFC3339Nano, stamp)
	if e != nil {
		return nil, e
	}
	doc := xmlRun{Scanner: "nmap", Version: "NetPulse 0.2.0", Format: "1.05", Start: at.Unix()}
	for _, h := range r.Hosts {
		typeName := "ipv4"
		if strings.Contains(h.Address, ":") {
			typeName = "ipv6"
		}
		host := xmlHost{Status: xmlState{State: h.State, Reason: "recorded"}, Addresses: []xmlAddress{{Addr: h.Address, Type: typeName}}}
		if h.State == "flapping" || h.State == "neighbor" {
			host.Status = xmlState{State: "unknown", Reason: "netpulse-" + h.State}
		}
		if len(h.Evidence) > 0 {
			host.Scripts = &xmlHostScripts{h.Evidence}
		}
		if len(h.Route) > 0 {
			host.Trace = &xmlTrace{h.Route}
		}
		if h.MAC != "" {
			host.Addresses = append(host.Addresses, xmlAddress{h.MAC, "mac", h.Vendor})
		}
		if h.Name != "" {
			host.Names = []xmlName{{h.Name, "user"}}
		}
		if h.OS != "" {
			host.OS = []xmlOS{{Name: h.OS}}
		}
		for _, g := range h.Groups {
			host.Extras = append(host.Extras, extra{g.State, g.Count, []extraReason{{g.Reason, g.Count, g.Protocol, g.Ports}}})
		}
		for _, s := range h.Services {
			p := xmlPort{ID: s.Port, Protocol: s.Protocol, State: xmlState{State: s.State, Reason: s.Reason}}
			if s.Name != "" || s.Product != "" {
				p.Service = &xmlService{Name: s.Name, Product: s.Product, Version: s.Version, Method: "probed"}
			}
			for _, v := range s.Evidence {
				p.Scripts = append(p.Scripts, xmlScript{v.ID, v.Output})
			}
			if s.Title != "" {
				p.Scripts = append(p.Scripts, xmlScript{"http-title", s.Title})
			}
			if s.Issuer != "" {
				p.Scripts = append(p.Scripts, xmlScript{"netpulse-cert-issuer", s.Issuer})
			}
			if s.CertDays != nil {
				p.Scripts = append(p.Scripts, xmlScript{"netpulse-cert-days", strconv.Itoa(*s.CertDays)})
			}
			host.Ports = append(host.Ports, p)
		}
		doc.Hosts = append(doc.Hosts, host)
		if h.State == "up" {
			doc.Stats.Hosts.Up++
		}
		if h.State == "down" {
			doc.Stats.Hosts.Down++
		}
	}
	doc.Stats.Hosts.Total = len(r.Hosts)
	doc.Stats.Finished = finish{Time: at.Unix() + int64(r.ElapsedSeconds), Exit: "success", Elapsed: strconv.FormatFloat(r.ElapsedSeconds, 'f', 3, 64), Summary: "NetPulse asset report"}
	b, e := xml.MarshalIndent(doc, "", "  ")
	return append([]byte(xml.Header), b...), e
}

func safeEvidence(in []Evidence) []Evidence {
	var out []Evidence
	for _, v := range in {
		switch v.ID {
		case "snmp-info", "smb-os-discovery", "ssl-cert", "http-title":
			out = append(out, Evidence{v.ID, clean(v.Output)})
		}
		if len(out) >= 8 {
			break
		}
	}
	return out
}
