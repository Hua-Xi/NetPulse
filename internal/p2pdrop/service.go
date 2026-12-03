// SPDX-License-Identifier: GPL-3.0-only
// Package p2pdrop transfers operator-approved files and text between LAN peers.
package p2pdrop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const protocol = "npdrop-v1"
const maxSize = 1 << 30
const maxText = 64 << 10
const rootPath = "/api/p2p/"

type Peer struct {
	Proto   string `json:"proto"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	OS      string `json:"os"`
	Version string `json:"version"`
	Port    int    `json:"port"`
	PIN     string `json:"pinHint"`
	Address string `json:"address,omitempty"`
}
type Item struct {
	ID          string `json:"id"`
	Direction   string `json:"direction"`
	Peer        string `json:"peer"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Size        int64  `json:"size"`
	Bytes       int64  `json:"bytes"`
	Rate        int64  `json:"rate"`
	Status      string `json:"status"`
	Text        string `json:"text,omitempty"`
	Detail      string `json:"detail,omitempty"`
	PartialFile string `json:"partialFile,omitempty"`
}
type View struct {
	Recent    []RecentPeer  `json:"recent,omitempty"`
	Queue     QueueProgress `json:"queue"`
	StartedAt int64         `json:"startedAt,omitempty"`
	Active    bool          `json:"active"`
	Addresses []string      `json:"addresses"`
	Self      Peer          `json:"self"`
	Peers     []Peer        `json:"peers"`
	Items     []Item        `json:"items"`
	AutoUntil int64         `json:"autoUntil"`
	Discovery string        `json:"discovery,omitempty"`
}
type transfer struct {
	Item
	ctx                              context.Context
	cancel                           context.CancelFunc
	decision                         chan bool
	ticket, ip, digest, sender, path string
	senderPeer                       RecentPeer
	at, started                      time.Time
}
type seen struct {
	Peer
	last time.Time
}
type Service struct {
	recent    []RecentPeer
	queue     QueueProgress
	startedAt int64
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	server    *http.Server
	self      Peer
	peers     map[string]seen
	transfers map[string]*transfer
	addresses []string
	discovery string
	autoUntil time.Time
	trusted   map[string]time.Time
	identity  string
	dir       string
}

