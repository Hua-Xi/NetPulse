package session

import (
	"context"
	"netpulse/internal/mtr"
	"runtime"
	"testing"
	"time"
)

func TestMTRPlaybackRetainsCompleteFramesAndCloneIsolation(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native MTR requires Windows")
	}
	manager := New(context.Background(), nil)
	defer manager.Close()
	id, err := manager.StartMTR(mtr.Config{Target: "127.0.0.1", Count: 3, IntervalMS: 50, TimeoutMS: 300, MaxHops: 4})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if err = manager.Wait(ctx, id); err != nil {
		t.Fatal(err)
	}
	got, err := manager.Get(id)
	if err != nil || len(got.Playback) != 3 {
		t.Fatal(got, err)
	}
	for i, f := range got.Playback {
		if f.Round != i+1 || len(f.Hops) != 1 || f.Hops[0].Sent != i+1 || f.Hops[0].LossPct != 0 {
			t.Fatal(f)
		}
	}
	got.Playback[0].Hops[0].Address = "modified externally"
	fresh, err := manager.Get(id)
	if err != nil || fresh.Playback[0].Hops[0].Address != "127.0.0.1" {
		t.Fatal(fresh, err)
	}
}
