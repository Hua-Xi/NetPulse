// SPDX-License-Identifier: GPL-3.0-only
package routeload

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// Session sends traffic only to the private IPv4 address and four NetPulse
// listener ports verified by its live, user-approved control handshake.
type Session struct {
	target     netip.Addr
	source     netip.Addr
	ports      [portCount]uint16
	key        [keySize]byte
	control    *net.TCPConn
	udp        *net.UDPConn
	ctx        context.Context
	cancel     context.CancelFunc
	roundRobin atomic.Uint64
	nextEcho   atomic.Uint64
	wg         sync.WaitGroup
	closeOnce  sync.Once

	mu           sync.Mutex
	closed       bool
	stopLifetime func() bool
	tcp          map[*net.TCPConn]struct{}
	echoes       map[uint64]pendingEcho
}

type pendingEcho struct {
	started time.Time
	reply   chan time.Duration
}

// OpenSession makes exactly one control connection. The supplied context
// governs the run lifetime. Call Close when finished.
func OpenSession(ctx context.Context, target, code, source string) (*Session, error) {
	addr, err := pairedEndpoint(target)
	if err != nil {
		return nil, err
	}
	if !validCode(code) {
		return nil, errors.New("请输入接收端显示的四位校验码")
	}
	var local netip.Addr
	if source != "" {
		local, err = parsePairedIPv4(source)
		if err != nil {
			return nil, err
		}
	}
	ctrl, err := dialPaired(ctx, addr, local)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			ctrl.Close()
		}
	}()
	stop := boundOperation(ctx, ctrl)
	defer stop()
	if _, err := io.WriteString(ctrl, prefix+string(opPair)+code); err != nil {
		return nil, err
	}
	if err := wireReply(ctrl); err != nil {
		return nil, err
	}
	var response [keySize + portCount*2]byte
	if _, err := io.ReadFull(ctrl, response[:]); err != nil {
		return nil, err
	}
	s := &Session{target: addr.Addr(), source: local, control: ctrl,
		tcp: make(map[*net.TCPConn]struct{}), echoes: make(map[uint64]pendingEcho)}
	copy(s.key[:], response[:keySize])
	for i := range s.ports {
		port := binary.BigEndian.Uint16(response[keySize+i*2:])
		if port < DefaultPort || port > maxPort || (i == 0 && port != addr.Port()) || (i > 0 && port <= s.ports[i-1]) {
			return nil, errors.New("接收端返回的端口不符合负载测试协议")
		}
		s.ports[i] = port
	}
	// Use the actual control connection's source IPv4 on multihomed hosts.
	if !local.IsValid() {
		s.source = ctrl.LocalAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
	}
	udpLocal := net.UDPAddrFromAddrPort(netip.AddrPortFrom(s.source, 0))
	s.udp, err = net.DialUDP("udp4", udpLocal, net.UDPAddrFromAddrPort(addr))
	if err != nil {
		return nil, err
	}
	stop()
	ctrl.SetDeadline(time.Now().Add(sessionTTL))
	s.ctx, s.cancel = context.WithCancel(ctx)
	s.wg.Add(2)
	s.mu.Lock()
	s.stopLifetime = context.AfterFunc(s.ctx, s.closeSockets)
	s.mu.Unlock()
	go s.monitor()
	go s.readEcho()
	success = true
	return s, nil
}

func dialPaired(ctx context.Context, target netip.AddrPort, source netip.Addr) (*net.TCPConn, error) {
	d := net.Dialer{Timeout: operationTimeout, KeepAlive: 10 * time.Second}
	if source.IsValid() {
		d.LocalAddr = net.TCPAddrFromAddrPort(netip.AddrPortFrom(source, 0))
	}
	c, err := d.DialContext(ctx, "tcp4", target.String())
	if err != nil {
		return nil, err
	}
	return c.(*net.TCPConn), nil
}

func boundOperation(ctx context.Context, c *net.TCPConn) func() {
	deadline := time.Now().Add(operationTimeout)
	if until, ok := ctx.Deadline(); ok && until.Before(deadline) {
		deadline = until
	}
	c.SetDeadline(deadline)
	// Wait for an already-running cancellation callback before extending the
	// lifetime of a held or control connection.
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		c.SetDeadline(time.Now())
		close(done)
	})
	return sync.OnceFunc(func() {
		if !stop() {
			<-done
		}
	})
}

func (s *Session) monitor() {
	defer s.wg.Done()
	var ignored [1]byte
	s.control.Read(ignored[:])
	s.closeSockets()
}

func (s *Session) closeSockets() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		opened := s.tcp
		s.tcp = nil
		stop := s.stopLifetime
		s.mu.Unlock()
		if stop != nil {
			stop()
		}
		s.cancel()
		s.control.Close()
		s.udp.Close()
		for conn := range opened {
			conn.Close()
		}
	})
}

func (s *Session) Close() error {
	s.closeSockets()
	s.wg.Wait()
	return nil
}

type trackedConn struct {
	*net.TCPConn
	s *Session
}

func (c trackedConn) Close() error {
	c.s.mu.Lock()
	delete(c.s.tcp, c.TCPConn)
	c.s.mu.Unlock()
	return c.TCPConn.Close()
}

