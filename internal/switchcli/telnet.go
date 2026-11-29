package switchcli

import (
	"bufio"
	"io"
	"net"
	"sync"
)

type telnet struct {
	net.Conn
	r  *bufio.Reader
	mu sync.Mutex
}

func (t *telnet) reply(p []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, e := t.Conn.Write(p)
	return e
}
func (t *telnet) Write(p []byte) (int, error) {
	var b []byte
	for _, c := range p {
		b = append(b, c)
		if c == 255 {
			b = append(b, c)
		}
	}
	if e := t.reply(b); e != nil {
		return 0, e
	}
	return len(p), nil
}
func (t *telnet) Read(p []byte) (int, error) {
	for n := 0; n < len(p); {
		c, e := t.r.ReadByte()
		if e != nil {
			return n, e
		}
		if c == 255 {
			cmd, e := t.r.ReadByte()
			if e != nil {
				return n, e
			}
			switch cmd {
			case 255:
			case 251, 252, 253, 254:
				opt, e := t.r.ReadByte()
				if e != nil {
					return n, e
				}
				if cmd == 251 || cmd == 253 {
					reply := byte(254)
					if cmd == 253 {
						reply = 252
					}
					if e = t.reply([]byte{255, reply, opt}); e != nil {
						return n, e
					}
				}
				continue
			case 250:
				for {
					v, e := t.r.ReadByte()
					if e != nil {
						return n, e
					}
					if v == 255 {
						v, e = t.r.ReadByte()
						if e != nil {
							return n, e
						}
						if v == 240 {
							break
						}
					}
				}
				continue
			default:
				continue
			}
		}
		p[n] = c
		n++
		if t.r.Buffered() == 0 || n == len(p) {
			return n, nil
		}
	}
	return 0, io.ErrNoProgress
}
