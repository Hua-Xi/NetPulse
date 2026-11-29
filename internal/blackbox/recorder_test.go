package blackbox

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRetentionAndFaultRuns(t *testing.T) {
	dir := t.TempDir()
	r, e := Open(dir, false)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	now := time.Now().Unix()/86400*86400 + 100 // avoid midnight splitting the fixture
	if now > time.Now().Unix() {
		now -= 86400
	}
	c := Config{Days: 7, Interval: 5}
	put := func(at int64, kind string, peak float64) {
		t.Helper()
		if e := r.record(at, c, []Event{{Target: "127.0.0.1", Kind: kind, Peak: peak}}); e != nil {
			t.Fatal(e)
		}
	}
	put(now-10*86400, "旧事件", 123)
	put(now, "正常", 1)
	put(now+5, "断线", 0)
	put(now+10, "断线", 0)
	put(now+15, "正常", 1)
	put(now+20, "抖动", 58)
	put(now+25, "抖动", 87)
	data, e := r.Events(168)
	if e != nil || len(data) != 2 || data[0].Rounds != 2 || data[0].Peak != 87 || data[1].Start != now+5 {
		t.Fatal(data, e)
	}
	path := filepath.Join(t.TempDir(), "timeline.txt")
	if e := r.ExportTimeline(path, 168); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(path)
	if e != nil || !strings.Contains(string(b), "共 2 段") {
		t.Fatal(string(b), e)
	}
	var n int
	r.db.QueryRow("SELECT COUNT(*) FROM spans WHERE kind='旧事件'").Scan(&n)
	if n != 0 {
		t.Fatal("retention")
	}
}
func TestStartPauseAndRelease(t *testing.T) {
	r, e := Open(t.TempDir(), false)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	ctx := context.Background()
	for _, c := range []Config{{Targets: []string{"nope"}}, {Targets: []string{"127.0.0.1"}, Interval: 1}, {Targets: []string{"127.0.0.1", "127.0.0.1"}}} {
		if r.Start(ctx, c) == nil {
			t.Fatal(c)
		}
	}
	c := Config{Targets: []string{"127.0.0.1"}}
	if e = r.Start(ctx, c); e != nil {
		t.Fatal(e)
	}
	if r.Start(ctx, c) == nil {
		t.Fatal("reentrant")
	}
	if e = r.Stop(true); e != nil {
		t.Fatal(e)
	}
	s, e := r.Status()
	if e != nil || s.Mode != "paused" || s.Config.Days != 7 {
		t.Fatal(s, e)
	}
	if e = r.Start(ctx, s.Config); e != nil {
		t.Fatal(e)
	}
	r.Close()
	if r.Start(ctx, c) == nil {
		t.Fatal("start after close")
	}
}

func TestFaultClassification(t *testing.T) {
	for _, tc := range []struct {
		ms   []float64
		kind string
		loss float64
	}{{nil, "断线", 100}, {[]float64{1, 2}, "丢包", 33.33}, {[]float64{1, 35, 2}, "抖动", 0}, {[]float64{120, 130, 125}, "高延迟", 0}, {[]float64{1, 2, 3}, "正常", 0}} {
		v := classify("127.0.0.1", tc.ms, 120)
		if v.Kind != tc.kind || v.Loss != tc.loss {
			t.Fatal(v)
		}
	}
}

func TestNormalizeOwnsTargetSlice(t *testing.T) {
	targets := []string{" 127.0.0.1 "}
	cfg := Config{Targets: targets}
	if e := cfg.normalize(); e != nil {
		t.Fatal(e)
	}
	if targets[0] != " 127.0.0.1 " {
		t.Fatal("modified original targets")
	}
	targets[0] = "192.0.2.1"
	if cfg.Targets[0] != "127.0.0.1" {
		t.Fatal("shared mutable target slice")
	}
}
