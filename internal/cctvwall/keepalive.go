package cctvwall

import (
	"bufio"
	"fmt"
	"io"
	"netpulse/internal/cctvprov"
	"strconv"
	"strings"
	"time"
)

func heartbeat(session string) time.Duration {
	for _, part := range strings.Split(session, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && strings.EqualFold(k, "timeout") {
			if n, e := strconv.Atoi(v); e == nil && n > 0 && n <= 3600 {
				return max(time.Second, min(25*time.Second, time.Duration(n)*time.Second/2))
			}
		}
	}
	return 25 * time.Second
}
func (c *client) keepalive(uri string) error {
	c.seq++
	h, e := c.a.Header(c.cred, "OPTIONS", uri)
	if e != nil {
		return e
	}
	auth := ""
	if h != "" {
		auth = "Authorization: " + h + "\r\n"
	}
	_, e = fmt.Fprintf(c.Conn, "OPTIONS %s RTSP/1.0\r\nCSeq: %d\r\nSession: %s\r\n%s\r\n", uri, c.seq, c.sid, auth)
	return e
}

// When RTP is interleaved a control response can appear between two data frames.
func controlReply(r *bufio.Reader, ip string) error {
	first, e := r.ReadSlice('\n')
	if e != nil {
		return bad
	}
	f := strings.Fields(string(first))
	if len(f) < 2 || f[0] != "/1.0" {
		return bad
	}
	n, total := 0, 0
	for {
		line, e := r.ReadSlice('\n')
		total += len(line)
		if e != nil || total > 32768 {
			return bad
		}
		s := strings.TrimSpace(string(line))
		if s == "" {
			break
		}
		k, v, ok := strings.Cut(s, ":")
		if !ok {
			return bad
		}
		if cctvprov.LoginHeadersRejected(func(name string) string {
			if strings.EqualFold(name, k) {
				return v
			}
			return ""
		}) {
			return cctvprov.Trip(ip)
		}
		if strings.EqualFold(k, "Content-Length") {
			n, e = strconv.Atoi(strings.TrimSpace(v))
			if e != nil || n < 0 || n > 65536 {
				return bad
			}
		}
	}
	body := make([]byte, n)
	if _, e = io.ReadFull(r, body); e != nil {
		return e
	}
	status, e := strconv.Atoi(f[1])
	if e != nil {
		return bad
	}
	if status == 401 || cctvprov.LoginRejected(status, body) {
		return cctvprov.Trip(ip)
	}
	if status != 200 {
		return bad
	}
	return nil
}
