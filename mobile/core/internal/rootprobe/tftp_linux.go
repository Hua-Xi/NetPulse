//go:build linux

package rootprobe

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

const maxTFTP = 16 << 20

type tftpResult struct {
	Peer  string `json:"peer"`
	Name  string `json:"name"`
	Bytes int    `json:"bytes"`
	Data  []byte `json:"data,omitempty"`
}

func serveTFTP(parent context.Context, nic string, source netip.Addr, q Request) (tftpResult, error) {
	var result tftpResult
	peer, err := netip.ParseAddr(q.Target)
	if err != nil || !peer.Is4() || !peer.IsGlobalUnicast() || peer == source {
		return result, errors.New("请输入交换机的现场 IPv4 地址")
	}
	if q.Name == "" || q.Name == "." || q.Name == ".." || len(q.Name) > 128 || strings.ContainsAny(q.Name, "/\\\x00\r\n") {
		return result, errors.New("请输入简单的 TFTP 文件名")
	}
	if q.Seconds < 5 || q.Seconds > 175 || len(q.Data) > maxTFTP {
		return result, errors.New("TFTP 等待时间应为 5–175 秒，文件不超过 16 MiB")
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(q.Seconds)*time.Second)
	defer cancel()
	cfg := net.ListenConfig{Control: bindNIC(nic, false)}
	listener, err := cfg.ListenPacket(ctx, "udp4", net.JoinHostPort(source.String(), "69"))
	if err != nil {
		return result, err
	}
	defer listener.Close()
	closeOnEnd := context.AfterFunc(ctx, func() { listener.Close() })
	defer closeOnEnd()
	want := uint16(1)
	if q.Data == nil {
		want = 2
	}
	var request [2048]byte
	for {
		n, from, err := listener.ReadFrom(request[:])
		if err != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			return result, err
		}
		addr := from.(*net.UDPAddr).AddrPort()
		if addr.Addr().Unmap() != peer || n < 4 {
			continue
		}
		parts := bytes.Split(request[2:n], []byte{0})
		if be.Uint16(request[:]) != want || len(parts) < 3 || string(parts[0]) != q.Name || !strings.EqualFold(string(parts[1]), "octet") {
			_, _ = listener.WriteTo(append([]byte{0, 5, 0, 1}, []byte("Unexpected file or mode\x00")...), from)
			continue
		}
		dialer := net.Dialer{LocalAddr: &net.UDPAddr{IP: source.AsSlice()}, Control: bindNIC(nic, false)}
		conn, err := dialer.DialContext(ctx, "udp4", net.JoinHostPort(peer.String(), strconv.Itoa(int(addr.Port()))))
		if err != nil {
			return result, err
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { conn.Close() })
		defer stop()
		result.Peer, result.Name = peer.String(), q.Name
		if want == 1 {
			result.Bytes, err = tftpDownload(ctx, conn, q.Data)
		} else {
			result.Data, err = tftpUpload(ctx, conn)
			result.Bytes = len(result.Data)
		}
		return result, err
	}
}

func tftpExchange(ctx context.Context, conn net.Conn, out []byte, op, block uint16, buf []byte) (int, error) {
	for range 4 {
		deadline := time.Now().Add(time.Second)
		if err := conn.SetDeadline(deadline); err != nil {
			return 0, err
		}
		if _, err := conn.Write(out); err != nil {
			return 0, err
		}
		for {
			n, err := conn.Read(buf)
			if err != nil {
				if ctx.Err() != nil {
					return 0, ctx.Err()
				}
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					break
				}
				return 0, err
			}
			if n < 4 {
				continue
			}
			switch be.Uint16(buf) {
			case 5:
				return 0, errors.New("对端返回 TFTP 错误 " + strconv.Itoa(int(be.Uint16(buf[2:]))))
			case op:
				if be.Uint16(buf[2:]) == block {
					return n, nil
				}
			}
		}
	}
	return 0, errors.New("对端未确认 TFTP 数据块，请核对传输状态后重试")
}

func tftpDownload(ctx context.Context, conn net.Conn, data []byte) (int, error) {
	packet := make([]byte, 4, 516)
	be.PutUint16(packet, 3)
	var ack [517]byte
	sent := 0
	for block := uint16(1); ; block++ {
		n := min(len(data)-sent, 512)
		be.PutUint16(packet[2:], block)
		if _, err := tftpExchange(ctx, conn, append(packet, data[sent:sent+n]...), 4, block, ack[:]); err != nil {
			return sent, err
		}
		sent += n
		if n < 512 {
			return sent, nil
		}
	}
}

func tftpUpload(ctx context.Context, conn net.Conn) ([]byte, error) {
	ack := []byte{0, 4, 0, 0}
	buf := make([]byte, 517)
	data := []byte{}
	for block := uint16(1); ; block++ {
		n, err := tftpExchange(ctx, conn, ack, 3, block, buf)
		if err != nil {
			return nil, err
		}
		if n > 516 || len(data)+n-4 > maxTFTP {
			_, _ = conn.Write(append([]byte{0, 5, 0, 3}, []byte("File too large\x00")...))
			return nil, errors.New("TFTP 文件超过 16 MiB 或数据块无效")
		}
		data = append(data, buf[4:n]...)
		be.PutUint16(ack[2:], block)
		if n < 516 {
			if _, err := conn.Write(ack); err != nil {
				return nil, err
			}
			// A final ACK can be lost. Briefly answer retries of the final block.
			_ = conn.SetReadDeadline(time.Now().Add(1200 * time.Millisecond))
			for {
				count, err := conn.Read(buf)
				if err != nil {
					break
				}
				if count == n && be.Uint16(buf) == 3 && be.Uint16(buf[2:]) == block {
					_, _ = conn.Write(ack)
				}
			}
			return data, nil
		}
	}
}
