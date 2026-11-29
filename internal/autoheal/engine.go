package autoheal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"netpulse/internal/envcheck"
	"netpulse/internal/netcard"
	"sync"
	"time"
)

type Engine struct {
	nic    *netcard.Service
	mu     sync.Mutex
	read   func(context.Context, int) (Evidence, error)
	repair func(context.Context, int, string, string, bool) (netcard.Backup, error)
	proxy  func(string, bool, uint32) error
	flags  func() (uint32, error)
}

func New(n *netcard.Service) *Engine {
	return &Engine{nic: n, read: func(ctx context.Context, index int) (Evidence, error) { return collect(ctx, n, index) }, repair: n.Heal, proxy: setManualProxy, flags: func() (uint32, error) { return proxyOptions(nil, 0) }}
}
func (e *Engine) Check(ctx context.Context, index int) (Report, error) {
	v, err := e.read(ctx, index)
	if err != nil {
		return Report{}, err
	}
	return Diagnose(v), nil
}

type Outcome struct {
	Before   Report              `json:"before"`
	After    Report              `json:"after"`
	BackupID string              `json:"backupId"`
	Summary  string              `json:"summary"`
	Guard    netcard.GuardStatus `json:"guard"`
}
type proxyBackup struct {
	ID, Address string
	Flags       uint32
}

func setManualProxy(address string, on bool, backup uint32) error {
	current, err := envcheck.ReadProxy()
	if err != nil || current.Address != address || current.Manual == on || !loopbackProxy(address) || backup&2 == 0 {
		return errors.New("代理设置已变化，请重新检查")
	}
	disabled := backup &^ uint32(2)
	if disabled == 0 {
		disabled = 1
	}
	old, next := backup, disabled
	if on {
		old, next = disabled, backup
	}
	_, err = proxyOptions(&old, next)
	return err
}

func (e *Engine) Apply(ctx context.Context, index int, id string, confirmed bool) (Outcome, error) {
	var out Outcome
	if !confirmed {
		return out, errors.New("请先核对建议并点击允许修复")
	}
	if !e.mu.TryLock() {
		return out, errors.New("上一项修复仍在执行")
	}
	defer e.mu.Unlock()
	if e.nic.GuardStatus().State == "pending" {
		return out, errors.New("请先确认上次修改或等待自动还原")
	}
	var err error
	out.Before, err = e.Check(ctx, index)
	if err != nil {
		return out, err
	}
	var p Plan
	for _, v := range out.Before.Plans {
		if v.ID == id {
			p = v
			break
		}
	}
	if p.ID == "" {
		return out, errors.New("当前网络与建议不再匹配，请重新体检")
	}
	v := out.Before.Evidence
	if p.NeedsAdmin && !v.Admin {
		return out, errors.New("请先以管理员身份重新启动 NetPulse")
	}
	if p.mode == "proxy" {
		if e.nic.Store == nil {
			return out, errors.New("现场数据库未打开，无法备份代理")
		}
		var nonce [16]byte
		if _, err = rand.Read(nonce[:]); err != nil {
			return out, err
		}
		flags, err := e.flags()
		if err != nil {
			return out, err
		}
		backup := proxyBackup{hex.EncodeToString(nonce[:]), v.Proxy, flags}
		if err = e.nic.Store.PutDocument(ctx, "heal-proxy", "last", backup); err != nil {
			return out, err
		}
		if err = e.proxy(v.Proxy, false, backup.Flags); err != nil {
			return out, err
		}
		out.BackupID = backup.ID
	} else {
		b, err := e.repair(ctx, v.Index, v.AdapterID, p.mode, true)
		if err != nil {
			return out, err
		}
		out.BackupID = b.ID
	}
	check, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out.After, err = e.Check(check, v.Index)
	out.Guard = e.nic.GuardStatus()
	if err != nil {
		out.Summary = "已执行，复测未完成，请检查网络后再确认。"
		return out, nil
	}
	out.Summary = verifyText(out.Before.Evidence, out.After.Evidence)
	return out, nil
}
func (e *Engine) UndoProxy(ctx context.Context, id string, confirmed bool) error {
	if !confirmed {
		return errors.New("请先确认恢复原系统代理")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.nic.Store == nil {
		return errors.New("无法读取代理备份")
	}
	var old proxyBackup
	if err := e.nic.Store.Document(ctx, "heal-proxy", "last", &old); err != nil {
		return err
	}
	if old.ID != id || id == "" || !loopbackProxy(old.Address) {
		return errors.New("代理备份已过期")
	}
	if err := e.proxy(old.Address, true, old.Flags); err != nil {
		return err
	}
	return e.nic.Store.DeleteDocument(ctx, "heal-proxy", "last")
}
