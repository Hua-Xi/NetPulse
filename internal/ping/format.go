package ping

import (
	"encoding/json"
	"math"
)

// RoundMetric rounds exported measurements while leaving accumulators intact.
func RoundMetric(x float64) float64 { return math.Round(x*100) / 100 }

func (s Stats) MarshalJSON() ([]byte, error) {
	type wire Stats
	s.AvgMs = RoundMetric(s.AvgMs)
	s.JitterMs = RoundMetric(s.JitterMs)
	s.P95Ms = RoundMetric(s.P95Ms)
	s.LossPct = RoundMetric(s.LossPct)
	return json.Marshal(wire(s))
}
