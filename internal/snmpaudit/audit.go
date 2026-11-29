package snmpaudit

import (
	"context"
	"errors"
	"math"
	"net"
	"net/netip"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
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
	PoE    PoEReport `json:"poe"`
	Target string    `json:"target"`
	DDM    string    `json:"ddm"`
	Ports  []Port    `json:"ports"`
	Optics []Sensor  `json:"optics"`
	CPU    []CPU     `json:"cpu"`
	Alerts []string  `json:"alerts"`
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

var counters = []string{ifX + "6", ifX + "10", ifEntry + "10", ifEntry + "16", ifEntry + "14", ifEntry + "19", ifEntry + "13", crc, ifX + "19", "1.3.6.1.2.1.1.3"}

func summarize(one, two tables) []Port {
	var result []Port
	maxSpeed := uint64(0)
	for k := range one[ifEntry+"8"] {
		maxSpeed = max(maxSpeed, one.n(ifX+"15", k), one.n(ifEntry+"5", k)/1000000)
	}
	for k, v := range one[ifEntry+"8"] {
		status, _ := v.number()
		p := Port{Index: k, Name: one[ifX+"1"][k].text(), Up: status == 1, Speed: float64(one.n(ifX+"15", k))}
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
		for i, oid := range counters[4:8] {
			v := two[oid][k]
			if n, ok := v.number(); ok && n > 0 {
				f := Fault{Name: []string{"入错包", "出丢弃", "入丢弃", "CRC"}[i], Count: n}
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
func address(s string) (string, error) {
	a, e := netip.ParseAddr(strings.TrimSpace(s))
	if e != nil || a.IsMulticast() || a.IsUnspecified() || a.String() == "255.255.255.255" {
		return "", errors.New("请输入单个交换机管理 IP")
	}
	return a.String(), nil
}
func Run(ctx context.Context, db *storage.Store, target, community string) (Report, error) {
	return runAt(ctx, db, target, community, 161, time.Second)
}
func runAt(ctx context.Context, db *storage.Store, target, community string, port int, pause time.Duration) (Report, error) {
	ip, e := address(target)
	if e != nil {
		return Report{}, e
	}
	if len(community) > 128 || strings.ContainsAny(community, "\x00\r\n") {
		return Report{}, errors.New("团体名格式无效")
	}
	slot := vault.Slot{Namespace: "snmp", Name: ip}
	supplied := community != ""
	if !supplied {
		b, e := slot.Get(ctx, db)
		if e != nil {
			return Report{}, errors.New("无法读取本用户的 SNMP 凭据")
		}
		community = string(b)
		clear(b)
		if community == "" {
			community = "public"
		}
	}
	r, e := audit(ctx, ip, port, []byte(community), pause)
	if e == nil && supplied {
		e = slot.Put(ctx, db, []byte(community))
	}
	return r, e
}
func audit(parent context.Context, ip string, port int, key []byte, pause time.Duration) (Report, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	r := Report{Target: ip}
	var dial net.Dialer
	conn, e := dial.DialContext(ctx, "udp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if e != nil {
		return r, e
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c := client{conn, key, nextID()}
	first, second := tables{}, tables{}
	read := func(t tables, oids []string) error {
		for _, oid := range oids {
			v, e := c.walk(ctx, oid)
			if e != nil {
				return e
			}
			t[oid] = v
		}
		return nil
	}
	if e = read(first, []string{ifEntry + "8", ifEntry + "2", ifX + "1", ifX + "15", ifEntry + "5", lag, ifEntry + "3", stackStatus}); e != nil {
		return r, e
	}
	if len(first[ifEntry+"8"]) == 0 {
		return r, errors.New("设备未开放 IF-MIB 端口表")
	}
	if e = read(first, counters); e != nil {
		return r, e
	}
	select {
	case <-ctx.Done():
		return r, ctx.Err()
	case <-time.After(pause):
	}
	if e = read(second, counters); e != nil {
		return r, e
	}
	r.Ports = summarize(first, second)
	groups := map[string][]Port{}
	for i := range r.Ports {
		p := &r.Ports[i]
		if len(key) > 0 {
			p.Name = strings.ReplaceAll(p.Name, string(key), "[已隐藏]")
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
	if e = readSensors(&r, c.walk, ctx); e != nil {
		return r, e
	}
	sort.Strings(r.Alerts)
	return r, nil
}
