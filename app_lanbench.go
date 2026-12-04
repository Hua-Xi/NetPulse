// SPDX-License-Identifier: GPL-3.0-only
package main

import "netpulse/internal/lanbench"

func (a *App) LanBenchStatus() lanbench.Status { return a.lanBench.Status() }

func (a *App) LanBenchReceive(ip string) error {
	return a.lanBench.StartReceiver(ip, lanbench.DefaultPort)
}

func (a *App) LanBenchStopReceiver() { a.lanBench.StopReceiver() }

func (a *App) LanBenchStart(config lanbench.Config) error { return a.lanBench.Start(config) }

func (a *App) LanBenchStop() { a.lanBench.Stop() }
