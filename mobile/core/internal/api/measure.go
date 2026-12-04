package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"netpulse.mobile/internal/networkinput"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"netpulse.mobile/internal/blackbox"
	"netpulse.mobile/internal/ghostloss"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/perf"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/speedtest"
)

// Each task has one owner. Switching pages does not cancel an in-flight field test.
type measureTask struct {
	target    string
	Running   bool              `json:"running"`
	Kind      string            `json:"kind,omitempty"`
	StartedAt int64             `json:"startedAt,omitempty"`
	Cancelled bool              `json:"cancelled,omitempty"`
	Error     string            `json:"error,omitempty"`
	Result    any               `json:"result,omitempty"`
	Count     int               `json:"count,omitempty"`
	Latest    *ghostloss.Frame  `json:"latest,omitempty"`
	Config    *ghostloss.Config `json:"config,omitempty"`
	cancel    context.CancelFunc
}
type measureService struct {
	mu                sync.Mutex
	wg                sync.WaitGroup
	closed            bool
	speed, lan, ghost measureTask
	ticket            *perf.Ticket
	report            ghostloss.Report
	reportGeneration  uint64
	store             *site.Store
	savedID           string
	saveError         string
	archiveScope      string
	archive           *blackbox.Archive
	netw              *network.Network
}

func newMeasureService(s *site.Store, n *network.Network) *measureService {
	return &measureService{netw: n, store: s}
}
func (m *measureService) Close() {
	m.mu.Lock()
	m.closed = true
	for _, t := range []*measureTask{&m.speed, &m.lan, &m.ghost} {
		if t.cancel != nil {
			t.cancel()
		}
	}
	m.mu.Unlock()
	m.wg.Wait()
}
func (m *measureService) status() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, generation := m.store.CaptureIdentity()
	ghost, saved, saveError := m.ghost, m.savedID, m.saveError
	if generation != m.reportGeneration {
		ghost = measureTask{Running: m.ghost.Running}
		saved, saveError = "", ""
	}
	return map[string]any{"speed": m.speed, "lan": m.lan, "ghost": ghost, "savedId": saved, "saveError": saveError}
}

// Caller owns mu until the goroutine is installed.
func (m *measureService) ready(t *measureTask) error {
	if m.closed {
		return errors.New("工作台正在关闭")
	}
	if t.Running {
		return errors.New("该任务正在运行，请先停止")
	}
	return nil
}
func (m *measureService) begin(t *measureTask, kind string, fn func(context.Context) (any, error)) {
	ctx, cancel := context.WithCancel(context.Background())
	*t = measureTask{Kind: kind, StartedAt: time.Now().UnixMilli(), Running: true, cancel: cancel}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		v, err := fn(ctx)
		m.mu.Lock()
		defer m.mu.Unlock()
		t.Running = false
		t.cancel = nil
		t.Cancelled = ctx.Err() != nil
		t.Result = v
		if err != nil && !t.Cancelled {
			t.Error = err.Error()
		}
		if t == &m.lan {
			m.ticket = nil
		}
		cancel()
	}()
}
func (m *measureService) startSpeed(kind, target string, fn func(context.Context) (any, error)) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ready(&m.speed); err != nil {
		return nil, err
	}
	m.begin(&m.speed, kind, fn)
	m.speed.target = target
	return m.speed, nil
}
func (m *measureService) stop(t *measureTask) map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.cancel != nil {
		t.cancel()
	}
	return map[string]bool{"ok": true}
}
func (m *measureService) startLAN(ip string, port, rateMbps int) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ready(&m.lan); err != nil {
		return nil, err
	}
	if port < 0 || port > 65535 {
		return nil, errors.New("端口范围为 0–65535")
	}
	if rateMbps == 0 {
		rateMbps = 100
	}
	srv, err := perf.ListenLimited(net.JoinHostPort(ip, strconv.Itoa(port)), rateMbps)
	if err != nil {
		return nil, err
	}
	ticket := srv.Ticket()
	m.ticket = &ticket
	m.begin(&m.lan, "lan-server", func(ctx context.Context) (any, error) { defer srv.Close(); return srv.Serve(ctx) })
	return ticket, nil
}
func (m *measureService) startGhost(cfg ghostloss.Config) (any, error) {
	cfg.Route = nil
	for _, link := range m.netw.Links().Interfaces {
		if link.Gateway != "" {
			cfg.Route = append(cfg.Route, link.Gateway)
		}
	}
	c, err := ghostloss.Normalize(cfg)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err = m.ready(&m.ghost); err != nil {
		return nil, err
	}
	archive, generation := m.currentArchive()
	m.report = ghostloss.Report{}
	m.reportGeneration = generation
	m.savedID, m.saveError = "", ""
	m.begin(&m.ghost, "ghost", func(ctx context.Context) (any, error) {
		accepted := 0
		r, err := ghostloss.Run(ctx, c, func(f ghostloss.Frame) {
			m.mu.Lock()
			defer m.mu.Unlock()
			_, current := m.store.CaptureIdentity()
			if current != generation {
				m.ghost.cancel()
				return
			}
			m.ghost.Latest = &f
			m.ghost.Count++
			accepted++
		}, m.netw)
		m.mu.Lock()
		r.Frames = r.Frames[:accepted]
		m.report = r
		if len(r.Frames) > 0 {
			// The recorder keeps the archive it started with, even when an import
			// or application shutdown cancels the final probe.
			m.persistReport(archive)
		}
		m.mu.Unlock()
		return nil, err
	})
	m.ghost.Config = &c
	return m.ghost, nil
}

