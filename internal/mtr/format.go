package mtr

import (
	"encoding/json"
	"netpulse/internal/ping"
)

func (h Hop) MarshalJSON() ([]byte, error) {
	type wire Hop
	h.AvgMs = ping.RoundMetric(h.AvgMs)
	h.JitterMs = ping.RoundMetric(h.JitterMs)
	h.P95Ms = ping.RoundMetric(h.P95Ms)
	h.LossPct = ping.RoundMetric(h.LossPct)
	return json.Marshal(wire(h))
}
