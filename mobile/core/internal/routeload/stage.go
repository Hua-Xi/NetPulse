// SPDX-License-Identifier: GPL-3.0-only

package routeload

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"syscall"
	"time"
)

type stageOutcome uint8

const (
	success stageOutcome = iota
	delay
	shortFailure
	udpLoss
	watchFailure
	clientLimit
	receiverLimit
	peerLimit
	underDelivered
	manualStop
)

const localReason = "测试设备自身连接数已达上限"
const localAdvice = "能确认的结果仅到上一稳定档。可换连接余量更大的测试设备复测。"

func (o stageOutcome) reason() string {
	switch o {
	case delay:
		return "复核后延迟持续升高"
	case shortFailure:
		return "复核后新建连接持续失败"
	case udpLoss:
		return "复核后小包持续丢失"
	case watchFailure:
		return "伴随业务连续失联或变慢"
	case clientLimit:
		return localReason
	case receiverLimit:
		return "接收端触发自身保护限额"
	case peerLimit:
		return "疑似触发企业路由或防火墙的单机连接数保护"
	case underDelivered:
		return "该档未达到预设负载"
	case manualStop:
		return "测试已手动停止"
	default:
		return ""
	}
}

func (o stageOutcome) advice() string {
	switch o {
	case delay:
		return "核对路由器的带载排队、并发限制和上联口，再在维护窗口复测。"
	case shortFailure:
		return "核对路由防火墙、连接数保护和对端日志。"
	case udpLoss:
		return "先核对无线干扰、链路质量和中间设备 UDP 规则。"
	case watchFailure:
		return "优先检查电视墙或核心业务链路，业务恢复后再测。"
	case clientLimit:
		return localAdvice
	case receiverLimit:
		return "可用更高规格的测试接收端复测。本轮只确认到上一稳定档。"
	case peerLimit:
		return "整网实际可带台数可能更多，请核对设备策略后分不同发起端复测。"
	case underDelivered:
		return "该档未计入稳定台数。检查发起端、接收端和网口吞吐后复测。"
	case manualStop:
		return "需要时可重新测一轮。"
	default:
		return ""
	}
}

func (o stageOutcome) lowerBound() bool {
	return o == clientLimit || o == receiverLimit || o == peerLimit || o == underDelivered || o == manualStop
}

func (o stageOutcome) feel() string {
	switch o {
	case delay, shortFailure, watchFailure:
		return "明显卡顿"
	case udpLoss:
		return "丢包停机"
	case clientLimit, receiverLimit, peerLimit, underDelivered, manualStop:
		return "未完成"
	default:
		return "流畅"
	}
}

func localLimit(err error) bool {
	return errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE) ||
		errors.Is(err, syscall.EADDRNOTAVAIL) || errors.Is(err, syscall.EADDRINUSE) ||
		errors.Is(err, syscall.Errno(10024)) || errors.Is(err, syscall.Errno(10048)) ||
		errors.Is(err, syscall.Errno(10049))
}

func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.Errno(10061))
}

type samples struct {
	rtt                  []time.Duration
	probes, failed       int
	echoes, lost         int
	holdFailed, rejected int
	downBytes, upBytes   int64
	watchBad             int
}

type stageSamples struct {
	mu            sync.Mutex
	total, window samples
	holds         []io.Closer
	stop          chan stageOutcome
	receiverQuota int
	hadWarning    bool
	heldBefore    int
}

func (s *stageSamples) add(ctx context.Context, err error, record func(*samples)) {
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if localLimit(err) {
		s.abort(clientLimit)
	} else if errors.Is(err, ErrPeerLimit) {
		s.receiverQuota++
		if s.receiverQuota >= 3 {
			s.abort(receiverLimit)
		}
	}
	record(&s.total)
	record(&s.window)
}

func (s *stageSamples) abort(outcome stageOutcome) {
	select {
	case s.stop <- outcome:
	default:
	}
}

