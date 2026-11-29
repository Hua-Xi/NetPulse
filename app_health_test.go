package main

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
	var q quickCheck
	defer q.stopAndWait()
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
	s := q.view()
	if s.Running || len(s.Steps) != 5 || !strings.Contains(s.Conclusion, "五项检查通过") {
		t.Fatal(s)
	}
	if len(targets) != 6 || targets[3] != "192.0.2.2" || targets[4] != "223.5.5.5" || targets[5] != "https://www.baidu.com/" {
		t.Fatal(targets)
	}
	s.Steps[0].Status = "changed"
	if q.view().Steps[0].Status != "ok" {
		t.Fatal("aliased view")
	}
}
func TestHealthDeadlineBlockedLocalRead(t *testing.T) {
	var q quickCheck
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
	q.stopAndWait()
	s := q.view()
	if s.Running || s.Steps[4].Status != "skipped" {
		t.Fatal(s)
	}
}
func TestCancelHealth(t *testing.T) {
	app := NewApp()
	in := fakeHealth()
	started := make(chan struct{})
	in.probe = func(c context.Context, _ ping.Config, _ int) ping.Sample {
		close(started)
		<-c.Done()
		return ping.Sample{Status: "cancelled"}
	}
	if e := app.health.start(context.Background(), in, 5*time.Second); e != nil {
		t.Fatal(e)
	}
	<-started
	app.StopQuickHealth()
	<-app.health.done
	app.health.stopAndWait()
	if app.health.view().Conclusion != "体检已停止。" {
		t.Fatal(app.health.view())
	}
}
