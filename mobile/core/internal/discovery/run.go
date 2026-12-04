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

type observationKey struct {
	ip, mac, serial string
}

// IP-only observations remain separate until every protocol has finished. A
// second camera can answer after an ONVIF or SSDP response from the shared IP.
type observations map[observationKey]network.Device

func addRecord(records observations, v Device) {
	k := observationKey{ip: v.IP, mac: mac(v.MAC)}
	if k.mac == "" {
		k.serial = v.Serial
	}
	d, exists := records[k]
	if !exists && len(records) >= 4096 {
		return
	}
	row := network.Device{IP: v.IP, LinkIPv6: v.LinkIPv6, LinkPort: v.Port, MAC: k.mac, State: "online", Kind: v.Kind, Name: v.Model, Model: v.Model,
		Vendor: v.Vendor, ManagementURL: v.ManagementURL, Serial: v.Serial, Firmware: v.Firmware,
		Mask: v.Mask, DefaultGateway: v.DefaultGateway, DHCP: v.DHCP, BootTime: v.BootTime,
		Activation: v.Activation, ResetAbility: v.ResetAbility, HTTPPort: v.HTTPPort, SDKPort: v.SDKPort,
		Method: strings.Join(v.Protocols, " / ")}
	if !exists {
		records[k] = row
		return
	}
	mergeObservation(&d, row)
	records[k] = d
}

func mergeObservation(d *network.Device, row network.Device) {
	if d.Serial != "" && row.Serial != "" && d.Serial != row.Serial {
		d.IdentityAmbiguous = true
	}
	if d.Kind != "" && row.Kind != "" && row.Kind != d.Kind {
		d.Kind = "类型待核对"
	}
	if network.ServiceName(d.Name) && row.Name != "" && !network.ServiceName(row.Name) {
		d.Name = row.Name
	}
	for _, field := range []struct {
		dst   *string
		value string
	}{
		{&d.LinkIPv6, row.LinkIPv6}, {&d.LinkPort, row.LinkPort}, {&d.Name, row.Name}, {&d.Model, row.Model}, {&d.Kind, row.Kind}, {&d.Vendor, row.Vendor}, {&d.ManagementURL, row.ManagementURL},
		{&d.Serial, row.Serial}, {&d.Firmware, row.Firmware}, {&d.Mask, row.Mask}, {&d.DefaultGateway, row.DefaultGateway},
		{&d.DHCP, row.DHCP}, {&d.BootTime, row.BootTime}, {&d.Activation, row.Activation}, {&d.ResetAbility, row.ResetAbility},
		{&d.HTTPPort, row.HTTPPort}, {&d.SDKPort, row.SDKPort},
	} {
		if *field.dst == "" {
			*field.dst = field.value
		}
	}
	for _, method := range strings.Split(row.Method, " / ") {
		if method == "" || strings.Contains(" / "+d.Method+" / ", " / "+method+" / ") {
			continue
		}
		if d.Method != "" {
			d.Method += " / "
		}
		d.Method += method
	}
}

// Match full serial numbers only when they have exactly one hardware owner.
func reconcileIP(rows []network.Device) []network.Device {
	known := make([]network.Device, 0, len(rows))
	serialOwner := map[string]int{}
	for _, d := range rows {
		if d.MAC == "" {
			continue
		}
		if d.Serial != "" {
			if _, exists := serialOwner[d.Serial]; exists || d.IdentityAmbiguous {
				serialOwner[d.Serial] = -1
			} else {
				serialOwner[d.Serial] = len(known)
			}
		}
		known = append(known, d)
	}
	var unidentified *network.Device
	for i := range rows {
		d := rows[i]
		if d.MAC != "" {
			continue
		}
		if d.Serial == "" {
			unidentified = &rows[i]
		} else if n, found := serialOwner[d.Serial]; found && n >= 0 {
			mergeObservation(&known[n], d)
		} else {
			known = append(known, d)
		}
	}
	if unidentified != nil {
		// A generic IP reply can supplement a single device. Never attach it
		// to a specific MAC if a second identity has appeared at this IP.
		if len(known) == 1 && !(known[0].Vendor != "" && unidentified.Vendor != "" && known[0].Vendor != unidentified.Vendor) {
			mergeObservation(&known[0], *unidentified)
		} else {
			known = append(known, *unidentified)
		}
	}
	return known
}

