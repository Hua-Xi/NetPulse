// SPDX-License-Identifier: GPL-3.0-only
package routeload

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	maxPending          = 256
	maxFailedPairings   = 12
	probesPerSecond     = 2600
	echoesPerSecond     = 2000
	maxBursts           = 2
	burstBytesPerSecond = 150 * 1000 * 1000
)

type ReceiverStatus struct {
	Address       string   `json:"address"`
	Ports         []uint16 `json:"ports"`
	Code          string   `json:"code"`
	Busy          bool     `json:"busy"`
	Active        bool     `json:"active"`
	StartedAt     int64    `json:"startedAt"`
	PairingLocked bool     `json:"pairingLocked,omitempty"`
}

type listeners struct {
	port uint16
	tcp  *net.TCPListener
	udp  *net.UDPConn
}

// Receiver owns a private IPv4 test endpoint and the resources of one paired run.
type Receiver struct {
	ip      netip.Addr
	ports   []listeners
	code    string
	started time.Time
	ctx     context.Context
	cancel  context.CancelFunc
	once    sync.Once
	wg      sync.WaitGroup

	mu             sync.Mutex
	idleSince      time.Time
	pending        int
	pairAttempts   rateBucket
	failedPairings int
	peer           *pairedPeer
	sockets        map[*net.TCPConn]struct{}
}

type pairedPeer struct {
	ip                             netip.Addr
	key                            [keySize]byte
	expires                        time.Time
	streams                        map[*net.TCPConn]byte
	holds, bursts                  int
	probeRate, echoRate, burstRate rateBucket
}

func StartReceiver(rawIP string) (*Receiver, error) {
	return startReceiver(rawIP, receiverIdle)
}

func startReceiver(rawIP string, idleTimeout time.Duration) (*Receiver, error) {
	ip, err := parsePairedIPv4(rawIP)
	if err != nil {
		return nil, err
	}
	code, err := pairingCode()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Receiver{ip: ip, code: code, started: time.Now(), ctx: ctx, cancel: cancel, sockets: make(map[*net.TCPConn]struct{})}
	r.idleSince = r.started
	for port := uint16(DefaultPort); port <= maxPort && len(r.ports) < portCount; port++ {
		addr := netip.AddrPortFrom(ip, port)
		tcp, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(addr))
		if err != nil {
			continue
		}
		udp, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(addr))
		if err != nil {
			tcp.Close()
			continue
		}
		r.ports = append(r.ports, listeners{port, tcp, udp})
	}
	if len(r.ports) != portCount {
		r.shutdown()
		return nil, errors.New("无法在所选网卡绑定 4 个负载测试端口，请检查网卡或端口占用")
	}
	for _, port := range r.ports {
		r.wg.Add(2)
		go r.accept(port)
		go r.echo(port.udp)
	}
	r.wg.Add(1)
	go r.watchIdle(idleTimeout)
	return r, nil
}

func (r *Receiver) Status() ReceiverStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx.Err() != nil {
		return ReceiverStatus{}
	}
	out := ReceiverStatus{Address: netip.AddrPortFrom(r.ip, r.ports[0].port).String(), Code: r.code,
		Busy: r.peer != nil, Active: true, StartedAt: r.started.UnixMilli(), PairingLocked: r.failedPairings >= maxFailedPairings, Ports: make([]uint16, 0, len(r.ports))}
	for _, port := range r.ports {
		out.Ports = append(out.Ports, port.port)
	}
	return out
}

func (r *Receiver) Close() error {
	r.shutdown()
	r.wg.Wait()
	return nil
}

// shutdown is also safe to call from the idle watcher itself.
func (r *Receiver) shutdown() {
	r.once.Do(func() {
		r.cancel()
		for _, port := range r.ports {
			port.tcp.Close()
			port.udp.Close()
		}
		r.mu.Lock()
		conns := r.sockets
		r.sockets = make(map[*net.TCPConn]struct{})
		r.mu.Unlock()
		for c := range conns {
			c.Close()
		}
	})
}

