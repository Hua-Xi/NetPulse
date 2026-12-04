package network

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
	"net"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"os"
	"os/exec"

	"strconv"
	"strings"
	"syscall"
	"time"
)

type ProbeResult struct {
	Online      bool    `json:"online"`
	Unavailable bool    `json:"unavailable,omitempty"`
	Method      string  `json:"method"`
	MS          float64 `json:"ms"`
	Detail      string  `json:"detail"`
}

func elapsed(start time.Time) float64 { return float64(time.Since(start).Microseconds()) / 1000 }
func echoSized(ctx context.Context, ip net.IP, payload int) error {
	return echoFrom(ctx, ip, "", payload)
}

// echoFrom can pin the socket to a specific local address on a multi-homed handset.
func echoFrom(ctx context.Context, ip net.IP, source string, payload int) error {
	transport, bind, protocol := "udp4", "0.0.0.0", 1
	var request, response icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply
	if ip.To4() == nil {
		transport, bind, protocol = "udp6", "::", 58
		request, response = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply
	}
	if source != "" {
		bind = source
	}
	c, e := icmp.ListenPacket(transport, bind)
	if e != nil {
		return e
	}
	defer c.Close()
	if payload == 0 {
		payload = 12
	}
	cookie := make([]byte, payload)
	var transaction [2]byte
	if _, e = rand.Read(transaction[:]); e != nil {
		return e
	}
	if _, e = rand.Read(cookie[:]); e != nil {
		return e
	}
	seq := int(binary.BigEndian.Uint16(transaction[:]))
	body := icmp.Message{Type: request, Body: &icmp.Echo{ID: 1, Seq: seq, Data: cookie[:]}}
	raw, e := body.Marshal(nil)
	if e != nil {
		return e
	}
	end, _ := ctx.Deadline()
	if e = c.SetDeadline(end); e != nil {
		return e
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if _, e = c.WriteTo(raw, &net.UDPAddr{IP: ip}); e != nil {
		return e
	}
	buf := make([]byte, max(1500, payload+128))
	for {
		size, from, e := c.ReadFrom(buf[:])
		if e != nil {
			return e
		}
		peer, ok := from.(*net.UDPAddr)
		if !ok || !peer.IP.Equal(ip) {
			continue
		}
		msg, e := icmp.ParseMessage(protocol, buf[:size])
		if e != nil || msg.Type != response {
			continue
		}
		v, ok := msg.Body.(*icmp.Echo)
		if ok && v.Seq == seq && bytes.Equal(v.Data, cookie[:]) {
			return nil
		}
	}
}

var systemPingAvailable = func() bool { info, e := os.Stat("/system/bin/ping"); return e == nil && !info.IsDir() }()

type probeTiming struct {
	icmp, systemPing, tcp time.Duration
	ports                 []int
}

var quickProbeTiming = probeTiming{280 * time.Millisecond, 360 * time.Millisecond, 240 * time.Millisecond, []int{80, 443, 554}}
var reviewProbeTiming = probeTiming{650 * time.Millisecond, 750 * time.Millisecond, 550 * time.Millisecond, []int{80, 443, 554, 8000, 22, 23}}

func probeIP(ctx context.Context, ip net.IP, port int) ProbeResult {
	return probeAddr(ctx, net.IPAddr{IP: ip}, port)
}

func probeAddr(ctx context.Context, addr net.IPAddr, port int) ProbeResult {
	return probeAddrWithTiming(ctx, addr, port, quickProbeTiming)
}

func probeAddrWithTiming(ctx context.Context, addr net.IPAddr, port int, timing probeTiming) ProbeResult {
	return probeFrom(ctx, addr, port, timing, "")
}

func probeFrom(ctx context.Context, addr net.IPAddr, port int, timing probeTiming, source string) ProbeResult {
	ip := addr.IP
	if ctx.Err() == nil && port == 0 && ip.To4() != nil {
		sub, done := context.WithTimeout(ctx, timing.icmp)
		t := time.Now()
		e := echoFrom(sub, ip, source, 0)
		done()
		if e == nil {
			return ProbeResult{Online: true, Method: "ICMP", MS: elapsed(t), Detail: "收到 ICMP 回应"}
		}
		// Android's stock ping can retain kernel ping privileges even where our socket is denied.
		if (errors.Is(e, syscall.EACCES) || errors.Is(e, syscall.EPERM) || errors.Is(e, syscall.EPROTONOSUPPORT)) && systemPingAvailable {
			sub, done = context.WithTimeout(ctx, timing.systemPing)
			t = time.Now()
			args := []string{"-n", "-c", "1", "-W", "1"}
			if source != "" {
				args = append(args, "-I", source)
			}
			e = exec.CommandContext(sub, "/system/bin/ping", append(args, ip.String())...).Run()
			done()
			if e == nil {
				return ProbeResult{Online: true, Method: "系统 Ping", MS: elapsed(t), Detail: "收到系统 Ping 回应"}
			}
		}
	}
	ports := timing.ports
	if port != 0 {
		ports = []int{port}
	}
	measuredTimeout := false
	for _, p := range ports {
		if ctx.Err() != nil {
			break
		}
		t := time.Now()
		d := net.Dialer{Timeout: timing.tcp}
		if source != "" {
			d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
		}
		conn, e := d.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), strconv.Itoa(p)))
		method := fmt.Sprintf("TCP/%d", p)
		if e == nil {
			conn.Close()
			return ProbeResult{Online: true, Method: method, MS: elapsed(t), Detail: "端口已连接"}
		}
		var ne net.Error
		if errors.As(e, &ne) && ne.Timeout() {
			measuredTimeout = true
		}
		if connectionRefused(e) {
			return ProbeResult{Online: true, Method: method, MS: elapsed(t), Detail: "主机回应，端口拒绝连接"}
		}
	}
	if !measuredTimeout || ctx.Err() != nil {
		return ProbeResult{Unavailable: true, Method: "TCP", Detail: "当前网络权限、路由或时间限制使探测无法完成"}
	}
	return ProbeResult{Method: "TCP", Detail: "本次探测未收到回应，设备也可能过滤探针"}
}

// ProbeIPv4OnLink checks exactly one address using only the supplied IPv4 source.
func ProbeIPv4OnLink(ctx context.Context, ip netip.Addr, link Interface, port int) ProbeResult {
	return probeFrom(ctx, net.IPAddr{IP: ip.AsSlice()}, port, reviewProbeTiming, link.IP)
}

func (n *Network) Probe(ctx context.Context, host string, port int) (ProbeResult, error) {
	host = strings.TrimSpace(networkinput.Normalize(host))
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " /@?#") || port < 0 || port > 65535 {
		return ProbeResult{}, errors.New("请输入有效主机与端口")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, e := n.lookup(ctx, host, "")
	if e != nil {
		return ProbeResult{}, e
	}
	if len(ips) == 0 {
		return ProbeResult{}, errors.New("域名没有地址")
	}
	addr := ips[0]
	for _, a := range ips {
		if a.IP.To4() != nil {
			addr = a
			break
		}
	}
	return probeAddr(ctx, addr, port), nil
}
