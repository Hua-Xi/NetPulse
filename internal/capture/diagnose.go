// SPDX-License-Identifier: GPL-3.0-only
package capture

import (
	"net"
	"net/netip"

	"netpulse/internal/diag"
	"netpulse/internal/packetdiag"
)

func NewDiagnosis(index int) *packetdiag.Analyzer {
	var prefixes []netip.Prefix
	if nic, err := net.InterfaceByIndex(index); err == nil {
		addrs, _ := nic.Addrs()
		for _, addr := range addrs {
			if p, err := netip.ParsePrefix(addr.String()); err == nil && p.Addr().Is4() {
				prefixes = append(prefixes, p)
			}
		}
	}
	return packetdiag.New(prefixes, diag.LookupVendor)
}
func ObserveDiagnosis(a *packetdiag.Analyzer, p Packet) { a.Observe(p.raw, p.Time) }
