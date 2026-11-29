package speedtest

import (
	"context"
	"fmt"
	"netpulse/internal/toolbox"
	"sort"
	"strconv"
	"strings"
)

type Rank struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}
type SessionReport struct {
	Total     int            `json:"total"`
	TCP       int            `json:"tcp"`
	UDP       int            `json:"udp"`
	States    map[string]int `json:"states"`
	Processes []Rank         `json:"processes"`
	Services  []Rank         `json:"services"`
	Warnings  []string       `json:"warnings"`
}

func Sessions(ctx context.Context) (SessionReport, error) {
	rows, e := toolbox.AllSockets(ctx)
	if e != nil {
		return SessionReport{}, e
	}
	return aggregate(rows), nil
}
func ranks(counts map[string]int) []Rank {
	rows := []Rank{}
	for k, n := range counts {
		rows = append(rows, Rank{k, n})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count == rows[j].Count {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].Count > rows[j].Count
	})
	return rows[:min(10, len(rows))]
}
func aggregate(rows []toolbox.Socket) SessionReport {
	r := SessionReport{Total: len(rows), States: map[string]int{"ESTABLISHED": 0, "LISTEN": 0, "TIME_WAIT": 0, "CLOSE_WAIT": 0, "SYN_SENT": 0}, Warnings: []string{}}
	procs := map[string]int{}
	ports := map[string]int{}
	for _, s := range rows {
		p := s.PortInfo
		procs[fmt.Sprintf("%s (%d)", p.Process, p.PID)]++
		if strings.HasPrefix(p.Protocol, "TCP") {
			r.TCP++
			r.States[s.State]++
			if s.RemotePort > 0 {
				ports["TCP/"+strconv.Itoa(s.RemotePort)]++
			}
		} else {
			r.UDP++
		}
	}
	if n := r.States["CLOSE_WAIT"]; n >= 16 && 4*n >= r.TCP {
		r.Warnings = append(r.Warnings, "有较多连接等本机应用关闭，建议复查同一进程是否持续累积。")
	}
	if n := r.States["TIME_WAIT"]; n >= 100 && 2*n >= r.TCP {
		r.Warnings = append(r.Warnings, "短连接收尾较多，可能是正常高峰。请对照下一次采样和端口使用情况。")
	}
	r.Processes = ranks(procs)
	r.Services = ranks(ports)
	return r
}
