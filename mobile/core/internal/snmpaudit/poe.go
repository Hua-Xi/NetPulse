package snmpaudit

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strings"
)

// RFC 3621 PSE ports have a composite group.port index, not IF-MIB's ifIndex.
const pse = "1.3.6.1.2.1.105.1.1.1."
const mainPSE = "1.3.6.1.2.1.105.1.3.1.1."
const ciscoWatts = "1.3.6.1.4.1.9.9.402.1.2.1.9"
const h3cWatts = "1.3.6.1.4.1.25506.2.14.1.1.5"
const huaweiWatts = "1.3.6.1.4.1.2011.5.25.195.3.1.10"

type PoEPort struct {
	AdminEnabled *bool    `json:"adminEnabled,omitempty"`
	Group        string   `json:"group"`
	Port         string   `json:"port"`
	State        string   `json:"state"`
	Class        *int     `json:"class,omitempty"`
	Watts        *float64 `json:"watts,omitempty"`
	Note         string   `json:"note"`
}
type PowerBudget struct {
	Group     string   `json:"group"`
	CapacityW *float64 `json:"capacityW,omitempty"`
	UsedW     *float64 `json:"usedW,omitempty"`
	Percent   *float64 `json:"percent,omitempty"`
}
type PoEReport struct {
	Ports   []PoEPort     `json:"ports"`
	Budgets []PowerBudget `json:"budgets"`
	Note    string        `json:"note"`
}

