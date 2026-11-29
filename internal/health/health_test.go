package health

import (
	"context"
	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
	"netpulse/internal/toolbox"
	"strings"
	"testing"
	"time"
)

func fakeHealth() healthInputs {
	return healthInputs{
		link: func() (envcheck.Link, error) {
			return envcheck.Link{Name: "无线", Gateway: "192.0.2.1", DNS: []string{"192.0.2.2"}, WiFi: &envcheck.WiFi{SSID: "Office", Signal: 83, Band: "2.4 GHz"}}, nil
		},
		proxy: func() (envcheck.ProxyState, error) { return envcheck.ProxyState{}, nil }, hosts: func() ([]toolbox.Mapping, error) { return nil, nil },
		probe: func(_ context.Context, c ping.Config, seq int) ping.Sample {
			return ping.Sample{Status: "success", RTTMs: float64(seq), HTTPStatus: 200, Answers: []string{"192.0.2.3"}}
		},
	}
}
func TestFiveStepsInOrder(t *testing.T) {
	var q Check
	defer q.Close()
	in := fakeHealth()
	var targets []string
	orig := in.probe
	in.probe = func(ctx context.Context, c ping.Config, seq int) ping.Sample {
		targets = append(targets, c.Target)
		return orig(ctx, c, seq)
	}
	if e := q.start(context.Background(), in, time.Second); e != nil {
		t.Fatal(e)
	}
	<-q.done
	s := q.View()
	if s.Running || len(s.Steps) != 5 || !strings.Contains(s.Conclusion, "五项检查通过") {
		t.Fatal(s)
	}
	if len(targets) != 6 || targets[3] != "192.0.2.2" || targets[4] != "223.5.5.5" || targets[5] != "https://www.baidu.com/" {
		t.Fatal(targets)
	}
	s.Steps[0].Status = "changed"
	if q.View().Steps[0].Status != "ok" {
		t.Fatal("aliased view")
	}
}
func TestHealthDeadlineBlockedLocalRead(t *testing.T) {
	var q Check
	in := fakeHealth()
	release, started := make(chan struct{}), make(chan struct{})
	in.link = func() (envcheck.Link, error) { close(started); <-release; return envcheck.Link{}, nil }
	if e := q.start(context.Background(), in, 100*time.Millisecond); e != nil {
		t.Fatal(e)
	}
	<-started
	if q.start(context.Background(), in, time.Second) == nil {
		t.Fatal("reentered health check")
	}
	select {
	case <-q.done:
	case <-time.After(time.Second):
		t.Fatal("driver blocked deadline")
	}
	close(release)
	q.Close()
	s := q.View()
	if s.Running || s.Steps[4].Status != "skipped" {
		t.Fatal(s)
	}
}
func TestCancelHealth(t *testing.T) {
	var checker Check
	in := fakeHealth()
	started := make(chan struct{})
	in.probe = func(c context.Context, _ ping.Config, _ int) ping.Sample {
		close(started)
		<-c.Done()
		return ping.Sample{Status: "cancelled"}
	}
	if e := checker.start(context.Background(), in, 5*time.Second); e != nil {
		t.Fatal(e)
	}
	<-started
	checker.Stop()
	<-checker.done
	checker.Close()
	if checker.View().Conclusion != "体检已停止。" {
		t.Fatal(checker.View())
	}
}

func TestDisplayHostsCountsAndWiFiIdentity(t *testing.T) {
	var q Check
	defer q.Close()
	in := fakeHealth()
	in.hosts = func() ([]toolbox.Mapping, error) {
		return []toolbox.Mapping{
			{IP: "0.0.0.0", Name: "a", Note: "自定义映射"}, {IP: "::1", Name: "localhost", Note: "本机回环"}, {IP: "192.0.2.2", Name: "baidu.com", Note: "自定义映射"}}, nil
	}
	if err := q.start(context.Background(), in, time.Second); err != nil {
		t.Fatal(err)
	}
	<-q.done
	r := q.View()
	if r.SSID != "Office" || !strings.Contains(r.Steps[2].Detail, "Hosts 共 3 条规则（其中 2 条指向本机/屏蔽）") || strings.Contains(r.Conclusion, r.Steps[2].Detail) {
		t.Fatalf("%+v", r)
	}
}
