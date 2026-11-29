package blackbox

import (
	"context"
	"net"
	"net/netip"
	"netpulse/internal/netcard"
	"netpulse/internal/ping"
	"time"
)

type Snapshot struct {
	At       int64  `json:"at"`
	Gateway  string `json:"gateway"`
	Internet string `json:"internet"`
	Routes   *int   `json:"routes"`
}

func captureSnapshot(ctx context.Context) Snapshot {
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	v := Snapshot{At: time.Now().Unix(), Gateway: "未测到", Internet: "未测到"}
	internet := make(chan string, 1)
	go func() {
		d := net.Dialer{Timeout: time.Second}
		c, e := d.DialContext(ctx, "tcp", "223.5.5.5:443")
		switch {
		case e == nil:
			c.Close()
			internet <- "通"
		case ctx.Err() != nil:
			internet <- "未测到"
		default:
			internet <- "不通"
		}
	}()
	inv, e := (netcard.WindowsExecutor{}).Inspect(ctx)
	if e == nil {
		n := 0
		best := int(^uint(0) >> 1)
		gw := ""
		for _, r := range inv.Routes {
			if r.Destination != "0.0.0.0/0" {
				continue
			}
			n++
			if ip, e := netip.ParseAddr(r.NextHop); e == nil && ip.Is4() && !ip.IsUnspecified() && r.Metric+r.InterfaceMetric < best {
				best = r.Metric + r.InterfaceMetric
				gw = ip.String()
			}
		}
		v.Routes = &n
		if gw != "" && ctx.Err() == nil {
			s := ping.Probe(ctx, ping.Config{Target: gw, Protocol: "icmp", Count: 1, TTL: 64, TimeoutMS: 750, Size: 32}, 1)
			if s.Status == "success" {
				v.Gateway = "通"
			} else if ctx.Err() == nil {
				v.Gateway = "不通"
			}
		}
	}
	v.Internet = <-internet
	return v
}
