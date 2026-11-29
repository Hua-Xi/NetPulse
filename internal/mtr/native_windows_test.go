//go:build windows

package mtr

import (
	"context"
	"testing"
)

func TestNativeLoopbackRounds(t *testing.T) {
	rounds := 0
	err := Run(context.Background(), Config{Target: "127.0.0.1", Count: 2, IntervalMS: 50, TimeoutMS: 1000, MaxHops: 4}, func(s Snapshot) {
		if s.Complete {
			rounds++
			if len(s.Hops) != 1 || !s.Hops[0].Reached || s.Hops[0].Address != "127.0.0.1" || s.Hops[0].LossPct != 0 {
				t.Errorf("bad native path %+v", s)
			}
		}
	})
	if err != nil || rounds != 2 {
		t.Fatalf("rounds=%d error=%v", rounds, err)
	}
}
