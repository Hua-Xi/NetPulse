// SPDX-License-Identifier: GPL-3.0-only
package nvrmetrics

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const Unknown = "未上报"

type Platform struct {
	Protocol     string `json:"protocol"`
	State        string `json:"state"`
	Host         string `json:"host"`
	Port         string `json:"port"`
	ID           string `json:"id"`
	Registration string `json:"registration"`
}
type Depth struct {
	Platforms []Platform `json:"platforms"`
	Recording string     `json:"recording"`
	Disabled  []string   `json:"disabled"`
	Clock     string     `json:"clock"`
	ClockTone string     `json:"clockTone"`
	Mode      string     `json:"mode"`
	NTP       string     `json:"ntp"`
}

var hostName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)

func host(raw string) string {
	if ip, e := netip.ParseAddr(raw); e == nil {
		return ip.String()
	}
	if hostName.MatchString(raw) {
		return raw
	}
	return ""
}

// Retain leaf values by tag name. The caller only exports known status fields.
type values map[string][]string

func xmlValues(d *xml.Decoder, root xml.StartElement) (values, error) {
	out := values{}
	stack := []string{strings.ToLower(root.Name.Local)}
	for len(stack) > 0 {
		t, e := d.Token()
		if e != nil {
			return nil, e
		}
		switch el := t.(type) {
		case xml.StartElement:
			stack = append(stack, strings.ToLower(el.Name.Local))
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if s := strings.TrimSpace(string(el)); s != "" {
				k := stack[len(stack)-1]
				out[k] = append(out[k], s)
			}
		}
	}
	return out, nil
}
func fields(b []byte, dahua bool) values {
	if dahua {
		v := values{}
		for _, line := range strings.Split(string(b), "\n") {
			k, x, ok := strings.Cut(line, "=")
			if ok {
				parts := strings.Split(strings.ToLower(strings.TrimSpace(k)), ".")
				k = parts[len(parts)-1]
				v[k] = append(v[k], strings.TrimSpace(x))
			}
		}
		return v
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := d.Token()
		if e != nil {
			return nil
		}
		if root, ok := t.(xml.StartElement); ok {
			v, _ := xmlValues(d, root)
			return v
		}
	}
}
func (v values) first(keys ...string) string {
	for _, k := range keys {
		if a := v[k]; len(a) > 0 {
			return a[0]
		}
	}
	return ""
}
func flag(s string) string {
	switch strings.ToLower(s) {
	case "true", "1", "enable", "enabled":
		return "启用"
	case "false", "0", "disable", "disabled":
		return "关闭"
	}
	return Unknown
}
func platform(protocol string, v values) Platform {
	p := Platform{Protocol: protocol, State: flag(v.first("enabled", "enable", "isenabled")), Host: host(v.first("ipaddress", "ipv4address", "serveraddress", "serverip", "platformip", "domainname", "address", "sipserverip")), Registration: Unknown}
	if n, e := strconv.Atoi(v.first("portno", "port", "serverport", "sipserverport")); e == nil && n > 0 && n <= 65535 {
		p.Port = strconv.Itoa(n)
	}
	if id := v.first("deviceid", "devicegbid", "sipuserid", "localid"); len(id) > 0 && len(id) <= 32 && strings.Trim(id, "0123456789") == "" {
		p.ID = id
	}
	switch strings.ToLower(v.first("registerstatus", "registrationstatus", "registerstate", "status", "onlinestatus", "registeredenabled", "online")) {
	case "true", "1", "online", "registered", "success":
		p.Registration = "在线"
	case "false", "0", "offline", "unregistered", "failed":
		p.Registration = "未注册"
	}
	return p
}
func clock(v values, now time.Time) (string, string) {
	raw := v.first("localtime", "result", "currenttime")
	var t time.Time
	var err error
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
		t, err = time.ParseInLocation(layout, raw, now.Location())
		if err == nil {
			break
		}
	}
	if err != nil {
		return Unknown, "unknown"
	}
	sec := int(math.Round(math.Abs(now.Sub(t).Seconds())))
	tone := "good"
	if sec > 300 {
		tone = "bad"
	} else if sec > 30 {
		tone = "warn"
	}
	return fmt.Sprintf("时钟偏差 %d 分 %d 秒", sec/60, sec%60), tone
}

var dhRecord = regexp.MustCompile(`(?i)^table\.Record\[([0-9]+)\]\.TimeSection\[([0-9]+)\]\[[0-9]+\](?:\.([A-Za-z]+))?=(.*)$`)

