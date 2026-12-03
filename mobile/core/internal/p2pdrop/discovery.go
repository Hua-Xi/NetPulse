// SPDX-License-Identifier: GPL-3.0-only
package p2pdrop

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/ipv4"
)

const beaconPort = 37920

var group = net.IPv4(239, 255, 255, 250)

// Interface is an IPv4 interface observed by the OS, including Android's native connectivity API.
type Interface struct {
	Index    int
	Name, IP string
	Bits     int
}
type iface struct {
	nic net.Interface
	ip  netip.Prefix
}

func adapters(native []Interface) []iface {
	var list []iface
	nics, _ := net.Interfaces()
	for _, nic := range nics {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := nic.Addrs()
		for _, a := range addrs {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && localIP(p.Addr()) && !p.Addr().IsLoopback() {
				list = append(list, iface{nic, p})
			}
		}
	}
	for _, nativeLink := range native {
		a, e := netip.ParseAddr(nativeLink.IP)
		if e != nil || !localIP(a) || a.IsLoopback() || nativeLink.Index <= 0 || nativeLink.Bits < 1 || nativeLink.Bits > 32 {
			continue
		}
		duplicate := false
		for _, i := range list {
			if i.ip.Addr() == a {
				duplicate = true
				break
			}
		}
		if !duplicate {
			list = append(list, iface{net.Interface{Index: nativeLink.Index, Name: nativeLink.Name}, netip.PrefixFrom(a, nativeLink.Bits)})
		}
	}
	return list
}
func (s *Service) localAddresses(links []iface) []string {
	var out []string
	for _, i := range links {
		out = append(out, net.JoinHostPort(i.ip.Addr().String(), strconv.Itoa(s.self.Port)))
	}
	return out
}

// Android may restrict interface enumeration. Add the address returned by its
// native ConnectivityManager for the selected adapter as a manual-pairing path.
func (s *Service) Hint(ip string) {
	a, e := netip.ParseAddr(ip)
	if e != nil || !localIP(a) || a.IsLoopback() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return
	}
	addr := net.JoinHostPort(ip, strconv.Itoa(s.self.Port))
	for _, x := range s.addresses {
		if x == addr {
			return
		}
	}
	s.addresses = append([]string{addr}, s.addresses...)
}
func validBeacon(b []byte, src netip.Addr, self string) (Peer, bool) {
	var p Peer
	if len(b) > 1024 || !localIP(src) || json.Unmarshal(b, &p) != nil || p.Proto != protocol || p.ID == self || len(p.ID) != 36 || !validID(strings.ReplaceAll(p.ID, "-", "")) || p.Port < 1 || p.Port > 65535 || p.Name == "" || len(p.Name) > 160 || p.OS != "windows" && p.OS != "android" || len(p.Version) > 30 || len(p.PIN) != 4 {
		return Peer{}, false
	}
	if _, e := strconv.ParseUint(p.PIN, 10, 16); e != nil {
		return Peer{}, false
	}
	p.Address = net.JoinHostPort(src.String(), strconv.Itoa(p.Port))
	return p, true
}
func (s *Service) discover(ctx context.Context, self Peer, links []iface) {
	conn, e := net.ListenUDP("udp4", &net.UDPAddr{Port: beaconPort})
	if e != nil {
		s.mu.Lock()
		if s.ctx == ctx {
			s.discovery = "自动发现端口不可用，请扫码或手填地址直连。"
		}
		s.mu.Unlock()
		return
	}
	defer conn.Close()
	done := context.AfterFunc(ctx, func() { conn.Close() })
	defer done()
	mc := ipv4.NewPacketConn(conn)

	for _, a := range links {
		_ = mc.JoinGroup(&a.nic, &net.UDPAddr{IP: group})
	}
	if len(links) == 0 {
		_ = mc.JoinGroup(nil, &net.UDPAddr{IP: group})
	}
	beacon, _ := json.Marshal(self)
	send := func() {
		s.mu.Lock()
		for id, p := range s.peers {
			if time.Since(p.last) >= 10*time.Second {
				delete(s.peers, id)
			}
		}
		s.mu.Unlock()
		conn.WriteToUDP(beacon, &net.UDPAddr{IP: net.IPv4bcast, Port: beaconPort})
		for _, a := range links {
			addr := a.ip.Addr().As4()
			mask := net.CIDRMask(a.ip.Bits(), 32)
			for i := range addr {
				addr[i] |= ^mask[i]
			}
			conn.WriteToUDP(beacon, &net.UDPAddr{IP: net.IP(addr[:]), Port: beaconPort})
			if mc.SetMulticastInterface(&a.nic) == nil {
				conn.WriteToUDP(beacon, &net.UDPAddr{IP: group, Port: beaconPort})
			}
		}
		if len(links) == 0 {
			conn.WriteToUDP(beacon, &net.UDPAddr{IP: group, Port: beaconPort})
		}
	}
	buf := make([]byte, 1025)
	for ctx.Err() == nil {
		send()
		conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		for ctx.Err() == nil {
			n, from, e := conn.ReadFromUDPAddrPort(buf)
			if e != nil {
				if x, ok := e.(net.Error); ok && x.Timeout() {
					break
				}
				return
			}
			if p, ok := validBeacon(buf[:n], from.Addr().Unmap(), self.ID); ok {
				s.mu.Lock()
				if s.ctx == ctx && (len(s.peers) < 128 || s.peers[p.ID].ID != "") {
					s.peers[p.ID] = seen{p, time.Now()}
				}
				s.mu.Unlock()
			}
		}
	}
}
func (s *Service) Outbox(id, name string) (string, error) {
	if !validID(id) || !validName(name) {
		return "", fmt.Errorf("所选文件无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return "", fmt.Errorf("请先开启局域网快传")
	}
	return filepath.Join(s.dir, "outbox", id, name), nil
}
