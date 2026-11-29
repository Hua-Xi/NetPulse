package netcard

import (
	"context"
	"errors"
	"testing"
	"time"
)

type testTimer struct {
	fn      func()
	stopped bool
}

func (t *testTimer) Stop() bool { was := !t.stopped; t.stopped = true; return was }

type testClock struct {
	at       time.Time
	timer    *testTimer
	duration time.Duration
}

func (c *testClock) Now() time.Time { return c.at }
func (c *testClock) AfterFunc(d time.Duration, f func()) cancelTimer {
	c.duration = d
	c.timer = &testTimer{fn: f}
	return c.timer
}
func (c *testClock) elapse(d time.Duration) {
	c.at = c.at.Add(d)
	c.duration -= d
	if c.duration <= 0 && !c.timer.stopped {
		c.timer.fn()
	}
}
func guardedChange(t *testing.T, s *Service) (Backup, *testClock) {
	t.Helper()
	c := &testClock{at: time.Unix(1670000000, 0)}
	s.guard.clock = c
	b, e := s.Change(context.Background(), Change{Index: 7, ID: "nic-1", Mode: "profile", RemoteGuard: true, Profile: Profile{DHCP: true}}, true)
	if e != nil || s.GuardStatus().BackupID != b.ID || s.GuardStatus().State != "pending" || c.duration != 15*time.Second {
		t.Fatal(b, e, s.GuardStatus())
	}
	return b, c
}
func TestGuardTimeoutRestoresExactBackup(t *testing.T) {
	s, m := setup(t)
	b, c := guardedChange(t, s)
	if _, e := s.Change(context.Background(), Change{}, true); e == nil {
		t.Fatal("overlapping mutation accepted")
	}
	c.elapse(14 * time.Second)
	if len(m.calls) != 1 {
		t.Fatal("early restore")
	}
	c.elapse(time.Second)
	if len(m.calls) != 2 || m.calls[1].Mode != "restoreIP" || m.calls[1].restore.Addresses[0] != b.Adapter.Addresses[0] || s.GuardStatus().State != "restored" {
		t.Fatal(m.calls, s.GuardStatus())
	}
	if e := s.ConfirmNetwork(b.ID); e == nil {
		t.Fatal("late confirmation")
	}
}
func TestGuardConfirmationAndStaleTimers(t *testing.T) {
	s, m := setup(t)
	b, c := guardedChange(t, s)
	if e := s.ConfirmNetwork("different"); e == nil {
		t.Fatal("wrong backup accepted")
	}
	c.elapse(14 * time.Second)
	if e := s.ConfirmNetwork(b.ID); e != nil {
		t.Fatal(e)
	}
	c.elapse(time.Minute)
	if len(m.calls) != 1 || s.GuardStatus().State != "confirmed" || !c.timer.stopped {
		t.Fatal(s.GuardStatus())
	}
	b2, _ := guardedChange(t, s)
	c.timer.fn()
	if len(m.calls) != 2 || s.GuardStatus().BackupID != b2.ID || s.GuardStatus().State != "pending" {
		t.Fatal("stale timer applied")
	}
	s.Close()
	if len(m.calls) != 3 || s.GuardStatus().State != "restored" {
		t.Fatal("shutdown discarded rollback")
	}
}
func TestGuardConfirmationAfterDeadlineAndRestoreFailure(t *testing.T) {
	s, m := setup(t)
	b, c := guardedChange(t, s)
	c.at = c.at.Add(16 * time.Second)
	m.onApply = func(Change) error { return errors.New("adapter removed") }
	if e := s.ConfirmNetwork(b.ID); e == nil || s.GuardStatus().State != "failed" || s.GuardStatus().Detail == "" {
		t.Fatal(s.GuardStatus())
	}
}

func TestGuardShutdownWaitsForInFlightApply(t *testing.T) {
	s, m := setup(t)
	s.guard.clock = &testClock{at: time.Unix(1670000000, 0)}
	entered, proceed := make(chan struct{}), make(chan struct{})
	m.onApply = func(c Change) error {
		if c.Mode == "profile" {
			close(entered)
			<-proceed
		}
		return nil
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Change(context.Background(), Change{Index: 7, ID: "nic-1", Mode: "profile", RemoteGuard: true, Profile: Profile{DHCP: true}}, true)
		done <- err
	}()
	<-entered
	closing := make(chan struct{})
	go func() { s.Close(); close(closing) }()
	close(proceed)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	<-closing
	if len(m.calls) != 2 || m.calls[1].Mode != "restoreIP" || s.GuardStatus().State != "restored" {
		t.Fatal("unconfirmed change survived shutdown", m.calls)
	}
	if _, err := s.Change(context.Background(), Change{}, true); err == nil {
		t.Fatal("new mutation after shutdown")
	}
}
