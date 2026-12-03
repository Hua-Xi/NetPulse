// Package capture decodes bounded Ethernet observations from a single local interface.
package capture

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"strings"
	"time"

	"netpulse/data"
	"netpulse/internal/discovery"
	"netpulse/internal/packetdiag"
)

const MaxPackets = 5000
const MaxBytes = 32 << 20

type Config struct {
	Listen     bool   `json:"listen,omitempty"`
	Continuous bool   `json:"continuous,omitempty"`
	Interface  int    `json:"interface"`
	Seconds    int    `json:"seconds"`
	Filter     string `json:"filter"`
	IP         string `json:"ip"`
	Port       int    `json:"port"`
}
type Packet struct {
	Time        time.Time `json:"time" ts_type:"string"`
	Source      string    `json:"source"`
	Destination string    `json:"destination"`
	Protocol    string    `json:"protocol"`
	SrcPort     uint16    `json:"srcPort,omitempty"`
	DstPort     uint16    `json:"dstPort,omitempty"`
	Wire        int       `json:"wire"`
	Issue       string    `json:"issue,omitempty"`
	Explanation string    `json:"explanation,omitempty"`
	raw         []byte
}
type Report struct {
	Diagnosis *packetdiag.Report `json:"diagnosis,omitempty"`
	Packets   []Packet           `json:"packets"`
	Issues    map[string]int     `json:"issues"`
	Reason    string             `json:"reason"`
}

var words map[string]struct{ Description string }

func init() {
	if err := json.Unmarshal(data.Glossary, &words); err != nil {
		panic(err)
	}
}

var be = binary.BigEndian

type observation struct {
	Packet
	ipProto string
	seq     uint32
	span    uint32
	syn     bool
	mac     string
}

func decode(b []byte) (o observation) {
	if len(b) < 14 {
		return
	}
	o.Source = net.HardwareAddr(b[6:12]).String()
	o.Destination = net.HardwareAddr(b[:6]).String()
	o.Protocol = "Ethernet"
	typ := be.Uint16(b[12:])
	p := b[14:]
	for typ == 0x8100 || typ == 0x88a8 {
		if len(p) < 4 {
			return
		}
		typ = be.Uint16(p[2:])
		p = p[4:]
	}
	var proto byte
	switch typ {
	case 0x0806:
		o.Protocol = "ARP"
		if len(p) >= 28 && be.Uint16(p) == 1 && be.Uint16(p[2:]) == 0x800 && p[4] == 6 && p[5] == 4 && (be.Uint16(p[6:]) == 1 || be.Uint16(p[6:]) == 2) {
			o.Source = net.IP(p[14:18]).String()
			o.Destination = net.IP(p[24:28]).String()
			o.mac = net.HardwareAddr(p[8:14]).String()
		}
		return
	case 0x0800:
		if len(p) < 20 || p[0]>>4 != 4 {
			return
		}
		h := int(p[0]&15) * 4
		end := int(be.Uint16(p[2:]))
		if h < 20 || h > len(p) || end < h {
			return
		}
		o.Protocol = "IPv4"
		o.Source = net.IP(p[12:16]).String()
		o.Destination = net.IP(p[16:20]).String()
		if be.Uint16(p[6:])&0x3fff != 0 {
			return
		}
		proto = p[9]
		p = p[h:min(len(p), end)]
	case 0x86dd:
		if len(p) < 40 || p[0]>>4 != 6 {
			return
		}
		o.Protocol = "IPv6"
		o.Source = net.IP(p[8:24]).String()
		o.Destination = net.IP(p[24:40]).String()
		proto = p[6]
		p = p[40:min(len(p), 40+int(be.Uint16(p[4:])))]
		for proto == 0 || proto == 43 || proto == 60 {
			if len(p) < 2 {
				return
			}
			n := (int(p[1]) + 1) * 8
			if n > len(p) {
				return
			}
			proto = p[0]
			p = p[n:]
		}
	default:
		return
	}
	switch proto {
	case 1, 58:
		o.Protocol = "ICMP"
		if len(p) >= 8 && ((proto == 1 && p[0] == 3) || (proto == 58 && p[0] == 1)) {
			o.Issue = "unreachable"
		}
		return
	case 6, 17:
		if len(p) < 8 {
			return
		}
		o.SrcPort = be.Uint16(p)
		o.DstPort = be.Uint16(p[2:])
		if proto == 6 {
			if len(p) < 20 {
				return
			}
			h := int(p[12]>>4) * 4
			if h < 20 || h > len(p) {
				return
			}
			o.Protocol = "TCP"
			o.seq = be.Uint32(p[4:])
			o.syn = p[13]&2 != 0
			o.span = uint32(len(p) - h)
			if o.syn {
				o.span++
			}
			if p[13]&1 != 0 {
				o.span++
			}
			if p[13]&4 != 0 {
				o.Issue = "rst"
			}
			p = p[h:]
		} else {
			o.Protocol = "UDP"
			n := int(be.Uint16(p[4:]))
			if n < 8 {
				return
			}
			p = p[8:min(len(p), n)]
		}
		o.ipProto = o.Protocol
		has := func(n uint16) bool { return o.SrcPort == n || o.DstPort == n }
		switch {
		case has(53):
			o.Protocol = "DNS"
			if proto == 6 {
				if len(p) < 2 {
					return
				}
				n := int(be.Uint16(p))
				p = p[2:min(len(p), 2+n)]
			}
			if len(p) >= 12 && p[2]&128 != 0 {
				switch p[3] & 15 {
				case 2:
					o.Issue = "servfail"
				case 3:
					o.Issue = "nxdomain"
				}
			}
		case proto == 17 && (has(67) || has(68) || has(546) || has(547)):
			o.Protocol = "DHCP"
		case has(554) || has(8000) || has(37777):
			o.Protocol = "RTSP"
		case has(443):
			o.Protocol = "HTTPS"
		case has(80):
			o.Protocol = "HTTP"
		}
	}
	return
}

