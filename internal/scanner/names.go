package scanner

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"net/netip"
	"netpulse/internal/discovery"
	"strings"
	"time"
)

func nodeStatus(ctx context.Context, ip string) string {
	addr, e := netip.ParseAddr(ip)
	if e != nil || !addr.Is4() {
		return ""
	}
	c, e := (&net.Dialer{}).DialContext(ctx, "udp4", net.JoinHostPort(ip, "137"))
	if e != nil {
		return ""
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	c.SetDeadline(deadline)
	q := make([]byte, 50)
	if _, e = rand.Read(q[:2]); e != nil {
		return ""
	}
	q[5] = 1
	q[12] = 32
	for i := 13; i < 45; i++ {
		q[i] = 'A'
	}
	q[13] = 'C'
	q[14] = 'K'
	q[47] = 0x21
	q[49] = 1
	if _, e = c.Write(q); e != nil {
		return ""
	}
	buf := make([]byte, 4096)
	n, e := c.Read(buf)
	if e != nil {
		return ""
	}
	return parseStatus(buf[:n], binary.BigEndian.Uint16(q))
}
func parseStatus(b []byte, id uint16) string {
	u := binary.BigEndian
	if len(b) < 12 || u.Uint16(b) != id || b[2]&128 == 0 || b[3]&15 != 0 {
		return ""
	}
	nameEnd := func(p int) int {
		for p < len(b) {
			n := int(b[p])
			p++
			if n == 0 {
				return p
			}
			if n&192 == 192 && p < len(b) {
				return p + 1
			}
			if n > 63 {
				return -1
			}
			p += n
		}
		return -1
	}
	p := 12
	for i := 0; i < int(u.Uint16(b[4:])); i++ {
		p = nameEnd(p)
		if p < 0 || p+4 > len(b) {
			return ""
		}
		p += 4
	}
	for i := 0; i < int(u.Uint16(b[6:])); i++ {
		p = nameEnd(p)
		if p < 0 || p+10 > len(b) {
			return ""
		}
		typ := u.Uint16(b[p:])
		n := int(u.Uint16(b[p+8:]))
		p += 10
		if p+n > len(b) {
			return ""
		}
		if typ == 33 && n > 0 {
			v := b[p : p+n]
			for j := 0; j < int(v[0]) && 1+(j+1)*18 <= len(v); j++ {
				item := v[1+18*j:]
				if item[15] == 0 && item[16]&128 == 0 {
					return clean(strings.TrimSpace(string(item[:15])))
				}
			}
		}
		p += n
	}
	return ""
}
func enrichName(ctx context.Context, h *Host, nb bool) {
	defer func() { h.Name = discovery.CleanDeviceName(h.Name) }()
	if h.State != "up" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 450*time.Millisecond)
	defer cancel()
	ch := make(chan string, 1)
	if nb {
		go func() { ch <- nodeStatus(ctx, h.Address) }()
	} else {
		ch <- ""
	}
	rev, _ := net.DefaultResolver.LookupAddr(ctx, h.Address)
	found := <-ch
	if h.Name != "" && h.Name != h.Address {
		return
	}
	if found != "" {
		h.Name = found
		return
	}
	if len(rev) > 0 {
		h.Name = clean(strings.TrimSuffix(rev[0], "."))
		return
	}
	for _, s := range h.Services {
		if s.State == "open" {
			if s.Title != "" {
				h.Name = s.Title
				return
			}
			if s.Product != "" {
				h.Name = s.Product
				return
			}
		}
	}
}
