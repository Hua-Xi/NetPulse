package discovery

import (
	"context"
	"errors"
	"net"
	"time"
)

// Merge preserves earlier observations. A device contributes at most one hit in a round.
func Merge(base, next Result) Result {
	if base.Index != next.Index {
		base = Result{}
	}
	out := next
	out.Rounds = base.Rounds + next.Rounds
	out.Devices = make([]Device, 0, len(base.Devices)+len(next.Devices))
	for _, d := range base.Devices {
		if d, ok := cleanDevice(d); ok {
			out.Devices = append(out.Devices, d)
		}
	}
	byMAC := map[string]int{}
	byIP := map[string]int{}
	ambiguous := map[string]bool{}
	identities := map[string]Identity{}
	for _, batch := range [][]Device{base.Devices, next.Devices} {
		for _, d := range batch {
			id := DeviceIdentity(d)
			if id.IP == "" || id.MAC == "" && id.Serial == "" {
				continue
			}
			known := identities[id.IP]
			if known.MAC != "" && id.MAC != "" && known.MAC != id.MAC || known.Serial != "" && id.Serial != "" && known.Serial != id.Serial {
				ambiguous[id.IP] = true
			}
			if id.MAC != "" {
				known.MAC = id.MAC
			}
			if id.Serial != "" {
				known.Serial = id.Serial
			}
			identities[id.IP] = known
		}
	}
	bySerial := map[string]int{}
	anonymous := map[string]int{}
	index := func(i int, d Device) {
		if d.MAC != "" {
			byMAC[d.MAC] = i
		}
		if d.Serial != "" {
			bySerial[d.Serial] = i
		}
		if d.MAC == "" && d.Serial == "" {
			anonymous[d.IP] = i
		}
		if d.IP != "" {
			byIP[d.IP] = i
		}
	}
	for i, d := range out.Devices {
		index(i, d)
	}
	seen := map[int]bool{}
	for _, raw := range next.Devices {
		d, keep := cleanDevice(raw)
		if !keep {
			continue
		}
		i, ok := byMAC[d.MAC]
		if !ok && d.Serial != "" {
			i, ok = bySerial[d.Serial]
			if ok && out.Devices[i].MAC != "" && d.MAC != "" && out.Devices[i].MAC != d.MAC {
				ok = false
			}
		}
		if !ok && ambiguous[d.IP] && d.MAC == "" && d.Serial == "" {
			i, ok = anonymous[d.IP]
		}
		if !ok && d.IP != "" && !ambiguous[d.IP] {
			i, ok = byIP[d.IP]
			if ok && d.MAC != "" && out.Devices[i].MAC != "" && out.Devices[i].MAC != d.MAC {
				ok = false
			}
		}
		if !ok {
			i = len(out.Devices)
			out.Devices = append(out.Devices, d)
		} else {
			old := out.Devices[i]
			retainCameraFields(&d, old)
			if seen[i] {
				d.Hits = old.Hits
			} else {
				d.Hits += old.Hits
			}
			if d.Model == "" {
				d.Model = old.Model
			}
			if d.Mask == "" {
				d.Mask = old.Mask
			}
			if d.Port == "" {
				d.Port = old.Port
			}
			if d.IP == "" || (d.LinkIPv6 != "" && d.IP == d.LinkIPv6 && old.IP != "" && old.IP != old.LinkIPv6) {
				d.IP = old.IP
				d.SameSubnet = old.SameSubnet
			}
			if d.LinkIPv6 == "" {
				d.LinkIPv6 = old.LinkIPv6
			}
			if d.Kind == "" {
				d.Kind = old.Kind
			}
			if d.MAC == "" {
				d.MAC = old.MAC
			}
			if d.Vendor == "" {
				d.Vendor = old.Vendor
			}
			if d.Activation == "" {
				d.Activation = old.Activation
			}
			d.Protocols = unique(append([]string{}, old.Protocols...), d.Protocols)
			d.URLs = unique(append([]string{}, old.URLs...), d.URLs)
			if old.IP != d.IP && byIP[old.IP] == i {
				delete(byIP, old.IP)
			}
			out.Devices[i] = d
		}
		seen[i] = true
		index(i, d)
	}
	out.Networks = unique(append([]string{}, base.Networks...), next.Networks)
	out.Warnings = unique(append([]string{}, base.Warnings...), next.Warnings)
	return out
}
func Run(ctx context.Context, c Config) (Result, error) { return Rounds(ctx, c, nil) }
func Rounds(ctx context.Context, c Config, completed func(Result) error) (Result, error) {
	n := c.Rounds
	if n == 0 {
		n = 3
	}
	if n < 1 || n > 5 {
		return Result{}, errors.New("每批支持 1 至 5 轮发现")
	}
	if c.Seconds < 0 || c.Seconds > 10 {
		return Result{}, errors.New("每轮窗口须为 1–10 秒")
	}
	var out Result
	for i := 0; i < n; i++ {
		if i > 0 {
			t := time.NewTimer(time.Duration(130+i*47) * time.Millisecond)
			select {
			case <-ctx.Done():
				t.Stop()
				return out, ctx.Err()
			case <-t.C:
			}
		}
		r, e := singleRound(ctx, c)
		if e != nil {
			return out, e
		}
		if completed != nil {
			if e = completed(r); e != nil {
				return out, e
			}
		}
		out = Merge(out, r)
	}
	return out, nil
}
func Scope(index int) string {
	if a, e := net.InterfaceByIndex(index); e == nil {
		return a.Name + "/" + a.HardwareAddr.String()
	}
	return ""
}
