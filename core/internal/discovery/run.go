package discovery

import (
	"context"
	"errors"
	"net"
	"netpulse.mobile/internal/network"
	oui "netpulse.mobile/internal/oui"
	"sort"
	"strings"
	"sync"
	"time"
)

func addRecord(records map[string]network.Device, v Device) {
	d, ok := records[v.IP]
	if !ok && len(records) >= 4096 {
		return
	}
	d.IP = v.IP
	d.State = "online"
	if d.Kind == "" {
		d.Kind = v.Kind
	} else if v.Kind != "" && d.Kind != v.Kind {
		d.Kind = "类型待核对"
	}
	if d.ManagementURL == "" {
		d.ManagementURL = v.ManagementURL
	}
	if v.Model != "" && (!network.ServiceName(v.Model) || d.Name == "") {
		d.Name = v.Model
	}
	if v.MAC != "" {
		d.MAC = v.MAC
	}
	if v.Vendor != "" {
		d.Vendor = v.Vendor
	}
	for _, pair := range [][2]*string{{&d.Serial, &v.Serial}, {&d.Firmware, &v.Firmware}, {&d.Mask, &v.Mask}, {&d.DefaultGateway, &v.DefaultGateway}, {&d.DHCP, &v.DHCP}, {&d.BootTime, &v.BootTime}, {&d.Activation, &v.Activation}, {&d.ResetAbility, &v.ResetAbility}, {&d.HTTPPort, &v.HTTPPort}, {&d.SDKPort, &v.SDKPort}} {
		if *pair[1] != "" {
			*pair[0] = *pair[1]
		}
	}

	for _, p := range v.Protocols {
		if !strings.Contains(d.Method, p) {
			if d.Method != "" {
				d.Method += " / "
			}
			d.Method += p
		}
	}
	records[v.IP] = d
}

func Run(ctx context.Context, local string) (network.Report, error) {
	return RunOnInterface(ctx, local, nil)
}

func RunOnInterface(ctx context.Context, local string, nic *net.Interface) (network.Report, error) {
	ip := net.ParseIP(local).To4()
	if ip == nil {
		return network.Report{}, errors.New("请连接局域网，并选择本机 IPv4 网卡")
	}
	if nic == nil {
		ifs, _ := net.Interfaces()
		for i := range ifs {
			as, _ := ifs[i].Addrs()
			for _, a := range as {
				p, _, _ := net.ParseCIDR(a.String())
				if p.Equal(ip) {
					nic = &ifs[i]
					break
				}
			}
		}
	}
	pp, e := probes()
	if e != nil {
		return network.Report{}, e
	}
	ctx, stop := context.WithTimeout(ctx, 3200*time.Millisecond)
	defer stop()
	records := map[string]network.Device{}
	r := network.Report{Devices: []network.Device{}, Warnings: []string{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	record := func(v Device) {
		mu.Lock()
		defer mu.Unlock()
		addRecord(records, v)
	}
	for _, p := range pp {
		wg.Add(1)
		go func(p probe) {
			defer wg.Done()
			if e := exchange(ctx, nic, ip, p, record); e != nil && ctx.Err() == nil {
				mu.Lock()
				r.Warnings = append(r.Warnings, p.name+"："+e.Error())
				mu.Unlock()
			}
		}(p)
	}
	wg.Wait()
	neighbors := network.Neighbors()
	for _, d := range records {
		if d.MAC == "" {
			d.MAC = neighbors[d.IP]
		}
		if d.Vendor == "" && d.MAC != "" {
			d.Vendor = oui.LookupVendor(d.MAC)
		}
		r.Devices = append(r.Devices, d)
	}
	sort.Slice(r.Devices, func(i, j int) bool { return r.Devices[i].IP < r.Devices[j].IP })
	sort.Strings(r.Warnings)
	return r, nil
}
