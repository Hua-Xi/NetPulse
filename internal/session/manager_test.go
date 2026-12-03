package session

import (
	"context"
	"net"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"netpulse/internal/ping"
	"netpulse/internal/storage"
)

func TestTaskSnapshotPersistenceAndStop(t *testing.T) {
	store, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var server sync.WaitGroup
	server.Add(1)
	go func() {
		defer server.Done()
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			c.Close()
		}
	}()
	m := New(context.Background(), store)
	defer m.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	id, err := m.StartPing(ping.Config{Target: "127.0.0.1", Protocol: "tcp", Port: port, Count: 3, IntervalMS: 50, TimeoutMS: 100})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err = m.Wait(ctx, id); err != nil {
		t.Fatal(err)
	}
	s, err := m.Get(id)
	if err != nil || s.Stats.Received != 3 || s.State != "completed" {
		t.Fatalf("%+v %v", s, err)
	}
	s.Samples[0].Target = "mutated"
	again, _ := m.Get(id)
	if again.Samples[0].Target == "mutated" {
		t.Fatal("snapshot aliases manager")
	}
	history, err := m.GetHistory(id)
	if err != nil || history.Stats.Sent != 3 {
		t.Fatal(history, err)
	}
	id, err = m.StartPing(ping.Config{Target: "127.0.0.1", Protocol: "tcp", Port: port, IntervalMS: 50, TimeoutMS: 100})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Stop(id); err != nil {
		t.Fatal(err)
	}
	if err = m.Wait(ctx, id); err != nil {
		t.Fatal(err)
	}
	s, _ = m.Get(id)
	if s.State != "cancelled" {
		t.Fatal(s.State)
	}
	listener.Close()
	server.Wait()
}
func TestManagerLifetimeAndLimit(t *testing.T) {
	m := New(context.Background(), nil)
	defer m.Close()
	wait := func(ctx context.Context, _ updateFn) error { <-ctx.Done(); return ctx.Err() }
	if _, err := m.start("ping", "a", nil, wait); err != nil {
		t.Fatal(err)
	}
	if _, err := m.start("ping", "b", nil, wait); err != nil {
		t.Fatal(err)
	}
	if _, err := m.start("ping", "c", nil, wait); err == nil {
		t.Fatal("active limit ignored")
	}
	m.Close()
	if _, err := m.start("ping", "d", nil, wait); err == nil {
		t.Fatal("closed manager accepted task")
	}
}

func TestPingActivityUsesSessionStartAndProbeCount(t *testing.T) {
	m := New(context.Background(), nil)
	defer m.Close()
	ready := make(chan struct{})
	id, err := m.start("ping", "192.0.2.15", nil, func(ctx context.Context, update updateFn) error {
		update(func(s *Session) { s.Stats.Sent = 7 })
		close(ready)
		<-ctx.Done()
		return ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	<-ready
	state, err := m.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	start, err := time.Parse(time.RFC3339Nano, state.StartedAt)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		rows := m.Activity()
		if len(rows) != 1 || rows[0].ID != id || rows[0].StartedAt != start.UnixMilli() || rows[0].Target != "192.0.2.15" || rows[0].Progress != "已探测 7 次" {
			t.Fatal(rows)
		}
	}
	m.Stop(id)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := m.Wait(ctx, id); err != nil {
		t.Fatal(err)
	}
	if rows := m.Activity(); len(rows) != 0 {
		t.Fatal(rows)
	}
}
