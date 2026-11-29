package blackbox

import (
	"errors"
	"math"
	"time"
)

type PeriodCounts struct {
	Offline int `json:"offline"`
	Loss    int `json:"loss"`
}
type NightReport struct {
	Day          PeriodCounts `json:"day"`
	Night        PeriodCounts `json:"night"`
	NightPercent float64      `json:"nightPercent"`
	Warning      string       `json:"warning"`
}

func (r *Recorder) NightAnalysis(hours int) (NightReport, error) {
	return r.nightSince(hours, time.Now(), time.Local)
}
func (r *Recorder) nightSince(hours int, now time.Time, loc *time.Location) (NightReport, error) {
	var report NightReport
	if hours != 24 && hours != 168 {
		return report, errors.New("请选择一天或七天")
	}
	// The recorder splits even uninterrupted spans at midnight UTC. Check the previous
	// row for this target so that overnight outages are counted only once.
	rows, e := r.db.Query(`SELECT s.first,s.kind FROM spans s
 LEFT JOIN spans p ON p.id=(SELECT id FROM spans WHERE target=s.target AND id<s.id ORDER BY id DESC LIMIT 1)
 WHERE s.first >= ? AND s.first <= ? AND s.kind IN ('断线','丢包')
 AND NOT (p.id IS NOT NULL AND p.kind=s.kind AND p.last/86400 != s.first/86400 AND s.first-p.last BETWEEN 0 AND 60)`, now.Add(-time.Duration(hours)*time.Hour).Unix(), now.Unix())
	if e != nil {
		return report, e
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		var kind string
		if e = rows.Scan(&at, &kind); e != nil {
			return report, e
		}
		h := time.Unix(at, 0).In(loc).Hour()
		p := &report.Day
		if h < 6 || h >= 18 {
			p = &report.Night
		}
		if kind == "断线" {
			p.Offline++
		} else {
			p.Loss++
		}
	}
	total := report.Day.Offline + report.Night.Offline
	if total > 0 {
		report.NightPercent = math.Round(10000*float64(report.Night.Offline)/float64(total)) / 100
	}
	if report.Night.Offline >= 2 && report.Night.Offline*100 >= 70*total {
		report.Warning = "夜间集中掉线，高度疑似红外补光开启后 PoE 供电不足或网线压降临界。请在补光开启时核对端口功耗和线长。"
	}
	return report, rows.Err()
}
