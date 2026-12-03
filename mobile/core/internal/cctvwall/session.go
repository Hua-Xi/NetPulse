package cctvwall

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/cctvguard"
	"strings"
	"sync"
	"time"
)

type State struct {
	StartedAt int64   `json:"startedAt,omitempty"`
	Target    string  `json:"target,omitempty"`
	Active    bool    `json:"active"`
	ID        string  `json:"id,omitempty"`
	RTSP      string  `json:"rtsp,omitempty"`
	Mode      string  `json:"mode,omitempty"`
	Fallback  bool    `json:"fallback,omitempty"`
	Codec     string  `json:"codec,omitempty"`
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	FPS       float64 `json:"fps"`
	Mbps      float64 `json:"mbps"`
	Error     string  `json:"error,omitempty"`
	Retryable bool    `json:"retryable,omitempty"`
}
type stream struct {
	cancel context.CancelFunc
	done   chan struct{}
	device cctv.Device
	main   bool
}
type Manager struct {
	ops, mu sync.Mutex
	session *stream
	state   State
	viewer  chan packet
	touched time.Time
	idle    time.Duration
}

func (m *Manager) Status() State { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *Manager) Touch(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id == m.state.ID {
		m.touched = time.Now()
	}
}
func (m *Manager) stop() {
	m.mu.Lock()
	s := m.session
	m.mu.Unlock()
	if s != nil {
		s.cancel()
		<-s.done
	}
}
func (m *Manager) Stop() { m.ops.Lock(); defer m.ops.Unlock(); m.stop() }
func (m *Manager) Start(d cctv.Device, main, h264 bool) (State, error) {
	if e := d.ValidateLive(); e != nil {
		return State{}, e
	}
	m.ops.Lock()
	defer m.ops.Unlock()
	return m.start(d, main, h264)
}
func (m *Manager) Compatible(id string) (State, error) {
	m.ops.Lock()
	defer m.ops.Unlock()
	m.mu.Lock()
	s := m.session
	ok := s != nil && m.state.ID == id
	m.mu.Unlock()
	if !ok {
		return State{}, errors.New("预览已切换")
	}
	state, err := m.start(s.device, s.main, false)
	if err == nil {
		m.mu.Lock()
		m.state.Fallback = true
		state = m.state
		m.mu.Unlock()
	}
	return state, err
}
func (m *Manager) start(d cctv.Device, main, h264 bool) (State, error) {
	var nonce [20]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return State{}, e
	}
	m.stop()
	ctx, cancel := context.WithCancel(context.Background())
	s := &stream{cancel: cancel, done: make(chan struct{}), device: d, main: main}
	m.mu.Lock()
	m.session = s
	u, _ := url.Parse(d.URL) // ValidateLive has checked this address.
	m.state = State{StartedAt: time.Now().UnixMilli(), Target: u.Hostname(), Active: true, ID: hex.EncodeToString(nonce[:])}
	m.touched = time.Now()
	m.mu.Unlock()
	go m.run(ctx, s, d, main, h264)
	return m.Status(), nil
}

const fallbackAdvice = "建议将子码流改为 H.264/MJPEG 或用电脑/现代手机查看"