func (s *stageSamples) hold(ctx context.Context, socket io.Closer, err error) {
	if err == nil && socket != nil {
		s.mu.Lock()
		s.holds = append(s.holds, socket)
		s.mu.Unlock()
		return
	}
	s.add(ctx, err, func(v *samples) {
		v.holdFailed++
		if refused(err) {
			v.rejected++
		}
	})
}

func (s *stageSamples) resetWindow() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hadWarning = true
	s.window = samples{watchBad: s.window.watchBad}
}

func (s *stageSamples) threshold(extreme bool, baseline time.Duration) stageOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := &s.window
	threshold := v.threshold(extreme, baseline)
	held := s.heldBefore + len(s.holds)
	if held >= 100 && held%100 == 0 && v.rejected >= 3 && len(v.rtt) >= 3 && threshold != delay && threshold != watchFailure {
		return peerLimit
	}
	return threshold
}

func (s samples) threshold(extreme bool, baseline time.Duration) stageOutcome {
	if s.watchBad >= 2 {
		return watchFailure
	}
	rtt := p90(s.rtt)
	multiplier, relativeMin, absolute := 2.5, 40*time.Millisecond, 100*time.Millisecond
	failRate, lossRate := .01, .02
	if extreme {
		multiplier, relativeMin, absolute = 3, 60*time.Millisecond, 150*time.Millisecond
		failRate, lossRate = .02, .03
	}
	if rtt > absolute || (rtt > relativeMin && float64(rtt) > float64(baseline)*multiplier) {
		return delay
	}
	if s.failed >= 3 && float64(s.failed) > float64(s.probes)*failRate {
		return shortFailure
	}
	if s.lost >= 3 && float64(s.lost) > float64(s.echoes)*lossRate {
		return udpLoss
	}
	return success
}

func p90(data []time.Duration) time.Duration {
	if len(data) == 0 {
		return 0
	}
	sorted := slices.Clone(data)
	slices.Sort(sorted)
	return sorted[(len(sorted)*9+9)/10-1]
}

func (s samples) row(devices int, outcome stageOutcome, hadWarning bool) Row {
	row := Row{Devices: devices, Feel: outcome.feel()}
	if hadWarning && outcome == success {
		row.Feel = "有点卡"
	}
	if len(s.rtt) > 0 {
		rtt := float64(p90(s.rtt)) / float64(time.Millisecond)
		row.RTTMs = &rtt
	}
	if s.echoes > 0 {
		loss := 100 * float64(s.lost) / float64(s.echoes)
		row.LossPct = &loss
	}
	return row
}

