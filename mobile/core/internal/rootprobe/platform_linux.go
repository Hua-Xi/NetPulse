//go:build linux

package rootprobe

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"netpulse.mobile/internal/packetdiag"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func platformProbe(ctx context.Context, q Request) (any, error) {
	if q.Action == "mtr" {
		return trace(ctx, q)
	}
	nic, err := net.InterfaceByName(q.Adapter)
	if err != nil || nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
		return nil, errors.New("请选择已连接的现场网卡")
	}
	source, err := linkSource(nic, q.Source)
	if err != nil {
		return nil, err
	}
	if q.Action == "tftp" {
		peer, err := netip.ParseAddr(q.Target)
		if err != nil || !source.Contains(peer) {
			return nil, errors.New("TFTP 目标须在所选网段内")
		}
		return serveTFTP(ctx, nic.Name, source.Addr(), q)
	}
	if len(nic.HardwareAddr) != 6 {
		return nil, errors.New("所选网卡没有以太网 MAC")
	}
	if q.Continuous && (q.Action != "radar" || !q.Capture) {
		return nil, errors.New("持续运行只适用于插线静听")
	}
	if q.Seconds < 1 || q.Seconds > 25 {
		return nil, errors.New("采集时间应为 1–25 秒")
	}
	if q.Action == "dhcp" {
		report, err := probeOnInterface(ctx, nic, source, q.Seconds)
		if err != nil || report.State == "complete" {
			return report, err
		}
		return observeLink(ctx, nic, source, q)
	}
	return observeLink(ctx, nic, source, q)
}

func linkSource(nic *net.Interface, source string) (netip.Prefix, error) {
	addr, err := netip.ParseAddr(source)
	if err != nil || !addr.Is4() || !addr.IsGlobalUnicast() {
		return netip.Prefix{}, errors.New("请选择网卡的现场 IPv4 地址")
	}
	addrs, err := nic.Addrs()
	if err != nil {
		return netip.Prefix{}, err
	}
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err == nil && p.Addr() == addr {
			return p, nil
		}
	}
	return netip.Prefix{}, errors.New("IPv4 不属于所选网卡，请刷新网络")
}

func bindNIC(name string, broadcast bool) func(string, string, syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		var optionErr error
		err := c.Control(func(fd uintptr) {
			optionErr = unix.SetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE, name)
			if optionErr == nil && broadcast {
				optionErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BROADCAST, 1)
			}
		})
		if err != nil {
			return err
		}
		return optionErr
	}
}

func probeOnInterface(ctx context.Context, nic *net.Interface, scope netip.Prefix, seconds int) (Report, error) {
	ip := scope.Masked().Addr().As4()
	for i := 0; i < 4; i++ {
		for bit := max(0, scope.Bits()-i*8); bit < 8; bit++ {
			ip[i] |= 1 << (7 - bit)
		}
	}
	cfg := net.ListenConfig{Control: bindNIC(nic.Name, true)}
	packet, err := cfg.ListenPacket(ctx, "udp4", "0.0.0.0:68")
	if err != nil {
		return Report{State: "unavailable", Detail: "UDP 68 无法绑定"}, nil
	}
	defer packet.Close()
	return probeOffers(ctx, packet.(*net.UDPConn), &net.UDPAddr{IP: ip[:], Port: 67}, nic.HardwareAddr, time.Duration(seconds)*time.Second)
}

func netOrder(v uint16) uint16 {
	var bytes [2]byte
	be.PutUint16(bytes[:], v)
	return binary.NativeEndian.Uint16(bytes[:])
}

type layerResult struct {
	Routing  []packetdiag.RoutingHint `json:"routing,omitempty"`
	Findings []string                 `json:"findings,omitempty"`
	Report
	Data    []byte `json:"data,omitempty"`
	Clipped bool   `json:"clipped,omitempty"`
}

