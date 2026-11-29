package sitechecks

import (
	"context"
	"net"
	"net/netip"
	"netpulse/internal/envcheck"
	"netpulse/internal/printer"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"time"
)

// Only IP/MAC pairs and a transient, target-specific Printer-MIB read key reach the audit.
func Printer(ctx context.Context, db *storage.Store, req printer.Request) (printer.Report, error) {
	var ev printer.Evidence
	if req.Role == "direct" {
		ev.KnownMAC = map[string]string{}
		ev.CurrentMAC, _ = envcheck.ARP(ctx)
		if ev.CurrentMAC == nil {
			ev.CurrentMAC = map[string]string{}
		}
		if db != nil {
			aa, e := db.Assets(ctx)
			if e != nil {
				return printer.Report{}, e
			}
			conflict := map[string]bool{}
			for _, a := range aa {
				h := a.Last
				if a.Baseline != nil {
					h = *a.Baseline
				}
				if h.Address == "" || h.MAC == "" {
					continue
				}
				if prev := ev.KnownMAC[h.Address]; prev != "" && prev != h.MAC {
					conflict[h.Address] = true
				}
				ev.KnownMAC[h.Address] = h.MAC
			}
			for ip := range conflict {
				delete(ev.KnownMAC, ip)
			}
			scans, e := db.RecentScans(ctx, 6)
			if e != nil {
				return printer.Report{}, e
			}
			newer := map[string]bool{}
			for _, mac := range ev.CurrentMAC {
				if m, e := net.ParseMAC(mac); e == nil {
					newer[m.String()] = true
				}
			}
			now := time.Now()
			for _, meta := range scans {
				at, e := time.Parse(time.RFC3339Nano, meta.Time)
				if e != nil || at.After(now) || now.Sub(at) > 24*time.Hour {
					continue
				}
				scan, e := db.Scan(ctx, meta.ID)
				if e != nil {
					return printer.Report{}, e
				}
				mergePrinterScan(&ev, scan.Hosts, newer, conflict)
			}
			for ip := range conflict {
				delete(ev.KnownMAC, ip)
			}
			if ip, e := netip.ParseAddr(req.Target); e == nil {
				key, e := (vault.Slot{Namespace: "snmp", Name: ip.String()}).Get(ctx, db)
				if e != nil {
					return printer.Report{}, e
				}
				ev.Community = key
				defer clear(key)
			}
		}
		// A single standard read-only community is used when the site has no saved key.
		if len(ev.Community) == 0 {
			ev.Community = []byte("public")
		}
	}
	return printer.Audit(ctx, req, ev)
}

// Process snapshots newest first. An older sighting at the previous address
// belongs to the history and must not overwrite a fresh location for that MAC.
func mergePrinterScan(ev *printer.Evidence, hosts []scanner.Host, newer, conflictingHistory map[string]bool) {
	batch := map[string]bool{}
	addresses := map[string]string{}
	for _, h := range hosts {
		m, e := net.ParseMAC(h.MAC)
		if e != nil || len(m) != 6 || m[0]&1 != 0 || h.Address == "" || h.State != "up" {
			continue
		}
		mac := m.String()
		if prior := ev.KnownMAC[h.Address]; prior == "" {
			ev.KnownMAC[h.Address] = mac
		} else if p, e := net.ParseMAC(prior); e != nil || p.String() != mac {
			conflictingHistory[h.Address] = true
		}
		if !newer[mac] {
			if prior, seen := addresses[h.Address]; !seen {
				addresses[h.Address] = mac
			} else if prior != mac {
				addresses[h.Address] = ""
			}
		}
		batch[mac] = true
	}
	for ip, mac := range addresses {
		if _, seen := ev.CurrentMAC[ip]; !seen {
			ev.CurrentMAC[ip] = mac
		}
	}
	for mac := range batch {
		newer[mac] = true
	}
}
