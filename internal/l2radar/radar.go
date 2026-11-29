// Package l2radar summarizes one bounded Ethernet observation. Frame contents never leave the analyzer.
package l2radar

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"hash/maphash"
	"math"
	"net"
	"netpulse/internal/diag"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"sort"
	"strconv"
	"time"
)

type Source struct {
	MAC    string `json:"mac"`
	Vendor string `json:"vendor"`
	Frames int    `json:"frames"`
}
type Bridge struct {
	MAC      string `json:"mac"`
	Vendor   string `json:"vendor"`
	Root     string `json:"root"`
	Previous string `json:"previous"`
	Event    string `json:"event"`
	VLAN     int    `json:"vlan"`
}
type Offer struct {
	Server  string `json:"server"`
	MAC     string `json:"mac"`
	Vendor  string `json:"vendor"`
	Address string `json:"address"`
	Subnet  string `json:"subnet"`
	Gateway string `json:"gateway"`
	Relay   string `json:"relay"`
}
type Report struct {
	State              string   `json:"state"`
	Detail             string   `json:"detail"`
	Seconds            float64  `json:"seconds"`
	Frames             int      `json:"frames"`
	BroadcastPPS       float64  `json:"broadcastPps"`
	MulticastPPS       float64  `json:"multicastPps"`
	ARPPPS             float64  `json:"arpPps"`
	DuplicatePPS       float64  `json:"duplicatePps"`
	VideoMbps          float64  `json:"videoMbps"`
	MulticastVideoMbps float64  `json:"multicastVideoMbps"`
	Top                []Source `json:"top"`
	Bridges            []Bridge `json:"bridges"`
	Offers             []Offer  `json:"offers"`
	Alerts             []string `json:"alerts"`
}
type analyzer struct {
	multicastVideoBytes int
	Report
	local                                                              net.HardwareAddr
	seed                                                               maphash.Seed
	hashes                                                             map[uint64]time.Time
	sources                                                            map[string]int
	roots                                                              map[int]string
	xid                                                                uint32
	broadcast, multicast, arp, duplicates, videoBytes, topologyChanges int
}

func newAnalyzer(mac net.HardwareAddr, id uint32) *analyzer {
	return &analyzer{local: mac, xid: id, seed: maphash.MakeSeed(), hashes: map[uint64]time.Time{}, sources: map[string]int{}, roots: map[int]string{}}
}

var be = binary.BigEndian

