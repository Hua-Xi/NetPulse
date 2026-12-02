package scanner

import (
	"context"
	"sync"
	"time"
)

// KnownOnline looks up historical evidence for unanswered addresses in this project.
type KnownOnline func(context.Context, []string) (map[string]bool, error)

const reviewInterval = 180 * time.Millisecond

// Copy the plan settings but keep the shared probe rate limiter and exclusion list.
func (b batchRun) slowReview() batchRun {
	b.p.cfg.Concurrency = min(8, b.p.cfg.Concurrency)
	b.p.cfg.TimeoutMS = max(1200, b.p.cfg.TimeoutMS)
	return b
}

func (b *batchRun) reviewMissing(hosts []Host, known map[string]bool, probe func(targetHost) string, progress func(done, total, onlineDelta int)) {
	var candidates []int
	for i, h := range hosts {
		if h.State != "up" && (known[h.Address] || h.State == "neighbor") {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return
	}
	progress(0, len(candidates), 0)
	var mu sync.Mutex
	done := 0
	b.parallel(len(candidates), func(job int) {
		i := candidates[job]
		h := &hosts[i]
		for attempt := 0; attempt < 2; attempt++ {
			if attempt > 0 {
				timer := time.NewTimer(reviewInterval)
				select {
				case <-b.ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
			reason := probe(b.p.targets[i])
			if b.ctx.Err() != nil {
				return
			}
			if reason != "" {
				h.State = "up"
				h.Discovery = reason + "（慢速复核）"
				break
			}
		}
		delta := 0
		if h.State == "up" {
			delta = 1
		} else if known[h.Address] {
			h.State = "flapping"
			h.Discovery = "上次已知在线，两次慢速复核未响应"
		} else {
			h.Discovery = "仅见邻居表缓存，两次慢速复核未响应"
		}
		mu.Lock()
		defer mu.Unlock()
		done++
		progress(done, len(candidates), delta)
	})
}
