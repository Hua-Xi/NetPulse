package sitechecks

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"netpulse/internal/blamesplit"
	"netpulse/internal/discovery"
	"netpulse/internal/health"
	"netpulse/internal/l2radar"
	"netpulse/internal/playbook"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/storage"
	"strings"
)

func Execute(ctx context.Context, db *storage.Store, b playbook.Book, target string, index int, notify func(playbook.Row)) (playbook.Report, error) {
	for _, step := range b.Steps {
		if step == "blame" || step == "snmp" {
			a, e := netip.ParseAddr(target)
			if e != nil || a.IsMulticast() || a.IsUnspecified() {
				return playbook.Report{}, errors.New("请选择单个设备 IP")
			}
		}
		if (step == "radar" || step == "discover") && index < 1 {
			return playbook.Report{}, errors.New("请选择本机网卡")
		}
	}
	return playbook.Run(ctx, b, func(c context.Context, s string) (string, string) {
		switch s {
		case "health":
			v, e := health.Run(c)
			if e != nil {
				return "yellow", e.Error()
			}
			level := "green"
			for _, r := range v.Steps {
				if r.Status == "fail" {
					level = "red"
					break
				}
				if r.Status != "ok" {
					level = "yellow"
				}
			}
			return level, v.Conclusion
		case "discover":
			v, e := discovery.Run(c, discovery.Config{Index: index, Seconds: 4, Rounds: 1, Neighbors: true})
			if e != nil {
				return "yellow", e.Error()
			}
			if len(v.Devices) == 0 {
				return "yellow", "没有设备回应"
			}
			return "green", fmt.Sprintf("找到 %d 台设备", len(v.Devices))
		case "blame":
			v, e := blamesplit.Run(c, target)
			if e != nil {
				return "yellow", e.Error()
			}
			if v.Error != "" || !v.Connected || v.HTTP >= 400 {
				return "red", v.Conclusion
			}
			if strings.Contains(v.Conclusion, "未发现故障") {
				return "green", v.Conclusion
			}
			return "yellow", v.Conclusion
		case "radar":
			v, e := l2radar.Run(c, index, 3, false)
			if e != nil {
				return "yellow", e.Error()
			}
			if v.State == "unavailable" {
				return "yellow", v.Detail
			}
			if len(v.Alerts) > 0 {
				return "red", strings.Join(v.Alerts, "；")
			}
			return "green", fmt.Sprintf("观察 %d 帧，未发现异常", v.Frames)
		case "snmp":
			if db == nil {
				return "yellow", "没有可用的现场凭据库"
			}
			v, e := snmpaudit.Run(c, db, target, "")
			if e != nil {
				return "yellow", e.Error()
			}
			if len(v.Alerts) > 0 {
				return "yellow", strings.Join(v.Alerts, "；")
			}
			if len(v.Ports) == 0 {
				return "yellow", "交换机没有返回端口信息"
			}
			return "green", fmt.Sprintf("%d 个端口完成检查", len(v.Ports))
		}
		return "yellow", "未识别的步骤"
	}, notify)
}
