package storage

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"netpulse/internal/inventory"
	"netpulse/internal/roster"
	"netpulse/internal/scanner"
)

type PointEntry struct {
	roster.Device
	Spot string `json:"spot"`
}

func (p *PointEntry) normalize() error {
	if len(p.ConflictingSerials) > 0 {
		return fmt.Errorf("%s 的设备报告了相互矛盾的序列号，请核对后入账", p.IP)
	}
	ip, err := netip.ParseAddr(p.IP)
	if err != nil || !ip.Is4() || ip.IsMulticast() || ip.IsUnspecified() || ip.String() == "255.255.255.255" {
		return errors.New("入账需要有效的单播 IPv4 地址")
	}
	p.IP = ip.String()
	if p.MAC != "" {
		m, err := net.ParseMAC(p.MAC)
		if err != nil || len(m) != 6 || m[0]&1 != 0 || m.String() == "00:00:00:00:00:00" {
			return fmt.Errorf("%s 的 MAC 无法识别", p.IP)
		}
		p.MAC = m.String()
	}
	p.Spot = strings.TrimSpace(p.Spot)
	for _, v := range []string{p.Spot, p.Name, p.Serial, p.Model} {
		if len(v) > 512 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return errors.New("点位或身份字段过长，或含控制字符")
		}
	}
	return nil
}

// SavePointLedger commits the whole selection together. Human-entered spot notes
// follow a device across observations and stay separate from address reservations.
func (s *Store) SavePointLedger(ctx context.Context, entries []PointEntry, observedAt string) error {
	if s == nil || len(entries) == 0 || len(entries) > 10000 {
		return errors.New("请选择要写入当前现场台账的设备")
	}
	var observed time.Time
	if observedAt != "" {
		var err error
		observed, err = time.Parse(time.RFC3339Nano, observedAt)
		if err != nil {
			return errors.New("观测时间无效，请刷新设备列表")
		}
	}
	seenIP := map[string]int{}
	for i := range entries {
		if err := entries[i].normalize(); err != nil {
			return err
		}
		seenIP[entries[i].IP]++
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	prior, err := assets(ctx, tx)
	if err != nil {
		return err
	}
	byKey := map[string]inventory.Asset{}
	bySN := map[string][]string{}
	byIP := map[string][]string{}
	for _, a := range prior {
		if a.Last.Camera != nil && a.Serial == "" {
			a.Serial = a.Last.Camera.Serial
		}
		byKey[a.Key] = a
		if a.Serial != "" {
			bySN[a.Serial] = append(bySN[a.Serial], a.Key)
		}
		byIP[a.Last.Address] = append(byIP[a.Last.Address], a.Key)
	}
	updated := map[string]bool{}
	incomingKeys, incomingSerials := map[string]bool{}, map[string]bool{}
	for _, p := range entries {
		host := scanner.Host{Address: p.IP, MAC: p.MAC}
		key := inventory.Key(host)
		if incomingKeys[key] || p.Serial != "" && incomingSerials[p.Serial] || p.MAC == "" && seenIP[p.IP] > 1 {
			return fmt.Errorf("%s 的身份重复或缺少可区分的 MAC，请核对后分别入账", p.IP)
		}
		incomingKeys[key] = true
		if p.Serial != "" {
			incomingSerials[p.Serial] = true
		}
		old, exists := byKey[key]
		if matches := bySN[p.Serial]; len(matches) > 0 {
			if len(matches) != 1 || exists && old.Key != matches[0] {
				return fmt.Errorf("%s 与台账中另一台设备的序列号冲突", p.IP)
			}
			old, exists = byKey[matches[0]], true
		}
		if !exists && p.MAC == "" && len(byIP[p.IP]) > 0 {
			return fmt.Errorf("%s 已登记其他身份，请核对 MAC 或完整序列号", p.IP)
		}
		if !exists && p.MAC != "" && len(byIP[p.IP]) == 1 && seenIP[p.IP] == 1 {
			weak := byKey[byIP[p.IP][0]]
			if weak.Last.MAC == "" && weak.Serial == "" && weak.Spot == "" && weak.Name == "" && weak.Area == "" && weak.Tags == "" && !weak.Trusted {
				old, exists = weak, true
			}
		}
		if exists {
			if old.Serial != "" && p.Serial != "" && old.Serial != p.Serial || old.Last.MAC != "" && p.MAC != "" && !strings.EqualFold(strings.ReplaceAll(old.Last.MAC, "-", ":"), p.MAC) {
				return fmt.Errorf("%s 的 MAC / 序列号与台账不一致", p.IP)
			}
			if old.Last.MAC != "" && p.MAC == "" {
				key = old.Key
			}
			if old.Last.Address != p.IP {
				previous, _ := time.Parse(time.RFC3339Nano, old.Seen)
				if observed.IsZero() || previous.After(observed) {
					return fmt.Errorf("%s 的地址已变化，请重新扫描", p.IP)
				}
			}
			if updated[old.Key] {
				return fmt.Errorf("%s 的多个条目指向同一个已有资产", p.IP)
			}
			updated[old.Key] = true
			if old.Key != key {
				if _, err = tx.ExecContext(ctx, "DELETE FROM inventory_assets WHERE k=?", old.Key); err != nil {
					return err
				}
			}
		}
		old.Key = key
		old.Last.Address = p.IP
		if p.MAC != "" {
			old.Last.MAC = p.MAC
		}
		if p.Serial != "" {
			old.Serial = p.Serial
		}
		if p.Model != "" {
			old.Model = p.Model
		}
		if p.Spot != "" {
			old.Spot = p.Spot
		}
		if p.Name != "" && old.Last.Name == "" {
			old.Last.Name = p.Name
		}
		previous, _ := time.Parse(time.RFC3339Nano, old.Seen)
		if !observed.IsZero() && !previous.After(observed) {
			old.Last.State = "up"
			old.Seen = observedAt
		}
		if err = writeAsset(ctx, tx, old); err != nil {
			return err
		}
	}
	return tx.Commit()
}
