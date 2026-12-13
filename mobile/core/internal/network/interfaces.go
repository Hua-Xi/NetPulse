package network

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Interface struct {
	SpeedMbps  float64  `json:"speedMbps,omitempty"`
	Default    bool     `json:"default,omitempty"`
	Routes     []string `json:"routes,omitempty"`
	DHCPServer string   `json:"dhcpServer,omitempty"`
	LeaseIP    string   `json:"leaseIP,omitempty"`
	Index      int      `json:"index,omitempty"`
	NetworkID  string   `json:"networkId,omitempty"`
	Name       string   `json:"name"`
	IP         string   `json:"ip"`
	Prefix     int      `json:"prefix"`
	Gateway    string   `json:"gateway"`
	Transport  string   `json:"transport,omitempty"`
	DNS        []string `json:"dns"`
}
type Links struct {
	MobilePaused bool        `json:"mobilePaused,omitempty"`
	Interfaces   []Interface `json:"interfaces"`
	DNS          []string    `json:"dns"`
}
type Network struct {
	mu           sync.RWMutex
	native       *Links
	lookupServer func(context.Context, string, string) ([]net.IPAddr, error)
}

func (n *Network) SetNative(v Links) error {
	if len(v.Interfaces) > 128 || len(v.DNS) > 16 {
		return errors.New("原生链路信息过多")
	}
	for _, a := range v.Interfaces {
		ip, e := netip.ParseAddr(a.IP)
		if e != nil || a.Index < 0 || a.Index > 1<<31-1 || len(a.Name) > 128 || len(a.Transport) > 16 || len(a.NetworkID) > 64 || len(a.DNS) > 16 || a.Prefix < 0 || a.Prefix > ip.BitLen() || a.SpeedMbps < 0 || a.SpeedMbps > 1_000_000 {
			return errors.New("原生链路地址无效")
		}
		if len(a.Routes) > 128 {
			return errors.New("原生路由表过大")
		}
		for _, r := range a.Routes {
			if p, e := netip.ParsePrefix(r); e != nil || !p.Addr().Is4() {
				return errors.New("原生 IPv4 路由无效")
			}
		}
		for _, server := range a.DNS {
			if _, err := netip.ParseAddr(server); err != nil {
				return err
			}
		}
		if a.DHCPServer != "" {
			server, err := netip.ParseAddr(a.DHCPServer)
			if err != nil || !server.Is4() || server.IsUnspecified() || server.IsMulticast() {
				return errors.New("DHCP 服务器地址无效")
			}
		}
		if a.LeaseIP != "" && (!ip.Is4() || a.LeaseIP != a.IP || a.DHCPServer == "") {
			return errors.New("DHCP 租约与当前接口地址不符")
		}
		if a.Gateway != "" {
			if _, e := netip.ParseAddr(a.Gateway); e != nil {
				return e
			}
		}
	}
	for _, s := range v.DNS {
		if _, e := netip.ParseAddr(s); e != nil {
			return e
		}
	}
	if len(v.Interfaces) != 0 {
		v.MobilePaused = false
	}
	// An offline native snapshot is still a valid empty list for the UI.
	if v.Interfaces == nil {
		v.Interfaces = []Interface{}
	}
	if v.DNS == nil {
		v.DNS = []string{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.native = &v
	return nil
}
func (n *Network) Links() Links {
	n.mu.RLock()
	v := n.native
	n.mu.RUnlock()
	if v != nil {
		return *v
	}
	result := Links{Interfaces: []Interface{}, DNS: []string{}}
	gw := map[string]string{}
	if file, e := os.Open("/proc/net/route"); e == nil {
		defer file.Close()
		s := bufio.NewScanner(file)
		for s.Scan() {
			f := strings.Fields(s.Text())
			if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
				continue
			}
			flags, e := strconv.ParseUint(f[3], 16, 32)
			if e != nil || flags&3 != 3 {
				continue
			}
			k, e := strconv.ParseUint(f[2], 16, 32)
			if e == nil {
				b := make([]byte, 4)
				binary.LittleEndian.PutUint32(b, uint32(k))
				gw[f[0]] = net.IP(b).String()
			}
		}
	}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		aa, _ := i.Addrs()
		for _, a := range aa {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && p.Addr().Is4() {
				result.Interfaces = append(result.Interfaces, Interface{Index: i.Index, Name: i.Name, IP: p.Addr().String(), Prefix: p.Bits(), Gateway: gw[i.Name]})
			}
		}
	}
	sort.SliceStable(result.Interfaces, func(i, j int) bool { return result.Interfaces[i].Gateway != "" && result.Interfaces[j].Gateway == "" })
	if f, e := os.Open("/etc/resolv.conf"); e == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			row := strings.Fields(s.Text())
			if len(row) >= 2 && row[0] == "nameserver" && net.ParseIP(row[1]) != nil {
				result.DNS = append(result.DNS, row[1])
			}
		}
	}
	return result
}

// Resolve uses DNS servers reported by Android's active network.
func (n *Network) Resolve(ctx context.Context, host string) ([]net.IPAddr, error) {
	return n.lookup(ctx, host, "")
}

func (n *Network) lookup(ctx context.Context, host, dns string) ([]net.IPAddr, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		return []net.IPAddr{{IP: net.IP(a.AsSlice()), Zone: a.Zone()}}, nil
	}
	servers := n.Links().DNS
	if dns != "" {
		if _, e := netip.ParseAddr(dns); e != nil {
			return nil, errors.New("DNS 服务器地址无效")
		}
		servers = []string{dns}
	}
	if len(servers) == 0 {
		return net.DefaultResolver.LookupIPAddr(ctx, host)
	}
	return n.resolveOn(ctx, host, servers)
}

func (n *Network) resolveOn(ctx context.Context, host string, servers []string) ([]net.IPAddr, error) {
	lookup := n.lookupServer
	if lookup == nil {
		lookup = lookupDNSServer
	}
	return lookupDNSList(ctx, host, servers, lookup)
}
func lookupDNSServer(ctx context.Context, host, server string) ([]net.IPAddr, error) {
	return lookupDNSAt(ctx, host, net.JoinHostPort(server, "53"))
}
func lookupDNSAt(ctx context.Context, host, endpoint string) ([]net.IPAddr, error) {
	resolver := net.Resolver{PreferGo: true, Dial: func(c context.Context, protocol, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(c, protocol, endpoint)
	}}
	return resolver.LookupIPAddr(ctx, host)
}

// Budget time for every configured server, including a working secondary when the first is silent.
func lookupDNSList(ctx context.Context, host string, servers []string, lookup func(context.Context, string, string) ([]net.IPAddr, error)) ([]net.IPAddr, error) {
	if len(servers) > 16 {
		return nil, errors.New("DNS 服务器过多")
	}
	var last error
	for i, server := range servers {
		if _, err := netip.ParseAddr(server); err != nil {
			return nil, errors.New("DNS 服务器地址无效")
		}
		budget := 1500 * time.Millisecond
		if end, ok := ctx.Deadline(); ok {
			budget = min(budget, time.Until(end)/time.Duration(len(servers)-i))
		}
		sub, cancel := context.WithTimeout(ctx, budget)
		ips, e := lookup(sub, host, server)
		cancel()
		if e == nil && len(ips) > 0 {
			return ips, nil
		}
		last = e
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if last == nil {
		last = errors.New("无 DNS 应答")
	}
	return nil, last
}
