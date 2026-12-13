package handover

import (
	"errors"
	"fmt"
	"net/netip"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/privacy"
	"netpulse.mobile/internal/rectify"
	"netpulse.mobile/internal/site"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

type CameraRow struct {
	Position int    `json:"position"`
	Host     string `json:"host"`
	Vendor   string `json:"vendor"`
	Channel  int    `json:"channel"`
}
type Observation struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	At      string `json:"at"`
}
type Export struct {
	Masked       bool          `json:"masked"`
	Share        bool          `json:"share"`
	CIDR         string        `json:"cidr"`
	Cameras      []CameraRow   `json:"cameras"`
	Measurements []Observation `json:"measurements"`
	SiteID       string        `json:"siteId"`
}

func cell(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, privacy.CredentialSafe(s))
	v := []rune(s)
	if len(v) > 2048 {
		v = v[:2048]
	}
	return string(v)
}
func chosen(v, fallback string) string {
	if v != "" {
		return v
	}
	return fallback
}
func Book(p site.Package, in Export) ([]byte, error) {
	return BookWithIssues(p, in, nil)
}

// The local-only sheet is populated by the store, never by an untrusted export request.
func BookWithIssues(p site.Package, in Export, issues []rectify.Item, links ...network.Interface) ([]byte, error) {
	if len(in.Cameras) > 9 || len(in.Measurements) > 64 {
		return nil, errors.New("报告行数超出范围")
	}
	if in.SiteID != "" && in.SiteID != p.Project.ID && in.SiteID != "legacy."+p.Project.Name {
		return nil, errors.New("现场已切换，请重新生成报告")
	}
	mask := in.Masked || in.Share
	a := sheet{"设备与IPAM", [][]string{{"类别", "资产或地址", "IP", "MAC", "点位名", "状态", "预留备注"}}, []int{16, 20, 26, 24, 25, 16, 35}}
	b := sheet{"监控点位", [][]string{{"点位", "管理地址", "接入方式", "通道"}}, []int{16, 40, 18, 12}}
	c := sheet{"光纤损耗", [][]string{{"时间", "检查项目", "实测记录"}}, []int{18, 22, 64}}
	d := sheet{"拓扑摘要", [][]string{{"节点", "上级", "名称", "IP", "MAC", "依据", "关联节点"}}, []int{26, 26, 26, 30, 24, 52, 26}}
	for i, x := range p.Assets {
		v := x.Device
		row := []string{"资产", fmt.Sprintf("设备 %d", i+1), v.IP, v.MAC, chosen(x.Name, v.Name), v.State, ""}
		if mask {
			row[2] = "已打码"
			row[3] = ""
			row[4] = ""
			row[5] = allowedState(v.State)
		}
		a.rows = append(a.rows, row)
	}
	if in.CIDR != "" {
		m, e := p.IPAM(in.CIDR, links...)
		if e != nil {
			return nil, e
		}
		for i, v := range m.Cells {
			state := "待查占用"
			if v.Reserved {
				state = "已预留"
			}
			if v.Occupied {
				state = "有占用记录"
			}
			switch v.Role {
			case "local":
				state = "本机"
			case "gateway":
				state = "网关"
			}
			row := []string{"IPAM", "地址 " + strconv.Itoa(i+1), v.IP, "", "", state, v.Note}
			if mask {
				row[2] = "已打码"
				row[6] = ""
			}
			a.rows = append(a.rows, row)
		}
	} else {
		for i, v := range p.Reservations {
			row := []string{"IPAM", "地址 " + strconv.Itoa(i+1), v.IP, "", "", "已记录", v.Note}
			if v.Reserved {
				row[5] = "已预留"
			}
			if mask {
				row[2] = "已打码"
				row[6] = ""
			}
			a.rows = append(a.rows, row)
		}
	}
	for _, v := range in.Cameras {
		if v.Position < 1 || v.Position > 9 || v.Channel < 1 || v.Channel > 512 {
			return nil, errors.New("监控点位或通道号无效")
		}
		ip, e := netip.ParseAddr(v.Host)
		if e != nil {
			return nil, errors.New("监控点位地址无效")
		}
		if v.Vendor != "onvif" && v.Vendor != "hikvision" && v.Vendor != "dahua" {
			return nil, errors.New("监控接入方式无效")
		}
		host := ip.String()
		if mask {
			host = "已打码"
		}
		b.rows = append(b.rows, []string{"点位 " + strconv.Itoa(v.Position), host, v.Vendor, strconv.Itoa(v.Channel)})
	}
	for _, v := range in.Measurements {
		if v.Title != "光功率" && v.Title != "OTDR 曲线" {
			continue
		}
		c.rows = append(c.rows, []string{privacy.Redact(v.At), v.Title, privacy.Redact(v.Summary)})
	}
	ids := make([]string, 0, len(p.Graph.Nodes))
	for id := range p.Graph.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	aliases := map[string]string{}
	for i, id := range ids {
		aliases[id] = "节点 " + strconv.Itoa(i+1)
	}
	for _, id := range ids {
		n := p.Graph.Nodes[id]
		row := []string{id, n.Parent, n.Label, n.IP, n.MAC, n.Evidence, n.Peer}
		if mask {
			row = []string{aliases[id], aliases[n.Parent], "", "", "", "", aliases[n.Peer]}
			if n.Manual {
				row[5] = "手工记录"
			} else if n.Fog {
				row[5] = "待核对"
			}
		}
		d.rows = append(d.rows, row)
	}
	ss := []sheet{a, b, c, d}
	if len(issues) > 0 {
		follow := sheet{"整改与复测", [][]string{{"点位", "现场问题", "负责人", "处理状态", "处理与复测说明", "最近更新"}}, []int{28, 44, 18, 20, 56, 32}}
		for i, item := range issues {
			row := []string{item.Place, item.Issue, item.Owner, item.Label(), item.Proof, item.UpdatedAt}
			if mask {
				row = []string{"记录 " + strconv.Itoa(i+1), "已隐藏", "", item.Label(), "", ""}
			}
			follow.rows = append(follow.rows, row)
		}
		ss = append(ss, follow)
	}
	for k := range ss {
		if len(ss[k].rows) == 1 {
			row := make([]string, len(ss[k].widths))
			row[0] = "暂无记录"
			ss[k].rows = append(ss[k].rows, row)
		}
		for _, row := range ss[k].rows {
			for j := range row {
				row[j] = cell(row[j])
			}
		}
	}
	return workbook(ss)
}
func allowedState(s string) string {
	switch s {
	case "up", "down", "online", "offline", "unknown", "在线", "离线":
		return s
	}
	return "已记录"
}
