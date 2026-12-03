// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"net/netip"

	oui "netpulse.mobile/internal/oui"
	"netpulse.mobile/internal/packetdiag"
)

// NewDiagnosis analyzes the frames already received through the protected
// capture channel. Only the app-side summary is exposed to the WebView.
func NewDiagnosis(prefix netip.Prefix) *packetdiag.Analyzer {
	var prefixes []netip.Prefix
	if prefix.IsValid() && prefix.Addr().Is4() {
		prefixes = []netip.Prefix{prefix}
	}
	return packetdiag.New(prefixes, oui.LookupVendor)
}
