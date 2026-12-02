// SPDX-License-Identifier: GPL-3.0-only
package lanlink

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"netpulse/internal/l2radar"
	"netpulse/internal/projectio"
)

//go:embed handset.html handset.js
var handset embed.FS

const Window = 15 * time.Minute

type ProbeFunc func(context.Context, string, int) (l2radar.Report, error)

type Status struct {
	Recovery  []RecoveryItem `json:"recovery,omitempty"`
	Origin    string         `json:"origin"`
	PIN       string         `json:"pin"`
	Until     string         `json:"until"`
	Peer      string         `json:"peer"`
	Published []string       `json:"published"`
	Probe     bool           `json:"probe"`
}

type Receiver struct {
	recovery               map[string]recoveryMaterial
	host, code, token, dir string
	scope                  netip.Prefix
	until                  time.Time
	probe                  ProbeFunc
	slot                   chan struct{}
	mu                     sync.Mutex
	tries                  int
	peer                   netip.Addr
	out                    map[string][]byte
}

func New(host, dir string, scope netip.Prefix, probe ProbeFunc) (*Receiver, error) {
	if !scope.IsValid() {
		return nil, errors.New("需要本机网段")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return nil, err
	}
	var key [32]byte
	if _, err = rand.Read(key[:]); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return &Receiver{host: host, dir: dir, scope: scope, probe: probe, code: fmt.Sprintf("%06d", n.Int64()), token: hex.EncodeToString(key[:]), until: time.Now().Add(Window), out: make(map[string][]byte), slot: make(chan struct{}, 1)}, nil
}

func (h *Receiver) Status() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := Status{Origin: "http://" + h.host, PIN: h.code, Until: h.until.Format(time.RFC3339), Probe: h.probe != nil}
	s.Recovery = h.recoveryListLocked()
	if h.peer.IsValid() {
		s.Peer = h.peer.String()
	}
	for _, kind := range []string{"site", "playbook", "dxf"} {
		if len(h.out[kind]) > 0 {
			s.Published = append(s.Published, kind)
		}
	}
	return s
}

func (h *Receiver) Publish(kind string, data []byte) error {
	if err := Validate(kind, data); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.out[kind] = data
	return nil
}

func (h *Receiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !h.scope.Contains(addr.Addr()) || r.Host != h.host || r.URL.RawQuery != "" || r.URL.ForceQuery || time.Now().After(h.until) {
		http.Error(w, "联动地址或配对已失效", 403)
		return
	}
	path := r.URL.EscapedPath()
	origin := r.Header.Get("Origin")
	if path == "/handset/" || path == "/handset/app.js" {
		if r.Method != "GET" || origin != "" && origin != "http://"+h.host {
			http.Error(w, "请求无效", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		file, typ := "handset.html", "text/html; charset=utf-8"
		if path == "/handset/app.js" {
			file, typ = "handset.js", "application/javascript; charset=utf-8"
		}
		w.Header().Set("Content-Type", typ)
		data, _ := handset.ReadFile(file)
		w.Write(data)
		return
	}
	// Mobile's native API rejects every Origin. The QR web client has a separate,
	// same-origin URL space, sharing only the credential and single-peer rules.
	if strings.HasPrefix(path, "/handset/api/") {
		if origin != "http://"+h.host && (origin != "" || r.Method != http.MethodGet) {
			http.Error(w, "来源无效", 403)
			return
		}
		path = strings.TrimPrefix(path, "/handset/api/")
	} else if strings.HasPrefix(path, "/netpulse-link/") && origin == "" {
		path = strings.TrimPrefix(path, "/netpulse-link/")
	} else {
		http.Error(w, "联动入口无效", 403)
		return
	}
	h.mu.Lock()
	if path == "pair" && r.Method == "POST" {
		if h.tries >= 6 || (h.peer.IsValid() && h.peer != addr.Addr()) || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-NetPulse-PIN")), []byte(h.code)) != 1 {
			h.tries++
			h.mu.Unlock()
			http.Error(w, "配对失败", 403)
			return
		}
		h.peer = addr.Addr()
		h.mu.Unlock()
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, h.token)
		return
	}
	allowed := h.peer == addr.Addr() && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-NetPulse-Link")), []byte(h.token)) == 1
	h.mu.Unlock()
	if !allowed {
		http.Error(w, "请先配对", 401)
		return
	}
	if path == "capabilities" {
		if r.Method != "GET" {
			w.WriteHeader(405)
			return
		}
		caps := map[string]any{"recovery": true, "documents": []string{"site", "playbook", "dxf"}, "probe": h.probe != nil}
		if h.probe != nil {
			caps["actions"] = []string{"dhcp_rogue", "radar"}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(caps)
		return
	}
	select {
	case h.slot <- struct{}{}:
		defer func() { <-h.slot }()
	default:
		http.Error(w, "上一个联动操作仍在进行", 429)
		return
	}
	if path == "recovery" || strings.HasPrefix(path, "recovery/") {
		h.serveRecovery(w, r, path)
		return
	}
	if path == "probe" {
		h.serveProbe(w, r)
		return
	}
	if Name(path) == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case "GET":
		h.mu.Lock()
		data := h.out[path]
		h.mu.Unlock()
		if len(data) == 0 {
			http.Error(w, "电脑端尚未共享此文档", 404)
			return
		}
		if path == "playbook" {
			w.Header().Set("ETag", treeVersion(data))
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(data)
	case "PUT":
		data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, Limit))
		if e != nil || Validate(path, data) != nil {
			http.Error(w, "文档格式不正确或过大", 400)
			return
		}
		if e = projectio.Write(filepath.Join(h.dir, Name(path)), data); e != nil {
			http.Error(w, "无法保存文档", 500)
			return
		}
		// Like the 1.2.1 shared directory, GET returns the last validated PUT.
		h.mu.Lock()
		h.out[path] = data
		h.mu.Unlock()
		w.WriteHeader(204)
	default:
		w.WriteHeader(405)
	}
}

type ProbeRequest struct {
	Action  string `json:"action"`
	Seconds int    `json:"seconds,omitempty"`
	Node    string `json:"node,omitempty"`
}

func (h *Receiver) serveProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if h.probe == nil {
		http.Error(w, "本次配对未开启探针", 501)
		return
	}
	var q ProbeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF || (q.Action != "radar" && q.Action != "dhcp_rogue") || q.Seconds < 0 || q.Seconds > 10 {
		http.Error(w, "仅支持所选网卡上 1–10 秒的 DHCP 或雷达观测", 400)
		return
	}
	if q.Seconds == 0 {
		q.Seconds = 4
	}
	card, err := h.delegatedCard(q, r.Header.Get("If-Match"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusPreconditionFailed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(q.Seconds+2)*time.Second)
	defer cancel()
	report, err := h.probe(ctx, q.Action, q.Seconds)
	if err != nil {
		http.Error(w, "采集失败："+err.Error(), 503)
		return
	}
	observation := assess(q.Action, report)
	if card != nil {
		observation, err = card.Follow(observation.Status, observation.Evidence)
		if err != nil {
			http.Error(w, "排障树无法匹配本次观测结果", http.StatusUnprocessableEntity)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(ProbeResult{Action: q.Action, Report: report, Observation: observation})
}
