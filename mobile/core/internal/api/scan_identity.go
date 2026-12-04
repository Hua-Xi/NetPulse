// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"net"
	"strings"

	"netpulse.mobile/internal/l3inventory"
	"netpulse.mobile/internal/network"
	oui "netpulse.mobile/internal/oui"
)

func fillScanIdentity(ctx context.Context, report *network.Report, lan []network.Device, source string) {
	candidates := []string{}
	for _, d := range report.Devices {
		if d.State == "online" && (d.Model == "" || d.MAC == "") {
			candidates = append(candidates, d.IP)
		}
	}
	mergeScanIdentity(report, lan, l3inventory.IdentityHints(ctx, candidates, source))
}

func mergeScanIdentity(report *network.Report, lan []network.Device, hints map[string]l3inventory.Device) {
	byIP := map[string][]network.Device{}
	for _, d := range lan {
		byIP[d.IP] = append(byIP[d.IP], d)
	}
	for i := range report.Devices {
		d := &report.Devices[i]
		rows := byIP[d.IP]
		var found network.Device
		if len(rows) == 1 && !rows[0].IPConflict && !rows[0].IdentityAmbiguous && matchingMAC(d.MAC, rows[0].MAC) {
			found = rows[0]
		} else if len(rows) > 0 {
			d.IdentityAmbiguous = true
			d.IPConflict = len(rows) > 1 || rows[0].IPConflict || !matchingMAC(d.MAC, rows[0].MAC)
		}
		hint := hints[d.IP]
		if d.IPConflict || !matchingMAC(d.MAC, hint.MAC) || !matchingMAC(found.MAC, hint.MAC) {
			hint = l3inventory.Device{}
		}
		if found.MAC != "" {
			d.MAC, d.MACFromNeighbor = found.MAC, found.MACFromNeighbor
			if !found.MACFromNeighbor {
				d.IdentityAmbiguous = false
			}
		} else if d.MAC == "" {
			d.MAC = hint.MAC
		}
		if found.Vendor != "" {
			d.Vendor = found.Vendor
		} else if d.Vendor == "" {
			d.Vendor = hint.Vendor
		}
		if d.Vendor == "" && d.MAC != "" {
			d.Vendor = oui.LookupVendor(d.MAC)
		}
		if d.Name == "" {
			d.Name = firstIdentity(found.Name, hint.Name)
		}
		if found.Model != "" || d.Model == "" {
			d.Model = firstIdentity(found.Model, hint.Model)
		}
		if found.Serial != "" || d.Serial == "" {
			d.Serial = firstIdentity(found.Serial, hint.Serial)
		}
		if found.Kind != "" || d.Kind == "" {
			d.Kind = firstIdentity(found.Kind, hint.Kind)
		}
		d.Kind = l3inventory.IdentifyKind(d.Kind, d.Vendor, d.Model, nil)
	}
}

func firstIdentity(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
func matchingMAC(a, b string) bool {
	if a == "" || b == "" {
		return true
	}
	aa, e := net.ParseMAC(a)
	bb, e2 := net.ParseMAC(b)
	return e == nil && e2 == nil && strings.EqualFold(aa.String(), bb.String())
}
