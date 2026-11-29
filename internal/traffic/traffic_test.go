package traffic

import (
	"context"
	"netpulse/internal/discovery"
	"netpulse/internal/toolbox"
	"runtime"
	"testing"
	"time"
)

func TestRatesAndPortScope(t *testing.T) {
	a := map[int]counter{1: {Name: "lan", ID: 1, In: 10}, 2: {ID: 2, In: 50}, 3: {ID: 3}}
	b := map[int]counter{1: {Name: "lan", ID: 1, In: 250010, OutPackets: 12}, 2: {ID: 2}, 3: {ID: 9}}
	r := rates(a, b, 2*time.Second)
	if len(r) != 1 || r[0].RxMbps != 1 || r[0].TxPPS != 6 {
		t.Fatal(r)
	}
	tcp := toolbox.Socket{PortInfo: toolbox.Port{Protocol: "TCP", Port: 443, PID: 2}, Remote: "192.0.2.1"}
	udp := toolbox.Socket{PortInfo: toolbox.Port{Protocol: "UDP", Port: 50, PID: 2}}
	p := processes([]toolbox.Socket{tcp, tcp, udp})
	if len(p) != 1 || p[0].Peers != 1 || p[0].TCP != 2 || p[0].UDP != 1 || len(p[0].Ports) != 2 {
		t.Fatal(p)
	}
}
func TestVisibleWireRanks(t *testing.T) {
	c := newCounts()
	p := make([]byte, 38)
	copy(p[6:], []byte{0x74, 0x39, 0x89, 1, 2, 3})
	p[12] = 0x81
	p[16] = 8
	p[18] = 0x45
	copy(p[30:], []byte{192, 0, 2, 1, 192, 0, 2, 2})
	c.frame(nil, 10)
	c.frame(p, 1500)
	c.frame(p, 2000)
	r := c.srcIP.top()
	if len(r) != 1 || r[0].Bytes != 3500 || r[0].Address != "192.0.2.1" || r[0].Vendor == "" || c.dstIP.top()[0].Address != "192.0.2.2" {
		t.Fatal(r)
	}
}
func TestWindowsSnapshot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows IP Helper")
	}
	ctx, c := context.WithTimeout(context.Background(), 8*time.Second)
	defer c()
	r, e := Run(ctx, 1, 0)
	if e != nil || len(r.Interfaces) == 0 || r.Seconds <= 0 {
		t.Fatal(r, e)
	}
	if !discovery.PassiveAvailable() && r.LAN.Note != "当前仅展示本机进程连接与网卡吞吐，安装 Npcap 后可解锁局域网主机流量 Top N" {
		t.Fatal(r.LAN.Note)
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, e = Run(cancelled, 10, 0); e == nil {
		t.Fatal("cancel ignored")
	}
}
