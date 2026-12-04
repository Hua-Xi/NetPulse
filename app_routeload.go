// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"time"

	"netpulse/internal/routeload"
)

func (a *App) RouteLoadStatus() routeload.Status {
	return a.routeLoad.View(routeLoadAddresses(), a.routeLoadBaseline())
}

func (a *App) RouteLoadReceive(ip string) error {
	if !routeLoadOwns(ip) {
		return errors.New("接收地址已变化，请重选本机 IPv4")
	}
	return a.routeLoad.Receive(ip)
}

func (a *App) RouteLoadStopReceiver() { a.routeLoad.StopReceiver() }
func (a *App) RouteLoadStop()         { a.routeLoad.Stop() }
func (a *App) RouteLoadSaveBaseline() error {
	return a.routeLoad.SaveBaseline(a.routeLoadBaseline())
}

func (a *App) RouteLoadStart(q routeload.Request) error {
	if !routeLoadOwns(q.Source) {
		return errors.New("请选择当前连接现场网络的网卡")
	}
	report := a.CheckEnvironment()
	var link routeload.Link
	var gateway routeload.Watch
	for _, nic := range report.Interfaces {
		for _, addr := range nic.Addresses {
			prefix, err := netip.ParsePrefix(addr)
			if err != nil || prefix.Addr().String() != q.Source {
				continue
			}
			link = routeload.Link{
				Prefix: prefix, WiFi: nic.Wireless, Speed: nic.LinkSpeedMbps,
				Virtual: routeload.VirtualLink(nic.Name, q.Source),
			}
			for _, ip := range nic.Gateways {
				if routeload.PrivateIPv4(ip) {
					gateway = routeLoadEcho(q.Source, ip)
					break
				}
			}
		}
	}
	if report.PreferredLink != nil && routeload.VirtualLink(report.PreferredLink.Name, report.PreferredLink.Source) {
		link.Virtual = true
	}
	return a.routeLoad.Start(q, link, false, routeLoadEcho(q.Source, q.Guard), gateway, a.routeLoadBaseline())
}

func routeLoadEcho(source, target string) routeload.Watch {
	if !routeload.PrivateIPv4(target) {
		return nil
	}
	return func(ctx context.Context) (time.Duration, error) { return lanBenchEcho(ctx, source, target) }
}

func (a *App) routeLoadBaseline() string {
	if a.dataDir == "" {
		return ""
	}
	return filepath.Join(a.dataDir, "routeload-baseline.json")
}

func routeLoadAddresses() []string {
	var addresses []string
	interfaces, _ := net.Interfaces()
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 {
			continue
		}
		values, _ := nic.Addrs()
		for _, v := range values {
			ip, _, _ := strings.Cut(v.String(), "/")
			if routeload.PrivateIPv4(ip) {
				addresses = append(addresses, ip)
			}
		}
	}
	return addresses
}

func routeLoadOwns(ip string) bool {
	for _, local := range routeLoadAddresses() {
		if ip == local {
			return true
		}
	}
	return false
}
