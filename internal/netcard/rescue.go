package netcard

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"netpulse/internal/auditlog"
	"netpulse/internal/storage"
)

type RescueRequest struct {
	Action      string    `json:"action"`
	Index       int       `json:"index"`
	ID          string    `json:"id"`
	Addresses   []Address `json:"addresses,omitempty"`
	Destination string    `json:"destination,omitempty"`
	NextHop     string    `json:"nextHop,omitempty"`
	Preset      string    `json:"preset,omitempty"`
	Revision    string    `json:"revision,omitempty"`
	Line        int       `json:"line,omitempty"`
	IP          string    `json:"ip,omitempty"`
	Names       string    `json:"names,omitempty"`
	Enabled     bool      `json:"enabled,omitempty"`
}

type RescueState struct {
	Category string    `json:"category"`
	Aliases  []Address `json:"aliases"`
	Routes   []Route   `json:"routes"`
	Firewall []string  `json:"firewall"`
}

type ownedAlias struct {
	Address
	// Windows supplies a creation timestamp per address instance, including after a reboot.
	Stamp uint64 `json:"stamp"`
}

type rescueExecutor interface {
	details(context.Context, Adapter) (RescueState, error)
	command(context.Context, Adapter, RescueRequest) error
	aliasStamp(Adapter, Address) (uint64, error)
	addAlias(context.Context, Adapter, Address) (ownedAlias, error)
	deleteAlias(Adapter, ownedAlias) error
}

func rescueAdapter(inv Inventory, index int, id string) (Adapter, error) {
	for _, a := range inv.Adapters {
		if a.Index == index && a.Index > 0 && a.ID != "" && a.ID == id {
			return a, nil
		}
	}
	return Adapter{}, ErrAdapterChanged
}

func staticRoute(r Route, index int) bool {
	p, err := netip.ParsePrefix(r.Destination)
	return err == nil && p.Addr().Is4() && p.Bits() > 0 && p == p.Masked() && r.Index == index && strings.EqualFold(r.Protocol, "NetMgmt")
}

func (s *Service) RescueState(ctx context.Context, catalog *storage.Store, index int, id string) (RescueState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, err := s.Exec.Inspect(ctx)
	if err != nil {
		return RescueState{}, err
	}
	a, err := rescueAdapter(inv, index, id)
	if err != nil {
		return RescueState{}, err
	}
	exec, ok := s.Exec.(rescueExecutor)
	if !ok {
		return RescueState{}, errors.New("网卡急救台仅支持 Windows")
	}
	state, err := exec.details(ctx, a)
	if err != nil {
		return state, rescueError(err)
	}
	for _, r := range inv.Routes {
		if staticRoute(r, index) {
			state.Routes = append(state.Routes, r)
		}
	}
	owned, err := loadAliases(ctx, catalog, exec, a)
	if err != nil {
		return state, err
	}
	for _, x := range owned {
		state.Aliases = append(state.Aliases, x.Address)
	}
	return state, nil
}

func loadAliases(ctx context.Context, catalog *storage.Store, exec rescueExecutor, a Adapter) ([]ownedAlias, error) {
	return loadOwnedAliases(ctx, catalog, exec, a, "rescue-alias-v1")
}

func loadOwnedAliases(ctx context.Context, catalog *storage.Store, exec rescueExecutor, a Adapter, kind string) ([]ownedAlias, error) {
	var stored []ownedAlias
	err := catalog.Document(ctx, kind, a.ID, &stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("无法读取辅助 IP 记录：%w", err)
	}
	current := []ownedAlias{}
	for _, x := range stored {
		if err := validateAddresses([]Address{x.Address}); err != nil || x.Stamp == 0 {
			continue
		}
		stamp, err := exec.aliasStamp(a, x.Address)
		if err != nil {
			return nil, rescueError(err)
		}
		if stamp == x.Stamp {
			current = append(current, x)
		}
	}
	return current, nil
}

func (s *Service) Rescue(ctx context.Context, catalog *storage.Store, r RescueRequest, confirmed bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !confirmed {
		return errors.New("请二次确认急救操作")
	}
	if _, ok := auditlog.RescueKind(r.Action); !ok {
		return errors.New("未知急救操作")
	}
	if s.closed || s.guard.status.State == "pending" {
		return errors.New("请等待网卡还原结束并重新打开急救台")
	}
	inv, err := s.Exec.Inspect(ctx)
	if err != nil {
		return rescueError(err)
	}
	if !inv.Admin {
		return errors.New("此操作需要管理员权限，请以管理员身份重新打开 NetPulse")
	}
	if strings.HasPrefix(r.Action, "hosts") {
		return editSystemHosts(r)
	}
	exec, ok := s.Exec.(rescueExecutor)
	if !ok {
		return errors.New("网卡急救台仅支持 Windows")
	}
	switch r.Action {
	case "flushDNS", "netbios", "winsock", "tcpip":
		return rescueError(exec.command(ctx, Adapter{}, r))
	}
	a, err := rescueAdapter(inv, r.Index, r.ID)
	if err != nil {
		return err
	}
	switch r.Action {
	case "release", "renew":
		if !a.DHCP {
			return errors.New("此网卡未启用 IPv4 DHCP，无法操作租约")
		}
	case "firewallAdd", "firewallRemove":
		if !slices.Contains([]string{"icmp", "snmp", "tftp", "http"}, r.Preset) {
			return errors.New("未知防火墙预设")
		}
	case "routeAdd", "routeRemove":
		p, e := netip.ParsePrefix(r.Destination)
		hop, h := netip.ParseAddr(r.NextHop)
		if e != nil || !p.Addr().Is4() || p.Bits() == 0 || p != p.Masked() {
			return errors.New("须输入非默认 IPv4 网络前缀，网络地址的主机位必须为零")
		}
		if h != nil || !hop.Is4() || (!validIPv4(hop) && !(r.Action == "routeRemove" && hop.IsUnspecified())) {
			return errors.New("下一跳须为有效 IPv4 地址")
		}
		exists := slices.ContainsFunc(inv.Routes, func(v Route) bool {
			return staticRoute(v, a.Index) && v.Destination == r.Destination && v.NextHop == r.NextHop
		})
		if r.Action == "routeRemove" && !exists {
			return errors.New("所选静态路由已变化，请刷新后重试")
		}
		if r.Action == "routeAdd" && exists {
			return errors.New("该网卡已存在相同静态路由")
		}
	case "aliasAdd", "aliasRemove", "aliasClear":
		return changeAliases(ctx, catalog, exec, inv, a, r)
	}
	return rescueError(exec.command(ctx, a, r))
}

