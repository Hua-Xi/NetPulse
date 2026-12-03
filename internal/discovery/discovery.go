package discovery

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
	"net"
	"net/netip"
	"netpulse/internal/diag"
	"netpulse/internal/envcheck"
	"sort"
	"strings"
	"sync"
	"time"
)

type Adapter struct {
	Hardware string   `json:"-"`
	Index    int      `json:"index"`
	Name     string   `json:"name"`
	Prefixes []string `json:"prefixes"`
}
type Config struct {
	Neighbors bool `json:"neighbors,omitempty"`
	Index     int  `json:"index"`
	Rounds    int  `json:"rounds"`
	Seconds   int  `json:"seconds"`
	Passive   bool `json:"passive"`
}
type Result struct {
	BatchID        string   `json:"batchID,omitempty"`
	BatchScope     string   `json:"batchScope,omitempty"`
	CurrentDevices []Device `json:"currentDevices"`
	Rounds         int      `json:"rounds"`
	Index          int      `json:"index"`
	Devices        []Device `json:"devices"`
	Warnings       []string `json:"warnings"`
	Networks       []string `json:"networks"`
	At             string   `json:"at"`
}

func Adapters() ([]Adapter, error) {
	ifs, e := net.Interfaces()
	if e != nil {
		return nil, e
	}
	out := []Adapter{}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagMulticast == 0 {
			continue
		}
		aa, e := i.Addrs()
		if e != nil {
			continue
		}
		v := Adapter{Hardware: i.HardwareAddr.String(), Index: i.Index, Name: i.Name, Prefixes: []string{}}
		for _, a := range aa {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && p.Addr().Is4() {
				v.Prefixes = append(v.Prefixes, p.String())
			}
		}
		if len(v.Prefixes) > 0 || PassiveAvailable() {
			out = append(out, v)
		}
	}
	return out, nil
}

type probe struct {
	name, group string
	port        int
	join        bool
	data        []byte
}

func probes() ([]probe, error) {
	var id [16]byte
	if _, e := rand.Read(id[:]); e != nil {
		return nil, e
	}
	id[6] = (id[6] & 15) | 64
	id[8] = id[8]&63 | 128
	uuid := fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	ws := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery"><s:Header><a:MessageID>urn:uuid:` + uuid + `</a:MessageID><a:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</a:To><a:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</a:Action></s:Header><s:Body><d:Probe/></s:Body></s:Envelope>`
	sadp := `<?xml version="1.0" encoding="UTF-8"?><Probe><Uuid>` + uuid + `</Uuid><Types>inquiry</Types></Probe>`
	body := []byte(`{"method":"DHDiscover.search","params":{"mac":"","uni":1},"id":1}`)
	dhip := make([]byte, 32)
	dhip[0] = 32
	copy(dhip[4:8], "DHIP")
	binary.LittleEndian.PutUint32(dhip[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(dhip[24:], uint32(len(body)))
	dhip = append(dhip, body...)
	md := dnsmessage.Message{Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("_services._dns-sd._udp.local."), Type: dnsmessage.TypePTR, Class: 0x8001}}}
	q, e := md.Pack()
	if e != nil {
		return nil, e
	}
	base := []probe{{"ONVIF", "239.255.255.250", 3702, false, []byte(ws)}, {"SADP", "239.255.255.250", 37020, true, []byte(sadp)}, {"DHIP", "239.255.255.252", 37810, false, dhip}, {"DHIP", "239.255.255.251", 37810, false, dhip}, {"mDNS", "224.0.0.251", 5353, false, q}, {"SSDP", "239.255.255.250", 1900, false, []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n")}}
	base = append(base, probe{"DHIP", localBroadcast, 37810, false, dhip})
	base = append(base, vendorProbes(uuid)...)
	return append(base, linkVendorProbes()...), nil
}
func exchange(ctx context.Context, n *net.Interface, local net.IP, p probe, record func(Device)) error {
	dst := &net.UDPAddr{IP: net.ParseIP(p.group), Port: p.port}
	var c *net.UDPConn
	var e error
	if p.join {
		c, e = net.ListenMulticastUDP("udp4", n, dst)
	} else {
		c, e = net.ListenUDP("udp4", &net.UDPAddr{IP: local})
	}
	if e != nil {
		return e
	}
	defer c.Close()
	if e = c.SetReadBuffer(2 << 20); e != nil {
		return e
	}
	h := ipv4.NewPacketConn(c)
	if e = h.SetMulticastInterface(n); e != nil {
		return e
	}
	if e = h.SetMulticastTTL(1); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, e = c.WriteToUDP(p.data, dst); e != nil {
		return e
	}
	const interval = 650 * time.Millisecond
	retry := time.Now().Add(interval)
	end, limited := ctx.Deadline()
	deadline := retry
	if limited && end.Before(retry) {
		deadline = end
	}
	if e = c.SetReadDeadline(deadline); e != nil {
		return e
	}
	// Closing our own socket also wakes the receiver during application shutdown.
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	buf := make([]byte, 32769)
	for packets := 0; packets < 4096 && ctx.Err() == nil; {
		now := time.Now()
		if limited && !now.Before(end) {
			return nil
		}
		if !retry.IsZero() && !now.Before(retry) {
			if _, e = c.WriteToUDP(p.data, dst); e != nil {
				if ctx.Err() != nil {
					return nil
				}
				return e
			}
			retry = time.Time{}
			if e = c.SetReadDeadline(end); e != nil {
				if ctx.Err() != nil {
					return nil
				}
				return e
			}
		}
		cnt, peer, err := c.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if retry.IsZero() {
					return nil
				}
				continue
			}
			return err
		}
		packets++
		for _, v := range Parse(p.name, buf[:cnt], peer.IP.String()) {
			record(v)
		}
	}
	return nil
}

