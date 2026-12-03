// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"net/netip"
	"runtime"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv6"
)

type ipv6Neighbor struct {
	address  netip.Addr
	hardware string
}

func eui64MAC(a netip.Addr) string {
	if !a.Is6() || !a.IsLinkLocalUnicast() {
		return ""
	}
	b := a.As16()
	if b[11] != 0xff || b[12] != 0xfe || b[2] != 0 || b[3] != 0 || b[4] != 0 || b[5] != 0 || b[6] != 0 || b[7] != 0 {
		return ""
	}
	return mac(net.HardwareAddr{b[8] ^ 2, b[9], b[10], b[13], b[14], b[15]}.String())
}

func ipv6Discovery(ctx context.Context, nic *net.Interface, receive func(Device)) {
	if nic == nil || nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagMulticast == 0 {
		return
	}
	zone := nic.Name
	local := netip.Addr{}
	for _, a := range mustInterfaceAddrs(nic) {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().IsLinkLocalUnicast() {
			local = p.Addr()
			break
		}
	}
	seen := map[netip.Addr]bool{}
	report := func(a netip.Addr, hardware string) {
		a = a.WithZone("")
		if !a.Is6() || !a.IsLinkLocalUnicast() || a == local || seen[a] || len(seen) >= 512 {
			return
		}
		if hardware == "" {
			hardware = eui64MAC(a)
		}
		seen[a] = true
		receive(Device{IP: a.String(), LinkIPv6: a.String(), MAC: hardware, Protocols: []string{"L2-IPv6"}})
	}
	cache := func() {
		for _, n := range readIPv6Neighbors(nic.Index) {
			report(n.address, n.hardware)
		}
	}
	cache()
	if !local.IsValid() || ctx.Err() != nil {
		return
	}
	probeCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	var native chan netip.Addr
	if runtime.GOOS == "windows" {
		native = make(chan netip.Addr, 1)
		go func() { native <- nativeMulticastEcho(probeCtx, local, nic.Index) }()
	}
	deadline, _ := probeCtx.Deadline()
	// The OS controls datagram ICMP access. On systems that restrict it, the
	// DNS-SD query and neighbor cache remain available without a raw socket.
	echo, _ := icmp.ListenPacket("udp6", local.String()+"%"+zone)
	var marker [8]byte
	_, _ = rand.Read(marker[:])
	if echo != nil {
		defer echo.Close()
		echo.SetDeadline(deadline)
		body := icmp.Message{Type: ipv6.ICMPTypeEchoRequest, Body: &icmp.Echo{Seq: 1, Data: marker[:]}}
		if raw, err := body.Marshal(nil); err == nil {
			echo.WriteTo(raw, &net.UDPAddr{IP: net.ParseIP("ff02::1"), Zone: zone})
		}
	}
	mdns, _ := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IP(local.AsSlice()), Zone: zone})
	if mdns != nil {
		defer mdns.Close()
		mdns.SetDeadline(deadline)
		p := ipv6.NewPacketConn(mdns)
		if p.SetMulticastInterface(nic) == nil && p.SetMulticastHopLimit(1) == nil {
			q := dnsmessage.Message{Header: dnsmessage.Header{ID: binary.BigEndian.Uint16(marker[:2])},
				Questions: []dnsmessage.Question{{Name: dnsmessage.MustNewName("_services._dns-sd._udp.local."), Type: dnsmessage.TypePTR, Class: 0x8001}}}
			if raw, err := q.Pack(); err == nil {
				mdns.WriteToUDP(raw, &net.UDPAddr{IP: net.ParseIP("ff02::fb"), Port: 5353, Zone: zone})
			}
		}
		for i := 0; i < 128; i++ {
			var buf [8192]byte
			n, peer, err := mdns.ReadFromUDPAddrPort(buf[:])
			if err != nil {
				break
			}
			var reply dnsmessage.Message
			if peer.Port() == 5353 && reply.Unpack(buf[:n]) == nil && reply.Response && len(reply.Answers) > 0 {
				report(peer.Addr(), "")
			}
		}
	}
	if echo != nil {
		for i := 0; i < 128; i++ {
			var buf [128]byte
			n, peer, err := echo.ReadFrom(buf[:])
			if err != nil {
				break
			}
			msg, err := icmp.ParseMessage(58, buf[:n])
			if err != nil || msg.Type != ipv6.ICMPTypeEchoReply {
				continue
			}
			body, ok := msg.Body.(*icmp.Echo)
			if !ok || string(body.Data) != string(marker[:]) {
				continue
			}
			if addr, ok := peer.(*net.UDPAddr); ok {
				if ip, ok := netip.AddrFromSlice(addr.IP); ok {
					report(ip, "")
				}
			}
		}
	}
	if native != nil {
		select {
		case addr := <-native:
			report(addr, "")
		case <-probeCtx.Done():
			select {
			case addr := <-native:
				report(addr, "")
			default:
			}
		}
	}
	cache()
}

func mustInterfaceAddrs(nic *net.Interface) []net.Addr {
	addresses, _ := nic.Addrs()
	return addresses
}
