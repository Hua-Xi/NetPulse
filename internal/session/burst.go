package session

import (
	"context"
	"net"
	"netpulse/internal/ping"
)

// StartBurst shares the ordinary task quota, persistence and cancellation path.
func (m *Manager) StartBurst(target string) (string, error) {
	c := (ping.Config{Target: target, Count: 4, Size: 1400, TimeoutMS: 900}).Normalize()
	if err := ping.Validate(c); err != nil {
		return "", err
	}
	return m.start("ping", target, c, func(ctx context.Context, update updateFn) error {
		c, err := ping.Resolve(ctx, c)
		if err != nil {
			return err
		}
		c.DF = net.ParseIP(c.Address).To4() != nil
		results := make(chan ping.Sample, c.Count)
		for i := 1; i <= c.Count; i++ {
			go func(seq int) { results <- ping.Probe(ctx, c, seq) }(i)
		}
		samples := make([]ping.Sample, c.Count)
		for range samples {
			s := <-results
			samples[s.Seq-1] = s
		}
		update(func(s *Session) {
			s.Samples = samples
			s.RetainedSamples = len(samples)
			for _, p := range samples {
				s.Stats.Update(p)
			}
		})
		return ctx.Err()
	})
}