func (r *Receiver) watchIdle(timeout time.Duration) {
	defer r.wg.Done()
	ticker := time.NewTicker(min(time.Second, timeout))
	defer ticker.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
			r.mu.Lock()
			idle := r.peer == nil && time.Since(r.idleSince) >= timeout
			// Mark closed before releasing the lock so pairing cannot race shutdown.
			if idle {
				r.cancel()
			}
			r.mu.Unlock()
			if idle {
				r.shutdown()
				return
			}
		}
	}
}

func (r *Receiver) accept(port listeners) {
	defer r.wg.Done()
	for {
		conn, err := port.tcp.AcceptTCP()
		if err != nil {
			if r.ctx.Err() != nil {
				return
			}
			// Let temporary resource failures clear without a tight retry loop.
			select {
			case <-r.ctx.Done():
				return
			case <-time.After(10 * time.Millisecond):
				continue
			}
		}
		ip := conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
		r.mu.Lock()
		admit := r.ctx.Err() == nil && pairedIPv4(ip) && r.pending < maxPending
		if admit {
			r.pending++
			r.sockets[conn] = struct{}{}
		}
		r.mu.Unlock()
		if !admit {
			conn.Close()
			continue
		}
		r.wg.Add(1)
		go r.readConnection(conn, ip, port.port == r.ports[0].port)
	}
}

func (r *Receiver) readConnection(conn *net.TCPConn, ip netip.Addr, controlPort bool) {
	defer r.wg.Done()
	defer conn.Close()
	pending := true
	defer func() {
		r.mu.Lock()
		delete(r.sockets, conn)
		if pending {
			r.pending--
		}
		r.mu.Unlock()
	}()
	deadline := time.Now().Add(operationTimeout)
	conn.SetDeadline(deadline)
	var header [headerSize]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil || string(header[:len(prefix)]) != prefix {
		return
	}
	op := header[len(prefix)]
	if op == opPair {
		if !controlPort {
			return
		}
		var code [4]byte
		if _, err := io.ReadFull(conn, code[:]); err != nil {
			return
		}
		peer, reply := r.pair(ip, code)
		if reply != wireOK {
			sendReply(conn, reply)
			return
		}
		r.mu.Lock()
		r.pending--
		pending = false
		r.mu.Unlock()
		defer r.unpair(peer)
		var response [1 + keySize + portCount*2]byte
		response[0] = wireOK
		copy(response[1:], peer.key[:])
		for i, port := range r.ports {
			binary.BigEndian.PutUint16(response[1+keySize+i*2:], port.port)
		}
		if _, err := conn.Write(response[:]); err == nil {
			conn.SetDeadline(peer.expires)
			// The control socket owns the run. Any input or close ends that run.
			conn.Read(header[:1])
		}
		return
	}
	if op != opHold && op != opProbe && op != opUpload && op != opDownload && op != opPacedDownload {
		return
	}
	var key [keySize]byte
	if _, err := io.ReadFull(conn, key[:]); err != nil {
		return
	}
	bytes, bytesPerSec := 0, 0
	if op == opUpload || op == opDownload || op == opPacedDownload {
		var size [4]byte
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(size[:])
		if n < 1 || n > maxBurst {
			return
		}
		bytes = int(n)
	}
	if op == opPacedDownload {
		var rate [4]byte
		if _, err := io.ReadFull(conn, rate[:]); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(rate[:])
		if n == 0 || n > maxLimitMbps*bytesPerMbps {
			return
		}
		bytesPerSec = int(n)
	}
	peer, reply := r.admit(conn, ip, op, key, bytes)
	if reply != wireOK {
		sendReply(conn, reply)
		return
	}
	pending = false
	defer r.releaseStream(peer, conn, op)
	if sendReply(conn, wireOK) != nil {
		return
	}
	switch op {
	case opHold:
		conn.SetKeepAlive(true)
		conn.SetKeepAlivePeriod(10 * time.Second)
		conn.SetDeadline(peer.expires)
		conn.Read(header[:1])
	case opDownload:
		sendPayload(conn, bytes)
	case opPacedDownload:
		ctx, cancel := context.WithDeadline(r.ctx, deadline)
		defer cancel()
		_ = sendPacedPayload(ctx, conn, bytes, bytesPerSec)
	case opUpload:
		if discardPayload(conn, bytes) == nil {
			sendReply(conn, wireOK)
		}
	}
	// The receiver closes completed short TCP requests.
}