func token() string {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}
func validID(id string) bool { v, e := hex.DecodeString(id); return len(v) == 16 && e == nil }
func localIP(ip netip.Addr) bool {
	return ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLoopback())
}
func validName(n string) bool {
	if n == "" || len(n) > 180 || !utf8.ValidString(n) || strings.TrimRight(n, ". ") != n || strings.ContainsAny(n, "/\\:<>|\"*?") || strings.IndexFunc(n, unicode.IsControl) >= 0 {
		return false
	}
	prefix := strings.ToUpper(strings.Split(n, ".")[0])
	switch prefix {
	case "CON", "NUL", "PRN", "AUX", "CLOCK$":
		return false
	}
	return !(len(prefix) == 4 && (strings.HasPrefix(prefix, "COM") || strings.HasPrefix(prefix, "LPT")) && prefix[3] >= '0' && prefix[3] <= '9')
}
func (s *Service) Start(dir, name, platform, version string, native ...Interface) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server != nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	ln, err := net.Listen("tcp4", ":37921")
	if err != nil {
		ln, err = net.Listen("tcp4", ":0")
	}
	if err != nil {
		return err
	}
	s.dir = dir
	s.recent = readRecent(dir)
	s.queue = QueueProgress{}
	if s.transfers == nil {
		s.transfers = make(map[string]*transfer)
		// Received items and SAF staging are session cache. When the process restarts
		// there are no resumable transfers; remove only our generated ID directories.
		for _, bucket := range []string{"inbox", "outbox"} {
			parent := filepath.Join(dir, bucket)
			entries, _ := os.ReadDir(parent)
			for _, entry := range entries {
				if entry.IsDir() && validID(entry.Name()) {
					_ = os.RemoveAll(filepath.Join(parent, entry.Name()))
				}
			}
		}
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.peers = make(map[string]seen)
	s.trusted = make(map[string]time.Time)
	s.autoUntil = time.Time{}
	if name == "" {
		name, _ = os.Hostname()
	}
	if name == "" {
		name = platform
	}
	id := token()
	s.identity = token()
	s.self = Peer{Proto: protocol, ID: id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:], Name: name, OS: platform, Version: version, Port: ln.Addr().(*net.TCPAddr).Port}
	var pin [2]byte
	rand.Read(pin[:])
	s.self.PIN = fmt.Sprintf("%04d", (int(pin[0])*256+int(pin[1]))%10000)
	ctx := s.ctx
	server := &http.Server{Handler: http.HandlerFunc(s.handle), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192, BaseContext: func(net.Listener) context.Context { return ctx }}
	s.server = server
	s.startedAt = time.Now().UnixMilli()
	links := adapters(native)
	s.addresses = s.localAddresses(links)
	s.discovery = ""
	go server.Serve(ln)
	go s.discover(ctx, s.self, links)
	return nil
}
func (s *Service) Stop() {
	s.mu.Lock()
	server := s.server
	if server != nil {
		s.cancel()
		s.server = nil
		for _, t := range s.transfers {
			if active(t.Status) {
				t.cancel()
				t.Status = "cancelled"
			}
		}
	}
	s.mu.Unlock()
	if server != nil {
		server.Close()
	}
}
func active(status string) bool {
	return status == "pending" || status == "approved" || status == "transferring" || status == "preparing"
}
func (s *Service) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Recent: slices.Clone(s.recent), Queue: s.queue, StartedAt: s.startedAt, Active: s.server != nil, Self: s.self, Addresses: append([]string{}, s.addresses...), Discovery: s.discovery}
	v.Queue.Problems = slices.Clone(v.Queue.Problems)
	if s.autoUntil.After(time.Now()) {
		v.AutoUntil = s.autoUntil.Unix()
	}
	for _, p := range s.peers {
		if time.Since(p.last) < 10*time.Second {
			v.Peers = append(v.Peers, p.Peer)
		}
	}
	sort.Slice(v.Peers, func(i, j int) bool { return v.Peers[i].Address < v.Peers[j].Address })
	ts := make([]*transfer, 0, len(s.transfers))
	for _, t := range s.transfers {
		ts = append(ts, t)
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].at.After(ts[j].at) })
	for _, t := range ts {
		v.Items = append(v.Items, t.Item)
	}
	return v
}
func (s *Service) Auto(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trusted = make(map[string]time.Time)
	s.autoUntil = time.Time{}
	if enabled {
		s.autoUntil = time.Now().Add(10 * time.Minute)
	}
}
func (s *Service) Decide(id string, accept bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.transfers[id]
	if t == nil || t.Direction != "in" || t.Status != "pending" {
		return errors.New("申请已结束")
	}
	if accept {
		t.Status = "approved"
		if s.autoUntil.After(time.Now()) {
			s.trusted[t.ip+"/"+t.sender] = s.autoUntil
		}
	} else {
		t.Status = "rejected"
	}
	t.decision <- accept
	return nil
}
func (s *Service) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.transfers[id]; t != nil && active(t.Status) {
		t.Status = "cancelled"
		t.cancel()
	}
}
func (s *Service) Received(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.transfers[id]
	if t == nil || t.Status != "done" || t.Direction != "in" || t.Kind != "file" {
		return "", errors.New("文件尚未通过校验")
	}
	return t.path, nil
}
func (s *Service) newLocked(item Item) (*transfer, error) {
	if s.server == nil {
		return nil, errors.New("请先开启局域网快传")
	}
	count := 0
	var oldest *transfer
	for _, t := range s.transfers {
		if active(t.Status) {
			count++
		} else if oldest == nil || t.at.Before(oldest.at) {
			oldest = t
		}
	}
	if count >= 6 {
		return nil, errors.New("等待中的传输过多，请稍后再试")
	}
	if len(s.transfers) >= 32 && oldest != nil {
		if oldest.path != "" && oldest.Direction == "in" {
			os.Remove(oldest.path)
			os.Remove(filepath.Dir(oldest.path))
		}
		delete(s.transfers, oldest.ID)
	}
	ctx, cancel := context.WithCancel(s.ctx)
	item.ID = token()
	t := &transfer{Item: item, ctx: ctx, cancel: cancel, at: time.Now(), decision: make(chan bool, 1)}
	s.transfers[item.ID] = t
	return t, nil
}
func (s *Service) finish(t *transfer, e error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !active(t.Status) {
		return
	}
	if e != nil {
		t.Status = "failed"
		t.Detail = transferError(e)
	} else {
		t.Status = "done"
	}
	t.cancel()
}

type meter struct {
	s *Service
	t *transfer
}

func (m meter) Write(p []byte) (int, error) {
	if e := m.t.ctx.Err(); e != nil {
		return 0, e
	}
	m.s.mu.Lock()
	m.t.Bytes += int64(len(p))
	d := time.Since(m.t.started)
	if d > 0 {
		m.t.Rate = int64(float64(m.t.Bytes) / d.Seconds())
	}
	m.s.mu.Unlock()
	return len(p), nil
}

// Notice contains only the metadata that another page needs for incoming offers.
type Notice struct {
	ID     string `json:"id"`
	Peer   string `json:"peer"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Size   int64  `json:"size"`
}

func (s *Service) Notices() []Notice {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return nil
	}
	var rows []*transfer
	for _, t := range s.transfers {
		if t.Direction == "in" && (t.Status == "pending" || t.Status == "done" && t.Kind == "text") {
			rows = append(rows, t)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].at.After(rows[j].at) })
	notices := make([]Notice, 0, len(rows))
	for _, t := range rows {
		notices = append(notices, Notice{ID: t.ID, Peer: t.Peer, Kind: t.Kind, Status: t.Status, Size: t.Size})
	}
	return notices
}
