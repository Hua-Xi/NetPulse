// SPDX-License-Identifier: GPL-3.0-only
package routeload

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"time"
)

const (
	DefaultPort      = 37932
	portCount        = 4
	maxPort          = DefaultPort + 31
	prefix           = "NPRL1"
	headerSize       = len(prefix) + 1
	keySize          = 16
	udpSize          = 96
	nonceOffset      = headerSize + keySize
	maxBurst         = 1 << 20
	maxHolds         = 9000
	operationTimeout = 750 * time.Millisecond
	receiverIdle     = 30 * time.Minute
	sessionTTL       = 3 * time.Minute
)

const (
	opPair          byte = 'p'
	opHold          byte = 'h'
	opProbe         byte = 's'
	opDownload      byte = 'd'
	opPacedDownload byte = 'D'
	opUpload        byte = 'u'
	opEcho          byte = 'e'
	wireOK          byte = 'K'
	wireDenied      byte = 'X'
	wireBusy        byte = 'B'
	wireLimit       byte = 'L'
)

// ErrPeerLimit distinguishes receiver resource limits from path loss.
var ErrPeerLimit = errors.New("接收端达到保护限额")

func pairedIPv4(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback())
}

func parsePairedIPv4(raw string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil || !pairedIPv4(ip) {
		return netip.Addr{}, errors.New("请选择局域网 IPv4 地址")
	}
	return ip, nil
}

func pairedEndpoint(raw string) (netip.AddrPort, error) {
	raw = strings.TrimSpace(raw)
	if ip, err := netip.ParseAddr(raw); err == nil {
		raw = netip.AddrPortFrom(ip, DefaultPort).String()
	}
	ap, err := netip.ParseAddrPort(raw)
	if err != nil || !pairedIPv4(ap.Addr()) || ap.Port() < DefaultPort || ap.Port() > maxPort {
		return netip.AddrPort{}, errors.New("请输入接收端显示的局域网 IPv4 和端口")
	}
	return ap, nil
}

func validCode(code string) bool {
	if len(code) != 4 {
		return false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func pairingCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", err
	}
	value := n.Int64()
	var code [4]byte
	for i := len(code) - 1; i >= 0; i-- {
		code[i] = byte(value%10) + '0'
		value /= 10
	}
	return string(code[:]), nil
}

func wireReply(r io.Reader) error {
	var reply [1]byte
	if _, err := io.ReadFull(r, reply[:]); err != nil {
		return err
	}
	switch reply[0] {
	case wireOK:
		return nil
	case wireDenied:
		return errors.New("接收端拒绝配对或会话已结束，请核对校验码")
	case wireBusy:
		return errors.New("接收端正在服务另一组测试")
	case wireLimit:
		return ErrPeerLimit
	default:
		return errors.New("接收端协议不匹配")
	}
}

func sendReply(c *net.TCPConn, reply byte) error {
	_, err := c.Write([]byte{reply})
	return err
}

const (
	maxLimitMbps      = 500
	defaultSingleMbps = 50
	bytesPerMbps      = 125000
)

func validateLimit(limit int) error {
	if limit < 0 || limit > maxLimitMbps {
		return errors.New("限速须填写 0 到 500 之间的整数（Mbps）")
	}
	return nil
}

var zeroPayload [64 * 1024]byte

// Pace each sender's payload in small writes without carrying credit into another burst.
func sendPacedPayload(ctx context.Context, w io.Writer, count, bytesPerSec int) error {
	if bytesPerSec == 0 {
		return sendPayload(w, count)
	}
	quantum := max(1, min(len(zeroPayload), bytesPerSec/100))
	for count > 0 {
		chunk := min(count, quantum)
		if !sleep(ctx, time.Duration(chunk)*time.Second/time.Duration(bytesPerSec)) {
			return ctx.Err()
		}
		n, err := w.Write(zeroPayload[:chunk])
		if err != nil {
			return err
		}
		if n != chunk {
			return io.ErrShortWrite
		}
		count -= n
	}
	return nil
}

func sendPayload(w io.Writer, count int) error {
	for count > 0 {
		chunk := min(count, len(zeroPayload))
		n, err := w.Write(zeroPayload[:chunk])
		if err != nil {
			return err
		}
		if n != chunk {
			return io.ErrShortWrite
		}
		count -= n
	}
	return nil
}

// Always consume exactly the authenticated frame size, with no per-stream large allocation.
func discardPayload(r io.Reader, count int) error {
	_, err := io.CopyN(io.Discard, r, int64(count))
	return err
}

type rateBucket struct {
	last   time.Time
	tokens float64
}

func (b *rateBucket) allow(now time.Time, rate, capacity, amount int) bool {
	if b.last.IsZero() {
		b.tokens = float64(capacity)
	} else {
		b.tokens = min(float64(capacity), b.tokens+now.Sub(b.last).Seconds()*float64(rate))
	}
	b.last = now
	if b.tokens < float64(amount) {
		return false
	}
	b.tokens -= float64(amount)
	return true
}
