package cctvprov

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
)

type Device struct {
	IP        string `json:"ip"`
	Name      string `json:"name"`
	Vendor    string `json:"vendor"`
	BaseURL   string `json:"baseURL,omitempty"`
	Profile   string `json:"profile,omitempty"`
	Interface string `json:"interface,omitempty"`
	SubRTSP   string `json:"subRTSP,omitempty"`
	MainRTSP  string `json:"mainRTSP,omitempty"`
	MAC       string `json:"mac,omitempty"`
}

var (
	ErrInactiveDevice = errors.New("这台设备还未激活，请先使用厂商官方工具激活")
	ErrDeviceChanged  = errors.New("发现记录里的 MAC 与所选设备不一致，请先核对 IP")
)

type Change struct {
	DahuaNIC       int              `json:"dahuaNIC,omitempty"`
	UseDHCP        bool             `json:"useDHCP,omitempty"`
	Reboot         bool             `json:"reboot,omitempty"`
	Encoder        *EncoderSettings `json:"encoder,omitempty"`
	Hostname       string           `json:"hostname,omitempty"`
	StartIP        string           `json:"startIP"`
	Mask           string           `json:"mask"`
	Gateway        string           `json:"gateway"`
	DNS            string           `json:"dns"`
	Name           string           `json:"name"`
	CSV            string           `json:"csv"`
	NTP            string           `json:"ntp"`
	TimeOSD        *bool            `json:"timeOSD"`
	RotatePassword bool             `json:"rotatePassword"`
}
type Credentials struct{ User, Password, NewPassword string }

func (Credentials) MarshalJSON() ([]byte, error) { return json.Marshal(struct{}{}) }

type Diff struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
	Known  bool   `json:"known"`
}
type Row struct {
	IP      string `json:"ip"`
	Name    string `json:"name"`
	Changes []Diff `json:"changes"`
}
type operation struct {
	device Device
	change Change
}
type Plan struct {
	Rows []Row `json:"rows"`
	ops  []operation
}
type Result struct {
	IP              string   `json:"ip"`
	Applied         []string `json:"applied,omitempty"`
	RebootNeeded    bool     `json:"rebootNeeded,omitempty"`
	PasswordChanged bool     `json:"passwordChanged,omitempty"`
	OK              bool     `json:"ok"`
	Message         string   `json:"message"`
}

