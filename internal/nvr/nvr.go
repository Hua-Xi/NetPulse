// Package nvr reads recorder status using the operator-selected vendor API.
package nvr

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"netpulse/internal/cctvprov"
	"netpulse/internal/nvrmetrics"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Channel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}
type Disk struct {
	ID           string   `json:"id"`
	State        string   `json:"state"`
	CapacityMB   *float64 `json:"capacityMB,omitempty"`
	CoverageDays *float64 `json:"coverageDays,omitempty"`
}
type Report struct {
	StreamSummary nvrmetrics.Summary `json:"streamSummary,omitempty"`
	Channels      []Channel          `json:"channels"`
	Disks         []Disk             `json:"disks"`
	Notes         []string           `json:"notes"`
}

func scalar(s string) *float64 {
	f, e := strconv.ParseFloat(s, 64)
	if e != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return nil
	}
	return &f
}
func state(s string) string {
	switch strings.ToLower(s) {
	case "true", "online", "connected":
		return "在线"
	case "false", "offline", "unconnect", "disconnected", "unconnected", "connecting":
		return "离线"
	}
	return "设备未说明"
}
func diskState(s string) string {
	switch strings.ToLower(s) {
	case "ok", "normal", "healthy", "success", "false":
		return "正常"
	case "error", "fault", "abnormal", "true":
		return "异常"
	case "unformatted", "uninitialized":
		return "未格式化"
	case "sleep", "sleeping", "standby":
		return "休眠"
	}
	return "设备未说明"
}
func reason(s string) string {
	s = strings.ToLower(s)
	for _, k := range []struct{ key, reason string }{{"pwd", "通道密码错误"}, {"connectfailed", "网络未连通"}, {"connecttimeout", "连接超时"}, {"password", "通道密码错误"}, {"auth", "通道登录失败"}, {"exceed", "超出解码能力"}, {"decode", "解码能力或格式不匹配"}, {"codec", "码流不兼容"}, {"unsupported", "码流不兼容"}, {"network", "网络未连通"}, {"offline", "设备离线"}} {
		if strings.Contains(s, k.key) {
			return k.reason
		}
	}
	return "设备未说明原因"
}
func readHik(b []byte, disks bool, r *Report) error {
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := dec.Token()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return errors.New("录像机 XML 回复不完整")
		}
		s, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		switch {
		case !disks && s.Name.Local == "InputProxyChannelStatus":
			var v struct {
				ID     string `xml:"id"`
				Name   string `xml:"name"`
				Online string `xml:"online"`
				Reason string `xml:"chanDetectResult"`
				Detail string `xml:"errorDescription"`
			}
			if e = dec.DecodeElement(&v, &s); e != nil {
				return e
			}
			if v.ID != "" {
				c := Channel{ID: v.ID, Name: v.Name, State: state(v.Online)}
				if c.State != "在线" {
					c.Reason = reason(v.Reason + " " + v.Detail)
				}
				r.Channels = append(r.Channels, c)
			}
		case disks && s.Name.Local == "hdd":
			var v struct {
				ID    string `xml:"id"`
				State string `xml:"status"`
				Cap   string `xml:"capacity"`
				Days  string `xml:"recordDays"`
			}
			if e = dec.DecodeElement(&v, &s); e != nil {
				return e
			}
			if v.ID != "" {
				r.Disks = append(r.Disks, Disk{v.ID, diskState(v.State), scalar(v.Cap), scalar(v.Days)})
			}
		}
	}
}

var diskRE = regexp.MustCompile(`^list\[([0-9]+)\](?:\.Detail\[([0-9]+)\])?\.(TotalBytes|IsError|State|RecordDays)$`)