func (a *analyzer) observe(f []byte, t time.Time) {
	if len(f) < 14 {
		return
	}
	a.Frames++
	src := net.HardwareAddr(f[6:12]).String()
	if _, ok := a.sources[src]; ok || len(a.sources) < 8192 {
		a.sources[src]++
	}
	if bytes.Equal(f[:6], broadcastMAC) {
		a.broadcast++
	} else if f[0]&1 != 0 {
		a.multicast++
	}
	h := maphash.Bytes(a.seed, f)
	if prev, ok := a.hashes[h]; ok && t.Sub(prev) < 250*time.Millisecond {
		a.duplicates++
	}
	if len(a.hashes) >= 8192 {
		clear(a.hashes)
	}
	a.hashes[h] = t
	k := be.Uint16(f[12:])
	p := f[14:]
	vlan := 0
	for depth := 0; (k == 0x8100 || k == 0x88a8) && depth < 2; depth++ {
		if len(p) < 4 {
			return
		}
		vlan = int(be.Uint16(p) & 4095)
		k = be.Uint16(p[2:])
		p = p[4:]
	}
	if k <= 1500 && bytes.Equal(f[:6], []byte{1, 128, 194, 0, 0, 0}) {
		a.bpdu(p, src, vlan)
		return
	}
	if k == 0x0806 && len(p) >= 28 && be.Uint16(p[6:]) == 1 {
		a.arp++
		return
	}
	var proto byte
	var segment []byte
	var ip string
	switch k {
	case 0x0800:
		if len(p) < 20 || p[0]>>4 != 4 {
			return
		}
		ihl := int(p[0]&15) * 4
		end := int(be.Uint16(p[2:]))
		if ihl < 20 || end < ihl || ihl > len(p) || be.Uint16(p[6:])&0x1fff != 0 {
			return
		}
		proto = p[9]
		ip = net.IP(p[12:16]).String()
		segment = p[ihl:min(end, len(p))]
	case 0x86dd:
		if len(p) < 40 || p[0]>>4 != 6 {
			return
		}
		proto = p[6]
		segment = p[40:min(len(p), 40+int(be.Uint16(p[4:])))]
	default:
		return
	}
	if (proto != 6 && proto != 17) || len(segment) < 8 {
		return
	}
	sp, dp := be.Uint16(segment), be.Uint16(segment[2:])
	if k == 0x800 && proto == 17 && sp == 67 && dp == 68 {
		end := int(be.Uint16(segment[4:]))
		if end >= 8 && end <= len(segment) {
			a.offer(segment[8:end], src, ip)
		}
		return
	}
	// Foreign unicast visible on this port may also be intentional mirror traffic.
	video := videoPort(sp) || videoPort(dp) || proto == 17 && len(segment) >= 20 && segment[8]>>6 == 2 && (segment[9]&127) >= 96
	if video && !bytes.Equal(f[6:12], a.local) {
		if f[0]&1 == 0 && !bytes.Equal(f[:6], a.local) {
			a.videoBytes += len(f)
		} else if f[0]&1 != 0 && !bytes.Equal(f[:6], broadcastMAC) {
			a.multicastVideoBytes += len(f)
		}
	}
}
func videoPort(p uint16) bool { return p == 554 || p == 8000 || p == 37777 }
func (a *analyzer) bpdu(p []byte, src string, vlan int) {
	if len(p) < 7 || !bytes.Equal(p[:5], []byte{0x42, 0x42, 3, 0, 0}) {
		return
	}
	b := p[3:]
	event := ""
	bridge := src
	root, old := "", ""
	switch b[3] {
	case 0x80:
		event = "TCN"
	case 0, 2:
		if len(b) < 35 {
			return
		}
		root = strconv.Itoa(int(be.Uint16(b[5:7]))) + " / " + net.HardwareAddr(b[7:13]).String()
		bridge = net.HardwareAddr(b[19:25]).String()
		old = a.roots[vlan]
		a.roots[vlan] = root
		if b[4]&1 != 0 {
			event = "TC"
		}
		if old != "" && old != root {
			event += " 根桥切换"
		}
	default:
		return
	}
	if event != "" {
		a.topologyChanges++
		if len(a.Bridges) < 128 {
			a.Bridges = append(a.Bridges, Bridge{bridge, diag.LookupOUI(bridge), root, old, event, vlan})
		}
	}
}
func (a *analyzer) finish(d time.Duration) Report {
	s := max(d.Seconds(), .001)
	rate := func(n int) float64 { return math.Round(float64(n)/s*100) / 100 }
	a.Seconds = math.Round(s*1000) / 1000
	a.BroadcastPPS = rate(a.broadcast)
	a.MulticastPPS = rate(a.multicast)
	a.ARPPPS = rate(a.arp)
	a.DuplicatePPS = rate(a.duplicates)
	a.MulticastVideoMbps = math.Round(float64(a.multicastVideoBytes)*8/s/1e4) / 100
	a.VideoMbps = math.Round(float64(a.videoBytes)*8/s/1e4) / 100
	for mac, n := range a.sources {
		a.Top = append(a.Top, Source{MAC: mac, Frames: n})
	}
	sort.Slice(a.Top, func(i, j int) bool {
		if a.Top[i].Frames == a.Top[j].Frames {
			return a.Top[i].MAC < a.Top[j].MAC
		}
		return a.Top[i].Frames > a.Top[j].Frames
	})
	a.Top = a.Top[:min(len(a.Top), 10)]
	for i := range a.Top {
		a.Top[i].Vendor = diag.LookupOUI(a.Top[i].MAC)
	}
	if a.BroadcastPPS+a.MulticastPPS >= 1000 || a.ARPPPS >= 300 || a.DuplicatePPS >= 100 {
		a.Alerts = append(a.Alerts, "广播、ARP 或重复帧速率偏高，疑似二层环路，请结合镜像位置复核")
	}
	if a.MulticastVideoMbps >= 20 {
		a.Alerts = append(a.Alerts, "本口视频特征组播流量较高，请核对订阅、IGMP Snooping 和端口镜像设置")
	}
	if a.VideoMbps >= 5 {
		a.Alerts = append(a.Alerts, "本口收到大量发往其他设备的视频特征单播，疑似未知单播洪泛；镜像口也可能观察到同样现象")
	}
	if a.topologyChanges >= 2 {
		a.Alerts = append(a.Alerts, "重复出现 STP 拓扑变更通知，请核对根桥和端口状态")
	}
	if len(a.Offers) >= 2 {
		a.Alerts = append(a.Alerts, "检测到多 DHCP / 疑似私接小路由器，请核对授权服务器和高可用配置")
	}
	a.State = "complete"
	return a.Report
}
func Run(parent context.Context, index, seconds int, dhcp bool) (Report, error) {
	if index <= 0 || seconds < 1 || seconds > 30 {
		return Report{}, errors.New("请选择网卡和 1–30 秒采集窗口")
	}
	nic, e := net.InterfaceByIndex(index)
	if e != nil {
		return Report{}, errors.New("找不到指定网卡")
	}
	unavailable := func(s string) (Report, error) { return Report{State: "unavailable", Detail: s}, nil }
	if !discovery.PassiveAvailable() {
		return unavailable("未安装可用的 Windows Npcap 驱动，无法测量二层指标")
	}
	if !envcheck.Check("").Admin {
		return unavailable("需要管理员权限捕获本口帧，请提权后重试")
	}
	if len(nic.HardwareAddr) != 6 {
		return unavailable("所选网卡没有以太网 MAC")
	}
	var packet []byte
	var id uint32
	if dhcp {
		var b [4]byte
		if _, e = rand.Read(b[:]); e != nil {
			return Report{}, e
		}
		id = be.Uint32(b[:]) | 1
		packet = discoverFrame(nic.HardwareAddr, id)
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(seconds)*time.Second)
	defer cancel()
	a := newAnalyzer(nic.HardwareAddr, id)
	start := time.Now()
	e = discovery.CaptureRadar(ctx, index, packet, func(b []byte) { a.observe(b, time.Now()) })
	if parent.Err() != nil {
		return Report{}, parent.Err()
	}
	if e != nil {
		return unavailable(e.Error())
	}
	return a.finish(time.Since(start)), nil
}
