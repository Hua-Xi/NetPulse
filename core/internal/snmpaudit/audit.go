package snmpaudit

import (
	"context"
	"errors"
	"math"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

const ifEntry = "1.3.6.1.2.1.2.2.1."
const ifX = "1.3.6.1.2.1.31.1.1.1."
const crc = "1.3.6.1.2.1.10.7.2.1.3"
const stackStatus = "1.3.6.1.2.1.31.1.2.1.3"
const lag = "1.2.840.10006.300.43.1.2.1.1.13"

type Port struct {
	Index       string   `json:"index"`
	Name        string   `json:"name"`
	Up          bool     `json:"up"`
	Speed       float64  `json:"speed"`
	InMbps      *float64 `json:"inMbps"`
	OutMbps     *float64 `json:"outMbps"`
	Utilization *float64 `json:"utilization"`
	Faults      []Fault  `json:"faults"`
	Flags       []string `json:"flags"`
	Aggregate   string   `json:"aggregate"`
	Duplex      string   `json:"duplex"`
}
type Fault struct {
	Name   string  `json:"name"`
	Count  uint64  `json:"count"`
	Growth *uint64 `json:"growth"`
}
type Sensor struct {
	Index     string  `json:"index"`
	Direction string  `json:"direction"`
	DBm       float64 `json:"dbm"`
	Weak      bool    `json:"weak"`
}
type CPU struct {
	Index   string `json:"index"`
	Percent int    `json:"percent"`
	Level   string `json:"level"`
}
type Report struct {
	System      SystemInfo    `json:"system"`
	Temperature []Temperature `json:"temperature"`
	Neighbors   []Neighbor    `json:"neighbors"`
	PoE         PoEReport     `json:"poe"`
	Target      string        `json:"target"`
	DDM         string        `json:"ddm"`
	Ports       []Port        `json:"ports"`
	Optics      []Sensor      `json:"optics"`
	CPU         []CPU         `json:"cpu"`
	Alerts      []string      `json:"alerts"`
}
type tables map[string]column

func (t tables) n(oid, id string) uint64 { n, _ := t[oid][id].number(); return n }
func delta(a, b atom) (uint64, bool) {
	x, ok := a.number()
	y, ok2 := b.number()
	if !ok || !ok2 || a.tag != b.tag {
		return 0, false
	}
	if y >= x {
		return y - x, true
	}
	if a.tag == 0x41 && x >= 0xf0000000 && y < 0x10000000 {
		return (1 << 32) - x + y, true
	}
	return 0, false
}
func rounded(v float64) *float64 { x := math.Round(v*1000) / 1000; return &x }
func rate(a, b atom, speed float64) *float64 {
	d, ok := delta(a, b)
	secs := b.at.Sub(a.at).Seconds()
	if !ok || secs <= 0 {
		return nil
	}
	if a.tag == 0x41 && speed*1e6*secs/8 >= 1<<32 {
		return nil
	}
	v := float64(d) * 8 / secs / 1e6
	if speed > 0 && v > speed*1.1 {
		return nil
	}
	return rounded(v)
}

var counters = []string{ifX + "6", ifX + "10", ifEntry + "10", ifEntry + "16", ifEntry + "14", ifEntry + "19", ifEntry + "13", crc, ifX + "19", "1.3.6.1.2.1.1.3", ifEntry + "20"}

func summarize(one, two tables) []Port {
	var result []Port
	maxSpeed := uint64(0)
	for k := range one[ifEntry+"8"] {
		maxSpeed = max(maxSpeed, one.n(ifX+"15", k), one.n(ifEntry+"5", k)/1000000)
	}
	for k, v := range one[ifEntry+"8"] {
		status, _ := v.number()
		p := Port{Index: k, Flags: []string{}, Faults: []Fault{}, Duplex: "未知", Name: one[ifX+"1"][k].text(), Up: status == 1, Speed: float64(one.n(ifX+"15", k))}
		switch one.n(duplexOID, k) {
		case 2:
			p.Duplex = "半双工"
		case 3:
			p.Duplex = "全双工"
		}
		if p.Name == "" {
			p.Name = one[ifEntry+"2"][k].text()
		}
		if p.Speed == 0 {
			p.Speed = float64(one.n(ifEntry+"5", k)) / 1e6
		}
		stable := one.n(ifX+"19", k) == two.n(ifX+"19", k) && one.n(counters[9], "0") <= two.n(counters[9], "0")
		if stable {
			read := func(hc, legacy string) *float64 {
				if _, ok := one[hc][k]; ok {
					return rate(one[hc][k], two[hc][k], p.Speed)
				}
				return rate(one[legacy][k], two[legacy][k], p.Speed)
			}
			p.InMbps = read(ifX+"6", ifEntry+"10")
			p.OutMbps = read(ifX+"10", ifEntry+"16")
			if p.Speed > 0 && p.InMbps != nil && p.OutMbps != nil {
				p.Utilization = rounded(100 * max(*p.InMbps, *p.OutMbps) / p.Speed)
				if *p.Utilization >= 80 {
					p.Flags = append(p.Flags, "端口负载偏高")
				}
			}
		}
		if p.Up && (p.Speed == 10 || p.Speed == 100) && maxSpeed >= 1000 {
			p.Flags = append(p.Flags, "低速协商，核对设计速率、网线和水晶头")
		}
		for i, oid := range []string{counters[4], counters[5], counters[6], crc, ifEntry + "20"} {
			v := two[oid][k]
			if n, ok := v.number(); ok && n > 0 {
				f := Fault{Name: []string{"入错包", "出丢弃", "入丢弃", "CRC", "出错包"}[i], Count: n}
				if d, valid := delta(one[oid][k], v); stable && valid {
					f.Growth = &d
				}
				p.Faults = append(p.Faults, f)
			}
		}
		if g := one.n(lag, k); g != 0 {
			p.Aggregate = strconv.FormatUint(g, 10)
		}
		result = append(result, p)
	}
	// Use only advertised relationships for virtual stacks or logical uplinks.
	members := map[string]string{}
	for pair, status := range one[stackStatus] {
		high, low, ok := strings.Cut(pair, ".")
		active, _ := status.number()
		if !ok || active != 1 || low == "0" || high == "0" {
			continue
		}
		name := strings.ToLower(one[ifX+"1"][high].text())
		if one.n(ifEntry+"3", high) == 161 || strings.HasPrefix(name, "stack") || strings.HasPrefix(name, "irf") || strings.HasPrefix(name, "virtual-switch-link") {
			members[low] = high
		}
	}
	for i := range result {
		if result[i].Aggregate == "" {
			result[i].Aggregate = members[result[i].Index]
		}
	}
	sort.Slice(result, func(i, j int) bool {
		a, _ := strconv.Atoi(result[i].Index)
		b, _ := strconv.Atoi(result[j].Index)
		return a < b
	})
	return result
}

// Public operations require an operator-selected LAN literal and an explicit community.
func address(s string) (string, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	a = a.Unmap()
	if err != nil || !(a.IsPrivate() || a.IsLinkLocalUnicast()) {
		return "", errors.New("请输入单个局域网交换机的管理 IP")
	}
	return a.String(), nil
}

func checkCommunity(s string) error {
	if strings.TrimSpace(s) == "" || len(s) > 128 || strings.ContainsAny(s, "\x00\r\n") {
		return errors.New("请填写有效的 SNMP 团体名（最多 128 字节）")
	}
	return nil
}

func Run(ctx context.Context, target, community string, versions ...string) (Report, error) {
	ip, err := address(target)
	if err != nil {
		return Report{}, err
	}
	if err = checkCommunity(community); err != nil {
		return Report{}, err
	}
	v, err := protocol(versions)
	if err != nil {
		return Report{}, err
	}
	key := []byte(community)
	defer clear(key)
	return audit(ctx, ip, 161, key, time.Second, v)
}
func audit(parent context.Context, ip string, port int, key []byte, pause time.Duration, version int) (Report, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	r := Report{Target: ip, Ports: []Port{}, CPU: []CPU{}, Optics: []Sensor{}, Temperature: []Temperature{}, Neighbors: []Neighbor{}, Alerts: []string{}, PoE: PoEReport{Ports: []PoEPort{}, Budgets: []PowerBudget{}}}
	var dial net.Dialer
	conn, e := dial.DialContext(ctx, "udp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if e != nil {
		return r, e
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c := client{conn, key, nextID(), version}
	// An unsupported optional MIB should not discard measurements from IF-MIB.
	// Cache stable identity/sensor tables only; both counter samples must reach the device.
	optional := tables{}
	walk := func(ctx context.Context, oid string) (column, error) {
		if v, ok := optional[oid]; ok {
			return v, nil
		}
		v, err := c.walk(ctx, oid)
		if err == nil {
			optional[oid] = v
		}
		return v, err
	}
	first, second := tables{}, tables{}
	first[ifEntry+"8"], e = c.walk(ctx, ifEntry+"8")
	if e != nil {
		return r, e
	}
	if len(first[ifEntry+"8"]) == 0 {
		r.Alerts = append(r.Alerts, "设备未开放 IF-MIB 端口状态表。")
	} else {
		missing := false
		read := func(t tables, oids []string) {
			for _, oid := range oids {
				if ctx.Err() != nil {
					missing = true
					return
				}
				rows, err := c.walk(ctx, oid)
				if err != nil {
					missing = true
					continue
				}
				t[oid] = rows
			}
		}
		read(first, []string{ifEntry + "2", ifX + "1", ifX + "15", ifEntry + "5", lag, ifEntry + "3", stackStatus, duplexOID})
		read(first, counters)
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
		read(second, counters)
		if missing {
			r.Alerts = append(r.Alerts, "部分端口表未读取完成，缺失的测量值留空。")
		}
		r.Ports = summarize(first, second)
	}
	if parent.Err() != nil {
		return r, parent.Err()
	}
	groups := map[string][]Port{}
	for i := range r.Ports {
		p := &r.Ports[i]
		if len(key) > 0 {
			p.Name = displayText(p.Name, key)
		}
		if p.Aggregate != "" && p.Up && p.Utilization != nil {
			groups[p.Aggregate] = append(groups[p.Aggregate], *p)
		}
	}
	for g, ps := range groups {
		if len(ps) < 2 {
			continue
		}
		lo, hi := 100.0, 0.
		for _, p := range ps {
			lo = min(lo, *p.Utilization)
			hi = max(hi, *p.Utilization)
		}
		if hi >= 50 && lo <= hi/5 {
			r.Alerts = append(r.Alerts, "聚合组 "+g+" 成员负载偏斜，请复核双上联与哈希分流")
		}
	}
	if e = readSensors(&r, walk, ctx); e != nil {
		if parent.Err() != nil {
			return r, parent.Err()
		}
		r.Alerts = append(r.Alerts, "部分 CPU、光模块或供电数据未读取完成。")
	}
	if err := supplement(ctx, &r, walk, key); err != nil {
		if parent.Err() != nil {
			return r, parent.Err()
		}
		r.Alerts = append(r.Alerts, "部分系统、温度或 LLDP 表未读取完成。")
	}
	if len(r.Ports) == 0 && r.System.Name == "" && r.System.Description == "" && r.System.ObjectID == "" && r.System.UptimeSeconds == nil && len(r.PoE.Ports) == 0 && len(r.Optics) == 0 && len(r.CPU) == 0 && len(r.Temperature) == 0 && len(r.Neighbors) == 0 {
		return r, errors.New("设备未开放可读取的系统、端口或传感器信息")
	}
	sort.Strings(r.Alerts)
	return r, nil
}