func readDahua(b []byte, disks bool, r *Report) error {
	if disks {
		m := map[string]*Disk{}
		capacities := map[string]map[string]float64{}
		for _, l := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
			g := diskRE.FindStringSubmatch(k)
			if !ok || g == nil {
				continue
			}
			d := m[g[1]]
			if d == nil {
				d = &Disk{ID: g[1], State: "设备未说明"}
				m[g[1]] = d
			}
			switch g[3] {
			case "TotalBytes":
				if n := scalar(v); n != nil {
					if capacities[d.ID] == nil {
						capacities[d.ID] = map[string]float64{}
					}
					capacities[d.ID][g[2]] = *n / (1024 * 1024)
				}
			case "IsError", "State":
				if d.State != "异常" {
					d.State = diskState(v)
				}
			case "RecordDays":
				d.CoverageDays = scalar(v)
			}
		}
		for _, d := range m {
			if sizes := capacities[d.ID]; len(sizes) > 0 {
				// Some models report the whole disk as well as its individual partitions.
				total, whole := sizes[""]
				if !whole {
					for _, size := range sizes {
						total += size
					}
				}
				d.CapacityMB = &total
			}
			r.Disks = append(r.Disks, *d)
		}
		sort.Slice(r.Disks, func(i, j int) bool { return r.Disks[i].ID < r.Disks[j].ID })
		return nil
	}
	var data any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if dec.Decode(&data) != nil {
		return errors.New("录像机通道列表格式不匹配")
	}
	var walk func(any, int)
	walk = func(v any, depth int) {
		if depth > 12 {
			return
		}
		switch x := v.(type) {
		case []any:
			for _, el := range x {
				walk(el, depth+1)
			}
		case map[string]any:
			id, _ := x["uniqueChannel"].(json.Number)
			if id == "" {
				id, _ = x["channel"].(json.Number)
			}
			if id != "" {
				s, _ := x["connectionState"].(string)
				n, _ := x["name"].(string)
				why, _ := x["errorMessage"].(string)
				if why == "" {
					why, _ = x["failedReason"].(string)
				}
				c := Channel{ID: id.String(), Name: n, State: state(s)}
				if c.State != "在线" {
					c.Reason = reason(why)
				}
				r.Channels = append(r.Channels, c)
				return
			}
			for _, k := range []string{"states", "cameras", "group", "cameraStates", "result", "params"} {
				walk(x[k], depth+1)
			}
		}
	}
	walk(data, 0)
	return nil
}
func Read(ctx context.Context, d cctvprov.Device, cr cctvprov.Credentials) (Report, error) {
	r := Report{Channels: []Channel{}, Disks: []Disk{}, Notes: []string{}}
	if _, e := d.Endpoint(); e != nil {
		return r, e
	}
	v := strings.ToLower(d.Vendor)
	if v != "hikvision" && v != "dahua" {
		return r, errors.New("请选择海康或大华录像机")
	}
	if cr.User == "" || cr.Password == "" {
		return r, errors.New("请先给这台录像机保存已知账号密码")
	}
	fetch, release, err := cctvprov.BeginRead(ctx, d, cr)
	if err != nil {
		return r, err
	}
	defer release()
	var channelData []byte
	for i := 0; i < 2; i++ {
		path, method, typ, body := "/ISAPI/ContentMgmt/InputProxy/channels/status", "GET", "", ""
		if i == 1 {
			path = "/ISAPI/ContentMgmt/Storage/hdd"
		}
		if v == "dahua" {
			if i == 0 {
				path = "/cgi-bin/api/LogicDeviceManager/getCameraState"
				method = "POST"
				typ = "application/json"
				body = `{"uniqueChannels":[-1]}`
			} else {
				path = "/cgi-bin/storageDevice.cgi?action=getDeviceAllInfo"
			}
		}
		b, e := fetch(ctx, method, path, typ, []byte(body), 2<<20)
		if i == 0 && e == nil {
			channelData = b
		}
		if e == nil {
			if v == "dahua" {
				e = readDahua(b, i == 1, &r)
			} else {
				e = readHik(b, i == 1, &r)
			}
		}
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		if cctvprov.AuthenticationFailed(e) || cctvprov.Blocked(d.IP) {
			return r, errors.New("录像机拒绝登录，已停止后续读取")
		}
		if e != nil {
			r.Notes = append(r.Notes, []string{"通道状态", "硬盘信息"}[i]+"读取失败："+e.Error())
		}
	}
	metrics, notes, err := nvrmetrics.Inspect(ctx, v, func(ctx context.Context, path string) ([]byte, error) {
		return fetch(ctx, "GET", path, "", nil, 2<<20)
	}, cctvprov.AuthenticationFailed, channelData)
	if err != nil {
		return r, err
	}
	r.StreamSummary = metrics
	r.Notes = append(r.Notes, notes...)
	if len(r.Channels) == 0 {
		r.Notes = append(r.Notes, "未读到通道状态")
	}
	if len(r.Disks) == 0 {
		r.Notes = append(r.Notes, "未读到硬盘状态")
	}
	for _, d := range r.Disks {
		if d.CoverageDays == nil {
			r.Notes = append(r.Notes, "录像机未报告录像覆盖天数")
			break
		}
	}
	return r, nil
}
