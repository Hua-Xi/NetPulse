// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"errors"
	"sync"
	"time"
)

// taskManager owns one bounded operation. Observer requests only copy its latest
// snapshot. Terminal results survive page navigation until the next operation.
type taskManager struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	state  taskSnapshot
	closed bool
}
type taskSnapshot struct {
	Running  bool   `json:"running"`
	Key      string `json:"key"`
	Started  int64  `json:"started"`
	Revision uint64 `json:"revision"`
	Result   any    `json:"result,omitempty"`
	Error    string `json:"error,omitempty"`
}

func (m *taskManager) snapshot() taskSnapshot { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *taskManager) start(key string, timeout time.Duration, run func(context.Context, func(any)) (any, error)) (taskSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.cancel != nil {
		return taskSnapshot{}, errors.New("同类任务仍在运行或工作台正在退出")
	}
	var ctx context.Context
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), timeout)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	done := make(chan struct{})
	m.done = done
	m.cancel = cancel
	m.state = taskSnapshot{Running: true, Key: key, Started: time.Now().UnixMilli(), Revision: m.state.Revision + 1}
	go func() {
		defer close(done)
		defer cancel()
		result, err := run(ctx, func(v any) { m.mu.Lock(); m.state.Result = v; m.mu.Unlock() })
		m.mu.Lock()
		defer m.mu.Unlock()
		if result != nil {
			m.state.Result = result
		}
		if err != nil {
			switch {
			case errors.Is(err, context.Canceled):
				m.state.Error = "任务已停止"
			case errors.Is(err, context.DeadlineExceeded):
				m.state.Error = "任务达到时限，已保留本次记录"
			default:
				m.state.Error = err.Error()
			}
		}
		m.state.Running = false
		m.cancel = nil
	}()
	return m.state, nil
}
func (m *taskManager) stop(closeManager bool) {
	m.mu.Lock()
	if closeManager {
		m.closed = true
	}
	done := m.done
	if m.cancel != nil {
		m.cancel()
	}
	m.mu.Unlock()
	if done != nil {
		<-done
	}
}

// clear detaches retained field evidence when the operator changes sites.
func (m *taskManager) clear() {
	m.stop(false)
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.state.Running {
		m.state = taskSnapshot{Revision: m.state.Revision}
	}
}
