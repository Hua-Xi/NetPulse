package netcard

import (
	"context"
	"errors"
)

func restoration(b Backup) Change {
	c := Change{Mode: "restoreIP", restore: b.Adapter}
	switch b.Mode {
	case "metric":
		c.Mode = "restoreMetrics"
		c.restore.Metrics = metricFamily(b.Adapter.Metrics, b.MetricFamily)
	case "repairDNS":
		c.Mode = "restoreDNS"
	}
	return c
}

// Heal accepts a closed list of local operations. Network changes always get a 30-second guard.
func (s *Service) Heal(ctx context.Context, index int, id, mode string, confirmed bool) (Backup, error) {
	if !confirmed {
		return Backup{}, errors.New("需要先确认修复")
	}
	c := Change{Index: index, ID: id, Mode: mode, RemoteGuard: true}
	switch mode {
	case "renewDHCP", "office", "repairDNS":
	case "dhcp":
		c.Mode = "profile"
		c.Profile.DHCP = true
	case "metric":
		c.Metric = Metric{Family: "IPv4", Value: 1}
	case "flushDNS", "clearARP":
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed || s.guard.status.State == "pending" {
			return Backup{}, errors.New("请先结束当前网卡变更")
		}
		inv, e := s.Exec.Inspect(ctx)
		if e != nil {
			return Backup{}, e
		}
		if !inv.Admin {
			return Backup{}, errors.New("请以管理员身份重新打开")
		}
		for _, a := range inv.Adapters {
			if a.Index == index && a.ID == id && id != "" {
				return Backup{}, s.Exec.Apply(ctx, a, c)
			}
		}
		return Backup{}, ErrAdapterChanged
	default:
		return Backup{}, errors.New("未知修复动作")
	}
	return s.change(ctx, c, true, true)
}
