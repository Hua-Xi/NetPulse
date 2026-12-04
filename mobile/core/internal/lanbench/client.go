// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"time"
)

type Progress struct {
	Ping    *Timing `json:"ping,omitempty"`
	Phase   string  `json:"phase"`
	Mbps    float64 `json:"mbps"`
	Elapsed float64 `json:"elapsed"`
	Total   int     `json:"total"`
}

func run(ctx context.Context, c Config, dest netip.AddrPort, phases []frame, progress func(Progress)) (result Result, failure error) {
	result.LimitMbps = c.LimitMbps
	source := net.ParseIP(c.Source)
	ctrl, err := dial(ctx, dest.String(), source)
	if err != nil {
		return result, fmt.Errorf("无法连接测速接收端，请核对地址、端口和防火墙: %w", err)
	}
	defer ctrl.Close()
	if local, ok := ctrl.LocalAddr().(*net.TCPAddr); ok {
		result.source = local.IP.String()
	}
	closeControl := context.AfterFunc(ctx, func() { _ = ctrl.Close() })
	defer closeControl()
	if err := ctrl.send(frame{Protocol: protocol, Kind: "open", PIN: c.PIN}); err != nil {
		return result, err
	}
	f, err := ctrl.require("ready")
	if err != nil {
		return result, err
	}
	if f.Protocol != protocol || len(f.Key) != 32 {
		return result, errors.New("对端测速协议不匹配")
	}
	link := echoLink{target: dest.String(), key: f.Key, source: source}
	defer link.close()
	var idle Timing
	baseline := time.Now()
	progress(Progress{Phase: "baseline", Total: 2})
	for i := range 4 {
		if err = wait(ctx, baseline.Add(time.Duration(i)*samplePeriod)); err != nil {
			return result, err
		}
		idle.add(link.sample(ctx))
	}
	if err = wait(ctx, baseline.Add(2*time.Second)); err != nil {
		return result, err
	}
	load := &liveTiming{}
	pingCtx, stopPing := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(samplePeriod)
		defer tick.Stop()
		for {
			select {
			case <-pingCtx.Done():
				return
			case <-tick.C:
				rtt, ok := link.sample(pingCtx)
				if pingCtx.Err() == nil {
					load.add(rtt, ok)
				}
			}
		}
	}()
	defer func() {
		stopPing()
		<-done
		timing := compareTiming(idle, load.read())
		result.Timing = &timing
	}()
	for _, p := range phases {
		_ = ctrl.SetDeadline(time.Now().Add(time.Duration(p.Seconds)*time.Second + 2*handshake))
		if err := ctrl.send(p); err != nil {
			return result, err
		}
		f, err := ctrl.require("phase")
		if err != nil {
			return result, err
		}
		raw, err := hex.DecodeString(f.Key)
		if err != nil || len(raw) != 16 {
			return result, errors.New("对端测速会话信息无效")
		}
		report := func(r Reading) {
			ping := load.read()
			progress(Progress{Phase: p.Phase, Mbps: r.Average, Elapsed: r.Seconds, Total: p.Seconds, Ping: &ping})
		}
		report(Reading{})
		switch p.Phase {
		case "udp":
			var key [16]byte
			copy(key[:], raw)
			sent, err := sendUDP(ctx, dest, source, p, key, report)
			if err != nil {
				return result, err
			}
			if sent == 0 {
				return result, errors.New("未能发送 UDP 测速包")
			}
			if err = wait(ctx, time.Now().Add(300*time.Millisecond)); err != nil {
				return result, err
			}
			if err = ctrl.send(frame{Kind: "udp-done", Sent: sent}); err != nil {
				return result, err
			}
			response, err := ctrl.require("udp-result")
			if err != nil {
				return result, err
			}
			if response.UDP == nil || response.UDP.Sent != sent {
				return result, errors.New("对端 UDP 统计不完整")
			}
			result.UDP = response.UDP
		case "download", "upload":
			r, err := runTCP(ctx, dest.String(), source, p, f.Key, report)
			if err != nil {
				return result, err
			}
			if p.Phase == "download" {
				result.Download = &r
			} else {
				result.Upload = &r
			}
		}
	}
	estimate(&result)
	return result, nil
}

type streamResult struct {
	bytes uint64
	err   error
}

func runTCP(ctx context.Context, target string, source net.IP, p frame, key string, progress func(Reading)) (Reading, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var bytes atomic.Uint64
	sockets := make([]wire, 0, p.Flows)
	defer func() {
		for _, s := range sockets {
			_ = s.Close()
		}
	}()
	setupDeadline := time.Now().Add(handshake)
	for range p.Flows {
		s, err := dial(ctx, target, source)
		if err != nil {
			return Reading{}, err
		}
		sockets = append(sockets, s)
		stop := context.AfterFunc(ctx, func() { _ = s.Close() })
		defer stop()
		_ = s.SetDeadline(setupDeadline)
		if err = s.send(frame{Kind: "stream", Protocol: protocol, Key: key}); err != nil {
			return Reading{}, err
		}
		if _, err = s.require("stream"); err != nil {
			return Reading{}, err
		}
	}
	finished := make(chan streamResult, p.Flows)
	start := time.Now()
	for _, s := range sockets {
		go func() { received, err := transferTCP(ctx, s, p, &bytes); finished <- streamResult{received, err} }()
	}
	tick := time.NewTicker(samplePeriod)
	defer tick.Stop()
	left := p.Flows
	lastTime := start
	var total, lastBytes uint64
	var r Reading
	var fault error
	record := func(now time.Time) {
		current := bytes.Load()
		rate := mbps(current-lastBytes, now.Sub(lastTime).Seconds())
		if lastTime.Equal(start) || rate < r.Minimum {
			r.Minimum = rate
		}
		if rate > r.Peak {
			r.Peak = rate
		}
		progress(Reading{Average: rate, Seconds: now.Sub(start).Seconds()})
		lastTime, lastBytes = now, current
	}
	for left > 0 {
		select {
		case done := <-finished:
			total += done.bytes
			left--
			if done.err != nil && fault == nil {
				fault = done.err
				cancel()
			}
		case <-tick.C:
			record(time.Now())
		}
	}
	if ctx.Err() != nil && fault == nil {
		fault = ctx.Err()
	}
	if fault != nil {
		return Reading{}, fault
	}
	end := time.Now()
	if end.Sub(lastTime) >= samplePeriod/2 || lastTime.Equal(start) {
		record(end)
	}
	r.Bytes, r.Seconds = total, end.Sub(start).Seconds()
	if r.Seconds < float64(p.Seconds)-.15 {
		return Reading{}, errors.New("对端提前关闭，测速结果不完整")
	}
	r.Average = mbps(r.Bytes, r.Seconds)
	return r, nil
}

func transferTCP(ctx context.Context, s wire, p frame, bytes *atomic.Uint64) (uint64, error) {
	defer s.Close()
	_ = s.SetDeadline(time.Now().Add(time.Duration(p.Seconds)*time.Second + handshake))
	if err := s.send(frame{Kind: "go"}); err != nil {
		return 0, err
	}
	if p.Phase == "download" {
		return receiveTCP(s, bytes)
	}
	if err := sendTCP(ctx, s, p, bytes); err != nil {
		return 0, err
	}
	receipt, err := s.require("received")
	return receipt.Bytes, err
}
