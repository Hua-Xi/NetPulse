// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"netpulse/internal/lanbench"
	"netpulse/internal/ping"
	"time"
)

func (a *App) LanBenchStatus() lanbench.Status { return a.lanBench.Status() }

func (a *App) LanBenchReceive(ip string) error {
	return a.lanBench.StartReceiver(ip, lanbench.DefaultPort)
}

func (a *App) LanBenchStopReceiver() { a.lanBench.StopReceiver() }

func (a *App) LanBenchStart(config lanbench.Config) error {
	return a.lanBench.StartGuarded(config, lanBenchEcho)
}

func (a *App) LanBenchStop() { a.lanBench.Stop() }

func lanBenchEcho(ctx context.Context, source, ip string) (time.Duration, error) {
	result := ping.Probe(ctx, ping.Config{Target: ip, Address: ip, Source: source, Protocol: "icmp", TimeoutMS: 375, Count: 1}, 1)
	if result.Status != "success" {
		return 0, errors.New("ICMP 未回应")
	}
	return time.Duration(result.RTTMs * float64(time.Millisecond)), nil
}