func observeLink(parent context.Context, nic *net.Interface, source netip.Prefix, q Request) (layerResult, error) {
	var result layerResult
	protocol := netOrder(unix.ETH_P_ALL)
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, int(protocol))
	if err != nil {
		return result, err
	}
	defer unix.Close(fd)
	sa := &unix.SockaddrLinklayer{Protocol: protocol, Ifindex: nic.Index}
	if err := unix.Bind(fd, sa); err != nil {
		return result, err
	}

	start := time.Now()
	var ctx context.Context
	var cancel context.CancelFunc
	if q.Continuous {
		ctx, cancel = context.WithCancel(parent)
	} else {
		ctx, cancel = context.WithTimeout(parent, time.Duration(q.Seconds)*time.Second)
	}
	defer cancel()
	var xid uint32
	if q.Action == "dhcp" {
		var n [4]byte
		if _, err := rand.Read(n[:]); err != nil {
			return result, err
		}
		xid = be.Uint32(n[:]) | 1
		if err := sendFrame(fd, nic.Index, unix.ETH_P_IP, discoverFrame(nic.HardwareAddr, xid)); err != nil {
			return result, err
		}
	}
	a := newAnalyzer(nic.HardwareAddr, xid)
	var health *packetdiag.Analyzer
	if q.Action == "radar" && q.HealthOnly {
		health = packetdiag.New([]netip.Prefix{source.Masked()}, nil)
	}
	cap := newCapture()
	if q.Capture {
		if q.emitPacket == nil {
			return result, errors.New("缺少受保护的抓包通道")
		}
		if err := q.emitPacket(cap.data); err != nil {
			return result, err
		}
	}
	var addr netip.Addr
	scope := source.Masked()
	if q.Action == "l2scan" {
		scope = netip.PrefixFrom(source.Addr(), max(source.Bits(), 24)).Masked()
		if scope.Bits() > 30 {
			return result, errors.New("当前子网没有可扫的主机范围")
		}
		addr = scope.Addr().Next()
	}
	poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	frame := make([]byte, 65535)
	nextSend := start
	for ctx.Err() == nil {
		now := time.Now()
		if addr.IsValid() && !now.Before(nextSend) {
			if !scope.Contains(addr.Next()) {
				addr = netip.Addr{}
			} else {
				if addr != source.Addr() {
					if err := sendFrame(fd, nic.Index, unix.ETH_P_ARP, arpWhoHas(nic.HardwareAddr, source.Addr(), addr)); err != nil {
						return result, err
					}
				}
				addr = addr.Next()
			}
			nextSend = now.Add(5 * time.Millisecond)
		}
		n, err := unix.Poll(poll, 5)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return result, err
		}
		if n == 0 {
			continue
		}
		if poll[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
			return result, errors.New("采集网卡已断开")
		}
		size, peer, err := unix.Recvfrom(fd, frame, unix.MSG_TRUNC)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil {
			return result, err
		}
		link, isLink := peer.(*unix.SockaddrLinklayer)
		outgoing := isLink && link.Pkttype == unix.PACKET_OUTGOING
		if outgoing && !q.Capture {
			continue
		}
		part := frame[:min(size, len(frame))]
		now = time.Now()
		if !outgoing {
			a.observe(part, now)
			if health != nil {
				health.Observe(part, now)
			}
		}
		if q.Capture {
			previous := len(cap.data)
			cap.packet(part, size, now)
			if len(cap.data) > previous {
				if err := q.emitPacket(cap.data[previous:]); err != nil {
					return result, err
				}
			}
			if cap.full {
				break
			}
		}
	}
	if err := parent.Err(); err != nil {
		return result, err
	}
	result.Report = a.finish(time.Since(start))
	if health != nil {
		report := health.Report(time.Now())
		result.Routing = report.Routing
		for _, f := range report.Findings {
			if f.Kind == "arp-conflict" || f.Kind == "dhcp-multiple" {
				result.Findings = append(result.Findings, f.Title+" "+f.Target)
			}
		}
	}
	if q.Action == "dhcp" {
		result.Detail = "UDP 68 无法独占，已通过所选网卡原始帧采集匹配的 DHCP Offer。"
	}
	if q.Capture {
		result.Clipped = cap.full
	}
	return result, nil
}

func sendFrame(fd, index, protocol int, frame []byte) error {
	to := unix.SockaddrLinklayer{Protocol: netOrder(uint16(protocol)), Ifindex: index, Halen: 6}
	copy(to.Addr[:], broadcastMAC)
	return unix.Sendto(fd, frame, 0, &to)
}

func arpWhoHas(mac net.HardwareAddr, source, target netip.Addr) []byte {
	frame := make([]byte, 42)
	copy(frame, broadcastMAC)
	copy(frame[6:], mac)
	be.PutUint16(frame[12:], unix.ETH_P_ARP)
	p := frame[14:]
	copy(p, []byte{0, 1, 8, 0, 6, 4, 0, 1})
	copy(p[8:], mac)
	copy(p[14:], source.AsSlice())
	copy(p[24:], target.AsSlice())
	return frame
}
