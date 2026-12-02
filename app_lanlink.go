// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/l2radar"
	"netpulse/internal/lanlink"
	"netpulse/internal/playbook"
	"netpulse/internal/projectio"
)

type desktopLink struct {
	mu       sync.Mutex
	server   *http.Server
	receiver *lanlink.Receiver
	timer    *time.Timer
	cancel   context.CancelFunc
	closing  bool
}

func (s *desktopLink) closeLocked() {
	if s.server == nil {
		return
	}
	s.receiver.RevokeRecovery()
	s.timer.Stop()
	s.cancel()
	// Closing connections also interrupts partially uploaded request bodies.
	s.server.Close()
	s.server = nil
	s.receiver = nil
}

func (s *desktopLink) shutdown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closing = true
	s.closeLocked()
}

func (a *App) linkDir() string { return filepath.Join(a.dataDir, "lanlink") }

func linkPrefix(index int, prefix string) (netip.Prefix, error) {
	p, e := netip.ParsePrefix(prefix)
	if e != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Bits() > 30 {
		return p, errors.New("请选择本机私网 IPv4 地址（/16 至 /30）")
	}
	nic, e := net.InterfaceByIndex(index)
	if e != nil || nic.Flags&net.FlagUp == 0 {
		return p, errors.New("所选网卡已断开")
	}
	addrs, e := nic.Addrs()
	if e != nil {
		return p, e
	}
	for _, addr := range addrs {
		if owned, err := netip.ParsePrefix(addr.String()); err == nil && owned == p {
			return p, nil
		}
	}
	return p, errors.New("网卡地址已变化，请重新选择")
}

func (a *App) StartLANLink(index int, prefix string, allowProbe bool) error {
	s := &a.link
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || a.ctx == nil || a.dataDir == "" {
		return errors.New("现场尚未就绪")
	}
	if s.server != nil {
		return errors.New("已开启一组配对，请先结束直连")
	}
	p, e := linkPrefix(index, prefix)
	if e != nil {
		return e
	}
	ln, e := net.Listen("tcp4", net.JoinHostPort(p.Addr().String(), "0"))
	if e != nil {
		return e
	}
	var probe lanlink.ProbeFunc
	if allowProbe {
		probe = func(ctx context.Context, action string, seconds int) (l2radar.Report, error) {
			if _, e := linkPrefix(index, prefix); e != nil {
				return l2radar.Report{}, e
			}
			if action == "dhcp_rogue" {
				report, err := l2radar.ProbeUDP(ctx, index, seconds)
				if err != nil || report.State != "unavailable" {
					return report, err
				}
				// Windows commonly reserves UDP 68. When Npcap is available, use the
				// same bounded DISCOVER-only observation as the desktop L2 radar.
				alt, err := l2radar.Run(ctx, index, seconds, true)
				if err == nil && alt.State == "unavailable" {
					alt.Detail = report.Detail + "；" + alt.Detail
				}
				return alt, err
			}
			return l2radar.Run(ctx, index, seconds, false)
		}
	}
	rec, e := lanlink.New(ln.Addr().String(), a.linkDir(), p, probe)
	if e != nil {
		ln.Close()
		return e
	}
	ctx, cancel := context.WithCancel(a.ctx)
	server := &http.Server{Handler: rec, BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	s.server, s.receiver, s.cancel = server, rec, cancel
	s.timer = time.AfterFunc(lanlink.Window, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.server == server {
			s.closeLocked()
		}
	})
	go func() {
		_ = server.Serve(ln)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.server == server {
			s.closeLocked()
		}
	}()
	return nil
}

func (a *App) StopLANLink() {
	a.link.mu.Lock()
	defer a.link.mu.Unlock()
	a.link.closeLocked()
}

type LinkDocument struct {
	Kind string `json:"kind"`
	Size int64  `json:"size"`
	At   string `json:"at"`
}
type LinkView struct {
	Session  *lanlink.Status `json:"session,omitempty"`
	Received []LinkDocument  `json:"received"`
}

