package scanner

import (
	"context"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPlanBoundariesAndExclusions(t *testing.T) {
	var lookups int
	lookup := func(ctx context.Context, network, name string) ([]netip.Addr, error) {
		lookups++
		return []netip.Addr{netip.MustParseAddr("192.0.2.6"), netip.MustParseAddr("192.0.2.7")}, nil
	}
	c := BatchConfig{Targets: "192.0.2.0/30\n198.51.100.1-4\noffice.test", Exclude: "198.51.100.2-3,192.0.2.6", Ports: "22,80,443,8000-8002", ExcludePorts: "22,80,8001", Preset: "top1000", UDP: true}
	p, e := prepare(context.Background(), c, lookup)
	if e != nil || lookups != 1 || len(p.targets) != 5 || fmt.Sprint(p.tcp) != "[443 8000 8002]" || fmt.Sprint(p.discovery) != "[443]" || len(p.udp) != 0 {
		t.Fatal(p, e, lookups)
	}
	for _, bad := range []string{"10.0.0.0/8", "192.0.2.8-3", "999.999.0.1", "::/0", "127.0.0.1-256", "239.1.2.3", "255.255.255.255", "10.0.0.0/20,10.1.0.1-3"} {
		if _, e = prepare(context.Background(), BatchConfig{Targets: bad}, lookup); e == nil {
			t.Fatal(bad)
		}
	}
	if lookups != 1 {
		t.Fatal("DNS touched for rejected input")
	}
	for _, v := range []struct {
		k string
		n int
	}{{"top100", 100}, {"top1000", 1000}, {"camera", 12}, {"no_ping", 100}, {"hosts", 0}} {
		p, e := prepare(context.Background(), BatchConfig{Targets: "127.0.0.1", Preset: v.k}, lookup)
		if e != nil || len(p.tcp) != v.n || p.cfg.NoPing != (v.k == "no_ping") {
			t.Fatal(v, p.cfg, e)
		}
	}
	if _, err := AISelection(context.Background(), BatchConfig{Targets: "127.0.0.1-17", Preset: "camera"}); err == nil {
		t.Fatal("AI host limit")
	}
	a, err := AISelection(context.Background(), BatchConfig{Targets: "127.0.0.1-16", Preset: "camera"})
	if err != nil || len(strings.Split(a.Targets, ",")) != 16 || !CommonAIPorts(a.Ports) {
		t.Fatal(a, err)
	}
}
func listener(t *testing.T) (net.Listener, int) {
	t.Helper()
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	return l, l.Addr().(*net.TCPAddr).Port
}
func TestBatchLivePortsAndGlobalSpacing(t *testing.T) {
	var ls []net.Listener
	var ns []int
	var callbacks atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		l, n := listener(t)
		ls = append(ls, l)
		ns = append(ns, n)
		if i != 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, e := l.Accept()
				if e == nil {
					callbacks.Add(1)
					fmt.Fprint(c, "SSH-2.0-office-test\r\n")
					c.Close()
				}
			}()
		}
	}
	defer func() {
		for _, l := range ls {
			l.Close()
		}
		wg.Wait()
	}()
	closed, n := listener(t)
	closed.Close()
	ns = append(ns, n)
	ss := make([]string, 0, len(ns))
	for _, p := range ns {
		ss = append(ss, strconv.Itoa(p))
	}
	start := time.Now()
	p := BatchConfig{Targets: "127.0.0.1-2", Exclude: "127.0.0.2", Preset: "no_ping", Ports: strings.Join(ss, ","), ExcludePorts: ss[2], IntervalMS: 20, TimeoutMS: 300, Concurrency: 3}
	var last Progress
	r, e := RunBatch(context.Background(), p, func(p Progress) { last = p })
	if e != nil || len(r.Hosts) != 1 || len(r.Hosts[0].Services) != 3 || last.Stage != "完成" || last.Done != 3 || last.Online != 1 || callbacks.Load() != 2 {
		t.Fatal(e, r, last)
	}
	if time.Since(start) < 50*time.Millisecond {
		t.Fatal("global pacing bypassed")
	}
	for _, s := range r.Hosts[0].Services {
		if s.Port == n {
			if s.State != "closed" {
				t.Fatal(s)
			}
		} else if s.State != "open" || !strings.Contains(s.Product, "office-test") {
			t.Fatal(s)
		}
	}
}
func TestCancelBatchDrainsConnectedWorkers(t *testing.T) {
	l, n := listener(t)
	defer l.Close()
	accepted := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		c, e := l.Accept()
		if e == nil {
			defer c.Close()
			close(accepted)
			c.SetReadDeadline(time.Now().Add(2 * time.Second))
			var buf [1]byte
			c.Read(buf[:])
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, e := RunBatch(ctx, BatchConfig{Preset: "no_ping", Targets: "127.0.0.1-100", Ports: strconv.Itoa(n), IntervalMS: 5, TimeoutMS: 2000}, nil)
		done <- e
	}()
	select {
	case <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("no connection")
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("workers not joined")
	}
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("socket leaked")
	}
}
func TestUDPProtocolsAndSilence(t *testing.T) {
	for _, port := range udpPorts {
		t.Run(strconv.Itoa(port), func(t *testing.T) {
			pc, e := net.ListenPacket("udp4", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer pc.Close()
			if err := pc.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			pc.SetDeadline(time.Now().Add(2 * time.Second))
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				b := make([]byte, 512)
				n, peer, e := pc.ReadFrom(b)
				if e != nil {
					return
				}
				b = b[:n]
				switch port {
				case 53:
					b[2] |= 128
				case 123:
					copy(b[24:32], b[40:48])
					b[0] = 0x24
				case 161:
					var m snmpMessage
					if _, e = asn1.Unmarshal(b, &m); e != nil {
						t.Error(e)
						return
					}
					var sc scoped
					if _, e = asn1.Unmarshal(m.Data.FullBytes, &sc); e != nil {
						t.Error(e)
						return
					}
					sc.PDU.FullBytes = nil
					sc.PDU.Tag = 8
					d, _ := asn1.Marshal(sc)
					m.Data.FullBytes = d
					b, _ = asn1.Marshal(m)
				case 500:
					b = make([]byte, 28)
					b[17] = 0x20
					binary.BigEndian.PutUint32(b[24:], 28)
				}
				pc.WriteTo(b, peer)
			}()
			s := udpEndpoint(context.Background(), pc.LocalAddr().String(), port, time.Second)
			wg.Wait()
			if s.State != "open" || s.Name == "udp" {
				t.Fatal(s)
			}
		})
	}
	pc, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer pc.Close()
	if s := udpEndpoint(context.Background(), pc.LocalAddr().String(), 500, 80*time.Millisecond); s.State != "open|filtered" {
		t.Fatal(s)
	}
}
func TestGroupPortRoundtripAndFilter(t *testing.T) {
	r, _ := newReport("批量")
	r.Hosts = []Host{{Address: "127.0.0.1", State: "up", Groups: []PortGroup{{Protocol: "tcp", Ports: "1-3,9", Count: 4, Reason: "拒绝", State: "closed"}}}}
	for _, f := range []string{"csv", "xml", "json", "html"} {
		b, e := Export(r, f)
		if e != nil || !strings.Contains(string(b), "1-3,9") {
			t.Fatal(f, e)
		}
		if f == "xml" {
			v, e := ImportXML(context.Background(), string(b))
			if e != nil {
				t.Fatal(e)
			}
			v, e = (Filter{ExcludePorts: "1,9"}).Apply(v)
			if e != nil || v.Hosts[0].Groups[0].Ports != "2-3" {
				t.Fatal(e, v)
			}
		}
	}
	for _, v := range []string{"1-65535,1-65535", "0-2", "2-1"} {
		if _, e := groupPorts(v); e == nil {
			t.Fatal(v)
		}
	}
	ns, e := groupPorts("1-3,5")
	if e != nil || !sort.IntsAreSorted(ns) {
		t.Fatal(e)
	}
}
