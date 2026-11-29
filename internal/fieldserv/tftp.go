package fieldserv

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

func tfError(code byte, msg string) []byte { return append(append([]byte{0, 5, 0, code}, msg...), 0) }
func (s *Service) serveTFTP(ctx context.Context, sock *net.UDPConn) {
	var wg sync.WaitGroup
	defer wg.Wait()
	var b [2048]byte
	for ctx.Err() == nil {
		n, src, e := sock.ReadFromUDP(b[:])
		if e != nil {
			return
		}
		if n < 4 || b[0] != 0 || b[1] != 1 {
			sock.WriteToUDP(tfError(2, "Read only"), src)
			continue
		}
		fields := bytes.Split(b[2:n], []byte{0})
		if n == len(b) || len(fields) < 3 || len(fields[len(fields)-1]) != 0 || !strings.EqualFold(string(fields[1]), "octet") {
			sock.WriteToUDP(tfError(4, "Invalid octet RRQ"), src)
			continue
		}
		name := string(fields[0])
		if _, e = parts(name); e != nil || name == "" {
			sock.WriteToUDP(tfError(2, "Access denied"), src)
			continue
		}
		select {
		case s.slots <- struct{}{}:
		default:
			sock.WriteToUDP(tfError(0, "Busy"), src)
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-s.slots }()
			s.transfer(ctx, sock.LocalAddr().(*net.UDPAddr), src, name)
		}()
	}
}
func (s *Service) transfer(ctx context.Context, local, peer *net.UDPAddr, name string) {
	u, e := net.DialUDP("udp", &net.UDPAddr{IP: local.IP, Zone: local.Zone}, peer)
	if e != nil {
		return
	}
	defer u.Close()
	stop := context.AfterFunc(ctx, func() { u.Close() })
	defer stop()
	f, e := s.root.open(name)
	if e != nil {
		u.Write(tfError(1, "Unavailable"))
		return
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || !st.Mode().IsRegular() {
		u.Write(tfError(2, "Access denied"))
		return
	}
	var p [516]byte
	p[1] = 3
	for block := uint16(1); ctx.Err() == nil; block++ {
		n, e := io.ReadFull(f, p[4:])
		if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
			return
		}
		binary.BigEndian.PutUint16(p[2:4], block)
		ok := false
		for retry := 0; retry < 4 && !ok; retry++ {
			u.SetDeadline(time.Now().Add(time.Second))
			if _, e = u.Write(p[:4+n]); e != nil {
				return
			}
			var ack [5]byte
			for {
				nr, e := u.Read(ack[:])
				if e != nil {
					break
				}
				if nr == 4 && ack[0] == 0 && ack[1] == 4 && binary.BigEndian.Uint16(ack[2:4]) == block {
					ok = true
					break
				}
				if nr >= 2 && ack[1] == 5 {
					return
				}
			}
		}
		if !ok {
			return
		}
		if n < 512 {
			s.log("Info", peer.String(), "TFTP 下载 "+name, true)
			return
		}
	}
}
