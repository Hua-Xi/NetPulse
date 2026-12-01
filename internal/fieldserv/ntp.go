package fieldserv

import (
	"context"
	"encoding/binary"
	"net"
	"time"
)

func ntpTimestamp(b []byte, t time.Time) {
	binary.BigEndian.PutUint32(b, uint32(t.Unix()+2208988800))
	binary.BigEndian.PutUint32(b[4:], uint32((uint64(t.Nanosecond())<<32)/1e9))
}

// Basic unicast SNTP (RFC 4330). Advertise this machine's local clock at
// low priority. The operator must check its clock before serving cameras.
func ntpReply(req []byte, reference, received, transmit time.Time) ([48]byte, bool) {
	var out [48]byte
	if len(req) != 48 {
		return out, false
	}
	version := req[0] >> 3 & 7
	if req[0]&7 != 3 || (version != 3 && version != 4) {
		return out, false
	}
	out[0] = version<<3 | 4
	out[1] = 15
	out[2] = req[2]
	out[3] = 246 // local clock precision 2^-10 seconds
	binary.BigEndian.PutUint32(out[8:], 1<<16)
	copy(out[12:16], []byte{127, 127, 1, 0}) // conventional local reference-clock address
	ntpTimestamp(out[16:], reference)
	copy(out[24:32], req[40:48])
	ntpTimestamp(out[32:], received)
	ntpTimestamp(out[40:], transmit)
	return out, true
}
func (s *Service) serveNTP(ctx context.Context, sock *net.UDPConn) {
	reference := time.Now()
	var buf [49]byte
	for ctx.Err() == nil {
		n, addr, err := sock.ReadFromUDP(buf[:])
		if err != nil {
			return
		}
		received := time.Now()
		reply, ok := ntpReply(buf[:n], reference, received, time.Now())
		if !ok {
			continue
		}
		if _, err := sock.WriteToUDP(reply[:], addr); err == nil {
			s.log("Info", addr.String(), "已回复本机时间", false)
		}
	}
}
