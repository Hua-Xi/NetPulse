package toolbox

import (
	"context"
	"encoding/binary"
	"errors"
	"netpulse.mobile/internal/networkinput"

	"net"
	"net/netip"
	"netpulse.mobile/internal/discovery"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"netpulse.mobile/internal/network"
)

func LAN(links network.Links, name, source string) (netip.Prefix, error) {
	for _, a := range links.Interfaces {
		if a.Name != name || a.IP != source {
			continue
		}
		ip, err := netip.ParseAddr(a.IP)
		if err != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLinkLocalUnicast()) || a.Transport == "cellular" || a.Transport == "vpn" || a.Prefix < 1 || a.Prefix > 32 {
			break
		}
		return netip.PrefixFrom(ip, a.Prefix), nil
	}
	return netip.Prefix{}, errors.New("请先选择已连接的局域网 IPv4 网卡")
}

func broadcast(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As4()
	binary.BigEndian.PutUint32(b[:], binary.BigEndian.Uint32(b[:])|(^uint32(0)>>p.Bits()))
	return netip.AddrFrom4(b)
}

func peer(p netip.Prefix, target string) (netip.Addr, error) {
	ip, err := netip.ParseAddr(networkinput.Normalize(target))
	if err != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLinkLocalUnicast()) || !p.Contains(ip) || ip == p.Addr() || (p.Bits() < 31 && (ip == p.Masked().Addr() || ip == broadcast(p))) {
		return netip.Addr{}, errors.New("请输入所选网卡同一网段内的一台设备 IPv4 地址")
	}
	return ip, nil
}

func Wake(ctx context.Context, p netip.Prefix, mac string) error {
	b, err := Magic(mac)
	if err != nil {
		return err
	}
	if p.Bits() > 30 {
		return errors.New("当前网段没有可用的定向广播地址")
	}
	addr := &net.UDPAddr{IP: net.IP(p.Addr().AsSlice())}
	cn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return errors.New("无法使用所选网卡发送唤醒包")
	}
	defer cn.Close()
	if err = ctx.Err(); err != nil {
		return err
	}
	_ = cn.SetWriteDeadline(time.Now().Add(time.Second))
	_, err = cn.WriteToUDP(b, &net.UDPAddr{IP: net.IP(broadcast(p).AsSlice()), Port: 9})
	if err != nil {
		return errors.New("发送失败，请检查局域网是否允许定向广播")
	}
	return nil
}

type PortResult struct {
	Service  string `json:"service"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	State    string `json:"state"`
}

func Ports(ctx context.Context, p netip.Prefix, target string) ([]PortResult, error) {
	ip, err := peer(p, target)
	if err != nil {
		return nil, err
	}
	dial := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IP(p.Addr().AsSlice())}, Timeout: 600 * time.Millisecond}
	out := []PortResult{}
	for _, svc := range []struct {
		port int
		name string
	}{{22, "SSH"}, {23, "Telnet"}, {80, "HTTP"}, {443, "HTTPS"}, {554, "RTSP"}, {8000, "摄像机服务"}, {445, "SMB 文件共享"}, {3389, "远程桌面"}} {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		c, e := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(svc.port)))
		state := "未确认，可能超时或受过滤"
		if e == nil {
			c.Close()
			state = "可连接"
		} else if errors.Is(e, syscall.ECONNREFUSED) {
			state = "拒绝连接"
		}
		out = append(out, PortResult{svc.name, "TCP", svc.port, state})
	}
	out = append(out, PortResult{"SNMP", "UDP", 161, snmpPort(ctx, p.Addr(), ip)})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	state := "未收到发现回执，可在监控施工台使用多播发现"
	if discovery.DirectedONVIF(ctx, p.Addr(), ip) {
		state = "已收到发现回执"
	}
	return append(out, PortResult{"ONVIF 设备发现", "UDP", 3702, state}), ctx.Err()
}

type Lamp struct {
	startedAt   int64
	target      string
	mu          sync.Mutex
	closed      bool
	morseCancel context.CancelFunc
}

func (s *Lamp) Activity() (string, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.morseCancel == nil {
		return "", 0
	}
	return s.target, s.startedAt
}
func (s *Lamp) Running() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.morseCancel != nil }
func (s *Lamp) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.morseCancel != nil {
		s.morseCancel()
	}
}
func (s *Lamp) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.morseCancel != nil {
		s.morseCancel()
	}
}

func (s *Lamp) Morse(ctx context.Context, p netip.Prefix, target string, seconds int) (int, error) {
	ip, err := peer(p, target)
	if err != nil {
		return 0, err
	}
	if seconds < 1 || seconds > 15 {
		return 0, errors.New("指示时间可设为 1–15 秒")
	}
	s.mu.Lock()
	if s.closed || s.morseCancel != nil {
		s.mu.Unlock()
		return 0, errors.New("已有寻灯任务或服务已关闭")
	}
	run, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	s.morseCancel = cancel
	s.target = target
	s.startedAt = time.Now().UnixMilli()
	s.mu.Unlock()
	defer func() { cancel(); s.mu.Lock(); s.morseCancel = nil; s.mu.Unlock() }()
	socket, err := icmp.ListenPacket("udp4", p.Addr().String())
	if err != nil {
		return 0, errors.New("系统未开放免 Root 的 ICMP 指示功能")
	}
	defer socket.Close()
	if err = socket.IPv4PacketConn().SetTTL(1); err != nil {
		return 0, errors.New("无法设置单跳指示")
	}
	return pulses(run, func(seq int) error {
		raw, err := (&icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: 1, Seq: seq, Data: []byte("NetPulse")}}).Marshal(nil)
		if err != nil {
			return err
		}
		_ = socket.SetWriteDeadline(time.Now().Add(150 * time.Millisecond))
		_, err = socket.WriteTo(raw, &net.UDPAddr{IP: net.IP(ip.AsSlice())})
		if err != nil {
			return errors.New("发送指示失败，请检查设备网络")
		}
		return nil
	})
}

func pulses(ctx context.Context, send func(int) error) (int, error) {
	start := time.Now()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	sent := 0
	for {
		select {
		case <-ctx.Done():
			return sent, nil
		case now := <-tick.C:
			t := now.Sub(start) % (4 * time.Second)
			if ctx.Err() == nil && (t < 1250*time.Millisecond || (t >= 2*time.Second && t < 2500*time.Millisecond)) {
				if err := send(sent + 1); err != nil {
					return sent, err
				}
				sent++
			}
		}
	}
}
