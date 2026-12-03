// Package projectio transfers a positive list of site observations. Database documents,
// provider settings, raw probe payloads, banners and credentials are never serialized wholesale.
package projectio

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"netpulse/internal/baseline"
	"netpulse/internal/inventory"
	"netpulse/internal/monitor"
	"netpulse/internal/ping"
	"netpulse/internal/playbook"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"netpulse/internal/topology"
	"regexp"
	"strings"
)

const MaxBytes = 16 << 20
const schema = "netpulse.site/1"

type Port struct {
	Number          int
	Protocol, State string
}
type Device struct {
	Source                             string `json:"source,omitempty"`
	IP, MAC, Name, Kind, Vendor, State string
	Ports                              []Port
}

func device(h scanner.Host) Device {
	d := Device{IP: h.Address, MAC: h.MAC, Name: h.Name, Kind: h.Kind, Vendor: h.Vendor, State: h.State}
	if strings.HasPrefix(h.Discovery, "L3-") {
		d.Source = h.Discovery
	}
	for _, s := range h.Services {
		d.Ports = append(d.Ports, Port{s.Port, s.Protocol, s.State})
	}
	return d
}
func (d Device) host() (scanner.Host, error) {
	h := scanner.Host{Discovery: d.Source, Address: d.IP, MAC: d.MAC, Name: d.Name, Kind: d.Kind, Vendor: d.Vendor, State: d.State}
	if _, e := netip.ParseAddr(h.Address); e != nil {
		return h, e
	}
	for _, p := range d.Ports {
		if p.Number < 1 || p.Number > 65535 || (p.Protocol != "tcp" && p.Protocol != "udp") {
			return h, errors.New("端口无效")
		}
		h.Services = append(h.Services, scanner.Service{Port: p.Number, Protocol: p.Protocol, State: p.State})
	}
	return h, nil
}

type Asset struct {
	Serial                 string `json:"serial,omitempty"`
	Model                  string `json:"model,omitempty"`
	Spot                   string `json:"spot,omitempty"`
	NetworkKey             string `json:"networkKey,omitempty"`
	Device                 Device
	Name, Area, Tags, Seen string
	Trusted                bool
	Baseline               *Device
}
type Scan struct {
	NetworkKey              string `json:"networkKey,omitempty"`
	ID, Time, Source, Scope string
	Devices                 []Device
}
type Summary struct {
	ID, Kind, Target, State, StartedAt, FinishedAt string
	Stats                                          ping.Stats
}
type Reservation struct {
	IP       string `json:"ip"`
	Note     string `json:"note"`
	Reserved bool   `json:"reserved"`
}
type Package struct {
	Books        []playbook.Book          `json:"playbooks,omitempty"`
	Schema       string                   `json:"schema"`
	Project      storage.Project          `json:"project"`
	Assets       []Asset                  `json:"assets"`
	Scans        []Scan                   `json:"snapshots"`
	Graph        topology.Graph           `json:"graph"`
	Map          topology.Map             `json:"map"`
	Health       baseline.Snapshot        `json:"health"`
	Targets      []storage.TargetBookmark `json:"targets"`
	History      []Summary                `json:"history"`
	Workspaces   []monitor.Workspace      `json:"workspaces"`
	Reservations []Reservation            `json:"reservations"`
}

func safeTarget(s string) string {
	if strings.Contains(s, "://") {
		u, e := url.Parse(s)
		if e != nil {
			return ""
		}
		return u.Scheme + "://" + u.Host
	}
	return s
}
func optional(e error) error {
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	return e
}

