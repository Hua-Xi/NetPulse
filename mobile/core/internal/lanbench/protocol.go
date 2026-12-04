// SPDX-License-Identifier: GPL-3.0-only
// Package lanbench measures throughput between consenting NetPulse peers on a LAN.
package lanbench

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultPort  = 37931
	protocol     = "NETPULSE-LANBENCH/1"
	packetSize   = 1200
	packetHeader = 28
	samplePeriod = 500 * time.Millisecond
	handshake    = 3 * time.Second
)

var pinPattern = regexp.MustCompile("^[0-9]{4}$")

type Config struct {
	Target    string   `json:"target"`
	Source    string   `json:"source"`
	PIN       string   `json:"pin"`
	Mode      string   `json:"mode"`
	Direction string   `json:"direction"`
	Seconds   int      `json:"seconds"`
	Flows     int      `json:"flows"`
	Mbps      int      `json:"mbps"`
	LimitMbps int      `json:"limitMbps"`
	Guards    []string `json:"guards"`
}

type Reading struct {
	Average float64 `json:"average"`
	Peak    float64 `json:"peak"`
	Minimum float64 `json:"minimum"`
	Bytes   uint64  `json:"bytes"`
	Seconds float64 `json:"seconds"`
}

type UDPReading struct {
	Reading
	Sent      uint32  `json:"sent"`
	Received  uint32  `json:"received"`
	Loss      float64 `json:"loss"`
	Jitter    float64 `json:"jitter"`
	Reordered uint32  `json:"reordered"`
}

type Result struct {
	source       string
	Timing       *EchoTiming `json:"timing,omitempty"`
	Download     *Reading    `json:"download,omitempty"`
	Upload       *Reading    `json:"upload,omitempty"`
	UDP          *UDPReading `json:"udp,omitempty"`
	WeakMbps     float64     `json:"weakMbps"`
	Cameras4     int         `json:"cameras4"`
	Cameras8     int         `json:"cameras8"`
	Protection   string      `json:"protection,omitempty"`
	LimitMbps    int         `json:"limitMbps,omitempty"`
	FastEthernet bool        `json:"fastEthernet"`
}

func estimate(result *Result) {
	rate := 0.0
	switch {
	case result.Download != nil && result.Upload != nil:
		rate = math.Min(result.Download.Average, result.Upload.Average)
	case result.Upload != nil:
		rate = result.Upload.Average
	case result.Download != nil:
		rate = result.Download.Average
	}
	result.WeakMbps = rate
	result.Cameras4 = int(rate * .75 / 4)
	result.Cameras8 = int(rate * .75 / 8)
	result.FastEthernet = false
	if result.LimitMbps != 0 {
		return
	}
	for _, reading := range []*Reading{result.Download, result.Upload} {
		if reading != nil && reading.Average >= 80 && reading.Average <= 98 {
			result.FastEthernet = true
			return
		}
	}
}

type frame struct {
	Protocol  string      `json:"protocol,omitempty"`
	Kind      string      `json:"kind,omitempty"`
	PIN       string      `json:"pin,omitempty"`
	Key       string      `json:"key,omitempty"`
	Phase     string      `json:"phase,omitempty"`
	Seconds   int         `json:"seconds,omitempty"`
	Flows     int         `json:"flows,omitempty"`
	Mbps      int         `json:"mbps,omitempty"`
	LimitMbps int         `json:"limitMbps,omitempty"`
	Sent      uint32      `json:"sent,omitempty"`
	Bytes     uint64      `json:"bytes,omitempty"`
	UDP       *UDPReading `json:"udp,omitempty"`
	Error     string      `json:"error,omitempty"`
}

type wire struct {
	*net.TCPConn
	reader *bufio.Reader
}

func newWire(c *net.TCPConn) wire { return wire{c, bufio.NewReaderSize(c, 4096)} }

func (w wire) read() (frame, error) {
	var f frame
	line, err := w.reader.ReadSlice('\n')
	if err != nil {
		return f, err
	}
	err = json.Unmarshal(line, &f)
	return f, err
}

func (w wire) send(f frame) error { return json.NewEncoder(w.TCPConn).Encode(f) }

func (w wire) require(kind string) (frame, error) {
	f, err := w.read()
	if err != nil {
		return f, err
	}
	if f.Error != "" {
		return f, errors.New(f.Error)
	}
	if f.Kind != kind {
		return f, errors.New("对端测速协议不匹配")
	}
	return f, nil
}

func localAddress(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback())
}

func endpoint(value string) (netip.AddrPort, error) {
	value = strings.TrimSpace(networkinput.Normalize(value))
	if ip, err := netip.ParseAddr(value); err == nil {
		value = netip.AddrPortFrom(ip, DefaultPort).String()
	}
	addr, err := netip.ParseAddrPort(value)
	if err != nil || addr.Port() == 0 || !localAddress(addr.Addr()) {
		return netip.AddrPort{}, errors.New("请输入局域网 IPv4 地址，可附加端口，如 192.168.1.20:37931")
	}
	return addr, nil
}

func validPhase(f frame) bool {
	if f.Seconds != 5 && f.Seconds != 10 && f.Seconds != 30 {
		return false
	}
	switch f.Phase {
	case "download", "upload":
		return (f.Flows == 1 || f.Flows == 4 || f.Flows == 8) && (f.LimitMbps == 0 || f.LimitMbps == 50 || f.LimitMbps == 100)
	case "udp":
		return f.Mbps == 10 || f.Mbps == 50 || f.Mbps == 100
	}
	return false
}

func (c Config) phases() ([]frame, error) {
	f := frame{Kind: "phase", Seconds: c.Seconds, Flows: c.Flows, Mbps: c.Mbps, LimitMbps: c.LimitMbps}
	var order []string
	switch {
	case c.Mode == "udp":
		order = []string{"udp"}
	case c.Mode == "tcp" && c.Direction == "both":
		order = []string{"download", "upload"}
	case c.Mode == "tcp" && (c.Direction == "download" || c.Direction == "upload"):
		order = []string{c.Direction}
	default:
		return nil, errors.New("请选择 TCP 方向或 UDP 模式")
	}
	phases := make([]frame, 0, len(order))
	for _, phase := range order {
		f.Phase = phase
		if !validPhase(f) {
			return nil, errors.New("测速时长、流数或 UDP 目标速率无效")
		}
		phases = append(phases, f)
	}
	return phases, nil
}

func addresses() []string {
	out := []string{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err == nil && localAddress(p.Addr()) && !p.Addr().IsLoopback() {
			out = append(out, p.Addr().String())
		}
	}
	return out
}

func pin() (string, error) {
	var b [4]byte
	// Reject the leftover portion to keep all four-digit codes equally likely.
	for {
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		n := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		if n < 4294960000 {
			return fmt.Sprintf("%04d", n%10000), nil
		}
	}
}

func randomKey() ([16]byte, string, error) {
	var key [16]byte
	_, err := rand.Read(key[:])
	return key, hex.EncodeToString(key[:]), err
}

func socketAddress(ip string, port int) string { return net.JoinHostPort(ip, strconv.Itoa(port)) }

func wait(ctx context.Context, deadline time.Time) error {
	if time.Until(deadline) <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