func (d Device) Endpoint() (*url.URL, error) {
	ip, e := netip.ParseAddr(d.IP)
	if e != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsMulticast() {
		return nil, errors.New("请填写单台摄像头的 IPv4 地址")
	}
	raw := d.BaseURL
	if raw == "" {
		raw = "http://" + d.IP
	}
	u, e := url.Parse(raw)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Hostname() != d.IP || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("管理地址只能指向所选设备，账号密码请填在凭据框")
	}
	for _, s := range []string{d.SubRTSP, d.MainRTSP} {
		if s != "" {
			r, e := url.Parse(s)
			if e != nil || r.Scheme != "rtsp" || r.Hostname() != d.IP || r.User != nil || r.Fragment != "" || r.RawQuery != "" && !safeStreamQuery(r) {
				return nil, errors.New("码流地址应指向本机设备，不能含登录信息")
			}
		}
	}
	return u, nil
}
func safeStreamQuery(u *url.URL) bool {
	for k, v := range u.Query() {
		if k != "channel" && k != "subtype" {
			return false
		}
		for _, s := range v {
			for _, c := range s {
				if c < '0' || c > '9' {
					return false
				}
			}
		}
	}
	return true
}
func key(s string) string {
	if m, e := net.ParseMAC(strings.TrimSpace(s)); e == nil {
		return m.String()
	}
	return strings.TrimSpace(s)
}
func names(s string) (map[string]string, error) {
	out := map[string]string{}
	if len(s) > 128*1024 {
		return nil, errors.New("映射表太大")
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(s, "\ufeff")))
	r.FieldsPerRecord = 2
	r.TrimLeadingSpace = true
	for i := 0; ; i++ {
		a, e := r.Read()
		if e == io.EOF {
			return out, nil
		}
		if e != nil {
			return nil, fmt.Errorf("映射表第 %d 行需要两列", i+1)
		}
		k := key(a[0])
		if i == 0 && (strings.EqualFold(k, "IP") || strings.EqualFold(k, "IP/MAC") || strings.EqualFold(k, "MAC")) {
			continue
		}
		if net.ParseIP(k) == nil {
			if _, e := net.ParseMAC(k); e != nil {
				return nil, errors.New("映射表第一列应是 IP 或 MAC")
			}
		}
		v := strings.TrimSpace(a[1])
		if len(v) == 0 || len(v) > 256 || out[k] != "" {
			return nil, errors.New("点位名为空、过长或地址重复")
		}
		out[k] = v
	}
}
func Preview(devices []Device, c Change, occupied map[string]bool) (Plan, error) {
	var p Plan
	if c.DahuaNIC != 0 {
		if c.DahuaNIC < 0 || (!c.UseDHCP && c.StartIP == "") || c.Reboot || c.RotatePassword || c.Encoder != nil || c.Hostname != "" || c.Name != "" || c.CSV != "" || c.NTP != "" || c.TimeOSD != nil {
			return p, errors.New("大华网口改参仅支持单独设置静态地址或 DHCP")
		}
		for _, d := range devices {
			m, e := net.ParseMAC(d.MAC)
			if !strings.EqualFold(d.Vendor, "dahua") || e != nil || len(m) != 6 || m[0]&1 != 0 {
				return p, errors.New("请仅勾选发现列表中带 MAC 的大华设备")
			}
		}
	}
	if len(devices) < 1 || len(devices) > 256 {
		return p, errors.New("每批可选 1–256 台摄像头")
	}
	labels, e := names(c.CSV)
	if e != nil {
		return p, e
	}
	if c.UseDHCP && (c.StartIP != "" || c.Mask != "" || c.Gateway != "" || c.DNS != "") {
		return p, errors.New("自动获取地址时请清空静态地址、掩码、网关和 DNS")
	}
	if c.Reboot && (c.UseDHCP || c.Encoder != nil || c.Hostname != "" || c.StartIP != "" || c.Mask != "" || c.Gateway != "" || c.DNS != "" || c.Name != "" || c.CSV != "" || c.NTP != "" || c.TimeOSD != nil || c.RotatePassword) {
		return p, errors.New("重启请单独预览，下发配置后再安排重启")
	}
	if c.Hostname != "" && !validHostname(c.Hostname) {
		return p, errors.New("设备主机名限 1–63 位字母、数字和中划线，首尾不能是中划线")
	}
	if len(c.Name) > 256 {
		return p, errors.New("点位名太长")
	}
	var next netip.Addr
	var bits int
	if c.StartIP != "" {
		next, e = netip.ParseAddr(c.StartIP)
		mask := net.ParseIP(c.Mask).To4()
		if e != nil || !next.Is4() || mask == nil {
			return p, errors.New("请填写起始 IPv4 和子网掩码")
		}
		bits, _ = net.IPMask(mask).Size()
		if bits < 1 || bits > 30 {
			return p, errors.New("子网掩码不适合分配摄像头地址")
		}
	} else if c.Mask != "" {
		return p, errors.New("填了掩码还需要起始 IP")
	}
	for _, s := range []string{c.Gateway, c.DNS, c.NTP} {
		if s != "" && net.ParseIP(s).To4() == nil {
			return p, errors.New("网关、DNS 和 NTP 请填写 IPv4 地址")
		}
	}
	taken := map[string]bool{}
	for _, d := range devices {
		if _, e := d.Endpoint(); e != nil {
			return p, e
		}
		if taken[d.IP] {
			return p, errors.New("设备 IP 重复")
		}
		taken[d.IP] = true
	}
	var subnet netip.Prefix
	if next.IsValid() {
		subnet = netip.PrefixFrom(next, bits).Masked()
		if c.Gateway != "" && !subnet.Contains(netip.MustParseAddr(c.Gateway)) {
			return p, errors.New("网关不在分配的网段")
		}
	}
	for _, d := range devices {
		v := c
		if c.Encoder != nil {
			copy := *c.Encoder
			if !copy.valid() {
				return Plan{}, errors.New("请核对编码参数和码率模式")
			}
			v.Encoder = &copy
		}
		v.CSV = ""
		if c.TimeOSD != nil {
			value := *c.TimeOSD
			v.TimeOSD = &value
		}
		if t := labels[d.IP]; t != "" {
			v.Name = t
		} else if t := labels[key(d.MAC)]; t != "" {
			v.Name = t
		}
		if c.StartIP != "" {
			if !next.IsValid() || next.IsLoopback() || next.IsMulticast() || next.As4()[0] == 0 || !subnet.Contains(next) || next == subnet.Addr() || !subnet.Contains(next.Next()) || next.String() == c.Gateway {
				return Plan{}, errors.New("地址范围越过网段或碰到网关、网络号、广播地址")
			}
			v.StartIP = next.String()
			if v.StartIP != d.IP && (occupied[v.StartIP] || taken[v.StartIP]) {
				return Plan{}, fmt.Errorf("%s 已被占用或预留", v.StartIP)
			}
			next = next.Next()
		}
		r := Row{IP: d.IP, Name: d.Name}
		add := func(f, old, new string, known bool) {
			if new != "" {
				r.Changes = append(r.Changes, Diff{f, old, new, known})
			}
		}
		if v.Encoder != nil {
			add("视频编码", "", v.Encoder.String()+"（如切换编码，设备可能软重启失联 20–30 秒）", false)
		}
		if c.UseDHCP {
			add("地址分配", "", "自动获取，改完请重新发现设备", false)
		}
		if c.DahuaNIC > 0 {
			add("写入接口", "", "DHIP 核对网口 → 大华 CGI 认证改参，收到回执后请重新发现", false)
		}
		if (v.StartIP != "" || v.UseDHCP) && strings.EqualFold(d.Vendor, "hikvision") {
			add("写入接口", "", "海康 ISAPI 登录改参", false)
		}
		if c.Reboot {
			add("软重启", "", "重启设备，录像和实时画面将短暂中断", false)
		}
		add("设备主机名", "", v.Hostname, false)
		add("设备 IP", d.IP, v.StartIP, true)
		add("子网掩码", "", v.Mask, false)
		add("网关", "", v.Gateway, false)
		add("DNS", "", v.DNS, false)
		add("点位名称", d.Name, v.Name, d.Name != "")
		add("NTP", "", v.NTP, false)
		if v.TimeOSD != nil {
			state := "关"
			if *v.TimeOSD {
				state = "开"
			}
			add("时间水印", "", state, false)
		}
		if v.RotatePassword {
			add("登录密码", "", "更新密码", false)
		}
		if len(r.Changes) == 0 {
			if c.CSV != "" {
				continue
			}
			return Plan{}, errors.New("请至少选择一项改动")
		}
		p.Rows = append(p.Rows, r)
		p.ops = append(p.ops, operation{d, v})
	}
	if len(p.ops) == 0 {
		return Plan{}, errors.New("映射表中没有选中设备")
	}
	return p, nil
}

