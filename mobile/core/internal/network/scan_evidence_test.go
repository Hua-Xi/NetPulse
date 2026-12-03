package network

import (
	"context"
	"net"
	"testing"
)

func TestScanPreservesMeasuredManagementEvidence(t *testing.T) {
	for _, example := range []struct{ method, detail, want string }{
		{"TCP/80", "端口已连接", "TCP/80 端口已连接"},
		{"TCP/443", "主机回应，端口拒绝连接", "TCP/443 主机回应，端口拒绝连接"},
		{"ICMP", "收到 ICMP 回应", ""},
		{"TCP/554", "端口已连接", ""},
	} {
		report, err := scanWithKnown(context.Background(), "192.0.2.20/32", Interface{}, nil,
			func(context.Context, net.IPAddr, int, probeTiming) ProbeResult {
				return ProbeResult{Online: true, Method: example.method, Detail: example.detail}
			},
			func() map[string]string { return nil })
		if err != nil || !report.Completed || report.Devices[0].ManagementCheck != example.want {
			t.Fatal(report, err)
		}
	}
}
