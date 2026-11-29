package ghostloss

import (
	"context"
	"testing"
	"time"
)

func TestWindowsLoopbackSession(t *testing.T) {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	r, e := Run(ctx, Config{Targets: []string{"127.0.0.1"}, DurationSec: 1, IntervalMS: 500}, nil)
	if e != nil || len(r.Frames) == 0 || !r.Frames[0].Points[0].OK {
		t.Fatalf("loopback frames: %+v, %v", r, e)
	}
}
