package ghostloss

import (
	"strings"
	"testing"
)

func TestStaticSummaryCountsEachRole(t *testing.T) {
	r := Report{Config: Config{Targets: []string{"192.0.2.1", "", "", "service.example"}}, Frames: []Frame{
		{Points: []Point{{OK: true, RTT: 2}, {}, {}, {Unknown: true}}},
		{ElapsedMS: 500, Points: []Point{{OK: true, RTT: 6}, {}, {}, {}}},
	}}
	b, err := HTML(r, false)
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := strings.Cut(string(b), "<canvas")
	for _, v := range []string{"共 2 轮，异常 1 轮", "默认网关 · 192.0.2.1", "收到 2，超时 0，未测到 0，平均延迟 4.00 ms", "业务目标 · service.example", "收到 0，超时 1，未测到 1，未取得延迟"} {
		if !strings.Contains(s, v) {
			t.Fatal(v)
		}
	}
	if strings.Contains(s, "核心或汇聚") {
		t.Fatal("empty role in summary")
	}
}
func TestStaticSummaryHonorsMask(t *testing.T) {
	r := Report{Config: Config{Targets: []string{"private-switch.corp"}, Route: []string{"10.1.1.1"}}, Frames: []Frame{{Points: []Point{{}}, Event: "private site credential"}}}
	b, err := HTML(r, true)
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := strings.Cut(string(b), "<canvas")
	if !strings.Contains(s, "默认网关 · 靶点 1") {
		t.Fatal("missing masked role")
	}
	for _, v := range []string{"private", "10.1.1.1", "credential"} {
		if strings.Contains(string(b), v) {
			t.Fatalf("export contains %q", v)
		}
	}
}
