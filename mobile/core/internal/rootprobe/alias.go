// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
)

type Alias struct {
	NIC  string `json:"nic"`
	CIDR string `json:"cidr"`
}
type aliasStatus struct {
	Interfaces []string `json:"interfaces"`
	Aliases    []Alias  `json:"aliases"`
}
type aliasInterface struct {
	name  string
	index int
	addrs []netip.Addr
}
type aliasRecord struct {
	Alias
	index  int
	prefix netip.Prefix
}
type aliasSession struct {
	snapshot func() ([]aliasInterface, error)
	change   func(index int, prefix netip.Prefix, add bool) error
	records  []aliasRecord
}

var aliasNIC = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$`)

func privateIPv4(addr netip.Addr) bool {
	return addr.Is4() && (addr.IsPrivate() || addr.IsLinkLocalUnicast())
}

func safeAlias(raw string) (netip.Prefix, error) {
	p, err := netip.ParsePrefix(raw)
	if err != nil || !privateIPv4(p.Addr()) || p.Bits() < 8 || p.Bits() > 30 {
		return netip.Prefix{}, errors.New("请输入私有或 169.254 IPv4 和 /8–/30 掩码")
	}
	netAddr := p.Masked().Addr()
	network := netAddr.As4()
	hostMask := ^uint32(0) >> p.Bits()
	last := netip.AddrFrom4([4]byte{network[0] | byte(hostMask>>24), network[1] | byte(hostMask>>16), network[2] | byte(hostMask>>8), network[3] | byte(hostMask)})
	if !privateIPv4(netAddr) || !privateIPv4(last) || p.Addr() == netAddr || p.Addr() == last {
		return netip.Prefix{}, errors.New("辅助地址须为完整私有网段内的可用主机地址")
	}
	return p, nil
}

func (s *aliasSession) status(nics []aliasInterface) aliasStatus {
	out := aliasStatus{Interfaces: []string{}, Aliases: []Alias{}}
	for _, nic := range nics {
		out.Interfaces = append(out.Interfaces, nic.name)
	}
	for _, record := range s.records {
		out.Aliases = append(out.Aliases, record.Alias)
	}
	return out
}

func (s *aliasSession) run(q Request) (aliasStatus, error) {
	nics, err := s.snapshot()
	if err != nil {
		return aliasStatus{}, err
	}
	switch q.Action {
	case "list_aliases":
	case "clear_aliases":
		err = s.clear()
	case "del_alias":
		p, e := safeAlias(q.CIDR)
		if e != nil {
			return aliasStatus{}, e
		}
		i := slices.IndexFunc(s.records, func(r aliasRecord) bool { return r.NIC == q.NIC && r.prefix == p })
		if i < 0 {
			return aliasStatus{}, errors.New("只能撤销本次由 NetPulse 挂载的地址")
		}
		err = s.remove(i, nics)
	case "add_alias":
		err = s.add(q, nics)
	default:
		err = errors.New("未知临时辅助地址操作")
	}
	return s.status(nics), err
}

func (s *aliasSession) add(q Request, nics []aliasInterface) error {
	i := slices.IndexFunc(nics, func(n aliasInterface) bool { return n.name == q.NIC })
	if i < 0 || q.NIC == "lo" || !aliasNIC.MatchString(q.NIC) {
		return errors.New("请选择实际存在的非回环网卡")
	}
	var p netip.Prefix
	used := func(ip netip.Addr) bool {
		return slices.ContainsFunc(nics, func(n aliasInterface) bool { return slices.Contains(n.addrs, ip) })
	}
	switch {
	case q.CIDR != "" && q.TargetIP == "":
		var err error
		if p, err = safeAlias(q.CIDR); err != nil {
			return err
		}
	case q.CIDR == "" && q.TargetIP != "":
		target, err := netip.ParseAddr(q.TargetIP)
		if err != nil || !privateIPv4(target) {
			return errors.New("目标必须是私有或 169.254 IPv4")
		}
		if used(target) {
			return errors.New("目标设备的地址已被本机使用，请先核对地址冲突")
		}
		network := netip.PrefixFrom(target, 24).Masked()
		for _, r := range s.records {
			if r.NIC == q.NIC && r.index == nics[i].index && r.prefix.Contains(target) && slices.Contains(nics[i].addrs, r.prefix.Addr()) {
				return nil
			}
		}
		for _, octet := range []byte{240, 241, 242, 249, 239, 200} {
			a := network.Addr().As4()
			a[3] = octet
			ip := netip.AddrFrom4(a)
			if ip != target && !used(ip) {
				p = netip.PrefixFrom(ip, 24)
				break
			}
		}
		if !p.IsValid() {
			return errors.New("候选辅助地址均被本机占用，请手动填写 CIDR")
		}
	default:
		return errors.New("请填写目标设备 IP 或显式 CIDR")
	}
	if used(p.Addr()) {
		if slices.ContainsFunc(s.records, func(r aliasRecord) bool { return r.index == nics[i].index && r.prefix == p }) {
			return nil
		}
		return errors.New("此地址已由本机使用")
	}
	if len(s.records) >= 16 {
		return errors.New("本次最多挂载 16 个临时地址")
	}
	if err := s.change(nics[i].index, p, true); err != nil {
		return fmt.Errorf("无法加辅助地址：%w", err)
	}
	if stale := slices.IndexFunc(s.records, func(r aliasRecord) bool { return r.NIC == q.NIC && r.prefix == p }); stale >= 0 {
		s.records = slices.Delete(s.records, stale, stale+1)
	}
	s.records = append(s.records, aliasRecord{Alias: Alias{NIC: q.NIC, CIDR: p.String()}, index: nics[i].index, prefix: p})
	return nil
}

func (s *aliasSession) remove(i int, nics []aliasInterface) error {
	r := s.records[i]
	if slices.ContainsFunc(nics, func(n aliasInterface) bool {
		return n.index == r.index && n.name == r.NIC && slices.Contains(n.addrs, r.prefix.Addr())
	}) {
		if err := s.change(r.index, r.prefix, false); err != nil {
			return fmt.Errorf("无法撤销 %s：%w", r.CIDR, err)
		}
	}
	s.records = slices.Delete(s.records, i, i+1)
	return nil
}

func (s *aliasSession) clear() error {
	if len(s.records) == 0 {
		return nil
	}
	nics, err := s.snapshot()
	if err != nil {
		return err
	}
	for i := len(s.records) - 1; i >= 0; i-- {
		err = errors.Join(err, s.remove(i, nics))
	}
	return err
}
