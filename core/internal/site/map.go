package site

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrMapConflict = errors.New("地图已修改或现场已切换，请重新读取后再保存")

type MapDevice struct {
	IP    string `json:"ip"`
	Label string `json:"label"`
	State string `json:"state"`
	Seen  string `json:"seen"`
}

type MapStatus struct {
	Revision string      `json:"revision"`
	Devices  []MapDevice `json:"devices"`
}

type MapView struct {
	MapStatus
	Map Map `json:"map"`
}

type MapUpdate struct {
	Revision string `json:"revision"`
	Map      *Map   `json:"map"`
}

func DecodeMapUpdate(r io.Reader) (MapUpdate, error) {
	var q MapUpdate
	b, e := io.ReadAll(io.LimitReader(r, Limit+1))
	if e != nil {
		return q, e
	}
	if len(b) > Limit {
		return q, errors.New("地图请求超过 16 MiB")
	}
	// Check array widths before decoding typed vectors on memory-limited phones.
	if e = checkShape(b); e != nil {
		return q, e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&q); e != nil || d.Decode(&struct{}{}) != io.EOF || q.Map == nil || q.Revision == "" {
		return q, errors.New("需要有效的地图和编辑版本")
	}
	return q, nil
}

type mapIndex struct {
	session  string
	sequence uint64
	digest   [sha256.Size]byte
	devices  []MapDevice
	pins     []Pin
	live     map[string]MapDevice
	probing  string
}

func (s *Store) indexMap(p Package) {
	// Cache only the digest and small observations. Status polling never
	// decodes the photo or duplicates a large DXF drawing in memory.
	v := displayMap(p.Map)
	b, _ := json.Marshal(v) // persist has already marshalled and validated p.
	hash := sha256.Sum256(b)
	if hash != s.maps.digest {
		s.maps.digest = hash
		s.maps.sequence++
		s.maps.live = nil
		s.maps.pins = append([]Pin(nil), p.Map.Pins...)
	}
	s.maps.devices = observations(p)
}

func displayMap(m Map) Map {
	if m.Pins == nil {
		m.Pins = []Pin{}
	}
	if m.CAD != nil && m.CAD.Hidden == nil {
		d := *m.CAD
		d.Hidden = []string{}
		m.CAD = &d
	}
	return m
}

func normalizeState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "up", "online", "ok", "reachable", "connected", "在线":
		return "online"
	case "down", "offline", "unreachable", "disconnected", "离线":
		return "offline"
	}
	return "unknown"
}

func observedAt(raw string) time.Time {
	if t, e := time.Parse(time.RFC3339Nano, raw); e == nil {
		return t
	}
	// The desktop exporter also uses a local timestamp without an offset.
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", raw, time.Local)
	return t
}

func observations(p Package) []MapDevice {
	type row struct {
		device MapDevice
		at     time.Time
	}
	rows := map[string]row{}
	record := func(ip, label, state, seen string) {
		addr, e := netip.ParseAddr(ip)
		if e != nil {
			return
		}
		ip = addr.String()
		v, exists := rows[ip]
		if label != "" {
			v.device.Label = label
		}
		at := observedAt(seen)
		if !exists || !at.Before(v.at) {
			v.device.IP = ip
			v.device.Seen = seen
			v.at = at
			v.device.State = normalizeState(state)
		}
		rows[ip] = v
	}
	for _, scan := range p.Scans {
		for _, d := range scan.Devices {
			record(d.IP, d.Name, d.State, scan.Time)
		}
	}
	for _, a := range p.Assets {
		label := a.Name
		if label == "" {
			label = a.Device.Name
		}
		record(a.Device.IP, label, a.Device.State, a.Seen)
	}
	for _, r := range p.Health.Latency {
		record(r.IP, "", r.Status, p.Health.Time)
	}
	// Each saved pin remains selectable and has a defined state before discovery.
	for _, pin := range p.Map.Pins {
		if _, ok := rows[pin.IP]; !ok {
			record(pin.IP, pin.Label, "", "")
		}
	}
	out := make([]MapDevice, 0, len(rows))
	for _, v := range rows {
		out = append(out, v.device)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
	return out
}

func (s *Store) mapRevision() string {
	return fmt.Sprintf("%s-%x-%x", s.maps.session, s.generation, s.maps.sequence)
}
func (s *Store) mapStatusLocked() MapStatus {
	devices := append([]MapDevice{}, s.maps.devices...)
	for i := range devices {
		d := &devices[i]
		if v, ok := s.maps.live[d.IP]; ok && !observedAt(d.Seen).After(observedAt(v.Seen)) {
			d.State = v.State
			d.Seen = v.Seen
		}
	}
	return MapStatus{Revision: s.mapRevision(), Devices: devices}
}
func (s *Store) MapStatus() MapStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.mapStatusLocked()
}

func (s *Store) ReadMap() (MapView, error) {
	s.mu.RLock()
	status, raw := s.mapStatusLocked(), s.raw
	s.mu.RUnlock()
	// raw is immutable after publication. Decode only the requested field.
	var part struct {
		Map Map `json:"map"`
	}
	if e := json.Unmarshal(raw, &part); e != nil {
		return MapView{}, e
	}
	return MapView{MapStatus: status, Map: displayMap(part.Map)}, nil
}
func (s *Store) SaveMap(q MapUpdate) (MapView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.Map == nil {
		return MapView{}, errors.New("缺少地图")
	}
	if q.Revision != s.mapRevision() {
		return MapView{}, ErrMapConflict
	}
	var p Package
	if e := json.Unmarshal(s.raw, &p); e != nil {
		return MapView{}, e
	}
	p.Map = *q.Map
	p.Project.UpdatedAt = stamp()
	if e := s.persist(p); e != nil {
		return MapView{}, e
	}
	return MapView{MapStatus: s.mapStatusLocked(), Map: displayMap(p.Map)}, nil
}

// ProbePins tests only saved pins in the current map. The callback is shared
// with the ordinary diagnostic probe. Results are transient and never exported.
func (s *Store) ProbePins(ctx context.Context, revision string, probe func(context.Context, string) (string, error)) (MapStatus, error) {
	s.mu.Lock()
	if revision != s.mapRevision() {
		s.mu.Unlock()
		return MapStatus{}, ErrMapConflict
	}
	if s.maps.probing == revision {
		s.mu.Unlock()
		return MapStatus{}, errors.New("正在检测当前地图的标点，请稍候")
	}
	pins := append([]Pin(nil), s.maps.pins...)
	if len(pins) == 0 {
		s.mu.Unlock()
		return MapStatus{}, errors.New("请先保存设备标点")
	}
	s.maps.probing = revision
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.maps.probing == revision {
			s.maps.probing = ""
		}
		s.mu.Unlock()
	}()
	run, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	results := make([]MapDevice, len(pins))
	jobs := make(chan int, len(pins))
	for i, pin := range pins {
		results[i] = MapDevice{IP: pin.IP, State: "unknown", Seen: stamp()}
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for i := 0; i < min(6, len(pins)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if run.Err() != nil {
					return
				}
				state, e := probe(run, pins[i].IP)
				if e == nil && run.Err() == nil {
					results[i].State = normalizeState(state)
				}
				results[i].Seen = stamp()
			}
		}()
	}
	wg.Wait()
	if e := ctx.Err(); e != nil {
		return MapStatus{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if revision != s.mapRevision() {
		return MapStatus{}, ErrMapConflict
	}
	s.maps.live = make(map[string]MapDevice, len(results))
	for _, v := range results {
		s.maps.live[v.IP] = v
	}
	return s.mapStatusLocked(), nil
}
