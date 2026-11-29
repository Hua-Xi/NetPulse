// Package perf measures traffic between two cooperating peers. Each listener accepts one authenticated test.
package perf

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"time"
)

type Config struct {
	Target    string `json:"target"`
	Seconds   int    `json:"seconds"`
	UDP       bool   `json:"udp"`
	Direction string `json:"direction"`
}
type Direction struct {
	Bytes     int64   `json:"bytes"`
	Seconds   float64 `json:"seconds"`
	Mbps      float64 `json:"mbps"`
	Sent      int     `json:"sent"`
	Received  int     `json:"received"`
	Loss      float64 `json:"lossPercent"`
	Jitter    float64 `json:"jitterMs"`
	Reordered int     `json:"reordered"`
}
type Report struct {
	Protocol string     `json:"protocol"`
	Up       *Direction `json:"up,omitempty"`
	Down     *Direction `json:"down,omitempty"`
}
type Ticket struct {
	Listen string `json:"listen"`
	Token  string `json:"token"`
}
type hello struct {
	Token  string
	Config Config
}
type accept struct {
	OK     bool
	Port   int
	Cookie []byte
}
type local struct {
	Sent int
	Rx   Direction
}
type Server struct {
	ln       net.Listener
	reserved *net.UDPConn // Same-port reservation when the caller requests port zero.
	ticket   Ticket
}

