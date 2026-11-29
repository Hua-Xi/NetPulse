package mtr

import (
	"netpulse/internal/ping"
	"testing"
)

func TestHopStatistics(t *testing.T) {
	h := Hop{TTL: 1, Address: "*"}
	h.update(ping.Sample{Status: "ttl_expired", Address: "192.0.2.1", RTTMs: 10, Responded: true})
	h.update(ping.Sample{Status: "timeout"})
	h.update(ping.Sample{Status: "ttl_expired", Address: "192.0.2.1", RTTMs: 20, Responded: true})
	if h.Sent != 3 || h.Received != 2 || h.AvgMs != 15 || h.P95Ms != 20 || h.JitterMs != 10 || h.Reached || h.Address != "192.0.2.1" {
		t.Fatalf("%+v", h)
	}
	// A local error with an unreachable code does not invent a router response.
	h.update(ping.Sample{Status: "unreachable", Address: "192.0.2.99", Responded: false})
	if h.Received != 2 || h.Address != "192.0.2.1" {
		t.Fatal("counted a locally generated error as a response")
	}
}

func TestValidation(t *testing.T) {
	for _, c := range []Config{{Target: "127.0.0.1", MaxHops: 65}, {Target: "127.0.0.1", MaxHops: -1}, {Target: "127.0.0.1", Count: -1}} {
		if Validate(c) == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}
