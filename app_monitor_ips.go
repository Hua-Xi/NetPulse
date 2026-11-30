package main

import "netpulse/internal/monitor"

func (a *App) ImportMonitorIPs(text string) ([]monitor.Target, error) { return monitor.ParseIPs(text) }
