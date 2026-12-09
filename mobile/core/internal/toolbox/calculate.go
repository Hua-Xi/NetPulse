package toolbox

import (
	"errors"
	"math/big"
	"net"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"netpulse.mobile/internal/oui"
	"strconv"
	"strings"
)

type Network struct {
	Mask      string   `json:"mask"`
	Prefix    string   `json:"prefix"`
	Last      string   `json:"last"`
	Addresses string   `json:"addresses"`
	Parts     []string `json:"parts"`
}

func CIDR(s string, split *int) (Network, error) {
	var out Network
	s = strings.TrimSpace(networkinput.Normalize(s))
	addr, mask, hasMask := strings.Cut(s, "/")
	if hasMask {
		addr, mask = strings.TrimSpace(addr), strings.TrimSpace(mask)
		if strings.Contains(mask, ".") {
			ip := net.ParseIP(mask).To4()
			if ip == nil {
				return out, errors.New("IPv4 掩码格式无效")
			}
			prefix, total := net.IPMask(ip).Size()
			if total != 32 {
				return out, errors.New("请输入连续的 IPv4 掩码")
			}
			mask = strconv.Itoa(prefix)
		}
		s = addr + "/" + mask
	}
	p, e := netip.ParsePrefix(s)
	if e != nil {
		return out, errors.New("请输入 IP/前缀长度或 IPv4/点分掩码")
	}
	p = p.Masked()
	n := p.Addr().BitLen()
	bits := p.Bits()
	if split != nil {
		bits = *split
	}
	if bits < p.Bits() || bits > n || bits-p.Bits() > 8 {
		return out, errors.New("子前缀须在原网段内，一次最多拆分 256 段")
	}
	start := new(big.Int).SetBytes(p.Addr().AsSlice())
	one := big.NewInt(1)
	count := new(big.Int).Lsh(big.NewInt(1), uint(n-p.Bits()))
	value := func(i *big.Int) netip.Addr { a, _ := netip.AddrFromSlice(i.FillBytes(make([]byte, n/8))); return a }
	last := new(big.Int).Add(start, count)
	last.Sub(last, one)
	out = Network{Prefix: p.String(), Last: value(last).String(), Addresses: count.String()}
	if n == 32 {
		out.Mask = net.IP(net.CIDRMask(p.Bits(), 32)).String()
	} else {
		out.Mask = "/" + strconv.Itoa(p.Bits())
	}
	step := new(big.Int).Lsh(big.NewInt(1), uint(n-bits))
	for i := 0; i < 1<<(bits-p.Bits()); i++ {
		out.Parts = append(out.Parts, netip.PrefixFrom(value(start), bits).String())
		start.Add(start, step)
	}
	return out, nil
}

type Formats struct {
	Vendor   string `json:"vendor,omitempty"`
	Standard string `json:"standard"`
	Huawei   string `json:"huawei"`
	Cisco    string `json:"cisco"`
	Plain    string `json:"plain"`
}

func MAC(s string) (Formats, error) {
	s = strings.TrimSpace(networkinput.Normalize(s))
	if len(s) == 14 && s[4] == '-' && s[9] == '-' {
		s = strings.ReplaceAll(s, "-", ".")
	}
	if len(s) == 12 {
		var pairs []string
		for i := 0; i < 12; i += 2 {
			pairs = append(pairs, s[i:i+2])
		}
		s = strings.Join(pairs, ":")
	}
	a, e := net.ParseMAC(s)
	if e != nil || len(a) != 6 {
		return Formats{}, errors.New("需要 48 位 MAC 地址")
	}
	raw := strings.ReplaceAll(a.String(), ":", "")
	groups := []string{raw[:4], raw[4:8], raw[8:]}
	return Formats{Standard: a.String(), Huawei: strings.Join(groups, "-"), Cisco: strings.Join(groups, "."), Plain: strings.ToUpper(raw), Vendor: diag.LookupOUI(a.String())}, nil
}
func Magic(s string) ([]byte, error) {
	m, e := MAC(s)
	if e != nil {
		return nil, e
	}
	a, _ := net.ParseMAC(m.Standard)
	if a[0]&1 != 0 || m.Plain == "000000000000" {
		return nil, errors.New("请选择单播设备 MAC")
	}
	b := make([]byte, 102)
	for i := 0; i < 6; i++ {
		b[i] = 255
	}
	for i := 6; i < 102; i += 6 {
		copy(b[i:], a)
	}
	return b, nil
}
