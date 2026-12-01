package snmpaudit

import (
	"context"
	"math"
	"sort"
	"strconv"
	"strings"
)

type walkFn func(context.Context, string) (column, error)

func readSensors(r *Report, walk walkFn, ctx context.Context) error {
	ids, e := walk(ctx, "1.3.6.1.2.1.1.2")
	if e != nil {
		return e
	}
	vendor, _ := oidString(ids["0"].b)
	var cpu, base, rx, tx string
	switch {
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.2011."):
		base = "1.3.6.1.4.1.2011.5.25.31.1.1.3.1."
		rx, tx = "8", "9"
		cpu = "1.3.6.1.4.1.2011.5.25.31.1.1.1.1.5"
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.25506."):
		base = "1.3.6.1.4.1.25506.2.70.1.1.1."
		rx, tx = "12", "9"
		cpu = "1.3.6.1.4.1.25506.2.6.1.1.1.1.6"
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.4881."):
		base = "1.3.6.1.4.1.4881.1.1.10.2.105.1.1.1."
		rx, tx = "76", "81"
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.9."):
		cpu = "1.3.6.1.4.1.9.9.109.1.1.1.1.6"
	}
	for _, oid := range []string{"1.3.6.1.2.1.25.3.3.1.2", cpu} {
		if oid == "" {
			continue
		}
		v, e := walk(ctx, oid)
		if e != nil {
			return e
		}
		for i, p := range v {
			if n, ok := p.number(); ok && n <= 100 {
				level := "正常"
				if n >= 95 {
					level = "红牌"
				} else if n >= 85 {
					level = "黄牌"
				}
				if n >= 85 {
					r.Alerts = append(r.Alerts, level+" · CPU "+i+" 负载 "+strconv.Itoa(int(n))+"%")
				}
				r.CPU = append(r.CPU, CPU{i, int(n), level})
			}
		}
		if len(r.CPU) > 0 {
			break
		}
	}
	if base != "" {
		for _, col := range []struct{ k, d string }{{rx, "Rx"}, {tx, "Tx"}} {
			v, e := walk(ctx, base+col.k)
			if e != nil {
				return e
			}
			for i, p := range v {
				n, ok := p.signed()
				if !ok || n <= -10000 || n > 3000 || base == "1.3.6.1.4.1.2011.5.25.31.1.1.3.1." && n == -1 {
					continue
				}
				addSensor(r, i, col.d, float64(n)/100)
			}
		}
	}
	if len(r.Optics) == 0 {
		bases := []string{"1.3.6.1.2.1.99.1.1.1."}
		if strings.HasPrefix(vendor, "1.3.6.1.4.1.9.") {
			bases = append(bases, "1.3.6.1.4.1.9.9.91.1.1.1.1.")
		}
		for _, b := range bases {
			types, e := walk(ctx, b+"1")
			if e != nil {
				return e
			}
			if len(types) == 0 {
				continue
			}
			cols := map[string]column{}
			for _, col := range []string{"2", "3", "4", "5"} {
				cols[col], e = walk(ctx, b+col)
				if e != nil {
					return e
				}
			}
			names, e := walk(ctx, "1.3.6.1.2.1.47.1.1.1.1.7")
			if e != nil {
				return e
			}
			desc, e := walk(ctx, "1.3.6.1.2.1.47.1.1.1.1.2")
			if e != nil {
				return e
			}
			units := column{}
			if b == bases[0] {
				units, e = walk(ctx, b+"6")
				if e != nil {
					return e
				}
			}
			for i, v := range types {
				typ, _ := v.number()
				status, _ := cols["5"][i].number()
				sc, ok := cols["2"][i].number()
				prec, ok2 := cols["3"][i].signed()
				raw, ok3 := cols["4"][i].signed()
				if !ok || !ok2 || !ok3 || status != 1 || sc < 1 || sc > 17 || prec < -8 || prec > 9 {
					continue
				}
				label := strings.ToLower(names[i].text() + " " + desc[i].text())
				dir := ""
				switch {
				case strings.Contains(label, "receive") || strings.Contains(label, "rx"):
					dir = "Rx"
				case strings.Contains(label, "transmit") || strings.Contains(label, "tx"):
					dir = "Tx"
				default:
					continue
				}
				val := float64(raw) * math.Pow10(3*(int(sc)-9)-int(max(prec, 0)))
				switch {
				case strings.EqualFold(units[i].text(), "dBm") || strings.Contains(label, "dbm"):
				case typ == 6 && val > 0:
					val = 10 * math.Log10(val*1000)
				default:
					continue
				}
				addSensor(r, i, dir, val)
			}
			if len(r.Optics) > 0 {
				break
			}
		}
	}
	if len(r.Optics) == 0 {
		r.DDM = "设备未开放标准 DDM 指标"
	} else {
		r.DDM = "弱光筛查参考线为接收功率 −20 dBm，请按模块规格复核"
	}
	sort.Slice(r.CPU, func(i, j int) bool { return r.CPU[i].Percent > r.CPU[j].Percent })
	sort.Slice(r.Optics, func(i, j int) bool {
		a, b := r.Optics[i], r.Optics[j]
		if a.Index == b.Index {
			return a.Direction < b.Direction
		}
		return a.Index < b.Index
	})
	r.PoE, e = readPoE(ctx, walk, vendor)
	if e != nil && ctx.Err() == nil {
		r.PoE.Note = "设备没有返回完整 PoE 表，请检查交换机的读取权限或稍后重试。"
		return nil
	}
	return e
}
func addSensor(r *Report, i, dir string, v float64) {
	if v < -80 || v > 30 || math.IsNaN(v) {
		return
	}
	r.Optics = append(r.Optics, Sensor{i, dir, *rounded(v), dir == "Rx" && v <= -20})
}
