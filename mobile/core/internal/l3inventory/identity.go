// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"context"
	"encoding/binary"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"netpulse.mobile/internal/discovery"
)

// IdentityHints reuses short, read-only requests for already responding LAN targets.
func IdentityHints(ctx context.Context, addresses []string, source string) map[string]Device {
	ctx, cancel := context.WithTimeout(ctx, 1700*time.Millisecond)
	defer cancel()
	jobs := make(chan string)
	results := map[string]Device{}
	var lock sync.Mutex
	var wg sync.WaitGroup
	for range min(12, len(addresses)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for address := range jobs {
				ip, err := netip.ParseAddr(address)
				if err != nil || !ip.Is4() || (!ip.IsPrivate() && !ip.IsLinkLocalUnicast()) {
					continue
				}
				d := readIdentity(ctx, ip, source)
				if d.MAC != "" || d.Name != "" || d.Kind != "" || d.Model != "" || d.Serial != "" {
					lock.Lock()
					results[address] = d
					lock.Unlock()
				}
			}
		}()
	}
send:
	for _, address := range addresses {
		select {
		case jobs <- address:
		case <-ctx.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	return results
}

func readIdentity(ctx context.Context, ip netip.Addr, source string) Device {
	child, end := context.WithTimeout(ctx, 280*time.Millisecond)
	defer end()
	var nb, video Device
	var probes sync.WaitGroup
	probes.Add(2)
	go func() {
		defer probes.Done()
		q := nbQuery()
		if len(q) == 0 {
			return
		}
		name, mac, _ := nbStatus(udpRead(child, source, ip, 137, q), binary.BigEndian.Uint16(q))
		if name != "" || mac != "" {
			nb.Name, nb.MAC, nb.Kind = name, normalizedMAC(mac), "NetBIOS 主机"
			nb.Vendor = lookupVendor(nb.MAC)
		}
	}()
	go func() {
		defer probes.Done()
		q := discovery.InventoryONVIFProbe()
		if len(q) == 0 {
			return
		}
		for _, d := range discovery.Parse("ONVIF", udpRead(child, source, ip, 3702, q), ip.String()) {
			if d.IP == ip.String() {
				video.Model, video.Serial, video.Kind, video.Vendor = d.Model, d.Serial, d.Kind, d.Vendor
				break
			}
		}
	}()
	probes.Wait()
	if video.Kind != "" {
		nb.Kind = video.Kind
	}
	if video.Vendor != "" {
		nb.Vendor = video.Vendor
	}
	nb.Model, nb.Serial = video.Model, video.Serial
	return nb
}

func IdentifyKind(kind, vendor, model string, ports []int) string {
	if kind != "" && kind != "未识别" {
		return kind
	}
	text := strings.ToUpper(model)
	switch {
	case strings.HasPrefix(text, "DS-76"), strings.HasPrefix(text, "DS-77"), strings.HasPrefix(text, "DS-96"), strings.HasPrefix(text, "NVR"), strings.HasPrefix(text, "DHI-NVR"):
		return "录像机"
	case strings.HasPrefix(text, "DS-K"), strings.HasPrefix(text, "ASI"):
		return "门禁 / 人脸设备"
	case strings.HasPrefix(text, "DS-2"), strings.HasPrefix(text, "IPC"), strings.HasPrefix(text, "DH-IPC"):
		return "摄像机"
	case strings.Contains(vendor, "宇视"):
		return "监控设备"
	case slices.Contains(ports, 9100) || slices.Contains(ports, 631) || slices.Contains(ports, 515):
		return "网络打印机"
	case strings.Contains(vendor, "Synology") || strings.Contains(vendor, "QNAP") || strings.Contains(vendor, "群晖"):
		return "NAS 存储"
	case slices.Contains(ports, 445):
		return "文件共享主机"
	case strings.Contains(vendor, "Cisco") || strings.Contains(vendor, "MikroTik") || strings.Contains(vendor, "Ubiquiti") || strings.Contains(vendor, "华三"):
		return "交换机 / 路由器"
	case slices.Contains(ports, 554):
		return "视频设备"
	}
	return "未识别"
}