func (r *Receiver) pair(ip netip.Addr, code [4]byte) (*pairedPeer, byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ctx.Err() != nil {
		return nil, wireDenied
	}
	now := time.Now()
	if r.failedPairings >= maxFailedPairings || !r.pairAttempts.allow(now, 1, 5, 1) {
		return nil, wireDenied
	}
	if subtle.ConstantTimeCompare(code[:], []byte(r.code)) != 1 {
		r.failedPairings++
		return nil, wireDenied
	}
	if r.peer != nil {
		return nil, wireBusy
	}
	p := &pairedPeer{ip: ip, expires: now.Add(sessionTTL), streams: make(map[*net.TCPConn]byte)}
	if _, err := rand.Read(p.key[:]); err != nil {
		return nil, wireDenied
	}
	r.failedPairings = 0
	r.peer = p
	return p, wireOK
}

func (r *Receiver) unpair(p *pairedPeer) {
	r.mu.Lock()
	if r.peer != p {
		r.mu.Unlock()
		return
	}
	streams := p.streams
	p.streams = nil
	r.peer = nil
	r.idleSince = time.Now()
	r.mu.Unlock()
	for c := range streams {
		c.Close()
	}
}

func (r *Receiver) activePeer(ip netip.Addr, key []byte, now time.Time) *pairedPeer {
	p := r.peer
	if p == nil || r.ctx.Err() != nil || p.ip != ip || !now.Before(p.expires) || subtle.ConstantTimeCompare(key, p.key[:]) != 1 {
		return nil
	}
	return p
}

func (r *Receiver) admit(conn *net.TCPConn, ip netip.Addr, op byte, key [keySize]byte, bytes int) (*pairedPeer, byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	p := r.activePeer(ip, key[:], now)
	if p == nil {
		return nil, wireDenied
	}
	switch op {
	case opHold:
		if p.holds == maxHolds {
			return nil, wireLimit
		}
		p.holds++
	case opProbe:
		if !p.probeRate.allow(now, probesPerSecond, probesPerSecond/4, 1) {
			return nil, wireLimit
		}
	case opUpload, opDownload, opPacedDownload:
		if p.bursts == maxBursts || !p.burstRate.allow(now, burstBytesPerSecond, 2*maxBurst, bytes) {
			return nil, wireLimit
		}
		p.bursts++
	}
	r.pending--
	p.streams[conn] = op
	return p, wireOK
}

func (r *Receiver) releaseStream(p *pairedPeer, conn *net.TCPConn, op byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(p.streams, conn)
	switch op {
	case opHold:
		p.holds--
	case opUpload, opDownload, opPacedDownload:
		p.bursts--
	}
}

func (r *Receiver) echo(conn *net.UDPConn) {
	defer r.wg.Done()
	var frame [udpSize + 1]byte
	for {
		n, remote, err := conn.ReadFromUDPAddrPort(frame[:])
		if err != nil {
			return
		}
		if n != udpSize || string(frame[:len(prefix)]) != prefix || frame[len(prefix)] != opEcho {
			continue
		}
		r.mu.Lock()
		now := time.Now()
		p := r.activePeer(remote.Addr().Unmap(), frame[headerSize:nonceOffset], now)
		allowed := p != nil && p.echoRate.allow(now, echoesPerSecond, echoesPerSecond/4, 1)
		r.mu.Unlock()
		if allowed {
			// Reflection cannot exceed the request size, and requires the live session key.
			conn.WriteToUDPAddrPort(frame[:udpSize], remote)
		}
	}
}