func changeAliases(ctx context.Context, catalog *storage.Store, exec rescueExecutor, inv Inventory, a Adapter, r RescueRequest) error {
	if !a.IPv4 {
		return errors.New("所选网卡未启用 IPv4")
	}
	if r.Action != "aliasClear" {
		if err := validateAddresses(r.Addresses); err != nil {
			return err
		}
	}
	owned, err := loadAliases(ctx, catalog, exec, a)
	if err != nil {
		return err
	}
	persist := func() error {
		saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		return catalog.PutDocument(saveCtx, "rescue-alias-v1", a.ID, owned)
	}
	if r.Action == "aliasAdd" {
		for _, x := range r.Addresses {
			for _, nic := range inv.Adapters {
				if slices.Contains(nic.LiveAddresses, x.IP) {
					return fmt.Errorf("%s 已配置在本机", x.IP)
				}
			}
		}
		var added []ownedAlias
		for _, x := range r.Addresses {
			x.Skip = false // allow source selection on each auxiliary subnet
			entry, e := exec.addAlias(ctx, a, x)
			if entry.Stamp != 0 {
				owned = append(owned, entry)
				added = append(added, entry)
			}
			if e == nil {
				e = persist()
			}
			if e != nil {
				err = rescueError(e)
				for _, item := range added {
					if undo := exec.deleteAlias(a, item); undo != nil {
						err = errors.Join(err, fmt.Errorf("临时 IP %s 未能回滚：%w", item.IP, rescueError(undo)))
					} else {
						owned = slices.DeleteFunc(owned, func(v ownedAlias) bool { return v == item })
					}
				}
				return errors.Join(err, persist())
			}
		}
		return nil
	}
	if r.Action == "aliasClear" {
		r.Addresses = nil
		for _, x := range owned {
			r.Addresses = append(r.Addresses, x.Address)
		}
	}
	find := func(x Address) int {
		return slices.IndexFunc(owned, func(y ownedAlias) bool { return x.IP == y.IP && x.Prefix == y.Prefix })
	}
	for _, x := range r.Addresses {
		if find(x) < 0 {
			return fmt.Errorf("%s 不是本工具添加的临时辅助地址，请刷新", x.IP)
		}
	}
	for _, x := range r.Addresses {
		i := find(x)
		if err := exec.deleteAlias(a, owned[i]); err != nil {
			return fmt.Errorf("清理 %s 失败，请刷新后核对剩余地址：%w", x.IP, rescueError(err))
		}
		owned = slices.Delete(owned, i, i+1)
		if err := persist(); err != nil {
			return fmt.Errorf("地址已移除，记录未能保存：%w", err)
		}
	}
	return nil
}

func rescueError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Windows 操作超时，请刷新并核对当前状态")
	}
	if errors.Is(err, context.Canceled) {
		return errors.New("急救操作已中止，请刷新当前状态")
	}
	msg := strings.ToLower(err.Error())
	for _, v := range []struct{ token, label string }{
		{"netpulse_adapter_changed", ErrAdapterChanged.Error()}, {"netpulse_dhcp", "DHCP 服务未能处理租约，请检查网线、DHCP 服务及当前网卡"}, {"netpulse_profile", "网卡无活动网络配置文件，或网络配置文件由域策略管理"}, {"netpulse_power", "网卡驱动未提供可修改的设备省电设置"}, {"netpulse_route", "静态路由已变化，请刷新再操作"}, {"netpulse_firewall", "同名防火墙规则已存在或由其他策略管理，请核对防火墙策略"}, {"netpulse_native", "Windows 系统工具返回失败，请检查系统服务与组策略"}, {"access is denied", "Windows 拒绝访问，请检查管理员权限与组策略"}, {"access denied", "Windows 拒绝访问，请检查管理员权限与组策略"}, {"already exists", "配置已存在，请刷新当前状态"}, {"not supported", "当前 Windows 版本或网卡驱动不支持这项操作"},
	} {
		if strings.Contains(msg, v.token) {
			return errors.New(v.label)
		}
	}
	return fmt.Errorf("本机网络操作未完成：%w", err)
}
