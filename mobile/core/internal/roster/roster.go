// Package roster compares a contractor's point list with one completed observation.
package roster

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"
)

type Device struct {
	Ambiguous          bool     `json:"ambiguous,omitempty"`
	ConflictingSerials []string `json:"conflictingSerials,omitempty"`
	KnownNames         []string `json:"-"`
	IP                 string   `json:"ip"`
	MAC                string   `json:"mac"`
	Serial             string   `json:"serial"`
	Model              string   `json:"model"`
	Name               string   `json:"name"`
}

type Point struct {
	IP     string `json:"ip"`
	Serial string `json:"serial"`
	Name   string `json:"name"`
	Lookup string `json:"lookup,omitempty"`
}

type Row struct {
	Point
	State       string `json:"state"`
	DeviceIndex int    `json:"deviceIndex"`
	Media       bool   `json:"media"`
}

type Result struct {
	Rows  []Row `json:"rows"`
	Extra []int `json:"extra"`
}

func heading(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ip", "ipv4", "地址", "ip地址", "ip 地址":
		return "ip"
	case "sn", "serial", "序列号", "完整序列号":
		return "serial"
	case "name", "点位", "点位名", "点位名称", "名称":
		return "name"
	}
	return ""
}

func Parse(text string) ([]Point, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	if len(text) > 1<<20 {
		return nil, errors.New("清单文本超过 1 MiB")
	}
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	first, _, _ := strings.Cut(text, "\n")
	if strings.Contains(first, "\t") {
		reader.Comma = '\t'
	}
	var out []Point
	var cols map[string]int
	for line := 1; ; line++ {
		fields, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("清单第 %d 行引号或分隔符有误", line)
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		if len(out) == 0 && cols == nil {
			headers := map[string]int{}
			for i, f := range fields {
				if key := heading(f); key != "" {
					if _, ok := headers[key]; ok {
						return nil, fmt.Errorf("清单表头重复：%s", f)
					}
					headers[key] = i
				}
			}
			if len(headers) > 0 {
				cols = headers
				continue
			}
		}
		var p Point
		if cols != nil {
			value := func(key string) string {
				if i, ok := cols[key]; ok && i < len(fields) {
					return fields[i]
				}
				return ""
			}
			p = Point{IP: value("ip"), Serial: value("serial"), Name: value("name")}
		} else {
			switch len(fields) {
			case 1:
				if a, e := netip.ParseAddr(fields[0]); e == nil && a.Is4() {
					p.IP = a.String()
				} else {
					p.Lookup = fields[0]
				}
			case 2:
				p.IP, p.Serial = fields[0], fields[1]
			case 3:
				p.IP, p.Serial, p.Name = fields[0], fields[1], fields[2]
			default:
				return nil, fmt.Errorf("清单第 %d 行列数不符，可在首行注明 IP、序列号、点位名", line)
			}
		}
		if p == (Point{}) {
			continue
		}
		if p.IP != "" {
			a, e := netip.ParseAddr(p.IP)
			if e != nil || !a.Is4() {
				return nil, fmt.Errorf("清单第 %d 行 IPv4 无效", line)
			}
			p.IP = a.String()
		}
		out = append(out, p)
		if len(out) > 10000 {
			return nil, errors.New("每份清单最多支持 10000 行")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("清单没有有效设备行")
	}
	return out, nil
}

type index map[string][]int

func (idx index) add(key string, i int) {
	if key != "" {
		idx[key] = append(idx[key], i)
	}
}

func Compare(points []Point, devices []Device, media map[string]bool) Result {
	ips, sns, names := index{}, index{}, index{}
	for i, d := range devices {
		ips.add(d.IP, i)
		sns.add(d.Serial, i)
		for _, serial := range d.ConflictingSerials {
			if serial != d.Serial {
				sns.add(serial, i)
			}
		}
		names.add(d.Name, i)
		seen := map[string]bool{d.Name: true}
		for _, alias := range d.KnownNames {
			if !seen[alias] {
				names.add(alias, i)
				seen[alias] = true
			}
		}
	}
	used := make([]bool, len(devices))
	result := Result{Rows: make([]Row, len(points)), Extra: []int{}}
	claims := index{}
	owners := map[int][]int{}
	for i, p := range points {
		r := Row{Point: p, State: "未发现", DeviceIndex: -1}
		matches := map[int]bool{}
		var sets [][]int
		switch {
		case p.IP != "" || p.Serial != "":
			if p.IP != "" {
				sets = append(sets, ips[p.IP])
				claims.add("ip/"+p.IP, i)
			}
			if p.Serial != "" {
				sets = append(sets, sns[p.Serial])
				claims.add("sn/"+p.Serial, i)
			}
		case p.Name != "":
			sets = append(sets, names[p.Name])
			claims.add("name/"+p.Name, i)
		default:
			combined := append([]int(nil), sns[p.Lookup]...)
			for _, k := range names[p.Lookup] {
				if devices[k].Serial != p.Lookup {
					combined = append(combined, k)
				}
			}
			sets = append(sets, combined)
			claims.add("lookup/"+p.Lookup, i)
		}
		complete := true
		for _, set := range sets {
			if len(set) != 1 {
				complete = false
			}
			for _, j := range set {
				matches[j] = true
				used[j] = true
			}
		}
		if len(matches) > 0 {
			r.State = "身份冲突"
			if complete && len(matches) == 1 {
				for j := range matches {
					if devices[j].Ambiguous || len(devices[j].ConflictingSerials) > 0 || len(sns[devices[j].Serial]) > 1 {
						continue
					}
					r.State, r.DeviceIndex = "已匹配", j
					owners[j] = append(owners[j], i)
					r.Media = len(ips[devices[j].IP]) == 1 && media[devices[j].IP]
				}
			}
		}
		result.Rows[i] = r
	}
	conflict := func(ids []int) {
		if len(ids) > 1 {
			for _, i := range ids {
				row := &result.Rows[i]
				row.State = "身份冲突"
				row.DeviceIndex = -1
				row.Media = false
			}
		}
	}
	for _, ids := range claims {
		conflict(ids)
	}
	for _, ids := range owners {
		conflict(ids)
	}
	for i, taken := range used {
		if !taken {
			result.Extra = append(result.Extra, i)
		}
	}
	return result
}
