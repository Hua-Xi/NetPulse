package switchcli

import (
	"bytes"
	"io"
	"net"
	"time"
)

const (
	iac    = 255
	will   = 251
	wont   = 252
	do     = 253
	dont   = 254
	sub    = 250
	endSub = 240
)

type telnetWriter struct {
	conn net.Conn
}

func (t *telnetWriter) Write(p []byte) (int, error) {
	// An interactive terminal sends CR-NUL for a literal carriage return (RFC 854).
	escaped := bytes.ReplaceAll(p, []byte{iac}, []byte{iac, iac})
	escaped = bytes.ReplaceAll(escaped, []byte{'\r'}, []byte{'\r', 0})
	if _, e := t.conn.Write(escaped); e != nil {
		return 0, e
	}
	return len(p), nil
}
func readTelnet(conn net.Conn, s *session) {
	buf := make([]byte, 4096)
	var state, verb byte
	for {
		n, err := conn.Read(buf)
		out := make([]byte, 0, n)
		var replies []byte
		for _, b := range buf[:n] {
			switch state {
			case 0:
				if b == iac {
					state = 1
				} else if b != 0 {
					out = append(out, b)
				}
			case 1:
				switch b {
				case iac:
					out = append(out, b)
					state = 0
				case will, wont, do, dont:
					verb = b
					state = 2
				case sub:
					state = 3
				default:
					state = 0
				}
			case 2:
				if verb == will {
					accept := byte(dont)
					if b == 1 || b == 3 {
						accept = do
					}
					replies = append(replies, iac, accept, b)
				} else if verb == do {
					accept := byte(wont)
					if b == 3 {
						accept = will
					}
					replies = append(replies, iac, accept, b)
				}
				state = 0
			case 3:
				if b == iac {
					state = 4
				}
			case 4:
				if b == endSub {
					state = 0
				} else {
					state = 3
				}
			}
		}
		if len(out) > 0 {
			s.Write(out)
		}
		if len(replies) > 0 {
			s.writeMu.Lock()
			conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_, e := conn.Write(replies)
			conn.SetWriteDeadline(time.Time{})
			s.writeMu.Unlock()
			if e != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

var _ io.Writer = (*telnetWriter)(nil)
