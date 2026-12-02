package handover

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"netpulse/internal/cctv"
	"netpulse/internal/nvr"
	"netpulse/internal/projectio"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/storage"
	"strconv"
	"strings"
	"time"
)

type sample[T any] struct {
	At   time.Time
	Data T
}

func save[T any](ctx context.Context, db *storage.Store, kind, ip string, v T) error {
	a, e := netip.ParseAddr(ip)
	if e != nil {
		return errors.New("体检目标须为 IP 地址")
	}
	return db.PutDocument(ctx, "handover-"+kind, a.String(), sample[T]{time.Now().UTC(), v})
}
func SaveSNMP(ctx context.Context, db *storage.Store, r snmpaudit.Report) error {
	return save(ctx, db, "snmp", r.Target, r)
}
func SaveNVR(ctx context.Context, db *storage.Store, ip string, r nvr.Report) error {
	r.Notes = nil
	r.Channels = append([]nvr.Channel(nil), r.Channels...)
	for i := range r.Channels {
		v := &r.Channels[i]
		v.Name = safe(v.Name)
		v.ID = safe(v.ID)
		v.Reason = safe(v.Reason)
		v.State = safe(v.State)
	}
	r.Disks = append([]nvr.Disk(nil), r.Disks...)
	for i := range r.Disks {
		v := &r.Disks[i]
		v.State = safe(v.State)
		v.ID = safe(v.ID)
	}
	data, e := json.Marshal(r)
	if e != nil {
		return e
	}
	if e = projectio.CheckVault(ctx, db, data); e != nil {
		return e
	}
	return save(ctx, db, "nvr", ip, r)
}
func SavePing(ctx context.Context, db *storage.Store, ip string, jitter float64) error {
	if jitter < 0 || math.IsNaN(jitter) || math.IsInf(jitter, 0) {
		return errors.New("抖动读数无效")
	}
	return save(ctx, db, "ping", ip, jitter)
}
func SaveCameras(ctx context.Context, db *storage.Store, rows []cctv.Result) error {
	for _, r := range rows {
		u, e := url.Parse(r.Endpoint)
		if e != nil || u.Hostname() == "" || r.Metrics.Packets == 0 {
			continue
		}
		if _, e := netip.ParseAddr(u.Hostname()); e != nil {
			continue
		}
		if e = save(ctx, db, "rtsp", u.Hostname(), r.Metrics); e != nil {
			return e
		}
	}
	return nil
}
func each[T any](ctx context.Context, db *storage.Store, kind string, fn func(string, T, time.Time)) error {
	keys, e := db.DocumentNames(ctx, "handover-"+kind)
	if e != nil {
		return e
	}
	for _, ip := range keys {
		var s sample[T]
		if e = db.Document(ctx, "handover-"+kind, ip, &s); e != nil {
			return e
		}
		fn(ip, s.Data, s.At)
	}
	return nil
}
func opt[T float64 | int](v *T) string {
	if v == nil {
		return "未提供"
	}
	return fmt.Sprint(*v)
}
func readMeasurements(ctx context.Context, db *storage.Store, r *Report) error {
	e := each(ctx, db, "snmp", func(ip string, s snmpaudit.Report, at time.Time) {
		add := func(kind, id, metric, value string) {
			r.SwitchRows = append(r.SwitchRows, []string{ip, at.Format(time.RFC3339), kind, safe(id), metric, value})
		}
		for _, p := range s.Ports {
			a := "Down"
			if p.Up {
				a = "Up"
			}
			add("接口", p.Index+" "+p.Name, "链路", a)
			add("接口", p.Index, "速率 Mbps", fmt.Sprint(p.Speed))
			for _, f := range p.Faults {
				add("接口", p.Index, safe(f.Name), fmt.Sprint(f.Count))
			}
		}
		for _, p := range s.PoE.Ports {
			add("PoE", p.Group+"."+p.Port, "供电状态", safe(p.State))
			add("PoE", p.Group+"."+p.Port, "单口实测 W", opt(p.Watts))
		}
		for _, b := range s.PoE.Budgets {
			add("PoE 电源组", b.Group, "已用 / 额定 W", opt(b.UsedW)+" / "+opt(b.CapacityW))
		}
		for _, o := range s.Optics {
			add("光模块", o.Index, safe(o.Direction)+" dBm", fmt.Sprint(o.DBm))
		}
	})
	if e != nil {
		return e
	}
	e = each(ctx, db, "rtsp", func(ip string, m cctv.Metrics, at time.Time) {
		r.CameraRows = append(r.CameraRows, []string{ip, at.Format(time.RFC3339), "RTSP", "视频", "采样", fmt.Sprintf("%.2f FPS / 丢包 %.2f%% / %.2f Mbps", m.FPS, m.Loss, m.Mbps)})
	})
	if e != nil {
		return e
	}
	return each(ctx, db, "nvr", func(ip string, n nvr.Report, at time.Time) {
		for _, c := range n.Channels {
			r.CameraRows = append(r.CameraRows, []string{ip, at.Format(time.RFC3339), "录像通道", safe(c.ID + " " + c.Name), safe(c.State), safe(c.Reason)})
		}
		for _, d := range n.Disks {
			r.CameraRows = append(r.CameraRows, []string{ip, at.Format(time.RFC3339), "硬盘", safe(d.ID), safe(d.State), opt(d.CapacityMB) + " MB / 录像天数 " + opt(d.CoverageDays)})
		}
	})
}

