package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/capture"
	"netpulse/internal/projectio"
	"netpulse/internal/switchcli"
	"netpulse/internal/vault"
	"os"
	"sync"
	"time"
)

type fieldConsole struct {
	poe        sync.Mutex
	mu         sync.Mutex
	session    *switchcli.Session
	last       *capture.Report
	recent     [2000]capture.Packet
	count      int
	started    time.Time
	tempPath   string
	generation uint64
	peer       string
}

func (a *App) PacketCapture(c capture.Config) (capture.Report, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "capture", fmt.Sprintf("网卡 %d", c.Interface))
	if e != nil {
		return capture.Report{}, e
	}
	defer end()
	f, err := os.CreateTemp("", "netpulse-capture-*.pcapng")
	if err != nil {
		return capture.Report{}, err
	}
	defer f.Close()
	if err = capture.Header(f); err != nil {
		f.Close()
		os.Remove(f.Name())
		return capture.Report{}, err
	}
	a.console.mu.Lock()
	old := a.console.tempPath
	a.console.tempPath = f.Name()
	a.console.last = nil
	a.console.recent = [2000]capture.Packet{}
	a.console.count = 0
	a.console.started = time.Now()
	a.console.mu.Unlock()
	if old != "" {
		os.Remove(old)
	}
	r, e := capture.Observe(ctx, c, func(p capture.Packet) error {
		if err := capture.WritePacket(f, p); err != nil {
			return err
		}
		a.console.mu.Lock()
		a.console.recent[a.console.count%len(a.console.recent)] = p
		a.console.count++
		a.console.mu.Unlock()
		return nil
	})
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e == nil {
		a.console.mu.Lock()
		a.console.last = &r
		a.rememberCapture(r)
		a.console.mu.Unlock()
	}
	return r, e
}

// LastCapture restores the retained report when the operator returns to the capture page.
func (a *App) LastCapture() *capture.Report {
	a.console.mu.Lock()
	defer a.console.mu.Unlock()
	if a.console.last != nil {
		return a.console.last
	}
	if a.console.started.IsZero() {
		return nil
	}
	n := min(a.console.count, len(a.console.recent))
	packets := make([]capture.Packet, 0, n)
	for i := a.console.count - n; i < a.console.count; i++ {
		packets = append(packets, a.console.recent[i%len(a.console.recent)])
	}
	return &capture.Report{Packets: packets, Reason: "最近采集摘要"}
}
func (a *App) SaveCapture() (string, error) {
	a.console.mu.Lock()
	r := a.console.last
	a.console.mu.Unlock()
	if r == nil {
		return "", errors.New("请先完成一次采集")
	}
	p, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存原始报文（包含真实地址与报文内容）", DefaultFilename: "NetPulse.pcapng", Filters: []runtime.FileFilter{{DisplayName: "PCAPNG", Pattern: "*.pcapng"}}})
	if e != nil || p == "" {
		return "", e
	}
	var b bytes.Buffer
	if e = capture.WriteNG(&b, *r); e != nil {
		return "", e
	}
	return p, projectio.Write(p, b.Bytes())
}
func (a *App) SwitchPorts() ([]string, error) { return switchcli.Ports() }

