package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"net"
	"sync"
	"time"
)

// ReadBefore fills the display copy only. Devices without credentials, or which don't
// answer before the overall deadline, keep their explicit "unknown" previous values.
func ReadBefore(ctx context.Context, p Plan, load func(Device) (Credentials, error)) Plan {
	if load == nil || len(p.ops) != len(p.Rows) {
		return p
	}
	scan, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	out := Plan{ops: p.ops, Rows: make([]Row, len(p.Rows))}
	for i, r := range p.Rows {
		out.Rows[i] = r
		out.Rows[i].Changes = append([]Diff(nil), r.Changes...)
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < min(4, len(out.Rows)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				d := p.ops[j].device
				if p.ops[j].change.DahuaNIC > 0 {
					continue
				} // CGI-only devices may not expose ONVIF.
				cred, e := load(d)
				if e != nil || cred.User == "" || cred.Password == "" {
					continue
				}
				for k := range out.Rows[j].Changes {
					diff := &out.Rows[j].Changes[k]
					if diff.Known || scan.Err() != nil {
						continue
					}
					old := previous(scan, d, cred, diff.Field)
					if old != "" {
						diff.Before = old
						diff.Known = true
					}
				}
			}
		}()
	}
queue:
	for i := range p.ops {
		select {
		case jobs <- i:
		case <-scan.Done():
			break queue
		}
	}
	close(jobs)
	wg.Wait()
	return out
}
func previous(ctx context.Context, d Device, cr Credentials, field string) string {
	if field == "视频编码" {
		s, e := encoder(ctx, d, cr)
		if e == nil {
			return s.reading().String()
		}
		return ""
	}
	type read struct{ operation, tag string }
	m := map[string]read{"子网掩码": {"GetNetworkInterfaces", ""}, "设备主机名": {"GetHostname", "Name"}, "网关": {"GetNetworkDefaultGateway", "IPv4Address"}, "DNS": {"GetDNS", "IPv4Address"}, "NTP": {"GetNTP", "IPv4Address"}}
	item, ok := m[field]
	if !ok {
		return ""
	}
	b, e := soap(ctx, d, cr, "/onvif/device_service", devNS, item.operation, "")
	if e != nil {
		return ""
	}
	if field != "子网掩码" {
		return first(b, item.tag, "")
	}
	type addr struct {
		Address      string
		PrefixLength int
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := dec.Token()
		if e != nil {
			break
		}
		s, ok := t.(xml.StartElement)
		if !ok || s.Name.Local != "NetworkInterfaces" {
			continue
		}
		var n struct {
			Static []addr `xml:"IPv4>Config>Manual"`
			DHCP   addr   `xml:"IPv4>Config>FromDHCP"`
		}
		if dec.DecodeElement(&n, &s) != nil {
			return ""
		}
		for _, a := range append(n.Static, n.DHCP) {
			if a.Address == d.IP && a.PrefixLength > 0 && a.PrefixLength <= 32 {
				return net.IP(net.CIDRMask(a.PrefixLength, 32)).String()
			}
		}
	}
	return ""
}