type EvidenceCard struct {
	Target     string `json:"target"`
	RTSP       string `json:"rtsp"`
	Ping       string `json:"ping"`
	Port       string `json:"port"`
	Conclusion string `json:"conclusion"`
}

func recent[T any](ctx context.Context, db *storage.Store, k, ip string, v *T) (bool, error) {
	var s sample[T]
	e := db.Document(ctx, "handover-"+k, ip, &s)
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	age := time.Since(s.At)
	if age < 0 || age > 5*time.Minute {
		return false, nil
	}
	*v = s.Data
	return true, nil
}
func historyPing(db *storage.Store, ip string) (float64, bool, error) {
	rows, e := db.ListSessions(128)
	if e != nil {
		return 0, false, e
	}
	for _, row := range rows {
		if row.Target != ip || row.Kind != "ping" || row.State != "completed" {
			continue
		}
		at, e := time.Parse(time.RFC3339Nano, row.FinishedAt)
		if e != nil || time.Since(at) < 0 || time.Since(at) > 5*time.Minute {
			continue
		}
		record, e := db.GetSession(row.ID)
		if e != nil {
			return 0, false, e
		}
		var s struct {
			Config string
			Stats  struct {
				Received int
				Jitter   float64 `json:"jitterMs"`
			}
		}
		if json.Unmarshal([]byte(record.Payload), &s) != nil || s.Stats.Received < 2 {
			continue
		}
		var c struct{ Protocol string }
		if json.Unmarshal([]byte(s.Config), &c) != nil || (c.Protocol != "icmp" && c.Protocol != "") {
			continue
		}
		return s.Stats.Jitter, true, nil
	}
	return 0, false, nil
}
func Evidence(ctx context.Context, db *storage.Store, target, switchIP, ifIndex, pse string) (EvidenceCard, error) {
	r := EvidenceCard{target, "近五分钟无实测", "近五分钟无实测", "未关联到近期端口读数", "证据还不够，请补测同一时段的三个环节。"}
	if _, e := netip.ParseAddr(target); e != nil {
		return r, errors.New("请选择摄像头 IP")
	}
	var m cctv.Metrics
	cam, e := recent(ctx, db, "rtsp", target, &m)
	if e != nil {
		return r, e
	}
	if cam {
		r.RTSP = fmt.Sprintf("%.2f FPS，丢包 %.2f%%", m.FPS, m.Loss)
	}
	var j float64
	ping, e := recent(ctx, db, "ping", target, &j)
	if e != nil {
		return r, e
	}
	if !ping {
		j, ping, e = historyPing(db, target)
		if e != nil {
			return r, e
		}
	}
	if ping {
		r.Ping = fmt.Sprintf("抖动 %.2f ms", j)
	}
	var s snmpaudit.Report
	var linked, bad bool
	var parts []string
	if switchIP != "" {
		if _, e := netip.ParseAddr(switchIP); e != nil {
			return r, errors.New("交换机地址无效")
		}
		ok, e := recent(ctx, db, "snmp", switchIP, &s)
		if e != nil {
			return r, e
		}
		if ok {
			for _, p := range s.Ports {
				if p.Index == ifIndex {
					linked = true
					part := "端口 " + safe(p.Index) + " " + safe(p.Name)
					for _, f := range p.Faults {
						part += " " + safe(f.Name) + " " + strconv.FormatUint(f.Count, 10)
						if f.Growth != nil && *f.Growth > 0 {
							bad = true
							part += "（增长）"
						}
					}
					parts = append(parts, part)
				}
			}
			for _, p := range s.PoE.Ports {
				if p.Group+"."+p.Port == pse {
					linked = true
					bad = bad || p.State == "Fault"
					parts = append(parts, "PoE "+pse+" "+safe(p.State)+" / "+opt(p.Watts)+" W")
				}
			}
		}
	}
	if len(parts) > 0 {
		r.Port = strings.Join(parts, "；")
	}
	if cam && ping && linked {
		switch {
		case bad && (m.Loss > 0 || j >= 30):
			r.Conclusion = "同一时段端口和视频链路均有异常，请先核对供电、网线与错包增长。"
		case m.Loss > 0 || j >= 30:
			r.Conclusion = "视频或探测链路出现波动，当前端口读数尚不能锁定原因。"
		default:
			r.Conclusion = "三段近期读数没有出现同步异常，建议在故障时再测一次。"
			if bad {
				r.Conclusion = "端口读数有异常，本次视频采样未见同步丢包。"
			}
		}
	}
	return r, nil
}

// RosterMedia returns keyed video frame observations after this scan, using
// the existing five-minute evidence window. Compare excludes ambiguous IPs.
func RosterMedia(ctx context.Context, db *storage.Store, observed time.Time) (map[string]bool, error) {
	media := map[string]bool{}
	if observed.IsZero() {
		return media, nil
	}
	now := time.Now()
	err := each(ctx, db, "rtsp", func(ip string, m cctv.Metrics, at time.Time) {
		if !at.Before(observed) && at.Sub(observed) <= 5*time.Minute && !at.After(now) && now.Sub(at) <= 5*time.Minute && m.Keyframes > 0 {
			media[ip] = true
		}
	})
	return media, err
}