func singleRound(ctx context.Context, c Config) (Result, error) {
	var r Result
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if c.Seconds == 0 {
		c.Seconds = 3
	}
	if c.Seconds < 1 || c.Seconds > 10 {
		return r, errors.New("发现窗口须为 1–10 秒")
	}
	ads, e := Adapters()
	if e != nil {
		return r, e
	}
	var a Adapter
	for _, v := range ads {
		if v.Index == c.Index {
			a = v
		}
	}
	if a.Index == 0 || len(a.Prefixes) == 0 && (!c.Passive || !PassiveAvailable()) {
		return r, errors.New("请选择已连接且支持组播的 IPv4 网卡")
	}
	n, e := net.InterfaceByIndex(a.Index)
	if e != nil {
		return r, e
	}
	timed, cancel := context.WithTimeout(ctx, time.Duration(c.Seconds)*time.Second)
	defer cancel()
	prefixes := []netip.Prefix{}
	for _, s := range a.Prefixes {
		prefixes = append(prefixes, netip.MustParsePrefix(s))
	}
	gateways := envcheck.Gateways(a.Index)
	rows := map[string]Device{}

	nets := map[string]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	record := func(d Device) {
		mu.Lock()
		defer mu.Unlock()
		key := d.IP
		if d.MAC != "" {
			key = "mac/" + d.MAC
		} else if d.Serial != "" {
			key = "serial/" + d.Serial
		}
		if key == "" {
			return
		}
		old, found := rows[key]
		if d.IP == "" || (d.LinkIPv6 != "" && d.IP == d.LinkIPv6 && old.IP != "" && old.IP != old.LinkIPv6) {
			d.IP = old.IP
		}
		if d.LinkIPv6 == "" {
			d.LinkIPv6 = old.LinkIPv6
		}
		if d.Kind == "" {
			d.Kind = old.Kind
		}
		if !found && len(rows) >= 4096 {
			return
		}
		d.Gateway = gateways[d.IP]
		d.Interface = a.Index
		ip, _ := netip.ParseAddr(d.IP)
		for _, p := range prefixes {
			if p.Contains(ip) {
				d.SameSubnet = true
			}
		}
		if ip.Is4() && !d.SameSubnet {
			nets[netip.PrefixFrom(ip, 24).Masked().String()] = true
		}
		if d.MAC == "" {
			d.MAC = old.MAC
		}
		if d.Mask == "" {
			d.Mask = old.Mask
		}
		if d.Model == "" {
			d.Model = old.Model
		}
		retainCameraFields(&d, old)
		if d.Port == "" {
			d.Port = old.Port
		}
		if d.Activation == "" {
			d.Activation = old.Activation
		}
		if d.Vendor == "" {
			d.Vendor = old.Vendor
		}
		if d.Vendor == "" {
			d.Vendor = diag.LookupVendor(d.MAC)
		}
		d.Protocols = unique(old.Protocols, d.Protocols)
		d.URLs = unique(old.URLs, d.URLs)
		rows[key] = d
	}
	job := func(label string, f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil && timed.Err() == nil {
				mu.Lock()
				r.Warnings = append(r.Warnings, label+"："+err.Error())
				mu.Unlock()
			}
		}()
	}
	pp, e := probes()
	if len(prefixes) == 0 {
		pp = nil
		r.Warnings = append(r.Warnings, "所选网卡没有 IPv4 地址，本轮仅监听链路元数据")
	}
	if e != nil {
		return r, e
	}
	if c.Neighbors {
		job("网段探活", func() error { return neighbors(timed, a, record) })
	}
	for _, p := range pp {
		job(p.name, func() error { return exchange(timed, n, net.IP(prefixes[0].Addr().AsSlice()), p, record) })
	}
	job("IPv6 链路本地", func() error { ipv6Discovery(timed, n, record); return nil })
	if c.Passive {
		job("Npcap", func() error { return listenFrames(timed, a.Index, record) })
	}
	wg.Wait()
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	r.Devices = []Device{}
	neighbors, _ := envcheck.ARPForInterface(ctx, a.Index)
	identified := map[string]bool{}
	for _, d := range rows {
		if d.MAC != "" || d.Serial != "" {
			identified[d.IP] = true
		}
	}
	for _, d := range rows {
		if d.MAC == "" && d.SameSubnet && !identified[d.IP] {
			d.MAC = mac(neighbors[d.IP])
		}
		if d.Vendor == "" || strings.Contains(d.Vendor, "未知") {
			if d.MAC != "" {
				d.Vendor = diag.LookupVendor(d.MAC)
			}
		}
		r.Devices = append(r.Devices, d)
	}
	sort.Slice(r.Devices, func(i, j int) bool { return r.Devices[i].IP+r.Devices[i].MAC < r.Devices[j].IP+r.Devices[j].MAC })
	for s := range nets {
		r.Networks = append(r.Networks, s)
	}
	sort.Strings(r.Networks)
	sort.Strings(r.Warnings)
	r.Index = a.Index
	r.Rounds = 1
	for i := range r.Devices {
		r.Devices[i].Hits = 1
	}
	r.At = time.Now().UTC().Format(time.RFC3339Nano)
	return r, nil
}
func unique(a, b []string) []string {
	for _, v := range b {
		if len(a) >= 16 {
			break
		}
		found := false
		for _, s := range a {
			if strings.EqualFold(v, s) {
				found = true
				break
			}
		}
		if !found {
			a = append(a, v)
		}
	}
	return a
}

// ObserveARP passively watches ARP sender addresses on a selected interface.
func ObserveARP(ctx context.Context, index int, record func(ip, mac string)) error {
	return listenFrames(ctx, index, func(d Device) {
		if len(d.Protocols) == 1 && d.Protocols[0] == "ARP" {
			record(d.IP, d.MAC)
		}
	})
}