type flow struct {
	src, dst string
	sp, dp   uint16
}
type collector struct {
	cfg     Config
	filters map[string]bool
	seq     map[flow]uint32
	arp     map[string]string
	size    int
	report  Report
}

func newCollector(c Config) (*collector, error) {
	if c.Continuous && !c.Listen {
		return nil, errors.New("持续运行只适用于插线静听")
	}
	if c.Listen {
		c.IP = ""
		c.Port = 0
		c.Filter = "all"
		c.Seconds = 15
	}
	if c.Interface < 1 || c.Seconds < 0 || c.Seconds > 60 || c.Port < 0 || c.Port > 65535 {
		return nil, errors.New("请选择有效网卡、1–60 秒与有效端口")
	}
	if c.IP != "" {
		ip, e := netip.ParseAddr(c.IP)
		if e != nil {
			return nil, errors.New("筛选地址必须是单个 IP")
		}
		c.IP = ip.Unmap().String()
	}
	if c.Seconds == 0 {
		c.Seconds = 60
	}
	if c.Filter == "" {
		c.Filter = "all"
	}
	filters := map[string]bool{}
	for _, f := range strings.Split(strings.ToUpper(c.Filter), ",") {
		switch f {
		case "ALL", "HTTP", "HTTPS", "DNS", "ARP", "DHCP", "ICMP", "RTSP":
			filters[f] = true
		default:
			return nil, errors.New("未知协议筛选")
		}
	}
	return &collector{cfg: c, filters: filters, seq: map[flow]uint32{}, arp: map[string]string{}, report: Report{Packets: []Packet{}, Issues: map[string]int{}}}, nil
}
func (c *collector) add(b []byte, n int, t time.Time) bool {
	o := decode(b)
	if o.Protocol == "" || !(c.filters["ALL"] || c.filters[o.Protocol]) || c.cfg.IP != "" && o.Source != c.cfg.IP && o.Destination != c.cfg.IP || c.cfg.Port != 0 && int(o.SrcPort) != c.cfg.Port && int(o.DstPort) != c.cfg.Port {
		return true
	}
	if c.size+len(b) > MaxBytes {
		c.report.Reason = "达到 32 MiB 字节上限"
		return false
	}
	if o.mac != "" && o.Source != "0.0.0.0" {
		if prev := c.arp[o.Source]; prev != "" && prev != o.mac {
			o.Issue = "arp_change"
		}
		c.arp[o.Source] = o.mac
	}
	if o.ipProto == "TCP" && o.span != 0 {
		k := flow{o.Source, o.Destination, o.SrcPort, o.DstPort}
		last, ok := c.seq[k]
		end := o.seq + o.span
		if ok && !o.syn && int32(o.seq-last) < 0 && o.Issue == "" {
			o.Issue = "seq_overlap"
		}
		if !ok || o.syn || int32(end-last) > 0 {
			c.seq[k] = end
		}
	}
	if o.Issue != "" {
		o.Explanation = words["capture_"+o.Issue].Description
		c.report.Issues[o.Issue]++
	}
	o.Time = t
	o.Wire = n
	o.raw = append([]byte(nil), b...)
	c.size += len(b)
	c.report.Packets = append(c.report.Packets, o.Packet)
	if len(c.report.Packets) >= MaxPackets {
		c.report.Reason = "达到 5000 包上限"
		return false
	}
	return true
}
func Run(ctx context.Context, cfg Config) (Report, error) {
	return Observe(ctx, cfg, nil)
}

// Observe publishes each accepted packet after filtering.
func Observe(ctx context.Context, cfg Config, accepted func(Packet) error) (Report, error) {
	c, e := newCollector(cfg)
	if e != nil {
		return Report{}, e
	}
	var sub context.Context
	var stop context.CancelFunc
	if c.cfg.Continuous {
		sub, stop = context.WithCancel(ctx)
	} else {
		sub, stop = context.WithTimeout(ctx, time.Duration(c.cfg.Seconds)*time.Second)
	}
	defer stop()
	var observeErr error
	diagnostics := NewDiagnosis(cfg.Interface)
	e = discovery.CapturePackets(sub, cfg.Interface, func(b []byte, n int, t time.Time) {
		if sub.Err() != nil {
			return
		}
		count := len(c.report.Packets)
		more := c.add(b, n, t)
		if len(c.report.Packets) > count {
			packet := c.report.Packets[count]
			ObserveDiagnosis(diagnostics, packet)
			if accepted != nil {
				observeErr = accepted(packet)
			}
		}
		if !more || observeErr != nil {
			stop()
		}
	})
	if observeErr != nil {
		return c.report, observeErr
	}
	if e != nil && sub.Err() == nil {
		return c.report, e
	}
	if c.report.Reason == "" {
		if ctx.Err() != nil {
			c.report.Reason = "已停止采集"
		} else {
			c.report.Reason = "采集窗口结束"
		}
	}
	diagnosis := diagnostics.Report(time.Now())
	c.report.Diagnosis = &diagnosis
	return c.report, nil
}
