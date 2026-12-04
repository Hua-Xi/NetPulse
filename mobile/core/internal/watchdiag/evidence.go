// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import "netpulse.mobile/internal/lanbench"

// Evidence contains measured values only. Addresses, credentials, PINs,
// device-provided strings and raw packets are outside the AI data source.
func Evidence(bench lanbench.ClientStatus, diag Status) map[string]any {
	out := map[string]any{"status": "本次尚无已完成的新诊断。"}
	if value := bench.Result; value != nil {
		out["lanBandwidth"] = map[string]any{
			"download": value.Download, "upload": value.Upload, "udp": value.UDP,
			"rttOverControl": value.Timing, "tcpLimitMbps": value.LimitMbps,
			"businessGuardTripped": value.Protection != "", "near100Mbps": value.FastEthernet,
			"estimatedFourMp": value.Cameras4, "estimatedEightMp": value.Cameras8,
		}
	}
	if report := diag.Report; report != nil {
		out["segmentedPing"] = report.Segment
		if diag.Mode == "network" {
			out["nvrOverview"] = map[string]any{"checked": report.Checked, "online": report.Online,
				"offline": report.Offline, "unhealthyDisks": report.DisksBad, "actualMbps": report.LiveMbps,
				"configuredCapMbps": report.ConfigMbps, "reviewStreams": report.HighStreams, "layer2Findings": len(report.Findings),
				"verdict": report.Verdict}
		}
	}
	if len(out) > 1 {
		delete(out, "status")
	}
	return out
}