func (s *Session) start(ctx context.Context, op byte, bytes, bytesPerSec int) (*trackedConn, func(), error) {
	select {
	case <-s.ctx.Done():
		return nil, nil, net.ErrClosed
	default:
	}
	index := int((s.roundRobin.Add(1) - 1) % portCount)
	remote := netip.AddrPortFrom(s.target, s.ports[index])
	dialCtx, cancelDial := context.WithCancel(ctx)
	stopDial := context.AfterFunc(s.ctx, cancelDial)
	conn, err := dialPaired(dialCtx, remote, s.source)
	stopDial()
	cancelDial()
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		conn.Close()
		return nil, nil, net.ErrClosed
	}
	s.tcp[conn] = struct{}{}
	s.mu.Unlock()
	c := &trackedConn{conn, s}
	stop := boundOperation(ctx, conn)
	var header [headerSize + keySize + 8]byte
	copy(header[:], prefix)
	header[len(prefix)] = op
	copy(header[headerSize:], s.key[:])
	n := headerSize + keySize
	if bytes > 0 {
		binary.BigEndian.PutUint32(header[n:], uint32(bytes))
		n += 4
	}
	if op == opPacedDownload {
		binary.BigEndian.PutUint32(header[n:], uint32(bytesPerSec))
		n += 4
	}
	if _, err = conn.Write(header[:n]); err == nil {
		err = wireReply(conn)
	}
	if err != nil {
		stop()
		c.Close()
		return nil, nil, err
	}
	return c, stop, nil
}

func (s *Session) Hold(ctx context.Context) (io.Closer, error) {
	conn, stop, err := s.start(ctx, opHold, 0, 0)
	if err != nil {
		return nil, err
	}
	stop()
	conn.SetDeadline(time.Time{})
	return conn, nil
}

func (s *Session) Probe(ctx context.Context) (time.Duration, error) {
	started := time.Now()
	conn, stop, err := s.start(ctx, opProbe, 0, 0)
	if err != nil {
		return 0, err
	}
	elapsed := time.Since(started)
	defer stop()
	defer conn.Close()
	// Wait for the peer to send FIN, so the receiver owns TIME_WAIT.
	var end [1]byte
	if n, err := conn.Read(end[:]); n != 0 || err != io.EOF {
		if err == nil {
			err = errors.New("接收端短连接响应无效")
		}
		return 0, err
	}
	return elapsed, nil
}

func (s *Session) Burst(ctx context.Context, download bool, bytes, bytesPerSec int) error {
	if bytes < 1 || bytes > maxBurst {
		return errors.New("突发传输数据量超过限制")
	}
	if bytesPerSec < 0 || bytesPerSec > maxLimitMbps*bytesPerMbps {
		return errors.New("突发传输限速无效")
	}
	op := opUpload
	if download {
		op = opDownload
		if bytesPerSec > 0 {
			op = opPacedDownload
		}
	}
	conn, stop, err := s.start(ctx, op, bytes, bytesPerSec)
	if err != nil {
		return err
	}
	defer stop()
	defer conn.Close()
	if download {
		return discardPayload(conn, bytes)
	}
	if err := sendPacedPayload(ctx, conn, bytes, bytesPerSec); err != nil {
		return err
	}
	return wireReply(conn)
}

func (s *Session) Echo(ctx context.Context) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()
	nonce := s.nextEcho.Add(1)
	reply := make(chan time.Duration, 1)
	s.mu.Lock()
	if s.closed || len(s.echoes) >= maxPending {
		s.mu.Unlock()
		if s.closedSession() {
			return 0, net.ErrClosed
		}
		return 0, errors.New("小包探针正在等待回复")
	}
	s.echoes[nonce] = pendingEcho{started: time.Now(), reply: reply}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.echoes, nonce)
		s.mu.Unlock()
	}()
	var frame [udpSize]byte
	copy(frame[:], prefix)
	frame[len(prefix)] = opEcho
	copy(frame[headerSize:], s.key[:])
	binary.BigEndian.PutUint64(frame[nonceOffset:], nonce)
	if _, err := s.udp.Write(frame[:]); err != nil {
		return 0, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.ctx.Done():
		return 0, net.ErrClosed
	case duration := <-reply:
		return duration, nil
	}
}

func (s *Session) closedSession() bool {
	select {
	case <-s.ctx.Done():
		return true
	default:
		return false
	}
}

func (s *Session) readEcho() {
	defer s.wg.Done()
	var frame [udpSize + 1]byte
	for {
		n, err := s.udp.Read(frame[:])
		if err != nil {
			// A UDP port error can be temporary. The peer's TCP lease still
			// decides when the complete session must end.
			if errors.Is(err, net.ErrClosed) || s.closedSession() {
				return
			}
			continue
		}
		if n != udpSize || string(frame[:len(prefix)]) != prefix || frame[len(prefix)] != opEcho ||
			subtle.ConstantTimeCompare(frame[headerSize:nonceOffset], s.key[:]) != 1 {
			continue
		}
		nonce := binary.BigEndian.Uint64(frame[nonceOffset:])
		s.mu.Lock()
		if pending, ok := s.echoes[nonce]; ok {
			delete(s.echoes, nonce)
			pending.reply <- time.Since(pending.started)
		}
		s.mu.Unlock()
	}
}