func Apply(ctx context.Context, p Plan, load func(Device) (Credentials, error), record func(Result) error) ([]Result, error) {
	if len(p.ops) == 0 || load == nil || record == nil {
		return nil, errors.New("请先预览，再确认下发")
	}
	jobs := make(chan int)
	results := make([]Result, len(p.ops))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var auditErr error
	for w := 0; w < min(4, len(p.ops)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				o := p.ops[i]
				r := Result{IP: o.device.IP}
				cr, e := load(o.device)
				if errors.Is(e, ErrInactiveDevice) || errors.Is(e, ErrDeviceChanged) {
					r.Message = e.Error()
				} else if e != nil || cr.User == "" || cr.Password == "" {
					r.Message = "没有可用的设备凭据"
				} else if e = applyOne(context.WithValue(ctx, receiptKey{}, &r), o, cr); e != nil {
					r.Message = e.Error()
					if len(r.Applied) > 0 {
						r.Message = "已接收 " + strings.Join(r.Applied, "、") + "；后续操作失败：" + r.Message
					}
				} else {
					r.OK = true
					r.Message = "设备已接收变更"
					if r.RebootNeeded {
						r.Message += "，需要安排重启后再核验新地址"
					}
				}
				results[i] = r
				mu.Lock()
				if e := record(r); e != nil {
					auditErr = errors.New("设备结果未能全部写入历史")
				}
				mu.Unlock()
			}
		}()
	}
	for i := range p.ops {
		select {
		case jobs <- i:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			for j := i; j < len(p.ops); j++ {
				results[j] = Result{IP: p.ops[j].device.IP, Message: "已停止，未下发"}
				if e := record(results[j]); e != nil {
					auditErr = errors.New("部分停止记录未能保存")
				}
			}
			return results, errors.Join(ctx.Err(), auditErr)
		}
	}
	close(jobs)
	wg.Wait()
	return results, auditErr
}
