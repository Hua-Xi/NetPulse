package traffic

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net"
	"netpulse/internal/diag"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/toolbox"
	"sort"
	"strconv"
	"strings"
	"time"
)

type counter struct {
	Name                           string
	ID                             uint64
	In, Out, InPackets, OutPackets uint64
}
type LinkRate struct {
	Name   string  `json:"name"`
	Index  int     `json:"index"`
	RxMbps float64 `json:"rxMbps"`
	TxMbps float64 `json:"txMbps"`
	RxPPS  float64 `json:"rxPps"`
	TxPPS  float64 `json:"txPps"`
}
type Process struct {
	Name  string   `json:"name"`
	PID   int      `json:"pid"`
	TCP   int      `json:"tcp"`
	UDP   int      `json:"udp"`
	Peers int      `json:"peers"`
	Ports []string `json:"ports"`
}
type Endpoint struct {
	Address string `json:"address"`
	MAC     string `json:"mac"`
	Vendor  string `json:"vendor"`
	Bytes   uint64 `json:"bytes"`
}
type LAN struct {
	Index  int        `json:"index"`
	Note   string     `json:"note"`
	SrcMAC []Endpoint `json:"srcMac"`
	DstMAC []Endpoint `json:"dstMac"`
	SrcIP  []Endpoint `json:"srcIp"`
	DstIP  []Endpoint `json:"dstIp"`
}
type Report struct {
	Seconds    float64    `json:"seconds"`
	Interfaces []LinkRate `json:"interfaces"`
	Processes  []Process  `json:"processes"`
	LAN        LAN        `json:"lan"`
}

func rates(a, b map[int]counter, d time.Duration) []LinkRate {
	var out []LinkRate
	rate := func(n uint64, scale float64) float64 { return math.Round(float64(n)*scale/d.Seconds()*1000) / 1000 }
	for k, y := range b {
		x, ok := a[k]
		if !ok || x.ID != y.ID || y.In < x.In || y.Out < x.Out || y.InPackets < x.InPackets || y.OutPackets < x.OutPackets || d <= 0 {
			continue
		}
		out = append(out, LinkRate{y.Name, k, rate(y.In-x.In, 8e-6), rate(y.Out-x.Out, 8e-6), rate(y.InPackets-x.InPackets, 1), rate(y.OutPackets-x.OutPackets, 1)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}
func processes(sockets []toolbox.Socket) []Process {
	type group struct {
		p            Process
		peers, ports map[string]bool
	}
	m := map[int]*group{}
	for _, s := range sockets {
		p := s.PortInfo
		g := m[p.PID]
		if g == nil {
			g = &group{p: Process{Name: p.Process, PID: p.PID}, peers: map[string]bool{}, ports: map[string]bool{}}
			m[p.PID] = g
		}
		g.ports[p.Protocol+"/"+strconv.Itoa(p.Port)] = true
		if strings.HasPrefix(p.Protocol, "TCP") {
			g.p.TCP++
			g.peers[s.Remote] = true
		} else {
			g.p.UDP++
		}
	}
	var out []Process
	for _, g := range m {
		g.p.Peers = len(g.peers)
		for p := range g.ports {
			g.p.Ports = append(g.p.Ports, p)
		}
		sort.Strings(g.p.Ports)
		out = append(out, g.p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.TCP+a.UDP == b.TCP+b.UDP {
			return a.PID < b.PID
		}
		return a.TCP+a.UDP > b.TCP+b.UDP
	})
	return out[:min(10, len(out))]
}

type bucket map[string]Endpoint

func (b bucket) add(k, mac string, n int) bool {
	v, ok := b[k]
	if !ok && len(b) >= 16384 {
		return false
	}
	if !ok {
		v.Address = k
		v.MAC = mac
	} else if v.MAC != mac {
		v.MAC = "多 MAC"
	}
	v.Bytes += uint64(n)
	b[k] = v
	return true
}
func (b bucket) top() []Endpoint {
	var out []Endpoint
	for _, v := range b {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bytes == out[j].Bytes {
			return out[i].Address < out[j].Address
		}
		return out[i].Bytes > out[j].Bytes
	})
	out = out[:min(10, len(out))]
	for i := range out {
		out[i].Vendor = diag.LookupOUI(out[i].MAC)
	}
	return out
}

type counts struct {
	src, dst, srcIP, dstIP bucket
	limited                bool
}

func newCounts() *counts { return &counts{bucket{}, bucket{}, bucket{}, bucket{}, false} }
func (c *counts) frame(b []byte, n int) {
	if len(b) < 14 || n < len(b) {
		return
	}
	src, dst := net.HardwareAddr(b[6:12]).String(), net.HardwareAddr(b[:6]).String()
	a := c.src.add(src, src, n)
	z := c.dst.add(dst, dst, n)
	c.limited = c.limited || !a || !z
	t, p := binary.BigEndian.Uint16(b[12:]), b[14:]
	for i := 0; i < 2 && (t == 0x8100 || t == 0x88a8); i++ {
		if len(p) < 4 {
			return
		}
		t = binary.BigEndian.Uint16(p[2:])
		p = p[4:]
	}
	var s, d net.IP
	switch {
	case t == 0x800 && len(p) >= 20 && p[0]>>4 == 4:
		s = p[12:16]
		d = p[16:20]
	case t == 0x86dd && len(p) >= 40 && p[0]>>4 == 6:
		s = p[8:24]
		d = p[24:40]
	default:
		return
	}
	a = c.srcIP.add(s.String(), src, n)
	z = c.dstIP.add(d.String(), dst, n)
	c.limited = c.limited || !a || !z
}
func Run(ctx context.Context, seconds, index int) (Report, error) {
	var out Report
	if seconds < 1 || seconds > 10 || index < 0 {
		return out, errors.New("采样须为 1–10 秒，网卡编号不能为负数")
	}
	a, e := counters()
	if e != nil {
		return out, e
	}
	start := time.Now()
	window, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	lan := LAN{Index: index}
	c := newCounts()
	if !discovery.PassiveAvailable() {
		lan.Note = "当前仅展示本机进程连接与网卡吞吐，安装 Npcap 后可解锁局域网主机流量 Top N"
	} else {
		if index == 0 {
			link, _ := envcheck.ActiveLink()
			index = link.Index
		}
		lan.Index = index
		if index <= 0 {
			lan.Note = "请选择用于局域网采样的网卡"
		} else if err := discovery.CaptureTraffic(window, index, c.frame); err != nil {
			lan.Note = err.Error()
		} else {
			lan.Note = "所选网口可见的以太网字节数，IP 行对应本跳 MAC"
			if c.limited {
				lan.Note += "（地址数超过统计容量）"
			}
		}
	}
	<-window.Done()
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	b, e := counters()
	if e != nil {
		return out, e
	}
	elapsed := time.Since(start)
	out.Seconds = math.Round(elapsed.Seconds()*1000) / 1000
	out.Interfaces = rates(a, b, elapsed)
	s, e := toolbox.ActiveSockets(ctx)
	if e != nil {
		return out, e
	}
	out.Processes = processes(s)
	lan.SrcMAC, lan.DstMAC, lan.SrcIP, lan.DstIP = c.src.top(), c.dst.top(), c.srcIP.top(), c.dstIP.top()
	out.LAN = lan
	return out, nil
}
