// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/networkinput"
	"netpulse.mobile/internal/routeload"
)

func (s *Server) routeLoadRequest(r *http.Request, action string) (any, error) {
	links := s.net.Links()
	baseline := s.routeLoadBaseline()
	switch action {
	case "status":
	case "receive-start":
		var input struct{ IP string }
		if err := parse(r, &input); err != nil {
			return nil, err
		}
		ip := strings.TrimSpace(networkinput.Normalize(input.IP))
		if _, err := routeLoadLink(links, ip); err != nil {
			return nil, err
		}
		if err := s.routeLoad.Receive(ip); err != nil {
			return nil, err
		}
	case "receive-stop":
		s.routeLoad.StopReceiver()
	case "start":
		var q routeload.Request
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		q.Source = strings.TrimSpace(networkinput.Normalize(q.Source))
		q.Guard = strings.TrimSpace(networkinput.Normalize(q.Guard))
		if q.Method == "paired" {
			q.Target = networkinput.Normalize(q.Target)
		}
		nic, err := routeLoadLink(links, q.Source)
		if err != nil {
			return nil, err
		}
		ip, _ := netip.ParseAddr(nic.IP)
		link := routeload.Link{
			Prefix: netip.PrefixFrom(ip, nic.Prefix), WiFi: nic.Transport == "wifi", Speed: nic.SpeedMbps,
			Virtual: nic.Transport == "vpn" || routeload.VirtualLink(nic.Name, nic.IP),
		}
		for _, candidate := range links.Interfaces {
			if candidate.Default && candidate.Transport == "vpn" {
				link.Virtual = true
			}
		}
		if err := s.routeLoad.Start(q, link, true, network.SessionGatewayEcho(nic.IP, q.Guard), network.SessionGatewayEcho(nic.IP, nic.Gateway), baseline); err != nil {
			return nil, err
		}
	case "stop":
		s.routeLoad.Stop()
	case "save-baseline":
		if err := s.routeLoad.SaveBaseline(baseline); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("未知路由负载测试操作")
	}
	var addresses []string
	for _, nic := range links.Interfaces {
		if routeload.PrivateIPv4(nic.IP) && nic.Transport != "cellular" && !slices.Contains(addresses, nic.IP) {
			addresses = append(addresses, nic.IP)
		}
	}
	return s.routeLoad.View(addresses, baseline), nil
}

func routeLoadLink(links network.Links, source string) (network.Interface, error) {
	for _, nic := range links.Interfaces {
		if nic.IP == source && nic.Transport != "cellular" && routeload.PrivateIPv4(nic.IP) {
			return nic, nil
		}
	}
	return network.Interface{}, errors.New("现场 IPv4 已变化，请重新选择网卡")
}

func (s *Server) routeLoadBaseline() string {
	project, _ := s.store.Snapshot()
	key := project.Project.ID
	if key == "" {
		key = project.Project.Name
	}
	hash := sha256.Sum256([]byte(key))
	return filepath.Join(s.store.Directory(), fmt.Sprintf("routeload-baseline-%x.json", hash[:8]))
}