func (a *App) LANLinkStatus() (LinkView, error) {
	var v LinkView
	a.link.mu.Lock()
	if r := a.link.receiver; r != nil {
		state := r.Status()
		v.Session = &state
	}
	a.link.mu.Unlock()
	if a.dataDir == "" {
		return v, errors.New("现场尚未就绪")
	}
	for _, kind := range []string{"site", "playbook", "dxf"} {
		st, e := os.Stat(filepath.Join(a.linkDir(), lanlink.Name(kind)))
		if errors.Is(e, os.ErrNotExist) {
			continue
		}
		if e != nil {
			return v, e
		}
		v.Received = append(v.Received, LinkDocument{kind, st.Size(), st.ModTime().Format(time.RFC3339)})
	}
	return v, nil
}

func (a *App) PublishLANLink(kind, tree string) (string, error) {
	a.link.mu.Lock()
	r := a.link.receiver
	a.link.mu.Unlock()
	if r == nil {
		return "", errors.New("请先开启配对")
	}
	var data []byte
	var e error
	switch kind {
	case "site":
		if a.catalog == nil || a.store == nil {
			return "", errors.New("现场数据库不可用")
		}
		p, e := a.catalog.Project(a.ctx, a.siteID)
		if e != nil {
			return "", e
		}
		data, e = projectio.Export(a.ctx, a.store, p)
		if e != nil {
			return "", e
		}
	case "playbook":
		t, e := a.branchTree(tree)
		if e != nil {
			return "", e
		}
		data, e = json.Marshal(t)
		if e != nil {
			return "", e
		}
	case "dxf":
		path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择要发给手机的 DXF 底图", Filters: []runtime.FileFilter{{DisplayName: "文本 DXF", Pattern: "*.dxf"}}})
		if err != nil || path == "" {
			return "", err
		}
		data, e = lanlink.Read(path, kind)
	default:
		return "", errors.New("未知文档类型")
	}
	if e != nil {
		return "", e
	}
	if kind != "dxf" {
		if a.catalog == nil {
			return "", errors.New("无法校验现场凭据")
		}
		if e = projectio.CheckVault(a.ctx, a.catalog, data); e != nil {
			return "", e
		}
		if a.store != nil && a.store != a.catalog && kind == "playbook" {
			if e = projectio.CheckVault(a.ctx, a.store, data); e != nil {
				return "", e
			}
		}
	}
	a.link.mu.Lock()
	defer a.link.mu.Unlock()
	if a.link.receiver != r {
		return "", errors.New("配对会话已改变，请重新共享")
	}
	if e = r.Publish(kind, data); e != nil {
		return "", e
	}
	return lanlink.Name(kind), nil
}

// Received bytes stay in the per-site inbox even after a failed import or a stopped session.
func (a *App) AcceptLANLink(kind string) (string, error) {
	if a.dataDir == "" || a.catalog == nil || a.store == nil {
		return "", errors.New("现场数据库不可用")
	}
	data, e := lanlink.Received(a.linkDir(), kind)
	if e != nil {
		return "", e
	}
	switch kind {
	case "site":
		p, e := projectio.Import(a.ctx, a.catalog, userDataDir(), bytes.NewReader(data))
		return p.Name, e
	case "playbook":
		t, e := playbook.SaveTree(a.ctx, a.store, data)
		return t.Name, e
	case "dxf":
		path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存收到的 DXF 底图", DefaultFilename: lanlink.Name(kind), Filters: []runtime.FileFilter{{DisplayName: "DXF 底图", Pattern: "*.dxf"}}})
		if e != nil || path == "" {
			return "", e
		}
		return path, projectio.Write(path, data)
	}
	return "", errors.New("未知文档类型")
}

// ReadLANLinkFloor returns the original encoding for the same bounded DXF
// parser used by the desktop floor-map editor.
func (a *App) ReadLANLinkFloor() (string, error) {
	if a.dataDir == "" {
		return "", errors.New("现场尚未就绪")
	}
	raw, e := lanlink.Received(a.linkDir(), "dxf")
	if e != nil {
		return "", e
	}
	if len(raw) > 4<<20 {
		return "", errors.New("当前底图编辑器支持 4 MiB 以内的文本 DXF，可使用保存底图保留原文件")
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}
