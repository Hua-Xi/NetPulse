// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"errors"
	"net"
	"net/netip"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
)

func (a *App) cameraDevice(dev cctvprov.Device) cctvprov.Device {
	if dev.IP == "" || dev.MAC != "" {
		return dev
	}
	want, err := netip.ParseAddr(dev.IP)
	if err != nil {
		return dev
	}
	var found string
	for _, row := range a.DiscoveryLast().Devices {
		ip, err := netip.ParseAddr(row.IP)
		if err != nil || ip.Unmap() != want.Unmap() {
			continue
		}
		mac, err := net.ParseMAC(row.MAC)
		if err == nil && len(mac) == 6 {
			if found != "" && found != mac.String() {
				return dev
			}
			found = mac.String()
		}
	}
	dev.MAC = found
	return dev
}

func (a *App) CameraCredentialStatus(device cctvprov.Device) (cameradesk.CredentialStatus, error) {
	return cameradesk.Status(a.ctx, a.store, a.cameraDevice(device))
}

func (a *App) SaveCameraCredential(device cctvprov.Device, scope, user, password string) error {
	return cameradesk.SetCredential(a.ctx, a.store, a.cameraDevice(device), scope, cameradesk.Login{User: user, Password: password})
}

func (a *App) ClearCameraCredential(device cctvprov.Device, scope string) error {
	return cameradesk.ClearCredential(a.ctx, a.store, a.cameraDevice(device), scope)
}

func directCameraPrefixes() ([]netip.Prefix, error) {
	adapters, err := net.Interfaces()
	if err != nil {
		return nil, errors.New("无法读取本机网卡地址")
	}
	var prefixes []netip.Prefix
	for _, adapter := range adapters {
		if adapter.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, err := adapter.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addresses {
			prefix, err := netip.ParsePrefix(addr.String())
			if err == nil && prefix.Addr().Is4() {
				prefixes = append(prefixes, prefix.Masked())
			}
		}
	}
	return prefixes, nil
}

func cameraOffSubnet(ips []string, prefixes []netip.Prefix) []string {
	off := []string{}
	for _, ip := range ips {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !addr.Is4() {
			continue
		}
		direct := false
		for _, prefix := range prefixes {
			if prefix.Contains(addr) {
				direct = true
				break
			}
		}
		if !direct {
			off = append(off, ip)
		}
	}
	return off
}

func (a *App) CameraOffSubnet(ips []string) ([]string, error) {
	if len(ips) > 128 {
		return nil, errors.New("一次最多核对 128 台摄像头")
	}
	prefixes, err := directCameraPrefixes()
	if err != nil {
		return nil, err
	}
	return cameraOffSubnet(ips, prefixes), nil
}