func (test *run) stage(ctx context.Context, profile scenario, devices, limitMbps int, extreme bool, clock timing, onWarning, onRecovery func()) (Row, stageOutcome) {
	stageCtx, stop := context.WithCancel(ctx)
	start := time.Now()
	s := stageSamples{heldBefore: len(test.holds), stop: make(chan stageOutcome, 1)}
	var workers sync.WaitGroup
	launch := func(fn func()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			fn()
		}()
	}
	wantHolds := max(0, devices*profile.long-len(test.holds))
	launch(func() {
		// Retry rejected opens slowly in the current stage. Keep already working
		// connections through both the ramp and the gaps between stages.
		test.openHolds(stageCtx, &s, start, wantHolds, clock)
	})
	probeRate, echoRate := devices*profile.short, devices*profile.packets
	launch(func() {
		paced(stageCtx, start, 0, probeRate, 64, clock, func(op context.Context) {
			rtt, err := test.wire.Probe(op)
			s.add(stageCtx, err, func(v *samples) {
				v.probes++
				if err == nil && rtt > 0 {
					v.rtt = append(v.rtt, rtt)
				} else {
					v.failed++
				}
			})
		})
	})
	launch(func() {
		paced(stageCtx, start, 0, echoRate, 48, clock, func(op context.Context) {
			_, err := test.wire.Echo(op)
			s.add(stageCtx, err, func(v *samples) {
				v.echoes++
				if err != nil {
					v.lost++
				}
			})
		})
	})
	upRate, downRate := burstRates(profile, devices, limitMbps)
	launch(func() { test.bursts(stageCtx, &s, false, upRate, limitMbps > 0, clock) })
	launch(func() { test.bursts(stageCtx, &s, true, downRate, limitMbps > 0, clock) })
	if test.watch != nil {
		launch(func() { test.guard(stageCtx, &s, clock) })
	}

	outcome := waitForStage(stageCtx, &s, start, extreme, test.baseline, clock, onWarning, onRecovery)
	stop()
	workers.Wait()
	select {
	case fault := <-s.stop:
		outcome = fault
	default:
	}
	test.holds = append(test.holds, s.holds...)
	if outcome == success {
		if s.total.holdFailed >= 3 && s.total.rejected >= 3 && len(test.holds) >= 100 &&
			len(test.holds)%100 == 0 && len(test.holds) < devices*profile.long &&
			len(s.total.rtt) >= 3 && !s.hadWarning {
			outcome = peerLimit
		} else if len(test.holds) < devices*profile.long ||
			!delivered(s.total, probeRate, echoRate, downRate, upRate, clock.stage) {
			outcome = underDelivered
		}
	}
	return s.total.row(devices, outcome, s.hadWarning), outcome
}

func burstRates(profile scenario, devices, limitMbps int) (up, down int) {
	total := devices * profile.peakKbps * 125
	if limitMbps > 0 {
		total = min(total, limitMbps*bytesPerMbps)
	}
	up = total * profile.uploadPercent / 100
	return up, total - up
}

const burstDutyPercent = 35
const minDelivery = .75

func delivered(s samples, probeRate, echoRate, downRate, upRate int, duration time.Duration) bool {
	seconds := duration.Seconds()
	// Leave room for scheduler jitter and partially completed requests, but do
	// not present a starved tester/receiver as a stable device count.
	burstSeconds := seconds * burstDutyPercent / 100
	return s.probes >= int(minDelivery*seconds*float64(probeRate)) &&
		s.echoes >= int(minDelivery*seconds*float64(echoRate)) &&
		s.downBytes >= int64(minDelivery*burstSeconds*float64(downRate)) &&
		s.upBytes >= int64(minDelivery*burstSeconds*float64(upRate))
}

func waitForStage(ctx context.Context, stats *stageSamples, start time.Time, extreme bool, baseline time.Duration, clock timing, warn, recover func()) stageOutcome {
	ticker := time.NewTicker(clock.sample)
	defer ticker.Stop()
	end := start.Add(clock.stage)
	var review time.Time
	for {
		select {
		case <-ctx.Done():
			return manualStop
		case fault := <-stats.stop:
			return fault
		case now := <-ticker.C:
			outcome := stats.threshold(extreme, baseline)
			if !review.IsZero() {
				if now.Before(review) {
					continue
				}
				if outcome != success {
					return outcome
				}
				review = time.Time{}
				stats.resetWindow()
				recover()
			} else if outcome != success {
				review = now.Add(clock.confirm)
				stats.resetWindow()
				warn()
				continue
			}
			if !now.Before(end) {
				return success
			}
		}
	}
}

func (test *run) guard(ctx context.Context, s *stageSamples, clock timing) {
	for sleep(ctx, 5*clock.sample) {
		op, cancel := context.WithTimeout(ctx, clock.timeout)
		rtt, err := test.watch(op)
		cancel()
		bad := err != nil || rtt > 60*time.Millisecond && float64(rtt) > 3*float64(test.watchBase)
		s.add(ctx, err, func(v *samples) {
			if bad {
				v.watchBad++
			} else {
				v.watchBad = 0
			}
		})
	}
}

