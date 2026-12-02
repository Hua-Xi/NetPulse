// SPDX-License-Identifier: GPL-3.0-only
package netcard

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"netpulse/internal/storage"
)

// Origin fields come directly from the selected Windows interface's IPv4 rows.
type IPv4Evidence struct {
	IP             string `json:"ip"`
	Prefix         int    `json:"prefix"`
	PrefixOrigin   string `json:"prefixOrigin"`
	SuffixOrigin   string `json:"suffixOrigin"`
	AddressState   string `json:"addressState"`
	Classification string `json:"classification"`
}

func linkLocal4(ip string) bool {
	parsed, err := netip.ParseAddr(ip)
	return err == nil && parsed.Is4() && parsed.IsLinkLocalUnicast()
}

func classify169(a Adapter, row IPv4Evidence, owned []ownedAlias) string {
	if !linkLocal4(row.IP) {
		return ""
	}
	if slices.ContainsFunc(owned, func(x ownedAlias) bool { return x.IP == row.IP && x.Prefix == row.Prefix }) {
		return "engineering"
	}
	if strings.EqualFold(row.PrefixOrigin, "Manual") && strings.EqualFold(row.SuffixOrigin, "Manual") {
		return "manual"
	}
	// WellKnown/Link with DHCP enabled is Windows' IPv4 autoconfiguration
	// signature. Unknown origin or a DHCP-disabled interface cannot establish APIPA.
	if a.DHCP && row.Prefix == 16 && strings.EqualFold(row.PrefixOrigin, "WellKnown") && strings.EqualFold(row.SuffixOrigin, "Link") &&
		strings.EqualFold(row.AddressState, "Preferred") {
		// During lease renewal, an autoconfigured row can briefly coexist with
		// a valid DHCP address. A missing lease cannot be inferred then.
		for _, other := range a.IPv4Evidence {
			if !linkLocal4(other.IP) && strings.EqualFold(other.PrefixOrigin, "Dhcp") && strings.EqualFold(other.AddressState, "Preferred") {
				return "unknown"
			}
		}
		return "automatic"
	}
	return "unknown"
}

func (s *Service) inventory169(ctx context.Context, catalog *storage.Store) (Inventory, error) {
	inv, err := s.Exec.Inspect(ctx)
	if err != nil {
		return inv, err
	}
	exec, available := s.Exec.(rescueExecutor)
	for i := range inv.Adapters {
		a := &inv.Adapters[i]
		// Compatibility with providers returning only the observed IP string.
		for _, ip := range a.LiveAddresses {
			if linkLocal4(ip) && !slices.ContainsFunc(a.IPv4Evidence, func(e IPv4Evidence) bool { return e.IP == ip }) {
				a.IPv4Evidence = append(a.IPv4Evidence, IPv4Evidence{IP: ip})
			}
		}
		if len(a.IPv4Evidence) == 0 {
			continue
		}
		var owned []ownedAlias
		if available && catalog != nil && slices.ContainsFunc(a.IPv4Evidence, func(e IPv4Evidence) bool { return linkLocal4(e.IP) }) {
			// Even when ownership storage is unavailable the OS origins remain useful.
			owned, _ = loadOwnedAliases(ctx, catalog, exec, *a, engineeringOwnership)
		}
		for j, row := range a.IPv4Evidence {
			a.IPv4Evidence[j].Classification = classify169(*a, row, owned)
		}
	}
	return inv, nil
}
func (s *Service) Inventory169(ctx context.Context, catalog *storage.Store) (Inventory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inventory169(ctx, catalog)
}

func (s *Service) RefreshAPIPADHCP(ctx context.Context, catalog *storage.Store, index int, id string, confirmed bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirmed || s.closed || s.guard.status.State == "pending" {
		return "", errors.New("请确认 DHCP 操作并等待当前网卡变更结束")
	}
	inv, err := s.inventory169(ctx, catalog)
	if err != nil {
		return "", rescueError(err)
	}
	a, err := rescueAdapter(inv, index, id)
	if err != nil {
		return "", err
	}
	if !inv.Admin || !a.DHCP || !a.IPv4 {
		return "", errors.New("需要管理员权限和已启用 IPv4 DHCP 的网卡")
	}
	if !slices.ContainsFunc(a.IPv4Evidence, func(e IPv4Evidence) bool { return e.Classification == "automatic" }) {
		return "", errors.New("所选网卡已无明确的 DHCP 自动临时地址，请刷新后核对")
	}
	exec, ok := s.Exec.(rescueExecutor)
	if !ok {
		return "", errors.New("DHCP 急救仅支持 Windows")
	}
	step := func(action string) error {
		return exec.command(ctx, a, RescueRequest{Index: index, ID: id, Action: action})
	}
	// The Windows dispatcher checks the selected GUID/index and DHCP state in
	// each command. Never release/renew a different adapter after a hotplug.
	var parts []string
	var stepErr error
	if e := step("release"); e != nil {
		stepErr = fmt.Errorf("释放租约未确认：%w", rescueError(e))
	} else {
		parts = append(parts, "已执行释放租约")
	}
	if ctx.Err() == nil && !errors.Is(stepErr, ErrAdapterChanged) {
		if e := step("renew"); e != nil {
			stepErr = errors.Join(stepErr, fmt.Errorf("重新获取租约失败：%w", rescueError(e)))
		} else {
			parts = append(parts, "已执行重新获取租约")
		}
	} else {
		stepErr = errors.Join(stepErr, errors.New("重新获取租约未执行"))
	}

	read, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	view, e := s.inventory169(read, catalog)
	if e == nil {
		var after Adapter
		after, e = rescueAdapter(view, index, id)
		if e == nil {
			active := strings.Join(after.LiveAddresses, "、")
			if active == "" {
				active = "未获取"
			}
			parts = append(parts, "回读活动 IPv4 "+active)
			if slices.ContainsFunc(after.IPv4Evidence, func(row IPv4Evidence) bool { return row.Classification == "automatic" }) {
				parts = append(parts, "仍观察到自动临时地址")
			}
		}
	}
	if e != nil {
		stepErr = errors.Join(stepErr, fmt.Errorf("实际生效项未获取：%w", rescueError(e)))
	}
	report := strings.Join(parts, "，")
	if stepErr != nil {
		return "", fmt.Errorf("%s · %w", strings.Join(append([]string{a.Name}, parts...), "，"), stepErr)
	}
	return report, nil
}
