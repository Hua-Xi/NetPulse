// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"testing"
	"time"
)

func TestBackgroundObserversDetachAndResume(t *testing.T) {
	var m taskManager
	ready := make(chan struct{})
	_, err := m.start("device", time.Minute, func(ctx context.Context, emit func(any)) (any, error) {
		emit("first response")
		close(ready)
		<-ctx.Done()
		return "partial result", ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	<-ready
	// An observer snapshots the job, then vanishes. The worker has its own lifetime.
	observer, leave := context.WithCancel(context.Background())
	_ = m.snapshot()
	leave()
	<-observer.Done()
	resumed := m.snapshot()
	if !resumed.Running || resumed.Result != "first response" {
		t.Fatal(resumed)
	}
	m.stop(false)
	finished := m.snapshot()
	if finished.Running || finished.Result != "partial result" {
		t.Fatal(finished)
	}
	m.stop(true)
	if _, e := m.start("next", time.Minute, nil); e == nil {
		t.Fatal("job accepted after shutdown")
	}
}
