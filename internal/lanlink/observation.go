// SPDX-License-Identifier: GPL-3.0-only
package lanlink

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"netpulse/internal/l2radar"
	"netpulse/internal/playbook"
)

// ProbeResult carries the measured data and the same branch decision for all clients.
type ProbeResult struct {
	Action      string               `json:"action"`
	Report      l2radar.Report       `json:"report"`
	Observation playbook.Observation `json:"observation"`
}

func treeVersion(raw []byte) string { return fmt.Sprintf(`"%x"`, sha256.Sum256(raw)) }

func (h *Receiver) delegatedCard(q ProbeRequest, version string) (*playbook.Node, error) {
	if q.Node == "" {
		return nil, nil
	}
	h.mu.Lock()
	raw := h.out["playbook"]
	h.mu.Unlock()
	if len(raw) == 0 || version != treeVersion(raw) {
		return nil, errors.New("电脑共享的排障树已变化，请重新载入")
	}
	tree, err := playbook.ParseTree(raw)
	if err != nil {
		return nil, err
	}
	for _, card := range tree.Nodes {
		if card.ID == q.Node && card.Type == "probe" && card.Action == q.Action {
			return &card, nil
		}
	}
	return nil, errors.New("共享排障树中没有对应的委托检查卡")
}

func assess(action string, r l2radar.Report) playbook.Observation {
	status := "yellow"
	var summary []string
	if action == "dhcp_rogue" {
		if r.State != "complete" {
			summary = append(summary, "DHCP Offer 未测或探针未完成")
			if r.Detail != "" {
				summary = append(summary, r.Detail)
			}
			return playbook.Observation{Status: "yellow", Evidence: strings.Join(summary, " / ")}
		}
		sources := make(map[string]bool)
		for _, offer := range r.Offers {
			if offer.Server != "" && !sources[offer.Server] {
				sources[offer.Server] = true
				summary = append(summary, offer.Server)
			}
		}
		switch len(sources) {
		case 0:
			summary = append(summary, "本次未收到 DHCP Offer")
		case 1:
			status = "green"
			summary = append([]string{"收到一台 DHCP 响应"}, summary...)
		default:
			status = "red"
			summary = append([]string{"多 DHCP 响应，请核对授权服务器"}, summary...)
		}
	} else {
		summary = append(summary, fmt.Sprintf("观察帧：%d", r.Frames))
		if len(r.Alerts) > 0 {
			status = "red"
		} else if r.Frames > 0 {
			status = "green"
		}
	}
	if r.State != "complete" {
		status = "yellow"
	}
	summary = append(summary, r.Alerts...)
	if r.Detail != "" {
		summary = append(summary, r.Detail)
	}
	return playbook.Observation{Status: status, Evidence: strings.Join(summary, " / ")}
}
