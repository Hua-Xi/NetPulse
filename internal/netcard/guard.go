package netcard

import (
	"context"
	"errors"
	"fmt"
	"netpulse/internal/auditlog"
	"time"
)

const confirmationWindow = 15 * time.Second

// GuardStatus identifies the exact configuration that may be confirmed.
type GuardStatus struct {
	BackupID   string `json:"backupId"`
	Adapter    string `json:"adapter"`
	State      string `json:"state"`
	DeadlineMS int64  `json:"deadlineMs"`
	Detail     string `json:"detail"`
}

type cancelTimer interface{ Stop() bool }
type guardClock interface {
	Now() time.Time
	AfterFunc(time.Duration, func()) cancelTimer
}
type realGuardClock struct{}

func (realGuardClock) Now() time.Time                                  { return time.Now() }
func (realGuardClock) AfterFunc(d time.Duration, f func()) cancelTimer { return time.AfterFunc(d, f) }

type rollbackGuard struct {
	deadline time.Time
	clock    guardClock
	status   GuardStatus
	timer    cancelTimer
	backup   Backup
}

// Called with s.mu held immediately after the adapter operation succeeds.
func (s *Service) armGuard(b Backup) {
	g := &s.guard
	if g.clock == nil {
		g.clock = realGuardClock{}
	}
	g.backup = b
	window := confirmationWindow
	if b.GuardSeconds > 0 {
		window = time.Duration(b.GuardSeconds) * time.Second
	}
	g.deadline = g.clock.Now().Add(window)
	g.status = GuardStatus{BackupID: b.ID, Adapter: b.Adapter.Name, State: "pending", DeadlineMS: g.deadline.UnixMilli()}
	g.timer = g.clock.AfterFunc(window, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if g.status.BackupID == b.ID && g.status.State == "pending" {
			s.revertLocked()
		}
	})
}

func (s *Service) GuardStatus() GuardStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.guard.status
}

func (s *Service) ConfirmNetwork(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := &s.guard
	if g.status.State != "pending" || g.status.BackupID != id {
		return errors.New("此变更已结束或备份编号不匹配")
	}
	if !g.clock.Now().Before(g.deadline) {
		s.revertLocked()
		return errors.New("确认已超时，请查看自动还原结果")
	}
	g.timer.Stop()
	g.status.State = "confirmed"
	g.backup = Backup{}
	return nil
}

// On orderly shutdown finish restoring the captured adapter before releasing storage.
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.guard.status.State == "pending" {
		s.revertLocked()
	}
}

func (s *Service) revertLocked() {
	g := &s.guard
	g.timer.Stop()
	b := g.backup
	// App shutdown may already have cancelled its context. The repair needs its own deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := s.Exec.Apply(ctx, b.Adapter, restoration(b)); err != nil {
		g.status.State = "failed"
		g.status.Detail = fmt.Sprintf("自动还原失败，请使用备份 %s 手动还原：%v", b.ID, err)
	} else {
		g.status.State = "restored"
		g.status.Detail = "已还原修改前的网卡配置"
	}
	if s.Store != nil {
		auditCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		if err := auditlog.Record(auditCtx, s.Store, "nic-rollback", g.status.State == "restored"); err != nil {
			g.status.Detail += "；还原结果未能记入现场流水"
		}
	}
	g.backup = Backup{}
}
