// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

const idleTimeout = 30 * time.Minute

type receiver struct {
	tcp     *net.TCPListener
	udp     *net.UDPConn
	ip      string
	port    int
	code    string
	started time.Time
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	wg      sync.WaitGroup

	mu         sync.Mutex
	active     *peer
	lastActive time.Time
	failures   int
	blockUntil time.Time
}

type peer struct {
	echoKey string
	ip      netip.Addr
	ctx     context.Context
	phase   frame
	key     [16]byte
	keyText string
	claims  int
	udp     *udpStats
}

func listen(ip string, base int) (*receiver, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !localAddress(addr) {
		return nil, errors.New("请选择本机的局域网 IPv4 地址")
	}
	if base < 1 || base > 65535 {
		return nil, errors.New("测速接收端口无效")
	}
	code, err := pin()
	if err != nil {
		return nil, err
	}
	for port := base; port < base+20 && port <= 65535; port++ {
		point := netip.AddrPortFrom(addr, uint16(port))
		tcp, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(point))
		if err != nil {
			continue
		}
		udp, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(point))
		if err != nil {
			_ = tcp.Close()
			continue
		}
		_ = udp.SetReadBuffer(1024 * 1024)
		ctx, cancel := context.WithCancel(context.Background())
		now := time.Now()
		r := &receiver{tcp: tcp, udp: udp, ip: ip, port: port, code: code, started: now, lastActive: now, ctx: ctx, cancel: cancel, done: make(chan struct{})}
		r.wg.Add(3)
		go r.accept()
		go r.datagrams()
		go r.watch()
		go func() { r.wg.Wait(); close(r.done) }()
		return r, nil
	}
	return nil, errors.New("无法绑定此地址的 TCP/UDP 端口，请检查网卡或更换端口")
}

func (r *receiver) close() {
	r.cancel()
	<-r.done
}

func (r *receiver) watch() {
	defer r.wg.Done()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	defer r.tcp.Close()
	defer r.udp.Close()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-t.C:
			r.mu.Lock()
			idle := r.active == nil && time.Since(r.lastActive) >= idleTimeout
			if idle {
				r.cancel()
			}
			r.mu.Unlock()
		}
	}
}

func (r *receiver) accept() {
	defer r.wg.Done()
	slots := make(chan struct{}, 16)
	for {
		c, err := r.tcp.AcceptTCP()
		if err != nil {
			return
		}
		select {
		case slots <- struct{}{}:
			r.wg.Add(1)
			go func() {
				defer r.wg.Done()
				defer func() { <-slots }()
				r.handle(c)
			}()
		default:
			_ = c.Close()
		}
	}
}

func (r *receiver) handle(c *net.TCPConn) {
	defer c.Close()
	stop := context.AfterFunc(r.ctx, func() { _ = c.Close() })
	defer stop()
	addr := c.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
	if !localAddress(addr) {
		return
	}
	w := newWire(c)
	_ = w.SetDeadline(time.Now().Add(handshake))
	f, err := w.read()
	if err != nil || f.Protocol != protocol {
		return
	}
	switch f.Kind {
	case "open":
		r.control(w, addr, f.PIN)
	case "stream":
		r.stream(w, addr, f.Key)
	case "echo":
		r.echo(w, addr, f.Key)
	}
}

func (r *receiver) authenticate(addr netip.Addr, code string) (*peer, context.CancelFunc, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if now.Before(r.blockUntil) {
		return nil, nil, "校验码错误次数过多，请稍后重试"
	}
	if subtle.ConstantTimeCompare([]byte(r.code), []byte(code)) != 1 {
		r.failures++
		if r.failures == 5 {
			r.failures = 0
			r.blockUntil = now.Add(15 * time.Second)
		}
		return nil, nil, "测速校验码不正确"
	}
	if r.active != nil {
		return nil, nil, "对端正在测速，请稍后重试"
	}
	r.failures = 0
	ctx, cancel := context.WithCancel(r.ctx)
	p := &peer{ip: addr, ctx: ctx}
	r.active = p
	return p, cancel, ""
}

