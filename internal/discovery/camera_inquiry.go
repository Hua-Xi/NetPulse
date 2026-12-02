package discovery

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// ConfirmCamera uses discovery only. The caller supplies the management address;
// an advertisement can never redirect an authenticated operation to another host.
func ConfirmCamera(ctx context.Context, index int, protocol, ip, hardware string) error {
	want := mac(hardware)
	if want == "" || address(ip) == "" || (protocol != "SADP" && protocol != "DHIP") {
		return errors.New("请从发现结果选择带 IP 和 MAC 的摄像头")
	}
	n, err := net.InterfaceByIndex(index)
	if err != nil {
		return errors.New("请选择连接摄像头的网卡")
	}
	addrs, err := n.Addrs()
	if err != nil {
		return err
	}
	var local net.IP
	for _, a := range addrs {
		host, _, e := net.ParseCIDR(a.String())
		if e == nil && host.To4() != nil {
			local = host.To4()
			break
		}
	}
	if local == nil {
		return errors.New("这张网卡没有 IPv4 地址")
	}
	list, err := probes()
	if err != nil {
		return err
	}
	found := false
	conflict := false
	for _, p := range list {
		if p.name != protocol {
			continue
		}
		window, stop := context.WithTimeout(ctx, 1500*time.Millisecond)
		err = exchange(window, n, local, p, func(d Device) {
			if d.IP == ip && d.MAC == want {
				found = true
			}
			if (d.IP == ip && d.MAC != "" && d.MAC != want) || (d.MAC == want && d.IP != ip) {
				conflict = true
			}
		})
		stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return errors.New("网卡未能完成设备发现，请检查网线、网卡选择与组播设置")
		}
	}
	if conflict {
		return errors.New("同一地址或 MAC 收到不同设备信息，请先排查地址冲突")
	}
	if !found {
		return errors.New("没有收到所选 IP 和 MAC 的发现回包，请核对网卡并重新发现设备")
	}
	return nil
}

// ScanRecoveryCameras only enumerates families supported by the built-in recovery picker.
func ScanRecoveryCameras(ctx context.Context, index int) ([]Device, error) {
	return scanCameraProbes(ctx, index, true)
}

func ScanCameras(ctx context.Context, index int) ([]Device, error) {
	return scanCameraProbes(ctx, index, false)
}

func scanCameraProbes(ctx context.Context, index int, recoveryOnly bool) ([]Device, error) {
	ads, e := Adapters()
	if e != nil {
		return nil, e
	}
	list, e := probes()
	if e != nil {
		return nil, e
	}
	type result struct {
		devices []Device
		err     error
	}
	out := make(chan result)
	var wg sync.WaitGroup
	for _, ad := range ads {
		if index != 0 && index != ad.Index || len(ad.Prefixes) == 0 {
			continue
		}
		n, e := net.InterfaceByIndex(ad.Index)
		if e != nil {
			continue
		}
		local, _, e := net.ParseCIDR(ad.Prefixes[0])
		if e != nil {
			continue
		}
		for _, p := range list {
			if p.name == "SSDP" || p.name == "mDNS" || (recoveryOnly && p.name != "SADP" && p.name != "DHIP") {
				continue
			}
			wg.Add(1)
			go func(n *net.Interface, local net.IP, p probe) {
				defer wg.Done()
				window, stop := context.WithTimeout(ctx, 2*time.Second)
				defer stop()
				seen := map[string]Device{}
				err := exchange(window, n, local, p, func(d Device) {
					if p.name == "ONVIF" && !onvifCameraURL(d.URLs) {
						return
					}
					if d.IP != "" && (!recoveryOnly || d.MAC != "") && len(seen) < 256 {
						d.Interface = n.Index
						key := d.MAC + "/" + d.IP
						if old, ok := seen[key]; ok {
							retainCameraFields(&d, old)
						}
						seen[key] = d
					}
				})
				r := result{err: err}
				for _, d := range seen {
					r.devices = append(r.devices, d)
				}
				out <- r
			}(n, local, p)
		}
	}
	go func() { wg.Wait(); close(out) }()
	ok := false
	var incomplete bool
	rows := map[string]Device{}
	for r := range out {
		if r.err == nil {
			ok = true
		} else {
			incomplete = true
		}
		for _, d := range r.devices {
			key := fmt.Sprintf("%d/%s/%s", d.Interface, d.MAC, d.IP)
			if old, exists := rows[key]; exists {
				retainCameraFields(&d, old)
				d.Protocols = unique(old.Protocols, d.Protocols)
				d.URLs = unique(old.URLs, d.URLs)
				if d.Model == "" {
					d.Model = old.Model
				}
				if d.Mask == "" {
					d.Mask = old.Mask
				}
				if d.Activation == "" {
					d.Activation = old.Activation
				}
				if d.Vendor == "" {
					d.Vendor = old.Vendor
				}
			}
			rows[key] = d
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !ok && len(rows) == 0 {
		return nil, errors.New("没有可用的摄像头发现网卡，请检查网线和本机 UDP 端口占用")
	}
	devices := make([]Device, 0, len(rows))
	// WS-Discovery often omits a MAC. Enrich a unique matching record and keep
	// genuinely conflicting MAC identities separate.
	type ipKey struct {
		index int
		ip    string
	}
	withMAC := map[ipKey][]string{}
	for key, d := range rows {
		if d.MAC != "" {
			k := ipKey{d.Interface, d.IP}
			withMAC[k] = append(withMAC[k], key)
		}
	}
	for key, d := range rows {
		if d.MAC != "" {
			continue
		}
		known := withMAC[ipKey{d.Interface, d.IP}]
		if len(known) == 0 {
			continue
		}
		if len(known) == 1 {
			old := rows[known[0]]
			retainCameraFields(&old, d)
			old.Protocols = unique(old.Protocols, d.Protocols)
			old.URLs = unique(old.URLs, d.URLs)
			if old.Model == "" {
				old.Model = d.Model
			}
			if old.Vendor == "" {
				old.Vendor = d.Vendor
			}
			rows[known[0]] = old
		}
		delete(rows, key)
	}
	for _, d := range rows {
		sort.Strings(d.Protocols)
		devices = append(devices, d)
	}
	sort.Slice(devices, func(i, j int) bool {
		a, b := devices[i], devices[j]
		if a.Interface != b.Interface {
			return a.Interface < b.Interface
		}
		if a.IP != b.IP {
			return a.IP < b.IP
		}
		return a.MAC < b.MAC
	})
	if incomplete && !recoveryOnly {
		return devices, errors.New("部分摄像头发现协议未完成")
	}
	return devices, nil
}

func onvifCameraURL(endpoints []string) bool {
	for _, s := range endpoints {
		u, err := url.Parse(s)
		if err == nil && strings.HasPrefix(strings.ToLower(u.Path), "/onvif/") {
			return true
		}
	}
	return false
}
