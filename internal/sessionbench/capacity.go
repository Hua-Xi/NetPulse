// SPDX-License-Identifier: GPL-3.0-only
package sessionbench

import (
	"errors"
	"strings"
)

// A scope identifies the same site and scenario for both readings.
type CapacityInput struct {
	Baseline      int    `json:"baseline"`
	Value         int    `json:"value"`
	Mode          string `json:"mode"` // "used" from a counter, or "remaining" from a reading.
	BaselineScope string `json:"baselineScope"`
	Scope         string `json:"scope"`
}

type CapacityResult struct {
	Baseline  int     `json:"baseline"`
	Remaining int     `json:"remaining"`
	Used      int     `json:"used"`
	Percent   float64 `json:"percent"` // Percentage remaining, on the 0..100 scale.
	Risk      string  `json:"risk"`
}

// Estimate accepts an operator's baseline and reading from the same session
// table. Counts of successful probes and simulated counts are separate data.
func Estimate(in CapacityInput) (CapacityResult, error) {
	scope := strings.TrimSpace(in.Scope)
	if scope == "" || scope != strings.TrimSpace(in.BaselineScope) {
		return CapacityResult{}, errors.New("请选择相同现场和场景的基准与读数")
	}
	if in.Baseline <= 0 {
		return CapacityResult{}, errors.New("基准上限必须大于零")
	}
	if in.Value < 0 || in.Value > in.Baseline {
		return CapacityResult{}, errors.New("当前读数须在零与基准上限之间，请核对采样范围")
	}
	remaining := in.Value
	switch in.Mode {
	case "remaining":
	case "used":
		remaining = in.Baseline - in.Value
	default:
		return CapacityResult{}, errors.New("请选择已用会话数或剩余可用会话数")
	}

	percent := 100 * float64(remaining) / float64(in.Baseline)
	risk := "充裕"
	switch {
	case percent < 10:
		risk = "接近耗尽"
	case percent < 30:
		risk = "偏紧"
	}
	return CapacityResult{Baseline: in.Baseline, Remaining: remaining, Used: in.Baseline - remaining, Percent: percent, Risk: risk}, nil
}

type SimulationInput struct {
	Limit  int `json:"limit"`  // Available slots in the model, including a canary.
	Target int `json:"target"` // Desired simulated session count.
	Step   int `json:"step"`   // Simulated sessions added every two seconds.
}

type SimulationResult struct {
	Peak           int    `json:"peak"`  // Last completed stage with room for an independent canary.
	Steps          int    `json:"steps"` // Number of attempted stages, including a fused final stage.
	ElapsedSeconds int    `json:"elapsedSeconds"`
	Fused          bool   `json:"fused"`
	Reason         string `json:"reason"`
}

// Simulate computes a two-second staircase using arithmetic. A step is stable
// only if one more slot can accept the model's canary. No sockets or timers
// are involved. Unchanged plateaus have the same outcome at each 500 ms check.
func Simulate(in SimulationInput) (SimulationResult, error) {
	const maxSlots = 1_000_000
	if in.Limit < 0 || in.Limit > maxSlots || in.Target < 1 || in.Target > maxSlots || in.Step < 1 || in.Step > maxSlots {
		return SimulationResult{}, errors.New("模拟容量须为 0 至 100 万，目标与步长须为 1 至 100 万的整数")
	}
	if in.Limit == 0 {
		return SimulationResult{Fused: true, Reason: "初始金丝雀没有可用会话槽，模拟已停止"}, nil
	}
	if in.Target >= in.Limit {
		stableSteps := (in.Limit - 1) / in.Step
		attempts := stableSteps + 1
		return SimulationResult{
			Peak: stableSteps * in.Step, Steps: attempts, ElapsedSeconds: attempts * 2,
			Fused: true, Reason: "达到模拟容量，金丝雀无法建立；已记录上一个稳定台阶",
		}, nil
	}
	steps := (in.Target + in.Step - 1) / in.Step
	return SimulationResult{Peak: in.Target, Steps: steps, ElapsedSeconds: steps * 2, Reason: "已达到模拟目标"}, nil
}