func (records observations) devices(neighbors []network.ARPNeighbor, iface string) []network.Device {
	byIP := map[string][]network.Device{}
	for _, d := range records {
		byIP[d.IP] = append(byIP[d.IP], d)
	}
	cached := map[string]string{}
	for _, n := range neighbors {
		if iface != "" && n.Interface == iface {
			cached[n.IP] = mac(n.MAC)
		}
	}
	out := make([]network.Device, 0, len(records))
	for ip, rows := range byIP {
		group := reconcileIP(rows)
		for _, d := range group {
			d.IPConflict = len(group) > 1
			if d.MAC == "" {
				d.IdentityAmbiguous = true
				if !d.IPConflict {
					// ARP may describe the last device to answer for this IP.
					// Display it as a clue, never as proof for a write.
					d.MAC = cached[ip]
					d.MACFromNeighbor = d.MAC != ""
				}
			}
			if d.Vendor == "" && d.MAC != "" {
				d.Vendor = oui.LookupVendor(d.MAC)
			}
			out = append(out, d)
		}
	}
	// Some devices ship with a cloned MAC. A link-layer operation would reach
	// both; across IPs a shared MAC is safe only with one consistent serial.
	hardware := map[string][]int{}
	for i, d := range out {
		if d.MAC != "" {
			hardware[d.MAC] = append(hardware[d.MAC], i)
		}
	}
	for _, indices := range hardware {
		if len(indices) < 2 {
			continue
		}
		first := out[indices[0]]
		for _, i := range indices {
			if first.Serial == "" || out[i].IdentityAmbiguous || out[i].Serial != first.Serial {
				for _, j := range indices {
					out[j].IdentityAmbiguous = true
				}
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IP != out[j].IP {
			return out[i].IP < out[j].IP
		}
		if out[i].MAC != out[j].MAC {
			return out[i].MAC < out[j].MAC
		}
		return out[i].Serial < out[j].Serial
	})
	return out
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
	records := observations{}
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
	wg.Add(1)
	go func() { defer wg.Done(); ipv6Discovery(ctx, nic, record) }()
	wg.Wait()
	var iface string
	if nic != nil {
		iface = nic.Name
	}
	r.Devices = mergeIPv6Rows(records.devices(network.ARPNeighbors(), iface))
	sort.Strings(r.Warnings)
	return r, nil
}

// A link-local observation can augment one hardware owner while leaving
// cloned MACs and colliding IPv4 rows available for manual verification.
func mergeIPv6Rows(rows []network.Device) []network.Device {
	owner := map[string]int{}
	for i, d := range rows {
		if d.MAC == "" || d.IP == d.LinkIPv6 {
			continue
		}
		if _, exists := owner[d.MAC]; exists {
			owner[d.MAC] = -1
		} else {
			owner[d.MAC] = i
		}
	}
	keep := make([]network.Device, 0, len(rows))
	merged := map[int]bool{}
	for i, d := range rows {
		if d.IP == d.LinkIPv6 && d.LinkIPv6 != "" {
			if index, ok := owner[d.MAC]; ok && index >= 0 && !rows[index].MACFromNeighbor {
				mergeObservation(&rows[index], network.Device{LinkIPv6: d.LinkIPv6, Method: d.Method})
				merged[i] = true
			}
		}
	}
	for i, d := range rows {
		if !merged[i] {
			keep = append(keep, d)
		}
	}
	return keep
}
