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
	"net/netip"
	"strconv"
	"time"
)

type Config struct {
	Target    string `json:"target"`
	Seconds   int    `json:"seconds"`
	RateMbps  int    `json:"rateMbps,omitempty"`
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
	OK       bool
	RateMbps int `json:"RateMbps,omitempty"`
}
type local struct {
	Sent int
	Rx   Direction
}
type Server struct {
	ln       net.Listener
	ticket   Ticket
	lifetime context.Context
	cancel   context.CancelFunc
	rateMbps int
}

func validateAddress(addr string, listen bool) error {
	host, rawPort, err := net.SplitHostPort(addr)
	ip, ipErr := netip.ParseAddr(host)
	port, portErr := strconv.ParseUint(rawPort, 10, 16)
	if err != nil || ipErr != nil || portErr != nil || !listen && port == 0 ||
		!(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
		return errors.New("请输入局域网 IP 和端口，自动监听端口可填 0")
	}
	return nil
}

func Listen(addr string) (*Server, error) { return ListenLimited(addr, 100) }

func ListenLimited(addr string, rateMbps int) (*Server, error) {
	if rateMbps < 1 || rateMbps > 500 {
		return nil, errors.New("监听限速应为 1–500 Mbps")
	}
	if err := validateAddress(addr, true); err != nil {
		return nil, err
	}
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	lifetime, cancel := context.WithCancel(context.Background())
	return &Server{ln: ln, ticket: Ticket{ln.Addr().String(), hex.EncodeToString(key[:])}, lifetime: lifetime, cancel: cancel, rateMbps: rateMbps}, nil
}
func (s *Server) Ticket() Ticket { return s.ticket }
func (s *Server) Close()         { s.cancel(); _ = s.ln.Close() }
func (c Config) valid() bool {
	return !c.UDP && c.Seconds >= 1 && c.Seconds <= 30 && c.RateMbps >= 0 && c.RateMbps <= 500 &&
		(c.Direction == "up" || c.Direction == "down" || c.Direction == "both")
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
	stopExternalClose := context.AfterFunc(s.lifetime, cancel)
	defer stopExternalClose()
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
	if cfg.RateMbps == 0 || cfg.RateMbps > s.rateMbps {
		cfg.RateMbps = s.rateMbps
	}
	c.SetDeadline(time.Now().Add(time.Duration(cfg.Seconds+6) * time.Second))
	reply := accept{OK: true, RateMbps: cfg.RateMbps}
	if e := send(c, reply); e != nil {
		return Report{}, true, e
	}
	mine, err := tcpRun(ctx, c, cfg, true)
	if err != nil {
		return Report{}, true, err
	}
	var other local
	if err := read(c, &other); err != nil {
		return Report{}, true, err
	}
	r := combine(cfg, other, mine)
	return r, true, send(c, r)
}
func Test(ctx context.Context, cfg Config, token string) (Report, error) {
	if cfg.Direction == "" {
		cfg.Direction = "both"
	}
	if err := validateAddress(cfg.Target, false); err != nil {
		return Report{}, err
	}
	if !cfg.valid() || len(token) != 32 {
		return Report{}, errors.New("请核对会话口令、TCP 方向、1–30 秒时长和 1–500 Mbps 限速")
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
	if a.RateMbps > 0 && a.RateMbps <= 500 {
		if cfg.RateMbps == 0 {
			cfg.RateMbps = 100
		}
		cfg.RateMbps = min(cfg.RateMbps, a.RateMbps)
	}
	mine, e := tcpRun(ctx, c, cfg, false)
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
	if c.Direction != "down" {
		r.Up = &server.Rx
	}
	if c.Direction != "up" {
		r.Down = &client.Rx
	}
	return r
}
func sendSide(c Config, server bool) bool {
	return c.Direction == "both" || server && c.Direction == "down" || !server && c.Direction == "up"
}
func tcpRun(ctx context.Context, c net.Conn, cfg Config, server bool) (local, error) {
	// Independent send and receive halves; a zero-length frame ends only that direction.
	rate := cfg.RateMbps
	if rate == 0 {
		rate = 100
	}
	rate *= 125000
	if tcp, ok := c.(*net.TCPConn); ok {
		// Keep unaccounted kernel buffering small at low configured rates.
		_ = tcp.SetReadBuffer(max(32<<10, min(rate/10, 1<<20)))
	}
	w := make(chan error, 1)
	go func() {
		blockSize := min(32768, rate/50)
		block := make([]byte, blockSize+2)
		binary.BigEndian.PutUint16(block, uint16(blockSize))
		start := time.Now()
		var sent int64
		until := time.Now().Add(time.Duration(cfg.Seconds) * time.Second)
		if sendSide(cfg, server) {
			for time.Now().Before(until) {
				if e := waitBudget(ctx, start, sent, rate); e != nil {
					w <- e
					return
				}
				if !time.Now().Before(until) {
					break
				}
				if _, e := c.Write(block); e != nil {
					w <- e
					return
				}
				sent += int64(blockSize)
			}
		}
		_, e := c.Write([]byte{0, 0})
		w <- e
	}()
	var r local
	start := time.Now()
	duration := time.Duration(cfg.Seconds) * time.Second
	capacity := int64(rate) * int64(cfg.Seconds)
	var tail int64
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
		// A desktop sender may already have queued frames when the measurement
		// window ends. Drain its bounded tail to reach the protocol terminator
		// without adding out-of-window traffic to the measured payload.
		count := int64(0)
		if time.Since(start) < duration {
			count = min(int64(n), capacity-r.Rx.Bytes)
		}
		tail += int64(n) - count
		if tail > 16<<20 {
			err = errors.New("测速对端在限时后仍持续发送数据")
			break
		}
		r.Rx.Bytes += count
		if count > 0 {
			if err = waitBudget(ctx, start, r.Rx.Bytes, rate); err != nil {
				break
			}
		}
	}
	secs := min(time.Since(start), duration).Seconds()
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

// Rate is per direction. Bound read-side throughput as well when an older
// desktop peer does not know the optional rateMbps control field.
func waitBudget(ctx context.Context, start time.Time, bytes int64, rate int) error {
	delay := time.Until(start.Add(time.Duration(float64(bytes) / float64(rate) * float64(time.Second))))
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
