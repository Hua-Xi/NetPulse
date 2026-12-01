package rootprobe

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"time"
)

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
