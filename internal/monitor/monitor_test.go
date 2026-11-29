package monitor

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"netpulse/internal/mtr"
	"netpulse/internal/netcard"
	"netpulse/internal/ping"
)

func TestMOSAndMetrics(t *testing.T) {
	if got, grade := MOS(10, 0, 0); got != 4.40 || grade != "高清会议" {
		t.Fatalf("MOS=%v %s", got, grade)
	}
	m := Measure([]float64{10, 20, -1, 30, 40})
	if m.Median != 25 || m.P95 != 40 || m.Jitter != 10 || m.Loss != 20 || m.Sent != 5 || m.Received != 4 {
		t.Fatalf("%+v", m)
	}
	if Measure([]float64{-1}).MOS != 1 || Measure(nil).MOS != 0 {
		t.Fatal("missing versus failed samples")
	}
	if a, _ := MOS(500, 100, 80); a >= 3 {
		t.Fatal(a)
	}
}
func TestImportAdversarial(t *testing.T) {
	good := "\ufeffIP,名称,分组,协议,端口\r\n127.0.0.1,\"会议,东区\",东区,icmp,\r\n192.168.0.1,核心,核心,tcp,443"
	v, e := Parse(good)
	if e != nil || len(v) != 2 || v[0].Name != "会议,东区" || v[1].Role != "core" {
		t.Fatal(v, e)
	}
	v, e = Parse("IP\t名称\t分组\t协议\t端口\n127.0.0.1\t设备\t现场\tdns\t53")
	if e != nil || len(v) != 1 || v[0].Protocol != "dns" {
		t.Fatal(v, e)
	}
	for _, bad := range []string{"", "host,a,b,icmp,", "127.0.0.1,a,b,tcp,65536", "127.0.0.1,a,b\n", "239.1.1.1,a,b,icmp,", "255.255.255.255,a,b,icmp,", "127.0.0.1,\"broken", strings.Repeat("X", 100000), "127.0.0.1,a,b,icmp,\n127.0.0.1,a,b,icmp,"} {
		if _, e = Parse(bad); e == nil {
			t.Fatalf("accepted malformed %.60q", bad)
		}
	}
}
func read(target int, v ...float64) Reading {
	return Reading{Target: target, Label: "主探测", Metrics: Measure(v), values: v}
}
func TestGroupInferenceAndAB(t *testing.T) {
	w := Workspace{Targets: []Target{{Group: "A"}, {Group: "A"}, {Group: "B"}, {Group: "核心", Role: "core"}}, SpikeMS: 100}
	frames := []Frame{
		{Time: 80, Readings: []Reading{read(0, 90), read(2, 20)}},
		{Time: 99, Readings: []Reading{read(0, 150), read(1, 20), read(3, 130)}},
		{Time: 100, Readings: []Reading{read(0, -1), read(1, -1), read(2, 160), read(3, 120)}},
	}
	f := Findings(frames, w)
	if len(f) != 2 || !strings.Contains(f[0], "光纤") || !strings.Contains(f[1], "二层泛洪") {
		t.Fatal(f)
	}
	c := Compare(frames, 100, 1)
	if len(c) != 4 || c[0].Before.P95 != 150 || c[0].Before.Loss != 0 || c[0].After.Loss != 100 || c[0].After.MOS != 1 {
		t.Fatal(c)
	}
	if len(Compare(frames, 100, 0)) != 0 {
		t.Fatal("unbounded comparison")
	}
}
func TestEventAggregationAndARP(t *testing.T) {
	w := Workspace{Targets: []Target{{IP: "192.0.2.1"}}, SpikeMS: 100, LossRounds: 2}
	tracker := Tracker{}
	step := func(at int64, r Reading, mac string) []Event {
		return tracker.update(Frame{Time: at, Readings: []Reading{r}}, w, map[string]string{"192.0.2.1": mac})
	}
	if len(step(1, read(0, -1), "a")) != 0 {
		t.Fatal("threshold too early")
	}
	if got := step(2, read(0, -1), "a"); len(got) != 1 || got[0].Kind != "loss" {
		t.Fatal(got)
	}
	if got := step(3, read(0, -1), ""); len(got) != 0 {
		t.Fatal(got)
	}
	if got := step(4, read(0, 5), "b"); len(got) != 2 || got[0].Kind != "recovered" || got[1].Kind != "arp" {
		t.Fatal(got)
	}
	if got := step(5, read(0, 101), "b"); len(got) != 1 || got[0].Kind != "spike" {
		t.Fatal(got)
	}
	if got := step(6, read(0, 105), "b"); len(got) != 0 {
		t.Fatal(got)
	}
}
func TestOnePacketPerRoundStillMeasuresJitter(t *testing.T) {
	prior := map[int]float64{}
	first := []Reading{read(0, 10)}
	stitchJitter(first, prior)
	stitchJitter([]Reading{read(0, -1)}, prior)
	next := []Reading{read(0, 27)}
	stitchJitter(next, prior)
	if next[0].Metrics.Jitter != 17 || next[0].Metrics.MOS >= first[0].Metrics.MOS {
		t.Fatalf("first=%+v next=%+v", first[0].Metrics, next[0].Metrics)
	}
}
func TestIndependentAlignedScheduler(t *testing.T) {
	r := New(context.Background(), t.TempDir(), nil)
	r.probe = func(ctx context.Context, c ping.Config, _ int) ping.Sample {
		select {
		case <-ctx.Done():
			return ping.Sample{Status: "cancelled"}
		case <-time.After(5 * time.Millisecond):
		}
		return ping.Sample{Status: "success", RTTMs: 1.25}
	}
	r.arp = func(context.Context) (map[string]string, error) { return nil, nil }
	cfg := Workspace{Name: "test", Targets: []Target{{IP: "127.0.0.1"}, {IP: "127.0.0.2"}, {IP: "127.0.0.3"}}, Burst: 4}
	if err := r.Start(cfg); err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Start(cfg); err == nil {
		t.Fatal("second workspace concurrently started")
	}
	until := time.Now().Add(2500 * time.Millisecond)
	for len(r.View(0).Frames) == 0 && time.Now().Before(until) {
		time.Sleep(25 * time.Millisecond)
	}
	v := r.View(0)
	if len(v.Frames) == 0 || len(v.Frames[0].Readings) != 3 || v.Frames[0].Readings[2].Metrics.Received != 4 {
		t.Fatal(v)
	}
	if len(r.View(v.Frames[len(v.Frames)-1].Time).Frames) != 0 {
		t.Fatal("incremental cursor returned old frames")
	}
	r.Privacy(true)
	if !r.View(0).Workspace.Privacy {
		t.Fatal("privacy")
	}
	if _, e := r.Mark("拔插"); e != nil {
		t.Fatal(e)
	}
	r.Stop()
	if r.View(0).Running {
		t.Fatal("worker leaked")
	}
}
func TestEvidencePNGAndPrivacy(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "wave.png")
	if err := WritePNG(out, []Frame{{Time: 101, Readings: []Reading{read(0, 10, 20, -1)}}}, 0, 101, []Bookmark{{Time: 90}}); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(file)
	file.Close()
	if err != nil || img.Bounds().Dx() != 1000 {
		t.Fatal(err)
	}
	path := filepath.Join(root, "trace.json")
	trace := mtr.Snapshot{Target: "192.168.1.2", Hops: []mtr.Hop{{Address: "192.168.1.1"}}, RouteChanges: []mtr.RouteChange{{From: "192.168.1.3"}}}
	if err = saveTrace(path, trace, nil, true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "192.168.") || !strings.Contains(string(data), "已隐藏") {
		t.Fatal(string(data))
	}
}
func TestOfficeEffectiveMetricAndCamera(t *testing.T) {
	inv := netcard.Inventory{Adapters: []netcard.Adapter{{Index: 1, Status: "Up", DNS: []string{"192.168.1.53"}}, {Index: 2, Status: "Up", DNS: []string{"192.168.2.53"}}}, Routes: []netcard.Route{
		{Index: 1, Destination: "0.0.0.0/0", NextHop: "192.168.1.1", Metric: 2, InterfaceMetric: 60},
		{Index: 2, Destination: "0.0.0.0/0", NextHop: "192.168.2.1", Metric: 5, InterfaceMetric: 10},
	}}
	w, err := Office(inv, "192.0.2.5", "1.1.1.1")
	if err != nil || w.Targets[0].IP != "192.168.2.1" || w.Targets[1].IP != "192.168.2.53" || len(w.Targets) != 4 {
		t.Fatal(w, err)
	}
	w, err = Camera("192.0.2.7", 554)
	if err != nil {
		t.Fatal(err)
	}
	p := plans(w)
	if len(p) != 4 || p[0].config.Size != 1400 || !p[0].config.DF || p[1].config.Size != 64 || p[2].config.Port != 554 || p[3].spacing != 50*time.Millisecond {
		t.Fatal(p)
	}
}
