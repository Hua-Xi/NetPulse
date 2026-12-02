package network

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// PingIP measures ICMP exclusively. A blocked probe cannot imply packet loss.
func PingIP(ctx context.Context, address netip.Addr) ProbeResult {
	return PingIPWithSize(ctx, address, 0)
}
func PingIPWithSize(ctx context.Context, address netip.Addr, payload int) ProbeResult {
	if payload < 0 || payload > 9000 {
		return ProbeResult{Unavailable: true, Method: "ICMP"}
	}
	start := time.Now()
	sample, stop := context.WithTimeout(ctx, 1100*time.Millisecond)
	defer stop()
	err := echoSized(sample, address.AsSlice(), payload)
	if err == nil {
		return ProbeResult{Online: true, Method: "ICMP", MS: elapsed(start)}
	}
	if !errors.Is(err, syscall.EACCES) && !errors.Is(err, syscall.EPERM) && !errors.Is(err, syscall.EPROTONOSUPPORT) {
		var networkError net.Error
		return ProbeResult{Unavailable: ctx.Err() != nil || (sample.Err() == nil && !(errors.As(err, &networkError) && networkError.Timeout())), Method: "ICMP"}
	}
	if !systemPingAvailable || ctx.Err() != nil {
		return ProbeResult{Unavailable: true, Method: "ICMP"}
	}
	fallback, cancel := context.WithTimeout(ctx, 1400*time.Millisecond)
	defer cancel()
	family := "-4"
	if address.Is6() {
		family = "-6"
	}
	args := []string{family, "-n", "-c", "1", "-W", "1"}
	if payload != 0 {
		args = append(args, "-s", strconv.Itoa(payload))
	}
	output, err := exec.CommandContext(fallback, "/system/bin/ping", append(args, address.String())...).CombinedOutput()
	if err == nil {
		for _, term := range strings.Fields(string(output)) {
			if strings.HasPrefix(term, "time=") || strings.HasPrefix(term, "time<") {
				if ms, e := strconv.ParseFloat(strings.TrimSuffix(term[5:], "ms"), 64); e == nil {
					return ProbeResult{Online: true, Method: "系统 Ping", MS: ms}
				}
			}
		}
	}
	return ProbeResult{Method: "系统 Ping", Unavailable: ctx.Err() != nil || (fallback.Err() == nil && !strings.Contains(string(output), "100% packet loss"))}
}
