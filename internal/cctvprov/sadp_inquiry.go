package cctvprov

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/ipv4"
)

type SADPObservation struct {
	Message    string   `json:"message"`
	Fields     []string `json:"fields"`
	Serial     string   `json:"serial,omitempty"`
	Firmware   string   `json:"firmware,omitempty"`
	sdkTLSPort uint32
}

var tagName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,39}$`)

// No content, attributes or namespaces are included in the field list.
func readInquiry(raw []byte, ip, mac, uuid string) (SADPObservation, bool) {
	var data struct {
		XMLName                                           xml.Name
		Uuid, IPv4Address, MAC, DeviceSN, SoftwareVersion string
		Result                                            string
		SDKOverTLSPort                                    uint32
	}
	if len(raw) > 32768 || xml.Unmarshal(raw, &data) != nil || (data.IPv4Address != "" && data.IPv4Address != ip) || (data.Uuid != "" && !strings.EqualFold(uuid, data.Uuid)) {
		return SADPObservation{}, false
	}
	address, e := net.ParseMAC(data.MAC)
	if e != nil || address.String() != mac {
		return SADPObservation{}, false
	}
	r := SADPObservation{sdkTLSPort: data.SDKOverTLSPort, Message: "设备已响应发现。此回包没有经验证的原厂找回材料；请在 SADP 的「忘记密码」页导出 XML 或二维码。"}
	if data.XMLName.Local != "ProbeMatch" {
		r.Message = "收到目标设备的其他格式回包，下面仅展示标签。请用原厂工具核对这台设备支持的方式。"
	}
	switch strings.ToLower(strings.TrimSpace(data.Result)) {
	case "failed", "failure", "denied", "refused", "forbidden":
		r.Message = "设备明确拒绝了请求。请核对设备状态，并从原厂工具的忘记密码页办理。"
	}
	if len(data.DeviceSN) <= 96 {
		r.Serial = strings.TrimSpace(data.DeviceSN)
	}
	if len(data.SoftwareVersion) <= 96 {
		r.Firmware = strings.TrimSpace(data.SoftwareVersion)
	}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	path := []string{}
	seen := map[string]bool{}
	roots := 0
	for {
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return SADPObservation{}, false
		}
		switch n := t.(type) {
		case xml.StartElement:
			if len(path) == 0 {
				roots++
				if roots > 1 {
					return SADPObservation{}, false
				}
			}
			name := n.Name.Local
			if !tagName.MatchString(name) {
				name = "其他节点"
			}
			if len(path) >= 12 {
				return SADPObservation{}, false
			}
			path = append(path, name)
			p := strings.Join(path, "/")
			if !seen[p] && len(r.Fields) < 48 {
				r.Fields = append(r.Fields, p)
				seen[p] = true
			}
		case xml.EndElement:
			path = path[:len(path)-1]
		}
	}
	return r, true
}

func inquireSocket(ctx context.Context, c *net.UDPConn, destinations []*net.UDPAddr, ip, mac string) (SADPObservation, error) {
	var id [16]byte
	if _, e := rand.Read(id[:]); e != nil {
		return SADPObservation{}, e
	}
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	uuid := fmt.Sprintf("%X-%X-%X-%X-%X", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
	query := []byte("<Probe><Uuid>" + uuid + "</Uuid><Types>inquiry</Types></Probe>")
	deadline, ok := ctx.Deadline()
	if !ok {
		return SADPObservation{}, errors.New("设备查询需要超时限制")
	}
	if e := c.SetDeadline(deadline); e != nil {
		return SADPObservation{}, e
	}
	stop := context.AfterFunc(ctx, func() { c.SetDeadline(time.Now()) })
	defer stop()
	sent := false
	for _, dst := range destinations {
		if ctx.Err() != nil {
			return SADPObservation{}, ctx.Err()
		}
		if _, err := c.WriteToUDP(query, dst); err == nil {
			sent = true
		}
	}
	if !sent {
		return SADPObservation{}, errors.New("网卡未能发出发现请求")
	}
	buf := make([]byte, 32769)
	for i := 0; i < 4096; i++ {
		n, src, e := c.ReadFromUDP(buf)
		if e != nil {
			if ctx.Err() != nil {
				return SADPObservation{}, ctx.Err()
			}
			return SADPObservation{}, e
		}
		if src.IP.String() != ip {
			continue
		}
		if r, ok := readInquiry(buf[:n], ip, mac, uuid); ok {
			return r, nil
		}
	}
	return SADPObservation{}, errors.New("收到的其他设备回包太多，请选择具体网卡重试")
}

func inquiryNIC(ctx context.Context, n net.Interface, ip, mac string) (SADPObservation, error) {
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 37020}
	addrs, e := n.Addrs()
	if e != nil {
		return SADPObservation{}, e
	}
	dsts := []*net.UDPAddr{group}
	seen := map[string]bool{}
	hasIPv4 := false
	for _, a := range addrs {
		p, e := netip.ParsePrefix(a.String())
		if e != nil || !p.Addr().Is4() {
			continue
		}
		hasIPv4 = true
		if p.Bits() >= 31 || p.Bits() == 0 {
			continue
		}
		base := p.Masked().Addr().As4()
		mask := net.CIDRMask(p.Bits(), 32)
		for i := range base {
			base[i] |= ^mask[i]
		}
		b := net.IP(base[:])
		if !seen[b.String()] {
			dsts = append(dsts, &net.UDPAddr{IP: b, Port: 37020})
			seen[b.String()] = true
		}
	}
	if !hasIPv4 {
		return SADPObservation{}, errors.New("网卡没有 IPv4 地址")
	}
	c, e := net.ListenMulticastUDP("udp4", &n, group)
	if e != nil {
		return SADPObservation{}, e
	}
	defer c.Close()
	p := ipv4.NewPacketConn(c)
	if e = p.SetMulticastInterface(&n); e != nil {
		return SADPObservation{}, e
	}
	if e = p.SetMulticastTTL(1); e != nil {
		return SADPObservation{}, e
	}
	return inquireSocket(ctx, c, dsts, ip, mac)
}

// InspectSADP queries discovery metadata only. No unicast fallback is performed.
func InspectSADP(parent context.Context, index int, mac, ip string) (SADPObservation, error) {
	m, e := net.ParseMAC(mac)
	addr, x := netip.ParseAddr(ip)
	if e != nil || len(m) != 6 || m[0]&1 != 0 || m.String() == "00:00:00:00:00:00" || x != nil || !addr.Is4() || !addr.IsGlobalUnicast() && !addr.IsLinkLocalUnicast() {
		return SADPObservation{}, errors.New("请选择带有效 MAC 和 IPv4 地址的发现记录")
	}
	ifs, e := net.Interfaces()
	if e != nil {
		return SADPObservation{}, e
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	type result struct {
		r SADPObservation
		e error
	}
	ch := make(chan result, len(ifs))
	var wg sync.WaitGroup
	count := 0
	for _, n := range ifs {
		if index != 0 && n.Index != index || n.Flags&net.FlagUp == 0 || n.Flags&net.FlagMulticast == 0 || n.Flags&net.FlagLoopback != 0 {
			continue
		}
		count++
		wg.Add(1)
		go func(n net.Interface) { defer wg.Done(); r, e := inquiryNIC(ctx, n, ip, m.String()); ch <- result{r, e} }(n)
	}
	defer func() { cancel(); wg.Wait() }()
	if count == 0 {
		return SADPObservation{}, errors.New("没有可用的 IPv4 组播网卡，请检查网线和网卡")
	}
	timeout := false
	for i := 0; i < count; i++ {
		v := <-ch
		if v.e == nil {
			return v.r, nil
		}
		var netErr net.Error
		if errors.As(v.e, &netErr) && netErr.Timeout() {
			timeout = true
		}
	}
	if parent.Err() != nil {
		return SADPObservation{}, parent.Err()
	}
	if timeout {
		return SADPObservation{}, errors.New("3 秒内没有收到该 IP 和 MAC 的匹配回包，请核对 VLAN 和网卡，或在 SADP 中导出原厂 XML")
	}
	return SADPObservation{}, errors.New("未能在网卡上收发 SADP，请检查 UDP 37020 占用和网卡设置")
}
