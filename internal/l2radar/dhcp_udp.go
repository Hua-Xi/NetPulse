package l2radar

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"time"
)

// ProbeUDP listens on the standard DHCP client port, sends one DISCOVER and never requests a lease.
func ProbeUDP(ctx context.Context, index, seconds int) (Report, error) {
	if index < 1 || seconds < 1 || seconds > 30 {
		return Report{}, errors.New("请选择网卡和 1–30 秒等待时间")
	}
	nic, err := net.InterfaceByIndex(index)
	if err != nil {
		return Report{}, errors.New("找不到所选网卡")
	}
	unavailable := func(reason string) (Report, error) { return Report{State: "unavailable", Detail: reason}, nil }
	if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagBroadcast == 0 || nic.Flags&net.FlagLoopback != 0 || len(nic.HardwareAddr) != 6 {
		return unavailable("请选择已经接通、支持广播的以太网或无线网卡")
	}
	addrs, err := nic.Addrs()
	if err != nil {
		return unavailable("无法读取网卡地址")
	}
	var dest *net.UDPAddr
	for _, addr := range addrs {
		n, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		ip := n.IP.To4()
		ones, bits := n.Mask.Size()
		if ip == nil || bits != 32 || ones < 1 || ones > 30 {
			continue
		}
		broadcast := net.IP{0, 0, 0, 0}
		for i := range broadcast {
			broadcast[i] = ip[i] | ^n.Mask[i]
		}
		peer := &net.UDPAddr{IP: broadcast, Port: 67}
		// A wildcard receive socket accepts broadcast offers. Reject ambiguous routes instead of sending on a different NIC.
		check, e := net.DialUDP("udp4", nil, peer)
		if e != nil {
			continue
		}
		selected := check.LocalAddr().(*net.UDPAddr).IP.Equal(ip)
		check.Close()
		if selected {
			dest = peer
			break
		}
	}
	if dest == nil {
		return unavailable("所选网卡没有可用 IPv4 广播路径，或系统会从另一张网卡发包")
	}
	sock, e := net.ListenUDP("udp4", &net.UDPAddr{Port: 68})
	if e != nil {
		return unavailable("UDP 68 被系统 DHCP 客户端占用，或当前权限不足；可改用已安装的抓包驱动观察回包")
	}
	defer sock.Close()
	return probeOffers(ctx, sock, dest, nic.HardwareAddr, time.Duration(seconds)*time.Second)
}

func probeOffers(ctx context.Context, sock *net.UDPConn, dest *net.UDPAddr, mac net.HardwareAddr, window time.Duration) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	start := time.Now()
	var nonce [4]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return Report{}, e
	}
	xid := be.Uint32(nonce[:]) | 1
	a := newAnalyzer(mac, xid)
	packet := discoverFrame(mac, xid)[42:]
	if e := sock.SetDeadline(start.Add(window)); e != nil {
		return Report{}, e
	}
	if _, e := sock.WriteToUDP(packet, dest); e != nil {
		return Report{State: "unavailable", Detail: "广播发送失败，请核对本机权限、所选网卡与防火墙"}, nil
	}
	done := context.AfterFunc(ctx, func() { sock.Close() })
	defer done()
	var buf [4096]byte
	for time.Since(start) < window {
		n, from, e := sock.ReadFromUDP(buf[:])
		if e != nil {
			if ctx.Err() != nil {
				return Report{}, ctx.Err()
			}
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				break
			}
			return Report{}, errors.New("接收 DHCP 回包失败")
		}
		if from.Port == dest.Port {
			a.offer(buf[:n], "", from.IP.String())
		}
	}
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	r := a.finish(time.Since(start))
	for i := range r.Offers {
		r.Offers[i].Vendor = ""
	}
	r.Detail = "已按服务器地址合并 Offer。纯 UDP 看不到对端 MAC；多个响应可能来自合法的双机配置。"
	if len(r.Offers) == 0 {
		r.Detail = "等待时间内没有收到匹配的 Offer。已占用端口、防火墙或交换机策略都可能影响收包，仍需核对 DHCP 服务器。"
	}
	return r, nil
}