func (m *Manager) run(ctx context.Context, s *stream, d cctv.Device, main, h264 bool) {
	defer close(s.done)
	defer s.cancel()
	idle := m.idle
	if idle <= 0 {
		idle = 15 * time.Minute
	}
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		t := time.NewTimer(idle)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.mu.Lock()
				remain := idle - time.Since(m.touched)
				if remain <= 0 {
					m.state.Error = "预览长时间无操作，已自动暂停"
				}
				m.mu.Unlock()
				if remain <= 0 {
					s.cancel()
					return
				}
				t.Reset(remain)
			}
		}
	}()
	defer func() {
		s.cancel()
		<-watchDone
		m.mu.Lock()
		m.state.Active = false
		m.session = nil
		if m.viewer != nil {
			close(m.viewer)
			m.viewer = nil
		}
		m.mu.Unlock()
	}()
	started := time.Now()
	var frames, bytes int
	emit := func(p packet) {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.state.Mode, m.state.Codec = p.mode, p.codec
		m.state.Width, m.state.Height = p.w, p.h
		frames++
		bytes += len(p.data)
		if dt := time.Since(started).Seconds(); dt >= 1 {
			m.state.FPS = float64(frames) / dt
			m.state.Mbps = float64(bytes) * 8e-6 / dt
			frames = 0
			bytes = 0
			started = time.Now()
		}
		if m.viewer != nil {
			select {
			case m.viewer <- p:
			default:
				close(m.viewer)
				m.viewer = nil
			}
		}
	}
	raw, e := d.LiveURI(ctx, main)
	if e == nil {
		m.mu.Lock()
		m.state.RTSP = raw
		m.mu.Unlock()
		e = pull(ctx, d, raw, h264, emit)
	}
	if ctx.Err() != nil {
		return
	}
	if errors.Is(e, errDenied) {
		m.mu.Lock()
		m.state.Error = errDenied.Error()
		m.mu.Unlock()
		return
	}
	if errors.Is(e, errFormat) {
		m.mu.Lock()
		m.state.Fallback = true
		m.mu.Unlock()
	}
	// Some cameras expose MJPEG over HTTP even when the RTSP substream is HEVC.
	d.LiveMJPEG(ctx, main, func(b []byte) error {
		p, err := jpegPacket(b)
		if err == nil {
			emit(p)
		}
		return err
	})
	for ctx.Err() == nil {
		start := time.Now()
		b, err := d.LiveSnapshot(ctx, main)
		if err != nil {
			if ctx.Err() == nil {
				m.mu.Lock()
				m.state.Error = err.Error() + "。" + fallbackAdvice
				m.state.Retryable = !cctvguard.Blocked(m.state.Target) && err.Error() != "设备返回 HTTP 403"
				m.mu.Unlock()
			}
			return
		}
		p, err := jpegPacket(b)
		if err != nil {
			m.mu.Lock()
			m.state.Error = fallbackAdvice
			m.mu.Unlock()
			return
		}
		emit(p)
		wait := max(200*time.Millisecond, time.Since(start)*2) - time.Since(start)
		t := time.NewTimer(max(time.Millisecond, wait))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}
func (m *Manager) Capture(ctx context.Context, id string) ([]byte, error) {
	m.mu.Lock()
	s := m.session
	ok := s != nil && m.state.ID == id
	m.mu.Unlock()
	if !ok {
		return nil, errors.New("预览已结束")
	}
	m.Touch(id)
	return s.device.LiveSnapshot(ctx, true)
}

// The unguessable per-session path is used by img on WebViews without header APIs.
func (m *Manager) Media(w http.ResponseWriter, r *http.Request, id string) {
	m.mu.Lock()
	if r.Method != "GET" || m.session == nil || !m.state.Active || id != m.state.ID {
		m.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if m.viewer != nil {
		close(m.viewer)
	}
	ch := make(chan packet, 3)
	m.viewer = ch
	mode := m.state.Mode
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		if m.viewer == ch {
			m.viewer = nil
		}
		m.mu.Unlock()
	}()
	started := false
	rc := http.NewResponseController(w)
	for {
		select {
		case <-r.Context().Done():
			return
		case p, ok := <-ch:
			if !ok || p.mode != mode {
				return
			}
			if !started && !p.key {
				continue
			}
			rc.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if !started {
				if mode == "MJPEG" {
					w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
				} else {
					w.Header().Set("Content-Type", "video/mp4")
					if _, e := w.Write(p.init); e != nil {
						return
					}
				}
				started = true
			}
			if mode == "MJPEG" {
				if _, e := fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(p.data)); e != nil {
					return
				}
			}
			if _, e := w.Write(p.data); e != nil {
				return
			}
			if mode == "MJPEG" {
				if _, e := w.Write([]byte("\r\n")); e != nil {
					return
				}
			}
			if e := rc.Flush(); e != nil && !strings.Contains(e.Error(), "not supported") {
				return
			}
		}
	}
}
