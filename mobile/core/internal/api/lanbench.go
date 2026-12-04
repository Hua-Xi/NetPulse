// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"netpulse.mobile/internal/lanbench"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/networkinput"
	"slices"
	"time"
)

func (s *Server) lanBenchRequest(r *http.Request, action string) (any, error) {
	if action == "status" && r.Method == http.MethodGet {
		return s.lanBenchStatus(), nil
	}
	if r.Method != http.MethodPost {
		return nil, errors.New("请选择测速操作")
	}
	switch action {
	case "receive-start":
		var input struct{ IP string }
		if err := parse(r, &input); err != nil {
			return nil, err
		}
		if err := s.lanBench.StartReceiver(networkinput.Normalize(input.IP), lanbench.DefaultPort); err != nil {
			return nil, err
		}
	case "receive-stop":
		s.lanBench.StopReceiver()
	case "start":
		var config lanbench.Config
		if err := parse(r, &config); err != nil {
			return nil, err
		}
		if err := s.lanBench.StartGuarded(config, lanBenchEcho); err != nil {
			return nil, err
		}
	case "stop":
		s.lanBench.Stop()
	default:
		return nil, errors.New("未知内网测速操作")
	}
	return s.lanBenchStatus(), nil
}

// Android supplies LinkProperties through the native bridge on systems where
// an unprivileged Go process cannot enumerate adapters with netlink.
func (s *Server) lanBenchStatus() lanbench.Status {
	status := s.lanBench.Status()
	for _, nic := range s.net.Links().Interfaces {
		ip, err := netip.ParseAddr(nic.IP)
		if err == nil && ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast()) &&
			!slices.Contains(status.Addresses, nic.IP) {
			status.Addresses = append(status.Addresses, nic.IP)
		}
	}
	return status
}

func lanBenchEcho(ctx context.Context, source, ip string) (time.Duration, error) {
	echo := network.SessionGatewayEcho(source, ip)
	if echo == nil {
		return 0, errors.New("盯防地址无效")
	}
	return echo(ctx)
}