func Listen(addr string) (*Server, error) {
	var key [16]byte
	if _, e := rand.Read(key[:]); e != nil {
		return nil, e
	}
	_, port, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, e
	}
	for attempt := 0; attempt < 16; attempt++ {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, err
		}
		server := &Server{ln: ln, ticket: Ticket{ln.Addr().String(), hex.EncodeToString(key[:])}}
		if port != "0" {
			return server, nil
		}
		// TCP and UDP have separate port spaces. Reserve the UDP socket before publishing the ticket.
		a := ln.Addr().(*net.TCPAddr)
		server.reserved, e = net.ListenUDP("udp", &net.UDPAddr{IP: a.IP, Zone: a.Zone, Port: a.Port})
		if e == nil {
			return server, nil
		}
		ln.Close()
	}
	return nil, e
}
func (s *Server) Ticket() Ticket { return s.ticket }
func (s *Server) Close() {
	s.ln.Close()
	if s.reserved != nil {
		s.reserved.Close()
	}
}
func (c Config) valid() bool {
	return c.Seconds >= 1 && c.Seconds <= 30 && (c.Direction == "up" || c.Direction == "down" || c.Direction == "both")
}
func round(v float64) float64 { return math.Round(v*1000) / 1000 }
func send(w io.Writer, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b) > 4096 {
		return errors.New("测速控制消息过长")
	}
	p := make([]byte, len(b)+2)
	binary.BigEndian.PutUint16(p, uint16(len(b)))
	copy(p[2:], b)
	_, e = w.Write(p)
	return e
}
func read(r io.Reader, v any) error {
	var h [2]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return e
	}
	n := int(binary.BigEndian.Uint16(h[:]))
	if n == 0 || n > 4096 {
		return errors.New("测速控制消息无效")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(r, b); e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func (s *Server) Serve(parent context.Context) (Report, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	defer s.Close()
	end := context.AfterFunc(ctx, s.Close)
	defer end()
	for {
		c, e := s.ln.Accept()
		if e != nil {
			return Report{}, e
		}
		r, claimed, e := s.session(ctx, c)
		if claimed {
			return r, e
		}
	}
}
func (s *Server) session(ctx context.Context, c net.Conn) (Report, bool, error) {
	defer c.Close()
	end := context.AfterFunc(ctx, func() { c.Close() })
	defer end()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	var h hello
	if read(c, &h) != nil || !h.Config.valid() || subtle.ConstantTimeCompare([]byte(h.Token), []byte(s.ticket.Token)) != 1 {
		_ = send(c, accept{})
		return Report{}, false, nil
	}
	s.ln.Close()
	cfg := h.Config
	c.SetDeadline(time.Now().Add(time.Duration(cfg.Seconds+6) * time.Second))
	reply := accept{OK: true}
	var u *net.UDPConn
	if cfg.UDP {
		addr := c.LocalAddr().(*net.TCPAddr)
		var e error
		u = s.reserved
		if u == nil {
			u, e = net.ListenUDP("udp", &net.UDPAddr{IP: addr.IP, Zone: addr.Zone, Port: addr.Port})
			if e != nil {
				return Report{}, true, e
			}
			defer u.Close()
		}
		reply.Port = u.LocalAddr().(*net.UDPAddr).Port
		reply.Cookie = make([]byte, 16)
		if _, e = rand.Read(reply.Cookie); e != nil {
			return Report{}, true, e
		}
	}
	if e := send(c, reply); e != nil {
		return Report{}, true, e
	}
	var mine, other local
	var e error
	if u != nil {
		stop := context.AfterFunc(ctx, func() { u.Close() })
		defer stop()
		peer, e2 := udpPeer(u, c.RemoteAddr().(*net.TCPAddr).IP, reply.Cookie)
		if e2 != nil {
			return Report{}, true, e2
		}
		if e = send(c, true); e == nil {
			ctrl := make(chan error, 1)
			go func() {
				err := read(c, &other)
				if err != nil {
					u.Close()
				}
				ctrl <- err
			}()
			mine, e = udpRun(ctx, u, peer, reply.Cookie, cfg, true)
			if e != nil {
				c.Close()
			}
			if err := <-ctrl; e == nil {
				e = err
			}
		}
	} else {
		mine, e = tcpRun(c, cfg, true)
	}
	if e != nil {
		return Report{}, true, e
	}
	if u == nil {
		if e = read(c, &other); e != nil {
			return Report{}, true, e
		}
	}
	r := combine(cfg, other, mine)
	return r, true, send(c, r)
}
func Test(ctx context.Context, cfg Config, token string) (Report, error) {
	if cfg.Direction == "" {
		cfg.Direction = "both"
	}
	if !cfg.valid() || len(token) != 32 {
		return Report{}, errors.New("请输入本次会话口令，测速时长 1–30 秒，方向 up/down/both")
	}
	d := net.Dialer{Timeout: 3 * time.Second}
	c, e := d.DialContext(ctx, "tcp", cfg.Target)
	if e != nil {
		return Report{}, e
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(time.Duration(cfg.Seconds+6) * time.Second))
	if e = send(c, hello{token, cfg}); e != nil {
		return Report{}, e
	}
	var a accept
	if e = read(c, &a); e != nil {
		return Report{}, e
	}
	if !a.OK {
		return Report{}, errors.New("会话口令无效或已使用")
	}
	var mine local
	if cfg.UDP {
		if len(a.Cookie) != 16 || a.Port != c.RemoteAddr().(*net.TCPAddr).Port {
			return Report{}, errors.New("对端 UDP 会话无效")
		}
		addr := c.LocalAddr().(*net.TCPAddr)
		u, e2 := net.ListenUDP("udp", &net.UDPAddr{IP: addr.IP, Zone: addr.Zone})
		if e2 != nil {
			return Report{}, e2
		}
		defer u.Close()
		end := context.AfterFunc(ctx, func() { u.Close() })
		defer end()
		remote := c.RemoteAddr().(*net.TCPAddr)
		peer := &net.UDPAddr{IP: remote.IP, Port: a.Port, Zone: remote.Zone}
		if _, e = u.WriteToUDP(a.Cookie, peer); e != nil {
			return Report{}, e
		}
		var ready bool
		if e = read(c, &ready); e != nil || !ready {
			return Report{}, errors.New("UDP 对端未就绪")
		}
		mine, e = udpRun(ctx, u, peer, a.Cookie, cfg, false)
	} else {
		mine, e = tcpRun(c, cfg, false)
	}
	if e != nil {
		return Report{}, e
	}
	if e = send(c, mine); e != nil {
		return Report{}, e
	}
	var r Report
	e = read(c, &r)
	return r, e
}
func combine(c Config, client, server local) Report {
	r := Report{Protocol: "TCP"}
	if c.UDP {
		r.Protocol = "UDP"
	}
	finish := func(rx Direction, sent int) *Direction {
		rx.Sent = sent
		if sent > 0 {
			rx.Loss = round(100 * float64(max(0, sent-rx.Received)) / float64(sent))
		}
		return &rx
	}
	if c.Direction != "down" {
		r.Up = finish(server.Rx, client.Sent)
	}
	if c.Direction != "up" {
		r.Down = finish(client.Rx, server.Sent)
	}
	return r
}
func sendSide(c Config, server bool) bool {
	return c.Direction == "both" || server && c.Direction == "down" || !server && c.Direction == "up"
}
func tcpRun(c net.Conn, cfg Config, server bool) (local, error) {
	// Independent send and receive halves; a zero-length frame ends only that direction.
	w := make(chan error, 1)
	go func() {
		block := make([]byte, 32770)
		binary.BigEndian.PutUint16(block, 32768)
		until := time.Now().Add(time.Duration(cfg.Seconds) * time.Second)
		if sendSide(cfg, server) {
			for time.Now().Before(until) {
				if _, e := c.Write(block); e != nil {
					w <- e
					return
				}
			}
		}
		_, e := c.Write([]byte{0, 0})
		w <- e
	}()
	var r local
	start := time.Now()
	buf := make([]byte, 65536)
	var err error
	for {
		if _, err = io.ReadFull(c, buf[:2]); err != nil {
			break
		}
		n := int(binary.BigEndian.Uint16(buf))
		if n == 0 {
			break
		}
		if _, err = io.ReadFull(c, buf[:n]); err != nil {
			break
		}
		r.Rx.Bytes += int64(n)
	}
	secs := time.Since(start).Seconds()
	r.Rx.Seconds = round(secs)
	if secs > 0 {
		r.Rx.Mbps = round(float64(r.Rx.Bytes) * 8 / secs / 1e6)
	}
	if err != nil {
		c.Close()
	}
	we := <-w
	if err == nil {
		err = we
	}
	return r, err
}
