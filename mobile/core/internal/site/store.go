package site

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"netpulse.mobile/internal/network"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const Limit = 16 << 20
const Schema = "netpulse.site/1"

var secretText = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]{8,}|(?:bearer\s+|(?:api[_-]?key|password|passwd|token|community|secret)\s*[:=]\s*)[^\s,;"']+|[a-z][a-z0-9+.-]*://[^/\s"]+@|-----BEGIN [^-]*PRIVATE KEY-----)`)
var secretKey = regexp.MustCompile(`(?i)password|passwd|secret|token|credential|community|authorization|cookie|api.?key|private.?key|密钥|密码|口令`)

func stamp() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func Decode(r io.Reader) (Package, error) {
	var p Package
	b, e := io.ReadAll(io.LimitReader(r, Limit+1))
	if e != nil {
		return p, e
	}
	if len(b) > Limit {
		return p, errors.New("交接包超过 16 MiB")
	}
	// Typed schema drops all unlisted fields before the document enters storage.
	if e = checkShape(b); e != nil {
		return p, e
	}
	if e = json.Unmarshal(b, &p); e != nil {
		return p, errors.New("现场包 JSON 格式无效")
	}
	for k := range p.Health.Facts {
		if secretKey.MatchString(k) {
			delete(p.Health.Facts, k)
		}
	}
	if e = p.validate(); e != nil {
		return p, e
	}
	return p, nil
}
func validateDevice(d Device) error {
	if _, e := netip.ParseAddr(d.IP); e != nil {
		return errors.New("资产 IP 无效")
	}
	for _, p := range d.Ports {
		if p.Number < 1 || p.Number > 65535 || (p.Protocol != "tcp" && p.Protocol != "udp") {
			return errors.New("资产端口无效")
		}
	}
	return nil
}
func (r Reservation) Valid() bool {
	ip, e := netip.ParseAddr(r.IP)
	return e == nil && ip.Is4() && len(r.Note) <= 512
}
func (p Package) validate() error {
	if p.Schema != Schema {
		return errors.New("需要 netpulse.site/1 现场包")
	}
	if strings.TrimSpace(p.Project.Name) == "" || utf8.RuneCountInString(p.Project.Name) > 80 || utf8.RuneCountInString(p.Project.SiteNote) > 512 {
		return errors.New("现场名称须为 1–80 字，备注最多 512 字")
	}
	if len(p.Assets) > 65536 || len(p.Scans) > 4096 || len(p.History) > 100 {
		return errors.New("现场包超出容量")
	}
	for _, a := range p.Assets {
		if e := validateDevice(a.Device); e != nil {
			return e
		}
		if a.Baseline != nil {
			if e := validateDevice(*a.Baseline); e != nil {
				return e
			}
		}
	}
	for _, s := range p.Scans {
		if s.ID == "" || len(s.Devices) > 4096 {
			return errors.New("扫描快照无效")
		}
		for _, d := range s.Devices {
			if e := validateDevice(d); e != nil {
				return e
			}
		}
	}
	for _, r := range p.Reservations {
		if !r.Valid() {
			return errors.New("地址预留无效")
		}
	}
	return p.validateExtras()
}

// Store publishes an immutable serialization only after atomic replacement succeeds.
// A generation prevents outstanding scans from writing into a newly imported site.
type Store struct {
	mu         sync.RWMutex
	path       string
	scope      string
	raw        []byte
	generation uint64
	maps       mapIndex
}

func (s *Store) Directory() string { return filepath.Dir(s.path) }

func Open(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	var session [16]byte
	if _, e := rand.Read(session[:]); e != nil {
		return nil, e
	}
	s := &Store{path: filepath.Join(dir, "site.json"), maps: mapIndex{session: hex.EncodeToString(session[:])}}
	f, e := os.Open(s.path)
	var p Package
	if errors.Is(e, os.ErrNotExist) {
		now := stamp()
		p = Package{Schema: Schema, Project: Project{"default", "未命名现场", "", now, now}}
	} else if e != nil {
		return nil, e
	} else {
		p, s.scope, e = readCurrent(f)
		f.Close()
		if e != nil {
			return nil, e
		}
	}
	if e = s.persist(p); e != nil {
		return nil, e
	}
	return s, nil
}
func (s *Store) persist(p Package) error {
	return s.persistWithScope(p, s.scope, false)
}

func (s *Store) persistWithScope(p Package, scope string, replacing bool) error {
	if e := p.validate(); e != nil {
		return e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	if len(b) > Limit {
		return errors.New("现场包超过 16 MiB")
	}
	if secretText.Match(b) {
		return errors.New("现场记录含疑似凭据，请移除后重试")
	}
	if scope == "" {
		scope = captureScope(p.Project, b)
	}
	tmp, e := stageSite(s.Directory(), scope, b)
	if e != nil {
		return e
	}
	defer os.Remove(tmp)
	if replacing {
		e = s.installReplacement(tmp)
	} else {
		e = os.Rename(tmp, s.path)
	}
	if e != nil {
		return e
	}
	s.scope = scope
	s.raw = b
	s.indexMap(p)
	return nil
}
func (s *Store) Snapshot() (Package, uint64) {
	s.mu.RLock()
	b, g := s.raw, s.generation
	s.mu.RUnlock()
	var p Package
	_ = json.Unmarshal(b, &p)
	return p, g
}
func (s *Store) Export() json.RawMessage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.RawMessage(s.raw)
}
func (s *Store) Import(p Package) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.replaceLocked(p, "")
}
func (s *Store) Update(fn func(*Package) error) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var p Package
	if e := json.NewDecoder(bytes.NewReader(s.raw)).Decode(&p); e != nil {
		return Project{}, e
	}
	if e := fn(&p); e != nil {
		return Project{}, e
	}
	p.Project.UpdatedAt = stamp()
	return p.Project, s.persist(p)
}
func (s *Store) Reserve(r Reservation) error {
	if !r.Valid() {
		return errors.New("地址或备注无效（备注最多 512 字节）")
	}
	_, err := s.Update(func(p *Package) error {
		kept := p.Reservations[:0]
		for _, v := range p.Reservations {
			if v.IP != r.IP {
				kept = append(kept, v)
			}
		}
		p.Reservations = kept
		if r.Note != "" || r.Reserved {
			p.Reservations = append(p.Reservations, r)
		}
		return nil
	})
	return err
}
func (s *Store) Observe(gen uint64, devices []Device) error {
	return s.ObserveScan(gen, devices, nil)
}

func (s *Store) ObserveScan(gen uint64, devices []Device, scan *Scan) error {
	if len(devices) == 0 && scan == nil {
		return nil
	}
	_, err := s.Update(func(p *Package) error {
		if gen != s.generation {
			return errors.New("现场已切换，请重新扫描")
		}
		if scan != nil {
			p.Scans = append(p.Scans, *scan)
			SortScans(p.Scans)
			if len(p.Scans) > 50 {
				p.Scans = p.Scans[len(p.Scans)-50:]
			}
		}
		// Keep inventory, labels, and trust attached to the observed hardware
		// and network. An IP-only read must not update a hardware-bound asset.
		type assetKey struct{ network, ip, mac string }
		index := make(map[assetKey]int, len(p.Assets))
		for i, asset := range p.Assets {
			key := assetKey{asset.NetworkKey, asset.Device.IP, UnicastMAC(asset.Device.MAC)}
			index[key] = i
		}
		seen := stamp()
		networkKey := ""
		if scan != nil {
			networkKey = scan.NetworkKey
		}
		for _, d := range devices {
			key := assetKey{networkKey, d.IP, UnicastMAC(d.MAC)}
			if i, found := index[key]; found {
				a := &p.Assets[i]
				a.Seen = seen
				a.Device.State = d.State
				if d.Source != "" {
					a.Device.Source = d.Source
				}
				if d.Kind != "" {
					a.Device.Kind = d.Kind
				}
				if d.MAC != "" {
					a.Device.MAC = d.MAC
				}
				if d.Vendor != "" {
					a.Device.Vendor = d.Vendor
				}
				if d.Name != "" {
					a.Device.Name = d.Name
				}
			} else {
				index[key] = len(p.Assets)
				p.Assets = append(p.Assets, Asset{Device: d, Seen: seen, NetworkKey: networkKey})
			}
		}
		return nil
	})
	return err
}

type Cell struct {
	Reservation
	Occupied bool   `json:"occupied"`
	Role     string `json:"role,omitempty"`
}
type Matrix struct {
	Cells   []Cell `json:"cells"`
	Used    int    `json:"used"`
	Warning bool   `json:"warning"`
}

func (p Package) IPAM(cidr string, links ...network.Interface) (Matrix, error) {
	prefix, e := netip.ParsePrefix(cidr)
	if e != nil || !prefix.Addr().Is4() || prefix.Bits() != 24 {
		return Matrix{}, errors.New("请输入 IPv4 /24 网段")
	}
	taken := map[string]bool{}
	for _, v := range p.Assets {
		taken[v.Device.IP] = true
	}
	for _, scan := range p.Scans {
		for _, d := range scan.Devices {
			if d.State == "up" || d.State == "online" || d.State == "flapping" || d.MAC != "" {
				taken[d.IP] = true
			}
		}
	}
	notes := map[string]Reservation{}
	for _, v := range p.Reservations {
		notes[v.IP] = v
	}
	roles := map[string]string{}
	for _, link := range links {
		if link.Gateway != "" {
			roles[link.Gateway] = "gateway"
		}
	}
	for _, link := range links {
		roles[link.IP] = "local"
	}
	m := Matrix{Cells: make([]Cell, 0, 254)}
	ip := prefix.Masked().Addr().Next()
	for i := 0; i < 254; i++ {
		key := ip.String()
		r := notes[key]
		r.IP = key
		c := Cell{Reservation: r, Occupied: taken[key] || roles[key] != "", Role: roles[key]}
		m.Cells = append(m.Cells, c)
		if c.Occupied || c.Reserved {
			m.Used++
		}
		ip = ip.Next()
	}
	m.Warning = m.Used*100 >= 254*85
	return m, nil
}