func readPoE(ctx context.Context, walk walkFn, vendor string) (PoEReport, error) {
	r := PoEReport{Ports: []PoEPort{}, Budgets: []PowerBudget{}}
	cols := tables{}
	read := func(oids ...string) error {
		for _, oid := range oids {
			c, e := walk(ctx, oid)
			if e != nil {
				return e
			}
			cols[oid] = c
		}
		return nil
	}
	if err := read(pse+"6", pse+"3", pse+"10", mainPSE+"2", mainPSE+"4"); err != nil {
		return r, err
	}
	var measuring string
	switch {
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.9."):
		measuring = ciscoWatts
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.25506."):
		measuring = h3cWatts
	case strings.HasPrefix(vendor, "1.3.6.1.4.1.2011."):
		measuring = huaweiWatts
	}
	if measuring != "" {
		if err := read(measuring); err != nil {
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
			r.Note = "设备没有返回单口功耗读数，以下状态取自标准 PoE 表。"
		}
	}
	ports := map[string]bool{}
	for _, oid := range []string{pse + "6", pse + "3", pse + "10", measuring} {
		for id := range cols[oid] {
			if strings.Count(id, ".") == 1 {
				ports[id] = true
			}
		}
	}
	states := map[uint64]string{1: "Disabled", 2: "Searching", 3: "Delivering", 4: "Fault", 5: "Testing", 6: "Fault"}
	for id := range ports {
		g, p, _ := strings.Cut(id, ".")
		entry := PoEPort{Group: g, Port: p, State: states[cols.n(pse+"6", id)], Note: "未开放单口实测瓦数"}
		if n, ok := cols[pse+"3"][id].number(); ok && (n == 1 || n == 2) {
			enabled := n == 1
			entry.AdminEnabled = &enabled
			if !enabled {
				entry.State = "Disabled"
			}
		}
		if entry.State == "" {
			entry.State = "Unknown"
		}
		if n, ok := cols[pse+"10"][id].number(); ok && n >= 1 && n <= 5 && entry.State == "Delivering" {
			v := int(n) - 1
			entry.Class = &v
		}
		if n, ok := cols[measuring][id].number(); measuring != "" && measuring != huaweiWatts && ok && n <= 200000 {
			entry.Watts = rounded(float64(n) / 1000)
			entry.Note = ""
		}
		r.Ports = append(r.Ports, entry)
	}
	// Huawei indexes measured mW by interface. Report it independently rather than guessing the PSE port.
	if measuring == huaweiWatts {
		for id, v := range cols[measuring] {
			if n, ok := v.number(); ok && n <= 200000 && !strings.Contains(id, ".") {
				r.Ports = append(r.Ports, PoEPort{Group: "ifIndex", Port: id, State: "Unknown", Watts: rounded(float64(n) / 1000)})
			}
		}
	}
	if strings.HasPrefix(vendor, "1.3.6.1.4.1.4881.") {
		if err := readWattSensors(ctx, walk, &r); err != nil {
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
			r.Note = "设备没有返回单口功耗传感器读数。"
		}
	}
	groups := map[string]bool{}
	for _, oid := range []string{mainPSE + "2", mainPSE + "4"} {
		for id := range cols[oid] {
			groups[id] = true
		}
	}
	for g := range groups {
		b := PowerBudget{Group: g}
		if n, ok := cols[mainPSE+"2"][g].number(); ok && n > 0 {
			b.CapacityW = rounded(float64(n))
		}
		if n, ok := cols[mainPSE+"4"][g].number(); ok {
			b.UsedW = rounded(float64(n))
		}
		if b.CapacityW != nil && b.UsedW != nil {
			b.Percent = rounded(*b.UsedW * 100 / *b.CapacityW)
		}
		r.Budgets = append(r.Budgets, b)
	}
	sort.Slice(r.Ports, func(i, j int) bool {
		a, b := r.Ports[i], r.Ports[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		return a.Port < b.Port
	})
	sort.Slice(r.Budgets, func(i, j int) bool { return r.Budgets[i].Group < r.Budgets[j].Group })
	if len(r.Ports) == 0 {
		r.Note = "设备未开放 PoE 端口读数"
	}
	return r, nil
}

var nonMeasurement = regexp.MustCompile(`(?i)\b(peak|limit|budget|allocat\w*|available|capacity|rated|threshold|max\w*|average)\b`)
var poeInterface = regexp.MustCompile(`(?i)\b(?:gi(?:gabitEthernet)?|fa(?:stEthernet)?|ge|ethernet|port)\s*\d+(?:/\d+){0,3}\b`)

// Some RGOS agents expose measured watts as ENTITY-SENSOR-MIB sensors. Only
// accept operational Watt sensors explicitly named for a PoE port.
func readWattSensors(ctx context.Context, walk walkFn, r *PoEReport) error {
	const base = "1.3.6.1.2.1.99.1.1.1."
	types, err := walk(ctx, base+"1")
	if err != nil {
		return err
	}
	var ids []string
	for id, v := range types {
		if n, _ := v.number(); n == 6 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	cols := tables{}
	const name = "1.3.6.1.2.1.47.1.1.1.1.7"
	const desc = "1.3.6.1.2.1.47.1.1.1.1.2"
	for _, oid := range []string{base + "2", base + "3", base + "4", base + "5", name, desc} {
		cols[oid], err = walk(ctx, oid)
		if err != nil {
			return err
		}
	}
	for _, id := range ids {
		label := cols[name][id].text() + " " + cols[desc][id].text()
		port := poeInterface.FindString(label)
		if !strings.Contains(strings.ToLower(label), "poe") || port == "" || nonMeasurement.MatchString(label) {
			continue
		}
		scale := cols.n(base+"2", id)
		precision, pok := cols[base+"3"][id].signed()
		raw, ok := cols[base+"4"][id].signed()
		if !ok || !pok || scale < 1 || scale > 17 || precision < 0 || precision > 9 || cols.n(base+"5", id) != 1 {
			continue
		}
		watts := float64(raw) * math.Pow10(3*(int(scale)-9)-int(precision))
		if watts >= 0 && watts <= 200 {
			r.Ports = append(r.Ports, PoEPort{Group: "传感器 " + id, Port: strings.TrimSpace(port), State: "Unknown", Watts: rounded(watts)})
		}
	}
	return nil
}
