package discovery

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
	"net"
	"runtime"
	"time"
)

type probe struct {
	name, group string
	port        int
	join        bool
	data        []byte
	retry       []byte
}

const multicastInterval = 650 * time.Millisecond

func discoveryUUID() (string, error) {
	var id [16]byte
	if _, e := rand.Read(id[:]); e != nil {
		return "", e
	}
	id[6] = (id[6] & 15) | 64
	id[8] = id[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}

func probes() ([]probe, error) {
	first, e := discoveryUUID()
	if e != nil {
		return nil, e
	}
	second, e := discoveryUUID()
	if e != nil {
		return nil, e
	}
	// Some receivers suppress repeated requests with the same identifier.
	onvif := func(uuid string) []byte {
		return []byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery"><s:Header><a:MessageID>urn:uuid:` + uuid + `</a:MessageID><a:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</a:To><a:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</a:Action></s:Header><s:Body><d:Probe/></s:Body></s:Envelope>`)
	}
	sadp := func(uuid string) []byte {
		return []byte(`<?xml version="1.0" encoding="UTF-8"?><Probe><Uuid>` + uuid + `</Uuid><Types>inquiry</Types></Probe>`)
	}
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
	list := []probe{
		{name: "ONVIF", group: "239.255.255.250", port: 3702, data: onvif(first), retry: onvif(second)},
		{name: "SADP", group: "239.255.255.250", port: 37020, join: true, data: sadp(first), retry: sadp(second)},
		{name: "DHIP", group: "239.255.255.252", port: 37810, data: dhip, retry: dhip},
		{name: "DHIP", group: "239.255.255.251", port: 37810, data: dhip, retry: dhip},
		{name: "mDNS", group: "224.0.0.251", port: 5353, data: q, retry: q},
		{name: "SSDP", group: "239.255.255.250", port: 1900, data: []byte("M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: ssdp:all\r\n\r\n")},
		{name: "DHIP", group: localBroadcast, port: 37810, data: dhip, retry: dhip},
		{name: "TDP", group: localBroadcast, port: 20002, data: []byte{2, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0x46, 0x3c, 0xb5, 0xd3}},
	}
	return append(list, linkVendorProbes()...), nil
}
func exchange(ctx context.Context, n *net.Interface, local net.IP, p probe, record func(Device)) error {
	dst := &net.UDPAddr{IP: net.ParseIP(p.group), Port: p.port}
	var c *net.UDPConn
	var e error
	if p.join {
		// Opening the reusable port before joining by index works on Android
		// even when net.Interface.Addrs is restricted.
		c, e = net.ListenUDP("udp4", dst)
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
	if p.join {
		if e = h.JoinGroup(n, dst); e != nil {
			return e
		}
		if e = h.SetMulticastLoopback(false); e != nil {
			return e
		}
	}
	var outgoing *ipv4.ControlMessage
	if n != nil && (runtime.GOOS == "linux" || runtime.GOOS == "android") {
		if e = h.SetControlMessage(ipv4.FlagInterface, true); e != nil {
			return e
		}
		outgoing = &ipv4.ControlMessage{IfIndex: n.Index, Src: local}
	}
	if n != nil {
		e = h.SetMulticastInterface(n)
	}
	if e != nil {
		return e
	}
	if e = h.SetMulticastTTL(1); e != nil {
		return e
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	end, _ := ctx.Deadline()
	if e = c.SetWriteDeadline(end); e != nil {
		return e
	}
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { defer close(done); _ = c.Close() })
	defer func() {
		if !stop() {
			<-done
		}
	}()
	if _, e = h.WriteTo(p.data, outgoing, dst); e != nil {
		return e
	}
	var next time.Time
	if len(p.retry) != 0 {
		next = time.Now().Add(multicastInterval)
		if !end.IsZero() && !next.Before(end) {
			next = time.Time{}
		}
	}
	deadline := end
	if !next.IsZero() {
		deadline = next
	}
	if e = c.SetReadDeadline(deadline); e != nil && ctx.Err() == nil {
		return e
	}
	buf := make([]byte, 32769)
	for packets := 0; packets < 4096 && ctx.Err() == nil; {
		if !next.IsZero() && !time.Now().Before(next) {
			next = time.Time{}
			if _, e = h.WriteTo(p.retry, outgoing, dst); e != nil && ctx.Err() == nil {
				return e
			}
			if e = c.SetReadDeadline(end); e != nil && ctx.Err() == nil {
				return e
			}
		}
		cnt, incoming, from, e := h.ReadFrom(buf)
		if e != nil {
			if ctx.Err() != nil {
				return nil
			}
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				if !next.IsZero() {
					continue
				}
				return nil
			}
			return e
		}
		packets++
		if outgoing != nil && (incoming == nil || incoming.IfIndex != n.Index) {
			continue
		}
		a := from.(*net.UDPAddr)
		for _, v := range Parse(p.name, buf[:cnt], a.IP.String()) {
			record(v)
		}
	}
	return nil
}