var secretText = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]{8,}|(?:bearer\s+|(?:api[_-]?key|password|passwd|token|community|secret)\s*[:=]\s*)[^\s,;"']+|[a-z][a-z0-9+.-]*://[^/\s]+@|-----BEGIN [^-]*PRIVATE KEY-----)`)

func Export(ctx context.Context, s *storage.Store, p storage.Project) ([]byte, error) {
	var out []byte
	err := s.ReadSnapshot(ctx, func(view *storage.Store) error { var e error; out, e = exportFrom(ctx, view, p); return e })
	if err == nil {
		err = CheckVault(ctx, s, out)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}
func exportFrom(ctx context.Context, s *storage.Store, p storage.Project) ([]byte, error) {
	b := Package{Schema: schema, Project: p}
	var e error
	b.Books, e = playbook.Custom(ctx, s)
	if e != nil {
		return nil, e
	}
	aa, e := s.Assets(ctx)
	if e != nil {
		return nil, e
	}
	for _, a := range aa {
		x := Asset{Serial: a.Serial, Model: a.Model, Spot: a.Spot, NetworkKey: a.NetworkKey, Device: device(a.Last), Name: a.Name, Area: a.Area, Tags: a.Tags, Trusted: a.Trusted, Seen: a.Seen}
		if a.Baseline != nil {
			d := device(*a.Baseline)
			x.Baseline = &d
		}
		b.Assets = append(b.Assets, x)
	}
	scanBytes := 0
	for offset := 0; ; {
		rs, e := s.ScanPage(ctx, 64, offset)
		if e != nil {
			return nil, e
		}
		for _, r := range rs {
			v, e := s.Scan(ctx, r.ID)
			if e != nil {
				return nil, e
			}
			snap := Scan{NetworkKey: v.NetworkKey, ID: v.ID, Time: v.Time, Source: v.Source, Scope: v.Scope}
			for _, h := range v.Hosts {
				snap.Devices = append(snap.Devices, device(h))
			}
			encoded, e := json.Marshal(snap)
			if e != nil {
				return nil, e
			}
			scanBytes += len(encoded)
			if scanBytes > MaxBytes || len(b.Scans) >= 4096 {
				return nil, errors.New("扫描历史超过交接包上限")
			}
			b.Scans = append(b.Scans, snap)
		}
		offset += len(rs)
		if len(rs) < 64 {
			break
		}
		if offset > 4096 {
			return nil, errors.New("快照数超过交接包上限")
		}
	}
	for _, r := range []struct {
		k, n string
		out  any
	}{{"topology", "graph", &b.Graph}, {"topology", "map", &b.Map}, {"health", "current", &b.Health}} {
		if e = optional(s.Document(ctx, r.k, r.n, r.out)); e != nil {
			return nil, e
		}
	}
	b.Graph.Cursor = 0
	b.Targets, e = s.TargetBookmarks(ctx)
	if e != nil {
		return nil, e
	}
	history, e := s.ListSessions(100)
	if e != nil {
		return nil, e
	}
	for _, r := range history {
		sum := Summary{ID: r.ID, Kind: r.Kind, Target: safeTarget(r.Target), State: r.State, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt}
		full, e := s.GetSession(r.ID)
		if e != nil {
			return nil, e
		}
		var st struct{ Stats ping.Stats }
		if e = json.Unmarshal([]byte(full.Payload), &st); e != nil {
			return nil, e
		}
		sum.Stats = st.Stats
		b.History = append(b.History, sum)
	}
	for _, k := range []string{"workspace", "ipam"} {
		names, e := s.DocumentNames(ctx, k)
		if e != nil {
			return nil, e
		}
		for _, n := range names {
			if k == "workspace" {
				var w monitor.Workspace
				if e = s.Document(ctx, k, n, &w); e != nil {
					return nil, e
				}
				b.Workspaces = append(b.Workspaces, w)
			} else {
				var v Reservation
				if e = s.Document(ctx, k, n, &v); e != nil {
					return nil, e
				}
				b.Reservations = append(b.Reservations, v)
			}
		}
	}
	out, e := json.MarshalIndent(b, "", "  ")
	if e != nil {
		return nil, e
	}
	if len(out) > MaxBytes {
		return nil, errors.New("交接包超过 16 MiB")
	}
	if secretText.Match(out) {
		return nil, errors.New("现场备注或标签含疑似凭据，请移除后导出")
	}
	return out, nil
}

// Decode checks the portable document before it enters the LAN inbox or the database.
func Decode(raw []byte) (Package, error) {
	var b Package
	if len(raw) > MaxBytes {
		return b, errors.New("交接包超过 16 MiB")
	}
	if e := checkShape(raw); e != nil {
		return b, e
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&b); e != nil {
		return b, e
	}
	if dec.Decode(&struct{}{}) != io.EOF || b.Schema != schema || len(b.Scans) > 4096 || len(b.History) > 100 || len(b.Assets) > 65536 || secretText.Match(raw) || strings.TrimSpace(b.Project.Name) == "" {
		return b, errors.New("交接包版本、范围或格式无效")
	}
	for _, a := range b.Assets {
		if _, e := a.Device.host(); e != nil {
			return b, e
		}
		if a.Baseline != nil {
			if _, e := a.Baseline.host(); e != nil {
				return b, e
			}
		}
	}
	for _, s := range b.Scans {
		if s.ID == "" || len(s.Devices) > 4096 {
			return b, errors.New("快照无效")
		}
		for _, d := range s.Devices {
			if _, e := d.host(); e != nil {
				return b, e
			}
		}
	}
	if b.Map.CAD != nil || b.Map.Photo != "" || len(b.Map.Pins) > 0 {
		if e := b.Map.Validate(); e != nil {
			return b, e
		}
	}
	return b, validateGraph(b.Graph)
}

func Import(ctx context.Context, c *storage.Store, root string, r io.Reader) (storage.Project, error) {
	raw, e := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if e != nil || len(raw) > MaxBytes {
		return storage.Project{}, errors.New("交接包读取失败或超过 16 MiB")
	}
	b, e := Decode(raw)
	if e != nil {
		return storage.Project{}, e
	}
	return c.CreateProject(ctx, root, b.Project.Name, b.Project.SiteNote, func(s *storage.Store) error {
		for _, a := range b.Assets {
			h, e := a.Device.host()
			if e != nil {
				return e
			}
			v := inventory.Asset{Serial: a.Serial, Model: a.Model, Spot: a.Spot, NetworkKey: a.NetworkKey, Key: inventory.Key(h), Name: a.Name, Area: a.Area, Tags: a.Tags, Seen: a.Seen, Last: h, Trusted: a.Trusted}
			if a.Baseline != nil {
				d, e := a.Baseline.host()
				if e != nil {
					return e
				}
				v.Baseline = &d
			}
			if e = s.RestoreAsset(ctx, v); e != nil {
				return e
			}
		}
		for i := len(b.Scans) - 1; i >= 0; i-- {
			v := b.Scans[i]
			if v.ID == "" || len(v.Devices) > 4096 {
				return errors.New("快照无效")
			}
			rep := scanner.Report{NetworkKey: v.NetworkKey, ID: v.ID, Time: v.Time, Source: v.Source, Scope: v.Scope}
			for _, d := range v.Devices {
				h, e := d.host()
				if e != nil {
					return e
				}
				rep.Hosts = append(rep.Hosts, h)
			}
			if e := s.SaveScan(ctx, rep); e != nil {
				return e
			}
		}
		if b.Map.CAD != nil || b.Map.Photo != "" || len(b.Map.Pins) > 0 {
			if e := b.Map.Validate(); e != nil {
				return e
			}
			if e := s.PutDocument(ctx, "topology", "map", b.Map); e != nil {
				return e
			}
		}
		if e := validateGraph(b.Graph); e != nil {
			return e
		}
		b.Graph.Cursor = 0
		if e := s.PutDocument(ctx, "topology", "graph", b.Graph); e != nil {
			return e
		}
		if b.Health.Time != "" {
			if e := s.PutDocument(ctx, "health", "current", b.Health); e != nil {
				return e
			}
		}
		for _, t := range b.Targets {
			if e := s.SetTargetBookmark(ctx, t.Target, t.Note, true); e != nil {
				return e
			}
		}
		seenBooks := map[string]bool{}
		for _, book := range b.Books {
			if seenBooks[book.Name] {
				return errors.New("剧本重名")
			}
			seenBooks[book.Name] = true
			if e := playbook.Save(ctx, s, book); e != nil {
				return e
			}
		}
		for _, w := range b.Workspaces {
			v, e := w.Normalize()
			if e != nil {
				return e
			}
			if e = s.PutDocument(ctx, "workspace", v.Name, v); e != nil {
				return e
			}
		}
		for _, v := range b.Reservations {
			ip, e := netip.ParseAddr(v.IP)
			if e != nil || !ip.Is4() || len(v.Note) > 512 {
				return errors.New("地址预留无效")
			}
			if e = s.PutDocument(ctx, "ipam", ip.String(), v); e != nil {
				return e
			}
		}
		for _, h := range b.History {
			body, e := json.Marshal(map[string]any{"id": h.ID, "kind": h.Kind, "target": safeTarget(h.Target), "state": h.State, "startedAt": h.StartedAt, "finishedAt": h.FinishedAt, "stats": h.Stats, "truncated": true})
			if e != nil {
				return e
			}
			if e = s.SaveSession(storage.Record{ID: h.ID, Kind: h.Kind, Target: safeTarget(h.Target), State: h.State, StartedAt: h.StartedAt, FinishedAt: h.FinishedAt, Payload: string(body)}); e != nil {
				return fmt.Errorf("历史摘要: %w", e)
			}
		}
		return nil
	})
}

// Check complete parent chains once, including disconnected subtrees, before publishing an import.
func validateGraph(g topology.Graph) error {
	if len(g.Nodes) > 16384 {
		return errors.New("拓扑超出上限")
	}
	done := map[string]bool{}
	for id, n := range g.Nodes {
		if id == "" || n.ID != id {
			return errors.New("拓扑节点标识无效")
		}
		chain := map[string]bool{}
		for at := id; at != "" && !done[at]; at = g.Nodes[at].Parent {
			if _, ok := g.Nodes[at]; !ok {
				return errors.New("拓扑父节点不存在")
			}
			if chain[at] {
				return errors.New("拓扑节点形成循环")
			}
			chain[at] = true
		}
		for k := range chain {
			done[k] = true
		}
	}
	return nil
}
