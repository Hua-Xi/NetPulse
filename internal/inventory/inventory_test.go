package inventory

import (
	"context"
	"netpulse/internal/scanner"
	"sync/atomic"
	"testing"
	"time"
)

func host(ip, m, state string, ss ...scanner.Service) scanner.Host {
	return scanner.Host{Address: ip, MAC: m, State: state, Services: ss}
}
func svc(n int, s string) scanner.Service { return scanner.Service{Port: n, Protocol: "tcp", State: s} }
func TestEvidenceDiff(t *testing.T) {
	old := scanner.Report{ID: "old", Scope: "site", Hosts: []scanner.Host{host("10.1.2.3", "00:01:02:03:04:05", "up", svc(22, "open"), svc(80, "open"), svc(443, "open")), host("10.1.2.4", "", "up"), host("10.1.2.9", "", "up")}}
	now := scanner.Report{ID: "new", Scope: "site", Hosts: []scanner.Host{host("10.1.2.3", "00:01:02:03:04:06", "up", svc(22, "filtered"), svc(445, "open")), host("10.1.2.4", "", "down"), host("10.1.2.6", "", "up")}}
	now.Hosts[0].Groups = []scanner.PortGroup{{Protocol: "tcp", State: "closed", Ports: "80-81"}}
	d := Changes(old, now, nil)
	kinds := map[string]Change{}
	for _, c := range d.Changes {
		kinds[c.Kind] = c
	}
	for _, k := range []string{"MAC 变更", "离线设备", "疑似离线", "新增设备", "新观察到开放端口", "已关闭端口"} {
		if _, ok := kinds[k]; !ok {
			t.Fatal(d)
		}
	}
	if kinds["已关闭端口"].Detail != "80/tcp" || !kinds["新观察到开放端口"].Alert {
		t.Fatal(d)
	}
	now.Hosts = []scanner.Host{host("10.1.2.11", "00:01:02:03:04:05", "up")}
	d = Changes(old, now, nil)
	if d.Changes[0].Kind != "IP 变更" {
		t.Fatal(d)
	}
}
func TestPlanRejectsBroadOrExternal(t *testing.T) {
	p := Plan{Name: "test", Minutes: 15, Targets: "10.0.0.1-4", Preset: "camera"}
	if _, e := p.Config(); e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"8.8.8.8", "10.0.0.0/8", "10.2.3.1-65", "some.tld"} {
		p.Targets = s
		if _, e := p.Config(); e == nil {
			t.Fatal(s)
		}
	}
}
func TestSchedulerNonOverlapAndCancellation(t *testing.T) {
	started := make(chan string, 3)
	ended := make(chan struct{}, 3)
	var count atomic.Int32
	s := NewScheduler(context.Background(), func(ctx context.Context, p Plan) { count.Add(1); started <- p.Name; <-ctx.Done(); ended <- struct{}{} })
	defer s.Close()
	p := Plan{Name: "A", Minutes: 15, Enabled: true}
	s.Set(p)
	s.tick(time.Now())
	if count.Load() != 0 {
		t.Fatal("started early")
	}
	future := time.Now().Add(16 * time.Minute)
	s.tick(future)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("never started")
	}
	for i := 0; i < 5; i++ {
		s.tick(future.Add(time.Hour))
	}
	if count.Load() != 1 {
		t.Fatal("overlap")
	}
	p.Enabled = false
	s.Set(p)
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("active run not cancelled")
	}
	s.Close()
	s.tick(future)
	if count.Load() != 1 {
		t.Fatal("started after close")
	}
}

func TestCloseJoinsInspection(t *testing.T) {
	entered := make(chan struct{})
	stopping := make(chan struct{})
	release := make(chan struct{})
	closed := make(chan struct{})
	s := NewScheduler(context.Background(), func(ctx context.Context, _ Plan) { close(entered); <-ctx.Done(); close(stopping); <-release })
	s.Set(Plan{Name: "case", Minutes: 15, Enabled: true})
	s.tick(time.Now().Add(time.Hour))
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	go func() { s.Close(); close(closed) }()
	select {
	case <-stopping:
	case <-time.After(time.Second):
		t.Fatal("not cancelled")
	}
	select {
	case <-closed:
		t.Fatal("returned before worker drained")
	default:
	}
	close(release)
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("not joined")
	}
}
