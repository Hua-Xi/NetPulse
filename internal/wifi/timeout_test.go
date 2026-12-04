package wifi

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestUnresponsiveDriverHasBoundedWait(t *testing.T) {
	var lock sync.Mutex
	release := make(chan struct{})
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	r, err := waitForScan(ctx, &lock, func(context.Context) (Report, error) {
		<-release
		return Report{}, nil
	})
	if err != nil || !r.TimedOut || !strings.Contains(r.Note, "隐私和安全性 → 位置") {
		t.Fatalf("expected a useful timeout, got %+v %v", r, err)
	}
	r, err = waitForScan(context.Background(), &lock, func(context.Context) (Report, error) {
		t.Error("started a second call while the driver is blocked")
		return Report{}, nil
	})
	if err != nil || !strings.Contains(r.Note, "上一次无线驱动读取尚未结束") {
		t.Fatalf("%+v %v", r, err)
	}
}
