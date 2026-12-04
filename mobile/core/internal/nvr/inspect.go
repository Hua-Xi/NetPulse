// Package nvr decodes read-only channel and storage reports.
package nvr

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"netpulse.mobile/internal/nvrmetrics"
	"sort"
	"strconv"
	"strings"
)

type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Capacity string `json:"capacity,omitempty"`
	Free     string `json:"free,omitempty"`
}
type Report struct {
	StreamSummary nvrmetrics.Summary `json:"streamSummary,omitempty"`
	Warnings      []string           `json:"warnings,omitempty"`
	Channels      []Item             `json:"channels"`
	Disks         []Item             `json:"disks"`
}

func Hik(b []byte, disk bool) ([]Item, error) {
	out := []Item{}
	seenList := false
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("无法解析录像机 XML")
		}
		el, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if (disk && strings.EqualFold(el.Name.Local, "hddList")) || (!disk && el.Name.Local == "InputProxyChannelStatusList") {
			seenList = true
		}
		if (disk && el.Name.Local != "hdd") || (!disk && el.Name.Local != "InputProxyChannelStatus") {
			continue
		}
		var v struct {
			ID       string `xml:"id"`
			Name     string `xml:"name"`
			Online   string `xml:"online"`
			Status   string `xml:"status"`
			Capacity string `xml:"capacity"`
			Free     string `xml:"freeSpace"`
		}
		if e := d.DecodeElement(&v, &el); e != nil {
			return nil, e
		}
		s := v.Status
		if !disk {
			switch strings.ToLower(v.Online) {
			case "true", "1":
				s = "在线"
			case "false", "0":
				s = "离线"
			}
		}
		if s == "" {
			s = "未知"
		}
		if v.Capacity != "" {
			v.Capacity += " MB"
		}
		if v.Free != "" {
			v.Free += " MB"
		}
		out = append(out, Item{v.ID, v.Name, s, v.Capacity, v.Free})
	}
	if !seenList && len(out) == 0 {
		return nil, errors.New("设备未提供通道或硬盘状态列表")
	}
	return out, nil
}
func Dahua(b []byte, disk bool) ([]Item, error) {
	rows := map[int]*Item{}
	partitions := map[int]map[string]uint64{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		k = strings.TrimPrefix(k, "table.")
		prefix := "ChannelTitle["
		if disk {
			prefix = "list["
		}
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		idx, field, ok := strings.Cut(k[len(prefix):], "].")
		if !ok {
			continue
		}
		i, e := strconv.Atoi(idx)
		if e != nil || i < 0 || i > 2048 {
			continue
		}
		if r := rows[i]; r == nil {
			rows[i] = &Item{ID: strconv.Itoa(i + 1), Status: "未知"}
		}
		r := rows[i]
		if strings.HasPrefix(field, "Detail[") {
			_, sub, ok := strings.Cut(field, "].")
			if ok && (sub == "FreeBytes" || sub == "TotalBytes") {
				n, e := strconv.ParseUint(v, 10, 64)
				if e == nil {
					if partitions[i] == nil {
						partitions[i] = map[string]uint64{}
					}
					if math.MaxUint64-partitions[i][sub] >= n {
						partitions[i][sub] += n
					}
				}
			}
			continue
		}
		switch field {
		case "Name", "DeviceName":
			r.Name = v
		case "State", "Status":
			r.Status = v
		case "TotalBytes", "UsedBytes", "FreeBytes":
			if _, e := strconv.ParseUint(v, 10, 64); e == nil {
				if field == "TotalBytes" {
					r.Capacity = v + " B"
				} else if field == "FreeBytes" {
					r.Free = v + " B"
				}
			}
		}
	}
	keys := make([]int, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	items := make([]Item, 0, len(keys))
	for _, k := range keys {
		r := rows[k]
		if n, ok := partitions[k]["FreeBytes"]; ok && r.Free == "" {
			r.Free = fmt.Sprint(n, " B")
		}
		if n, ok := partitions[k]["TotalBytes"]; ok && r.Capacity == "" {
			r.Capacity = fmt.Sprint(n, " B")
		}
		items = append(items, *r)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("设备未提供可识别的录像机信息")
	}
	return items, nil
}

// DahuaStates attaches live connection status when the recorder exposes
// LogicDeviceManager. Channel titles remain usable on older recorders.
func DahuaStates(channels []Item, b []byte) {
	type state struct {
		id   int
		name string
	}
	m := map[int]*state{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		for _, prefix := range []string{"states[", "state[", "result["} {
			if !strings.HasPrefix(k, prefix) {
				continue
			}
			idx, field, ok := strings.Cut(k[len(prefix):], "].")
			i, e := strconv.Atoi(idx)
			if !ok || e != nil || i < 0 || i > 2048 {
				break
			}
			if m[i] == nil {
				m[i] = &state{id: i}
			}
			switch field {
			case "connectionState", "ConnectionState", "State":
				m[i].name = v
			case "channel", "Channel":
				if id, e := strconv.Atoi(v); e == nil {
					m[i].id = id
				}
			}
			break
		}
	}
	for _, s := range m {
		switch strings.ToLower(s.name) {
		case "connected":
			s.name = "在线"
		case "unconnected", "offline", "disconnected":
			s.name = "离线"
		}
		if s.name == "" {
			continue
		}
		for i := range channels {
			if channels[i].ID == strconv.Itoa(s.id+1) {
				channels[i].Status = s.name
				break
			}
		}
	}
}
