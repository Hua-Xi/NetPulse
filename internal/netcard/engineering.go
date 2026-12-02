// SPDX-License-Identifier: GPL-3.0-only
package netcard

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"netpulse/internal/storage"
)

// Keys identify fixed presets or one of three local slots. The displayed name is never a command.
type EngineeringProfile struct {
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	DHCP      bool      `json:"dhcp"`
	Addresses []Address `json:"addresses"`
}

const engineeringOwnership = "engineering-addresses-v1"
const engineeringSlots = "engineering-profiles-v1"

func builtInEngineering() []EngineeringProfile {
	return []EngineeringProfile{
		{Key: "camera", Name: "海康/大华默认段", Addresses: []Address{{IP: "192.168.1.250", Prefix: 24}}},
		{Key: "direct", Name: "169.254 应急直连", Addresses: []Address{{IP: "169.254.250.250", Prefix: 16}}},
		{Key: "dhcp", Name: "一键恢复自动获取 DHCP", DHCP: true},
	}
}

func EngineeringProfiles(ctx context.Context, catalog *storage.Store) ([]EngineeringProfile, error) {
	if catalog == nil {
		return nil, errors.New("本机档案存储不可用")
	}
	profiles := builtInEngineering()
	for slot := 1; slot <= 3; slot++ {
		key := "site-" + strconv.Itoa(slot)
		var p EngineeringProfile
		err := catalog.Document(ctx, engineeringSlots, key, &p)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if p.Key != key {
			return nil, errors.New("自定义档案标识异常，请重新保存")
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}

func (s *Service) SaveEngineeringProfile(ctx context.Context, catalog *storage.Store, p EngineeringProfile, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirmed || catalog == nil || s.closed {
		return errors.New("请确认保存档案并检查本机存储")
	}
	if p.Key != "site-1" && p.Key != "site-2" && p.Key != "site-3" {
		return errors.New("仅支持三个自定义档案位")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len([]rune(p.Name)) > 60 || strings.ContainsAny(p.Name, "\r\n\x00") {
		return errors.New("档案名须为 1 至 60 个字符")
	}
	if p.DHCP {
		return errors.New("请使用内置 DHCP 档案")
	}
	if err := validateAddresses(p.Addresses); err != nil {
		return err
	}
	// Allow Windows to select the correct source address on each engineering subnet.
	for i := range p.Addresses {
		p.Addresses[i].Skip = false
	}
	return catalog.PutDocument(ctx, engineeringSlots, p.Key, p)
}

func addrText(x Address) string     { return fmt.Sprintf("%s/%d", x.IP, x.Prefix) }
func sameAddress(a, b Address) bool { return a.IP == b.IP && a.Prefix == b.Prefix }
func includesAddress(rows []Address, x Address) bool {
	return slices.ContainsFunc(rows, func(y Address) bool { return sameAddress(x, y) })
}

func (s *Service) ApplyEngineeringProfile(ctx context.Context, catalog *storage.Store, index int, id string, expected EngineeringProfile, confirmed bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirmed {
		return "", errors.New("请二次确认所选网卡与档案")
	}
	if s.closed || s.guard.status.State == "pending" {
		return "", errors.New("请先完成当前网卡变更确认")
	}
	profiles, err := EngineeringProfiles(ctx, catalog)
	if err != nil {
		return "", err
	}
	found := slices.IndexFunc(profiles, func(p EngineeringProfile) bool { return p.Key == expected.Key })
	if found < 0 {
		return "", errors.New("档案不存在，请刷新")
	}
	p := profiles[found]
	if p.Name != expected.Name || p.DHCP != expected.DHCP || !slices.Equal(p.Addresses, expected.Addresses) {
		return "", errors.New("档案已变更，请重新核对后确认")
	}
	exec, ok := s.Exec.(rescueExecutor)
	if !ok {
		return "", errors.New("工程网卡档案仅支持 Windows")
	}
	inv, err := s.Exec.Inspect(ctx)
	if err != nil {
		return "", rescueError(err)
	}
	a, err := rescueAdapter(inv, index, id)
	if err != nil {
		return "", err
	}
	if !inv.Admin || !a.IPv4 {
		return "", errors.New("需要管理员权限与已启用 IPv4 的网卡")
	}
	for _, x := range p.Addresses {
		for _, other := range inv.Adapters {
			if !slices.Contains(other.LiveAddresses, x.IP) {
				continue
			}
			if other.ID != id || !includesAddress(a.Addresses, x) {
				return "", fmt.Errorf("%s 已由其他网卡、租约或不同前缀使用，请核对地址", x.IP)
			}
			if slices.ContainsFunc(a.Addresses, func(v Address) bool { return v.IP == x.IP && v.Skip }) {
				return "", fmt.Errorf("%s 原有设置禁止用作源地址，请选择其他工程地址", x.IP)
			}
		}
	}

	owned, err := loadOwnedAliases(ctx, catalog, exec, a, engineeringOwnership)
	if err != nil {
		return "", err
	}
	// Only the instance recorded by this tool is eligible for removal.
	previous := slices.Clone(owned)
	var keep []Address
	for _, x := range a.Addresses {
		if !slices.ContainsFunc(owned, func(y ownedAlias) bool { return sameAddress(y.Address, x) }) {
			keep = append(keep, x)
		}
	}
	current := func(c context.Context) (Adapter, error) {
		view, err := s.Exec.Inspect(c)
		if err != nil {
			return Adapter{}, rescueError(err)
		}
		return rescueAdapter(view, index, id)
	}
	persist := func() error {
		save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		return catalog.PutDocument(save, engineeringOwnership, id, owned)
	}
	// Never remove an address by IP alone. Windows creation stamps distinguish an
	// address we installed from an externally re-created one with the same CIDR.
	apply := func() error {
		live := a
		if a.DHCP != p.DHCP {
			action := "engineeringStatic"
			if p.DHCP {
				action = "engineeringDHCP"
			}
			priorRescue, e := loadAliases(ctx, catalog, exec, a)
			if e != nil {
				return e
			}
			if e := exec.command(ctx, a, RescueRequest{Index: index, ID: id, Action: action}); e != nil {
				return fmt.Errorf("切换 IPv4 模式失败：%w", rescueError(e))
			}
			live, e = current(ctx)
			if e != nil {
				return e
			}
			if live.DHCP != p.DHCP {
				return errors.New("IPv4 模式未按档案生效")
			}
			// Some drivers discard manual addresses on a DHCP transition. Re-create
			// the exact prior CIDR/SkipAsSource without taking ownership of it.
			for _, x := range keep {
				if includesAddress(live.Addresses, x) {
					continue
				}
				entry, e := exec.addAlias(ctx, a, x)
				if e != nil {
					return fmt.Errorf("恢复原有地址 %s 失败：%w", addrText(x), rescueError(e))
				}
				if i := slices.IndexFunc(priorRescue, func(y ownedAlias) bool { return sameAddress(x, y.Address) }); i >= 0 {
					priorRescue[i] = entry
					save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
					e = catalog.PutDocument(save, "rescue-alias-v1", id, priorRescue)
					cancel()
					if e != nil {
						return fmt.Errorf("已恢复 %s，更新急救台地址记录失败：%w", addrText(x), e)
					}
				}
				live.Addresses = append(live.Addresses, x)
			}
		}
		for _, x := range p.Addresses {
			if includesAddress(live.Addresses, x) {
				continue
			}
			entry, e := exec.addAlias(ctx, a, x)
			if entry.Stamp != 0 {
				// A DAD failure may still leave a tentative row; it must be cleaned up.
				if e != nil {
					if cleanup := exec.deleteAlias(a, entry); cleanup == nil {
						return fmt.Errorf("添加 %s 失败：%w", addrText(x), rescueError(e))
					} else {
						e = errors.Join(e, cleanup)
					}
				}
				owned = append(owned, entry)
				if save := persist(); save != nil {
					undo := exec.deleteAlias(a, entry)
					return errors.Join(e, fmt.Errorf("记录 %s 所有权失败：%w", addrText(x), save), undo)
				}
			}
			if e != nil {
				return fmt.Errorf("添加 %s 失败：%w", addrText(x), rescueError(e))
			}
		}
		for i := len(owned) - 1; i >= 0; i-- {
			x := owned[i]
			if includesAddress(p.Addresses, x.Address) {
				continue
			}
			if e := exec.deleteAlias(a, x); e != nil {
				return fmt.Errorf("移除旧档案地址 %s 失败：%w", addrText(x.Address), rescueError(e))
			}
			owned = slices.Delete(owned, i, i+1)
			if e := persist(); e != nil {
				return fmt.Errorf("更新旧地址记录失败：%w", e)
			}
		}
		return nil
	}
	applyErr := apply()
	check, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	live, readErr := current(check)
	if readErr != nil {
		return "", errors.Join(applyErr, fmt.Errorf("网卡回读未完成，实际生效项未获取：%w", readErr))
	}
	mode := "静态 IPv4"
	if live.DHCP {
		mode = "DHCP 自动获取"
	}
	addresses := []string{}
	for _, x := range live.Addresses {
		addresses = append(addresses, addrText(x))
	}
	if len(addresses) == 0 {
		addresses = append(addresses, "无")
	}
	report := fmt.Sprintf("%s · 回读模式 %s，手工 IPv4 %s", a.Name, mode, strings.Join(addresses, "、"))
	if live.DHCP {
		active := strings.Join(live.LiveAddresses, "、")
		if active == "" {
			active = "未获取"
		}
		report += "，当前活动 IPv4 " + active
	}
	if live.DHCP != p.DHCP {
		applyErr = errors.Join(applyErr, errors.New("目标 IPv4 模式未生效"))
	}
	for _, x := range append(slices.Clone(keep), p.Addresses...) {
		if !includesAddress(live.Addresses, x) {
			applyErr = errors.Join(applyErr, fmt.Errorf("%s 未在回读中生效", addrText(x)))
		}
	}
	for _, old := range previous {
		if !includesAddress(p.Addresses, old.Address) && includesAddress(live.Addresses, old.Address) {
			applyErr = errors.Join(applyErr, fmt.Errorf("旧档案地址 %s 仍在接口上", addrText(old.Address)))
		}
	}
	if applyErr != nil {
		return "", fmt.Errorf("%s。未完成项：%w", report, applyErr)
	}
	return report, nil
}