func recording(b []byte, dahua bool) (string, []string) {
	tracks := map[string]string{}
	if dahua {
		fullDays := map[string]map[int]bool{}
		for _, l := range strings.Split(string(b), "\n") {
			m := dhRecord.FindStringSubmatch(strings.TrimSpace(l))
			if m == nil || m[3] != "" {
				continue
			}
			f := strings.Fields(m[4])
			if len(f) < 2 {
				continue
			}
			mask, e := strconv.Atoi(f[0])
			if e != nil {
				continue
			}
			n, _ := strconv.Atoi(m[1])
			id := strconv.Itoa(n + 1)
			kind := "未启用"
			if mask != 0 {
				kind = "定时"
				day, _ := strconv.Atoi(m[2])
				if mask&1 != 0 && day >= 0 && day < 7 && (f[1] == "00:00:00-24:00:00" || f[1] == "00:00:00-23:59:59") {
					if fullDays[id] == nil {
						fullDays[id] = map[int]bool{}
					}
					fullDays[id][day] = true
				}
				if mask&1 == 0 {
					kind = "事件"
				}
			}
			if tracks[id] == "" || kind != "未启用" {
				tracks[id] = kind
			}
		}
		for id, days := range fullDays {
			if len(days) == 7 {
				tracks[id] = "全天定时"
			}
		}
	} else {
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			t, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return Unknown, nil
			}
			el, ok := t.(xml.StartElement)
			if !ok || !strings.EqualFold(el.Name.Local, "Track") {
				continue
			}
			v, e := xmlValues(d, el)
			if e != nil {
				return Unknown, nil
			}
			id := validID(v.first("videochannelid", "videosourcechannelid", "channelid", "id"))
			if id == "" {
				continue
			}
			enabled := flag(v.first("enable", "enabled", "defaultrecordingenabled"))
			kind := ""
			modes := append(append([]string{}, v["actionrecordingmode"]...), v["recordingmode"]...)
			for _, m := range modes {
				switch strings.ToLower(m) {
				case "cmr", "continuous", "timing", "alltime", "continuousrecording":
					kind = "定时"
				case "motion", "alarm", "event", "mrd", "motr", "atr", "alarmandmotion", "alarmormotion", "movedetection", "motiondetection", "edr":
					kind = "事件"
				}
			}
			if enabled == "关闭" {
				kind = "未启用"
			} else if kind == "定时" && fullWeek(v) {
				kind = "全天定时"
			} else if kind == "" && enabled == "启用" {
				kind = "计划已启用"
			}
			if kind != "" {
				tracks[id] = kind
			}
		}
	}
	if len(tracks) == 0 {
		return Unknown, nil
	}
	counts := map[string]int{}
	var off []string
	for id, k := range tracks {
		counts[k]++
		if k == "未启用" {
			off = append(off, id)
		}
	}
	sort.Strings(off)
	return fmt.Sprintf("已配 %d/%d 路 · 全天定时 %d · 其他定时 %d · 事件 %d · 未启用 %d", len(tracks)-len(off), len(tracks), counts["全天定时"], counts["定时"], counts["事件"], len(off)), off
}
func fullWeek(v values) bool {
	if strings.EqualFold(v.first("scheduletype"), "alltime") {
		return true
	}
	starts, ends, days := v["starttime"], v["endtime"], v["dayofweek"]
	// ISAPI ScheduleActionStartTime/EndTime each contain DayOfWeek and TimeOfDay.
	if len(v["timeofday"]) == 14 && len(days) == 14 {
		days = nil
		for i := 0; i < 14; i += 2 {
			starts = append(starts, v["timeofday"][i])
			ends = append(ends, v["timeofday"][i+1])
			days = append(days, v["dayofweek"][i])
		}
	}
	if len(starts) == 0 {
		starts = v["starttime"]
	}
	if len(starts) != 7 || len(ends) != 7 || len(days) != 7 {
		return false
	}
	seen := map[string]bool{}
	for i, day := range days {
		if starts[i] != "00:00:00" || (ends[i] != "24:00:00" && ends[i] != "23:59:59") {
			return false
		}
		seen[day] = true
	}
	return len(seen) == 7
}
func inspectDepth(ctx context.Context, vendor string, get func(context.Context, string) ([]byte, error), denied func(error) bool) (Depth, error) {
	d := Depth{Clock: Unknown, ClockTone: "unknown", Mode: Unknown, Recording: Unknown}
	paths := [][2]string{{"EHome", "/ISAPI/System/Network/EHome"}, {"ISUP", "/ISAPI/System/Network/ISUP"}, {"GB28181", "/ISAPI/System/Network/GB28181Service"}, {"萤石云", "/ISAPI/System/Network/EZVIZ"}, {"录像", "/ISAPI/ContentMgmt/record/tracks"}, {"时钟", "/ISAPI/System/time"}}
	dh := vendor == "dahua"
	if dh {
		paths = [][2]string{{"GB28181", "/cgi-bin/configManager.cgi?action=getConfig&name=GB28181"}, {"录像", "/cgi-bin/configManager.cgi?action=getConfig&name=Record"}, {"时钟", "/cgi-bin/global.cgi?action=getCurrentTime"}, {"NTP", "/cgi-bin/configManager.cgi?action=getConfig&name=NTP"}}
	}
	for _, p := range paths {
		if ctx.Err() != nil {
			return d, ctx.Err()
		}
		b, e := get(ctx, p[1])
		if e != nil {
			if denied(e) {
				return d, e
			}
			b = nil
		}
		var v values
		if p[0] != "录像" {
			v = fields(b, dh)
		}
		switch p[0] {
		case "录像":
			d.Recording, d.Disabled = recording(b, dh)
		case "时钟":
			d.Clock, d.ClockTone = clock(v, time.Now())
			switch strings.ToLower(v.first("timemode")) {
			case "ntp":
				d.Mode = "NTP"
			case "manual":
				d.Mode = "手动"
			}
			d.NTP = host(v.first("ntpserver", "ipaddress", "hostname"))
			if !dh && d.Mode == "NTP" && d.NTP == "" {
				pathsNTP, e := get(ctx, "/ISAPI/System/time/ntpServers")
				if e != nil && denied(e) {
					return d, e
				}
				d.NTP = host(fields(pathsNTP, false).first("ipaddress", "hostname", "domainname"))
			}
		case "NTP":
			switch flag(v.first("enable", "enabled")) {
			case "启用":
				d.Mode = "NTP"
			case "关闭":
				d.Mode = "手动"
			}
			d.NTP = host(v.first("address", "server"))
		default:
			d.Platforms = append(d.Platforms, platform(p[0], v))
		}
	}
	return d, nil
}