func (test *run) openHolds(ctx context.Context, s *stageSamples, start time.Time, missing int, clock timing) {
	if missing == 0 {
		return
	}
	rate := int(float64(missing) / clock.ramp.Seconds())
	paced(ctx, start, missing, max(1, rate), 64, clock, func(op context.Context) {
		socket, err := test.wire.Hold(op)
		s.hold(ctx, socket, err)
	})
	// Open a small number of additional sockets if normal transient failures
	// left a gap. A repeating rejection becomes evidence, never unlimited churn.
	for attempt := 0; attempt < 6 && ctx.Err() == nil; attempt++ {
		s.mu.Lock()
		enough := len(s.holds) >= missing
		s.mu.Unlock()
		if enough || !sleep(ctx, clock.sample) {
			return
		}
		op, cancel := context.WithTimeout(ctx, clock.timeout)
		socket, err := test.wire.Hold(op)
		cancel()
		s.hold(ctx, socket, err)
	}
}

func paced(ctx context.Context, start time.Time, total, rate, concurrency int, clock timing, op func(context.Context)) {
	var group sync.WaitGroup
	jobs := make(chan struct{}, concurrency)
	for range concurrency {
		group.Add(1)
		go func() {
			defer group.Done()
			for range jobs {
				if ctx.Err() != nil {
					return
				}
				attempt, cancel := context.WithTimeout(ctx, clock.timeout)
				op(attempt)
				cancel()
			}
		}()
	}
	defer func() { close(jobs); group.Wait() }()
	ticker := time.NewTicker(clock.tick)
	defer ticker.Stop()
	allocated := 0
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			due := int(now.Sub(start).Seconds() * float64(rate))
			if total > 0 {
				due = min(due, total)
			}
			// Limit catch-up after a scheduler pause. Finite ramps keep unqueued
			// work due on the next tick without growing the queue or worker pool.
			capPerTick := 1 + int(2*clock.tick.Seconds()*float64(rate))
		dispatch:
			for range min(capPerTick, due-allocated) {
				select {
				case jobs <- struct{}{}:
					allocated++
				default:
					break dispatch
				}
			}
			if total == 0 {
				// Continuous probes represent the current interval. Discard missed
				// samples rather than replaying them as a later traffic spike.
				allocated = due
			} else if allocated == total {
				return
			}
		}
	}
}

func (test *run) bursts(ctx context.Context, s *stageSamples, download bool, rate int, paced bool, clock timing) {
	cycle := min(time.Second, clock.stage/5)
	active := cycle * burstDutyPercent / 100
	budget := int(active.Seconds() * float64(rate))
	timeout := max(active, 2*clock.timeout)
	bytesPerSec := 0
	if paced {
		bytesPerSec = rate
	}
	for next := time.Now(); ctx.Err() == nil; next = next.Add(cycle) {
		if now := time.Now(); now.Sub(next) >= cycle {
			next = now
		}
		if !sleep(ctx, time.Until(next)) {
			return
		}
		cycleEnd := next.Add(cycle)
		for remaining := budget; remaining > 0 && ctx.Err() == nil; {
			now := time.Now()
			if !now.Before(cycleEnd) {
				break
			}
			// Use one connection per window unless the wire payload limit
			// requires splitting. Handshake time comes from the cycle budget.
			chunk := min(remaining, maxBurst)
			deadline := now.Add(timeout)
			if deadline.After(cycleEnd) {
				deadline = cycleEnd
			}
			op, cancel := context.WithDeadline(ctx, deadline)
			err := test.wire.Burst(op, download, chunk, bytesPerSec)
			cancel()
			s.add(ctx, err, func(v *samples) {
				if err == nil {
					if download {
						v.downBytes += int64(chunk)
					} else {
						v.upBytes += int64(chunk)
					}
				}
			})
			if err != nil {
				break
			}
			remaining -= chunk
		}
	}
}
