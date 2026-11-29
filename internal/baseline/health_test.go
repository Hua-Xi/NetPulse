package baseline

import (
	"context"
	"testing"
)

func TestHealthDifferences(t *testing.T) {
	a := Snapshot{Time: "a", Facts: map[string]string{"网关 MAC": "old", "路由 A": "保留", "端口 tcp/80": "开放"}, Latency: []Reading{{"127.0.0.1", "success", 0.1}}}
	b := Snapshot{Time: "b", Facts: map[string]string{"网关 MAC": "new", "路由 A": "保留", "端口 tcp/443": "开放"}, Latency: []Reading{{"127.0.0.1", "timeout", 0}}}
	v := Compare(a, b)
	if len(v.Items) != 4 || v.Before != "a" || v.After != "b" {
		t.Fatal(v)
	}
	if len(Compare(a, a).Items) != 0 {
		t.Fatal("false positive")
	}
}
func TestBoundedMeasurements(t *testing.T) {
	if _, e := Measure(context.Background(), []string{"garbage"}, 8); e == nil {
		t.Fatal("invalid target")
	}
	if _, e := Measure(context.Background(), make([]string, 9), 8); e == nil {
		t.Fatal("target cap")
	}
	ctx, c := context.WithCancel(context.Background())
	c()
	if _, e := Measure(ctx, []string{"127.0.0.1"}, 1); e == nil {
		t.Fatal("not cancelled")
	}
}
