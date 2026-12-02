// SPDX-License-Identifier: GPL-3.0-only
package sessionbench

import "testing"

func TestEstimateCapacity(t *testing.T) {
	for _, test := range []struct {
		mode             string
		value, remaining int
		risk             string
	}{
		{"remaining", 300, 300, "充裕"}, {"used", 700, 300, "充裕"},
		{"remaining", 299, 299, "偏紧"}, {"remaining", 100, 100, "偏紧"},
		{"used", 901, 99, "接近耗尽"}, {"remaining", 0, 0, "接近耗尽"},
		{"used", 0, 1000, "充裕"},
	} {
		in := CapacityInput{Baseline: 1000, Value: test.value, Mode: test.mode, Scope: "A/办公", BaselineScope: "A/办公"}
		got, err := Estimate(in)
		if err != nil || got.Remaining != test.remaining || got.Used+got.Remaining != in.Baseline || got.Percent != float64(test.remaining)/10 || got.Risk != test.risk {
			t.Errorf("%+v: got %+v, %v", in, got, err)
		}
	}
}

func TestEstimateRejectsMismatchedReadings(t *testing.T) {
	valid := CapacityInput{Baseline: 500, Value: 200, Mode: "remaining", Scope: "A", BaselineScope: "A"}
	for _, mutate := range []func(*CapacityInput){
		func(i *CapacityInput) { i.Baseline = 0 }, func(i *CapacityInput) { i.Value = 501 },
		func(i *CapacityInput) { i.Value = -1 }, func(i *CapacityInput) { i.Mode = "simulated" },
		func(i *CapacityInput) { i.Scope = "B" }, func(i *CapacityInput) { i.Scope = " " },
	} {
		in := valid
		mutate(&in)
		if got, err := Estimate(in); err == nil || got != (CapacityResult{}) {
			t.Errorf("accepted %+v: %+v", in, got)
		}
	}
}

func TestCapacitySimulation(t *testing.T) {
	for _, test := range []struct {
		limit, target, step, peak, steps int
		fused                            bool
	}{
		{1200, 500, 200, 500, 3, false}, {501, 500, 100, 500, 5, false},
		{500, 500, 100, 400, 5, true}, {550, 2000, 100, 500, 6, true},
		{50, 500, 200, 0, 1, true}, {0, 500, 200, 0, 0, true},
	} {
		got, err := Simulate(SimulationInput{test.limit, test.target, test.step})
		if err != nil || got.Fused != test.fused || got.Peak != test.peak || got.Steps != test.steps || got.ElapsedSeconds != test.steps*2 || got.Reason == "" {
			t.Errorf("%+v: got %+v, %v", test, got, err)
		}
	}
	for _, in := range []SimulationInput{{-1, 500, 200}, {100, 0, 5}, {200, 500, 0}, {1_000_001, 5, 1}} {
		if _, err := Simulate(in); err == nil {
			t.Errorf("accepted %+v", in)
		}
	}
}