func (r *receiver) control(w wire, addr netip.Addr, code string) {
	p, cancel, problem := r.authenticate(addr, code)
	if problem != "" {
		_ = w.send(frame{Error: problem})
		return
	}
	defer func() {
		cancel()
		r.mu.Lock()
		r.active = nil
		r.lastActive = time.Now()
		r.mu.Unlock()
	}()
	_, key, err := randomKey()
	if err != nil {
		return
	}
	r.mu.Lock()
	p.echoKey = key
	r.mu.Unlock()
	_ = w.SetDeadline(time.Now().Add(2*time.Second + handshake))
	if w.send(frame{Kind: "ready", Protocol: protocol, Key: key}) != nil {
		return
	}
	for phase := 0; phase < 2; phase++ {
		f, err := w.read()
		if err != nil || f.Kind != "phase" || !validPhase(f) || (phase != 0 && f.Phase != "upload") {
			return
		}
		key, keyText, err := randomKey()
		if err != nil {
			return
		}
		r.mu.Lock()
		wasDownload := p.phase.Phase == "download"
		if phase != 0 && !wasDownload {
			r.mu.Unlock()
			return
		}
		p.phase, p.key, p.keyText, p.claims = f, key, keyText, 0
		if f.Phase == "udp" {
			p.udp = newUDP(f)
		}
		r.mu.Unlock()
		_ = w.SetDeadline(time.Now().Add(time.Duration(f.Seconds)*time.Second + 2*handshake))
		if w.send(frame{Kind: "phase", Key: keyText}) != nil {
			return
		}
		if f.Phase == "udp" {
			final, err := w.require("udp-done")
			if err != nil || final.Sent == 0 || uint64(final.Sent) >= uint64(len(p.udp.seen)) {
				return
			}
			r.mu.Lock()
			result := p.udp.result(final.Sent, f.Seconds)
			r.mu.Unlock()
			_ = w.send(frame{Kind: "udp-result", UDP: &result})
			return
		}
	}
	// Keep the group reserved until the final streams conclude or the
	// controlling socket disconnects.
	_, _ = w.reader.ReadByte()
}

func (r *receiver) stream(w wire, addr netip.Addr, key string) {
	r.mu.Lock()
	p := r.active
	if p == nil || p.ip != addr || p.keyText == "" || p.keyText != key || p.phase.Phase == "udp" || p.claims >= p.phase.Flows {
		r.mu.Unlock()
		return
	}
	p.claims++
	ctx, cfg := p.ctx, p.phase
	r.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { _ = w.Close() })
	defer stop()
	if w.send(frame{Kind: "stream"}) != nil || ctx.Err() != nil {
		return
	}
	if _, err := w.require("go"); err != nil {
		return
	}
	_ = w.SetDeadline(time.Now().Add(time.Duration(cfg.Seconds)*time.Second + handshake))
	if cfg.Phase == "download" {
		// Only report a clean EOF when the entire send phase succeeded.
		if err := sendTCP(ctx, w, cfg, nil); err != nil {
			_ = w.SetLinger(0)
		}
		return
	}
	if received, err := receiveTCP(w, nil); err == nil {
		_ = w.send(frame{Kind: "received", Bytes: received})
	} else {
		_ = w.SetLinger(0)
	}
}

func (r *receiver) datagrams() {
	defer r.wg.Done()
	data := make([]byte, packetSize+1)
	for {
		n, addr, err := r.udp.ReadFromUDPAddrPort(data)
		if err != nil {
			return
		}
		if n != packetSize {
			continue
		}
		now := time.Now()
		r.mu.Lock()
		if p := r.active; p != nil && p.udp != nil && p.ip == addr.Addr().Unmap() && subtle.ConstantTimeCompare(data[:16], p.key[:]) == 1 {
			p.udp.add(binary.BigEndian.Uint32(data[16:20]), int64(binary.BigEndian.Uint64(data[20:packetHeader])), now)
		}
		r.mu.Unlock()
	}
}

func (r *receiver) echo(w wire, addr netip.Addr, key string) {
	r.mu.Lock()
	p := r.active
	if p == nil || p.ip != addr || key == "" || p.echoKey != key {
		r.mu.Unlock()
		return
	}
	ctx := p.ctx
	r.mu.Unlock()
	stop := context.AfterFunc(ctx, func() { _ = w.Close() })
	defer stop()
	for ctx.Err() == nil {
		_ = w.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := w.require("ping"); err != nil {
			return
		}
		if err := w.send(frame{Kind: "pong"}); err != nil {
			return
		}
	}
}
