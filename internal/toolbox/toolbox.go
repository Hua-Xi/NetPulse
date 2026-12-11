package toolbox

import (
	"bufio"
	"context"
	"errors"
	"netpulse/internal/diag"

	"io"
	"math/big"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

type Network struct {
	Prefix    string   `json:"prefix"`
	Last      string   `json:"last"`
	Addresses string   `json:"addresses"`
	Parts     []string `json:"parts"`
}

func CIDR(s string, split *int) (Network, error) {
	var out Network
	s = strings.TrimSpace(strings.Map(func(ch rune) rune {
		switch {
		case ch == '　':
			return ' '
		case ch == '。':
			return '.'
		case ch >= '！' && ch <= '～':
			return ch - 0xFEE0
		default:
			return ch
		}
	}, s))
	if address, prefix, ok := strings.Cut(s, "/"); ok {
		s = strings.TrimSpace(address) + "/" + strings.TrimSpace(prefix)
	}
	p, e := netip.ParsePrefix(s)
	if e != nil {
		return out, errors.New("请输入有效的 IP/前缀长度，例如 192.168.10.5/26 或 2001:db8::1/64")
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
	s = strings.TrimSpace(s)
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
func Wake(ctx context.Context, s string) error {
	b, e := Magic(s)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	c, e := (&net.Dialer{}).DialContext(ctx, "udp4", "255.255.255.255:9")
	if e != nil {
		return e
	}
	defer c.Close()
	d, _ := ctx.Deadline()
	c.SetWriteDeadline(d)
	_, e = c.Write(b)
	return e
}

type Mapping struct {
	Line int    `json:"line"`
	IP   string `json:"ip"`
	Name string `json:"name"`
	Note string `json:"note"`
}

func Hosts(r io.Reader) ([]Mapping, error) {
	s := bufio.NewScanner(io.LimitReader(r, (2<<20)+1))
	s.Buffer(make([]byte, 4096), 65536)
	out := []Mapping{}
	n := 0
	seen := map[string]string{}
	for s.Scan() {
		n++
		line, _, _ := strings.Cut(s.Text(), "#")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 2 {
			out = append(out, Mapping{Line: n, Name: f[0], Note: "格式异常"})
			continue
		}
		ip, e := netip.ParseAddr(f[0])
		for _, host := range f[1:] {
			note := "自定义映射"
			name := strings.ToLower(host)
			switch {
			case e != nil:
				note = "地址格式异常"
			case name == "localhost" && ip.IsLoopback():
				note = "本机回环"
			case name == "localhost":
				note = "异常：localhost 指向非回环地址"
			case seen[name] != "" && seen[name] != ip.String():
				note = "同名多地址，需核对"
			}
			out = append(out, Mapping{n, f[0], host, note})
			seen[name] = ip.String()
			if len(out) > 16000 {
				return nil, errors.New("映射超过显示上限")
			}
		}
	}
	return out, s.Err()
}

type Port struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	Port     int    `json:"port"`
	PID      int    `json:"pid"`
	Process  string `json:"process"`
}

func portName(pid int, names map[int]string) string {
	if s := names[pid]; s != "" {
		return s
	}
	return "PID " + strconv.Itoa(pid)
}

type Socket struct {
	PortInfo   Port
	Remote     string
	RemotePort int
	State      string
}