// The caller holds mu while selecting or accessing an archive.
func (m *measureService) currentArchive() (*blackbox.Archive, uint64) {
	scope, generation := m.store.CaptureIdentity()
	if m.archive == nil || m.archiveScope != scope {
		m.archive = blackbox.NewArchive(filepath.Join(m.store.Directory(), "capture-sites", scope))
		m.archiveScope = scope
	}
	return m.archive, generation
}

func (m *measureService) persistReport(archive *blackbox.Archive) error {
	if m.savedID != "" {
		return nil
	}
	entry, err := archive.Save(m.report)
	if err != nil {
		m.saveError = err.Error()
		return err
	}
	m.savedID, m.saveError = entry.ID, ""
	return nil
}

func (m *measureService) save() (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	archive, generation := m.currentArchive()
	if generation != m.reportGeneration || m.ghost.Running || len(m.report.Frames) == 0 {
		return nil, errors.New("当前现场尚无已完成的采样")
	}
	if err := m.persistReport(archive); err != nil {
		return nil, err
	}
	return map[string]string{"id": m.savedID}, nil
}
func (m *measureService) read(id string) (ghostloss.Report, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	archive, generation := m.currentArchive()
	if id != "" {
		return archive.Read(id)
	}
	if generation != m.reportGeneration || m.ghost.Running || len(m.report.Frames) == 0 {
		return ghostloss.Report{}, errors.New("当前现场尚无已完成的采样")
	}
	return m.report, nil
}

// AI never silently attaches a recording from another imported site.
func (m *measureService) readCurrentSite() (ghostloss.Report, error) { return m.read("") }

func (m *measureService) handle(r *http.Request, sub string) (any, error) {
	engine := speedtest.Engine{Resolve: m.netw.Resolve}
	switch sub {
	case "status":
		return m.status(), nil
	case "records":
		m.mu.Lock()
		defer m.mu.Unlock()
		archive, _ := m.currentArchive()
		return archive.List()
	case "http":
		var c speedtest.Config
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		endpoint := c.Source
		if u, e := url.Parse(c.DownloadURL); e == nil && u.Hostname() != "" {
			endpoint = u.Hostname()
		}
		return m.startSpeed(sub, endpoint, func(ctx context.Context) (any, error) { return engine.Run(ctx, c) })
	case "dns":
		var c speedtest.DNSConfig
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		c.Host = networkinput.Normalize(c.Host)
		c.Server = networkinput.Normalize(c.Server)
		return m.startSpeed(sub, c.Host, func(ctx context.Context) (any, error) { return engine.DNS(ctx, c) })
	case "tls":
		var c struct{ Target string }
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		return m.startSpeed(sub, c.Target, func(ctx context.Context) (any, error) { return engine.SSL(ctx, c.Target) })
	case "lan-client":
		var c struct {
			Config perf.Config `json:"config"`
			Token  string      `json:"token"`
		}
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		c.Config.Target = networkinput.Normalize(c.Config.Target)
		return m.startSpeed(sub, c.Config.Target, func(ctx context.Context) (any, error) { return perf.Test(ctx, c.Config, c.Token) })
	case "lan-start":
		var c struct {
			IP       string
			Port     int
			RateMbps int
		}
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		return m.startLAN(networkinput.Normalize(c.IP), c.Port, c.RateMbps)
	case "lan-ticket":
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.ticket == nil {
			return nil, errors.New("局域网服务已结束")
		}
		return *m.ticket, nil
	case "lan-stop":
		return m.stop(&m.lan), nil
	case "speed-stop":
		return m.stop(&m.speed), nil
	case "ghost-start":
		var c ghostloss.Config
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		return m.startGhost(c)
	case "ghost-stop":
		return m.stop(&m.ghost), nil
	case "save":
		return m.save()
	case "replay", "html":
		var c struct {
			ID     string
			Masked bool
		}
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		rec, err := m.read(c.ID)
		if err != nil {
			return nil, err
		}
		if sub == "replay" {
			return ghostloss.Project(rec, c.Masked)
		}
		html, err := ghostloss.HTML(rec, c.Masked)
		if err != nil {
			return nil, err
		}
		return map[string][]byte{"base64": html}, nil
	case "remove":
		var c struct{ ID string }
		if err := parse(r, &c); err != nil {
			return nil, err
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		archive, _ := m.currentArchive()
		if err := archive.Remove(c.ID); err != nil {
			return nil, err
		}
		if m.savedID == c.ID {
			m.savedID = ""
		}
		return map[string]bool{"ok": true}, nil
	}
	return nil, nil
}
