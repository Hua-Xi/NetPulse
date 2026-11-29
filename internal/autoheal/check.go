package autoheal

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"netpulse/internal/envcheck"
	"netpulse/internal/netcard"
	"netpulse/internal/ping"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func selectLink(inv netcard.Inventory, index int) (Evidence, error) {
	var out Evidence
	up := map[int]netcard.Adapter{}
	for _, a := range inv.Adapters {
		if strings.EqualFold(a.Status, "up") && a.IPv4 && a.ID != "" {
			up[a.Index] = a
		}
	}
	var routes []netcard.Route
	for _, r := range inv.Routes {
		if r.Destination == "0.0.0.0/0" && up[r.Index].ID != "" {
			routes = append(routes, r)
		}
	}
	score := func(r netcard.Route) int { return r.Metric + r.InterfaceMetric }
	sort.SliceStable(routes, func(i, j int) bool { return score(routes[i]) < score(routes[j]) })
	best := -1
	if len(routes) > 0 {
		out.Exit = up[routes[0].Index].Name
		best = score(routes[0])
		if index == 0 {
			index = routes[0].Index
		}
	}
	if index == 0 {
		for _, a := range inv.Adapters {
			if up[a.Index].ID != "" {
				index = a.Index
				if a.Wired {
					break
				}
			}
		}
	}
	a, ok := up[index]
	if !ok {
		return out, errors.New("没有找到已连接的 IPv4 网卡")
	}
	out.Index, out.AdapterID, out.Adapter, out.Admin, out.DHCP = index, a.ID, a.Name, inv.Admin, a.DHCP
	out.Addresses = append([]string(nil), a.LiveAddresses...)
	out.DNS = append([]string(nil), a.DNS...)
	for _, p := range a.Addresses {
		out.StaticPrefixes = append(out.StaticPrefixes, p.IP+"/"+strconv.Itoa(p.Prefix))
	}
	for _, r := range routes {
		if r.Index == index {
			out.Gateway = r.NextHop
			out.MetricConflict = routes[0].Index != index && r.Metric+1 < best
			break
		}
	}
	if out.Gateway == "" && len(a.Gateways) > 0 {
		out.Gateway = a.Gateways[0].NextHop
	}
	for _, v := range a.BadNeighbors {
		if v == out.Gateway {
			out.BadNeighbor = true
		}
	}
	return out, nil
}
func loopbackProxy(s string) bool {
	parts := strings.Split(s, " / ")
	if len(parts) > 8 {
		return false
	}
	for _, part := range parts {
		if !localProxyEndpoint(part) {
			return false
		}
	}
	return true
}
func connectionRefused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.Errno(10061)) // WSAECONNREFUSED
}
func localProxyEndpoint(s string) bool {
	h, p, e := net.SplitHostPort(s)
	n, err := strconv.Atoi(p)
	if e != nil || err != nil || n < 1 || n > 65535 {
		return false
	}
	ip, _ := netip.ParseAddr(h)
	return strings.EqualFold(h, "localhost") || ip.IsLoopback()
}
func dialFrom(source string, udp bool) *net.Dialer {
	d := &net.Dialer{Timeout: 1200 * time.Millisecond}
	if source != "" {
		ip := net.ParseIP(source)
		if udp {
			d.LocalAddr = &net.UDPAddr{IP: ip}
		} else {
			d.LocalAddr = &net.TCPAddr{IP: ip}
		}
	}
	return d
}
func dnsLookup(ctx context.Context, ip, source string) bool {
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return dialFrom(source, strings.HasPrefix(network, "udp")).DialContext(ctx, network, net.JoinHostPort(ip, "53"))
	}}
	records, err := r.LookupIP(ctx, "ip4", "www.baidu.com.")
	return err == nil && len(records) > 0
}
func collect(ctx context.Context, s *netcard.Service, index int) (Evidence, error) {
	inv, err := s.Inspect(ctx)
	if err != nil {
		return Evidence{}, err
	}
	e, err := selectLink(inv, index)
	if err != nil {
		return e, err
	}
	if s.Store != nil {
		var a netcard.Adapter
		e.Office = s.Store.Document(ctx, "office-network", e.AdapterID, &a) == nil && a.ID == e.AdapterID
	}
	ctx, cancel := context.WithTimeout(ctx, 1900*time.Millisecond)
	defer cancel()
	e.GatewayTest, e.DNSTest, e.Connectivity = "unknown", "unknown", "unknown"
	source := ""
	for _, raw := range e.Addresses {
		ip, err := netip.ParseAddr(raw)
		if err == nil && ip.Is4() && !ip.IsLinkLocalUnicast() {
			source = ip.String()
			break
		}
	}
	var wg sync.WaitGroup
	task := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	task(func() {
		p, err := envcheck.ReadProxy()
		if err == nil && p.Manual && loopbackProxy(p.Address) {
			e.Proxy = p.Address
			seen := map[string]bool{}
			for _, host := range strings.Split(p.Address, " / ") {
				if seen[host] {
					continue
				}
				seen[host] = true
				c, err := (&net.Dialer{Timeout: 400 * time.Millisecond}).DialContext(ctx, "tcp", host)
				if c != nil {
					c.Close()
				}
				if !connectionRefused(err) {
					return
				}
			}
			e.ProxyRefused = true
		}
	})
	if source != "" {
		if e.Gateway != "" {
			task(func() {
				sample := ping.Probe(ctx, ping.Config{Target: e.Gateway, Address: e.Gateway, Source: source, Protocol: "icmp", Size: 32, TimeoutMS: 750, TTL: 64}, 1)
				if sample.Status == "success" {
					e.GatewayTest = "ok"
				} else {
					e.GatewayTest = "fail"
				}
			})
		}
		task(func() {
			conn, err := dialFrom(source, false).DialContext(ctx, "tcp", "223.5.5.5:53")
			if err == nil {
				conn.Close()
				e.Connectivity = "ok"
			} else {
				e.Connectivity = "fail"
			}
		})
		task(func() { // Use the operating system resolver here so cache flushing is meaningful.
			r, err := net.DefaultResolver.LookupIP(ctx, "ip4", "www.baidu.com.")
			if err == nil && len(r) > 0 {
				e.DNSTest = "ok"
			} else {
				e.DNSTest = "fail"
			}
		})
		task(func() { e.FallbackDNS = dnsLookup(ctx, "223.5.5.5", source) })
	}
	wg.Wait()
	return e, nil
}