type SwitchLogin struct {
	Ready       bool   `json:"ready"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func (a *App) SwitchConnect(c switchcli.Config, password string) (SwitchLogin, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "switch-connect")
	if e != nil {
		return SwitchLogin{}, e
	}
	defer end()
	a.console.mu.Lock()
	gen := a.console.generation
	used := a.console.session != nil
	a.console.mu.Unlock()
	if used {
		return SwitchLogin{}, errors.New("请先断开当前会话")
	}
	s, e := switchcli.Connect(ctx, c, password, a.store)
	if e != nil {
		var key switchcli.KeyCheck
		if errors.As(e, &key) {
			return SwitchLogin{Fingerprint: key.Fingerprint}, nil
		}
		return SwitchLogin{}, e
	}
	a.console.mu.Lock()
	defer a.console.mu.Unlock()
	if gen != a.console.generation || ctx.Err() != nil {
		s.Close()
		return SwitchLogin{}, context.Canceled
	}
	a.console.peer = c.Address
	a.console.session = s
	return SwitchLogin{Ready: true}, nil
}
func (a *App) SwitchDisconnect() {
	a.StopFieldAudit("switch-connect")
	a.StopFieldAudit("switch-command")
	a.console.poe.Lock()
	defer a.console.poe.Unlock()
	a.console.mu.Lock()
	s := a.console.session
	a.console.peer = ""
	a.console.session = nil
	a.console.generation++
	a.console.mu.Unlock()
	if s != nil {
		s.Close()
	}
}
func (a *App) currentSwitch() (*switchcli.Session, error) {
	a.console.mu.Lock()
	defer a.console.mu.Unlock()
	if a.console.session == nil {
		return nil, errors.New("请先连接交换机")
	}
	return a.console.session, nil
}
func (a *App) SwitchRead(cursor int64) (switchcli.View, error) {
	s, e := a.currentSwitch()
	if e != nil {
		return switchcli.View{}, e
	}
	return s.View(cursor), nil
}
func (a *App) SwitchApproval(line string) (bool, error) { return switchcli.NeedsApproval(line) }
func (a *App) SwitchSend(line string, confirmed bool) error {
	s, e := a.currentSwitch()
	if e != nil {
		return e
	}
	err := s.Send(line, confirmed)
	if risk, _ := switchcli.NeedsApproval(line); risk && confirmed {
		return a.auditAction(a.ctx, "switch", err)
	}
	return err
}
func (a *App) SwitchInspect(vendor, task, port string, approved bool) ([]switchcli.Pair, error) {
	if task == "poe-cycle" {
		return nil, errors.New("请在终端核对端口，点击 PoE 断电重启")
	}
	lines, e := switchcli.Plan(vendor, task, port)
	if e != nil {
		return nil, e
	}
	if task == "tdr" && !approved {
		return nil, errors.New("测距可能暂时中断铜口，需要人工确认")
	}
	s, e := a.currentSwitch()
	if e != nil {
		return nil, e
	}
	ctx, end, e := a.fieldJobs.begin(a.ctx, "switch-command")
	if e != nil {
		return nil, e
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	peer := a.switchPeer(s)
	if task == "tdr" {
		pairs, err := s.Measure(ctx, vendor, port, approved)
		err = a.auditAction(ctx, "switch", err)
		if err == nil {
			err = a.rememberCable(ctx, CableEvidence{Source: "TDR 测距", Device: peer, Port: port, Pairs: pairs})
		}
		return pairs, err
	}
	out, e := s.Execute(ctx, lines, true)
	if e != nil {
		return nil, e
	}
	pairs := switchcli.ParseTDR(out)
	if task == "tdr-result" && len(pairs) > 0 {
		e = a.rememberCable(ctx, CableEvidence{Source: "TDR 读取", Device: peer, Port: port, Pairs: pairs})
	}
	return pairs, e
}
func (a *App) SwitchPairs(text string) []switchcli.Pair {
	if len(text) > 512<<10 {
		return nil
	}
	pairs := switchcli.ParseTDR(text)
	if len(pairs) > 0 && a.store != nil {
		_ = a.rememberCable(a.ctx, CableEvidence{Source: "终端回显解析", Device: "手动选取的回显", Pairs: pairs})
	}
	return pairs
}
func (a *App) SwitchBackup(vendor string) (string, error) {
	s, e := a.currentSwitch()
	if e != nil {
		return "", e
	}
	lines, e := switchcli.Plan(vendor, "backup", "")
	if e != nil {
		return "", e
	}
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存当前 Windows 用户加密的配置备份", DefaultFilename: "switch-config.dpapi"})
	if e != nil || path == "" {
		return "", e
	}
	ctx, end, e := a.fieldJobs.begin(a.ctx, "switch-command")
	if e != nil {
		return "", e
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, e := s.Execute(ctx, lines, false)
	if e != nil {
		return "", e
	}
	cipher, e := vault.Seal([]byte(out))
	if e != nil {
		return "", e
	}
	if e = projectio.Write(path, cipher); e != nil {
		return "", e
	}
	peer := snapshotPeer(a.switchPeer(s), out)
	if peer == "" {
		return path, errors.New("加密文件已保存。无法识别交换机，未登记为可对比快照")
	}
	return path, retainConfig(ctx, a.store, peer, vendor, cipher)
}
