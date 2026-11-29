package ghostloss

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCases(t *testing.T) {
	c := Config{Targets: []string{"gateway", "core", "isp", "target"}, ThresholdMS: 100}
	good := Point{OK: true, RTT: 2}
	bad := Point{OK: true, RTT: 105}
	loss := Point{}
	for _, v := range []struct {
		points []Point
		hint   string
	}{
		{[]Point{bad, bad, loss, bad}, "四点同时"}, {[]Point{good, bad, bad, loss}, "从核心"}, {[]Point{good, good, bad, loss}, "出口链路"}, {[]Point{good, good, loss, good}, "限制了 ICMP"}, {[]Point{good, good, good, good}, ""},
	} {
		s := classify(c, v.points)
		if v.hint == "" && s != "" || !strings.Contains(s, v.hint) {
			t.Fatal(s)
		}
	}
	c.Targets[1] = ""
	if s := classify(c, []Point{good, {}, bad, bad}); strings.Contains(s, "出口链路") {
		t.Fatal(s)
	}
}
func TestBounds(t *testing.T) {
	for _, v := range []Config{
		{Targets: []string{"192.0.2.1"}, DurationSec: 1801}, {Targets: []string{""}}, {Targets: []string{"a", "a"}}, {Targets: []string{"a"}, IntervalMS: 1}, {Targets: []string{"https://user:pass@host/"}},
	} {
		if _, e := Normalize(v); e == nil {
			t.Fatal(v)
		}
	}
}
func TestAlignedCancellation(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var active atomic.Int32
	arrived := make(chan struct{}, 4)
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		r, e := record(ctx, Config{Targets: []string{"a", "b", "c", "d"}}, func(f Frame) { f.Points[0] = Point{}; stop() }, func(ctx context.Context, s string, timeout, seq int) Point {
			active.Add(1)
			defer active.Add(-1)
			arrived <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return Point{OK: true, RTT: 4}
		})
		if e != context.Canceled || len(r.Frames) != 1 || !r.Frames[0].Points[0].OK {
			t.Errorf("report %+v %v", r, e)
		}
	}()
	for i := 0; i < 4; i++ {
		select {
		case <-arrived:
		case <-time.After(time.Second):
			t.Fatal("probes not in flight")
		}
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("did not stop")
	}
	if active.Load() != 0 {
		t.Fatal("unfinished probes")
	}
}
func TestSelfContainedMaskedCapsule(t *testing.T) {
	r := Report{Config: Config{Targets: []string{"192.0.2.1", "core.corp"}, Route: []string{"192.0.2.5", "rtsp://name:secret@cam/"}}, Frames: []Frame{{Points: []Point{{OK: true, RTT: 1.5}, {}}, Event: "password:secret"}}}
	b, e := HTML(r, true)
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range []string{"core.corp", "192.0.2", "secret", "src=\"https:"} {
		if bytes.Contains(b, []byte(s)) {
			t.Fatal(s)
		}
	}
	hash := sha256.Sum256([]byte(player))
	if !strings.Contains(string(b), base64.StdEncoding.EncodeToString(hash[:])) || !strings.Contains(string(b), "slider.oninput=render") {
		t.Fatal("player")
	}
	if r.Config.Targets[0] != "192.0.2.1" {
		t.Fatal("export mutated source")
	}
	r.Frames[0].Points = nil
	if _, e = HTML(r, false); e == nil {
		t.Fatal("malformed frame")
	}
}
