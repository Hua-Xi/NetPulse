package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"netpulse/internal/autoheal"
	"netpulse/internal/blackbox"
	"netpulse/internal/cameradesk"
	"netpulse/internal/datadir"
	"netpulse/internal/health"
	"netpulse/internal/l3inventory"
	"netpulse/internal/lanbench"
	"netpulse/internal/routeload"
	"netpulse/internal/watchdiag"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/ai"
	"netpulse/internal/diag"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/inventory"
	"netpulse/internal/monitor"
	"netpulse/internal/mtr"
	"netpulse/internal/netcard"
	"netpulse/internal/p2pdrop"
	"netpulse/internal/ping"
	"netpulse/internal/playbook"
	"netpulse/internal/probeops"
	"netpulse/internal/scanner"
	"netpulse/internal/session"
	"netpulse/internal/storage"
)

//go:embed VERSION data/*.json data/*.csv
var knowledge embed.FS

type App struct {
	overnight         watchdiag.Sentinel
	watchDiag         watchdiag.Manager
	lanBench          lanbench.Manager
	routeLoad         routeload.Service
	power             cameraPower
	l3                l3inventory.Manager
	drop              p2pdrop.Service
	bench             benchPage
	link              desktopLink
	ghost             ghostCapture
	roaming           roamMonitor
	fiberMu           sync.Mutex
	heal              *autoheal.Engine
	healView          healCache
	cameraRecoveryMu  sync.Mutex
	cameraDesk        cameradesk.Desk
	streamSlots       chan struct{}
	recipe            playbook.Recorder
	phone             mobileView
	console           fieldConsole
	site              onsite
	box               *blackbox.Recorder
	perfView          serverView
	fieldJobs         auditJobs
	catalog           *storage.Store
	siteID            string
	blameMu           sync.Mutex
	blameCancel       context.CancelFunc
	health            health.Check
	elevationMu       sync.Mutex
	elevating         bool
	topoMu            sync.Mutex
	matrixIDs         []string
	inspectionNotify  func(context.Context, string, bool, bool) error
	inspector         *inventory.Scheduler
	planMu            sync.Mutex
	discoveryIndex    int
	discoveryCancel   context.CancelFunc
	lastDiscovery     discovery.Result
	scanMu            sync.Mutex
	scanClosing       bool
	scanCancel        context.CancelFunc
	scanActivity      session.Activity
	discoveryActivity session.Activity
	scanWG            sync.WaitGroup
	scanPermit        *scanner.Endpoint
	batchPermit       *scanner.BatchConfig
	scanStatus        LiveStatus
	agent             *ai.Engine
	presets           *ai.Presets
	monitor           *monitor.Runner
	netcard           *netcard.Service
	sentinel          *netcard.Sentinel
	ctx               context.Context
	manager           *session.Manager
	store             *storage.Store
	dataDir           string
	storageWarning    string
	mu                sync.Mutex
}

func NewApp() *App {
	a := &App{streamSlots: make(chan struct{}, 16)}
	a.cameraDesk.CheckDevice = a.checkCameraForChange
	return a
}
func userDataDir() string { return datadir.Current().Path }
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	root := userDataDir()
	a.siteID = storage.ActiveID(root)
	a.dataDir, _ = storage.SiteDirectory(root, a.siteID)
	var err error
	a.store, err = storage.Open(filepath.Join(a.dataDir, "history.db"))
	if err != nil {
		a.storageWarning = "历史数据库不可用，仍可运行探测：" + err.Error()
	}
	if a.siteID == "default" {
		a.catalog = a.store
	} else {
		a.catalog, _ = storage.Open(filepath.Join(root, "history.db"))
	}
	a.box, _ = blackbox.Open(a.dataDir, false)
	a.startOnsite()
	a.manager = session.New(ctx, a.store)
	a.presets = &ai.Presets{Store: a.catalog}
	a.agent = ai.NewEngine(ctx, ai.NewRegistry(diagnostics{a}, diagnostics{a}))
	a.netcard = &netcard.Service{Exec: netcard.WindowsExecutor{}, Store: a.store}
	a.heal = autoheal.New(a.netcard)
	a.monitor = monitor.New(ctx, a.dataDir, netcard.Notify)
	a.inspectionNotify = netcard.Notify
	a.inspector = inventory.NewScheduler(ctx, a.inspectOnce)
	if plans, e := a.InspectionPlans(); e == nil {
		for _, p := range plans {
			if _, e = p.Config(); e == nil {
				a.inspector.Set(p)
			}
		}
	}
	a.sentinel = netcard.NewSentinel(ctx, a.netcard.Exec, func(ctx context.Context, message string, sound bool) { _ = netcard.Notify(ctx, message, true, sound) })
	a.sentinel.OnLinkUp = func(ctx context.Context, index int) error {
		runtime.EventsEmit(a.ctx, "field:voice", "sentinel")
		if r, err := a.checkHeal(ctx, index, "插线哨兵"); err == nil && len(r.Plans) > 0 {
			runtime.EventsEmit(a.ctx, "heal:sentinel", index)
			_ = netcard.Notify(ctx, r.Evidence.Adapter+"："+r.Plans[0].Title+"。打开首页查看修复方案。", false, false)
		}
		_, e := a.discover(ctx, discovery.Config{Index: index, Seconds: 2, Rounds: 3})
		return e
	}
}
func (a *App) shutdown(context.Context) {
	a.l3.Close()
	a.bench.shutdown()
	a.lanBench.Close()
	a.routeLoad.Close()
	a.overnight.Stop(true)
	a.watchDiag.Close()
	a.link.shutdown()
	a.drop.Stop()
	a.roaming.stop(true)
	a.phone.guard.Lock()
	a.phone.closing = true
	a.stopPhone()
	a.phone.guard.Unlock()
	a.closeOnsite()
	a.SwitchDisconnect()
	a.fieldJobs.close()
	a.console.mu.Lock()
	if a.console.tempPath != "" {
		os.Remove(a.console.tempPath)
		a.console.tempPath = ""
	}
	a.console.mu.Unlock()
	a.StopBlame()
	a.health.Close()
	if a.netcard != nil {
		a.netcard.Close()
	}
	a.scanMu.Lock()
	a.scanClosing = true
	if a.discoveryCancel != nil {
		a.discoveryCancel()
	}
	if a.scanCancel != nil {
		a.scanCancel()
	}
	a.scanMu.Unlock()
	if a.inspector != nil {
		a.inspector.Close()
	}
	a.scanWG.Wait()
	if a.agent != nil {
		a.agent.Close()
	}
	if a.monitor != nil {
		a.monitor.Close()
	}
	if a.sentinel != nil {
		a.sentinel.Close()
	}
	if a.manager != nil {
		a.manager.Close()
	}
	if a.catalog != nil && a.catalog != a.store {
		a.catalog.Close()
	}
	if a.store != nil {
		_ = a.store.Close()
	}
}
func (a *App) GetVersion() string {
	data, _ := knowledge.ReadFile("VERSION")
	return strings.TrimSpace(string(data))
}
func (a *App) CheckEnvironment() envcheck.Report {
	r := envcheck.Check(a.dataDir)
	if a.storageWarning != "" {
		r.Checks = append(r.Checks, envcheck.CheckResult{Name: "历史记录", Status: "warn", Detail: a.storageWarning})
	}
	return r
}
func (a *App) GetGlossary() (map[string]map[string]string, error) {
	data, err := knowledge.ReadFile("data/glossary_zh.json")
	if err != nil {
		return nil, err
	}
	var result map[string]map[string]string
	err = json.Unmarshal(data, &result)
	return result, err
}
func (a *App) Explain(status string, code uint32) diag.Explanation {
	return diag.ExplanationFor(status, code)
}
func (a *App) ready() error {
	if a.manager == nil {
		return errors.New("桌面后端尚未就绪")
	}
	return nil
}
func (a *App) StartPing(c ping.Config) (string, error) {
	if e := a.ready(); e != nil {
		return "", e
	}
	id, e := a.manager.StartPing(c)
	if e == nil {
		a.phone.mu.Lock()
		a.phone.lastID = id
		a.phone.data.Ping = nil
		a.phone.mu.Unlock()
	}
	return id, e
}
func (a *App) StartMTR(c mtr.Config) (string, error) {
	if e := a.ready(); e != nil {
		return "", e
	}
	return a.manager.StartMTR(c)
}
func (a *App) StartMTU(c probeops.MTUConfig) (string, error) {
	if e := a.ready(); e != nil {
		return "", e
	}
	return a.manager.StartMTU(c)
}
func (a *App) StartSizeSweep(c probeops.SizeConfig) (string, error) {
	if e := a.ready(); e != nil {
		return "", e
	}
	return a.manager.StartSizeSweep(c)
}
func (a *App) StartSweep(c probeops.SweepConfig) (string, error) {
	if e := a.ready(); e != nil {
		return "", e
	}
	return a.manager.StartSweep(c)
}
func (a *App) StopSession(id string) error {
	if e := a.ready(); e != nil {
		return e
	}
	return a.manager.Stop(id)
}
func (a *App) GetSession(id string) (session.Session, error) {
	if e := a.ready(); e != nil {
		return session.Session{}, e
	}
	return a.manager.Get(id)
}
func (a *App) ListHistory() ([]storage.Record, error) {
	if e := a.ready(); e != nil {
		return nil, e
	}
	return a.manager.ListHistory()
}
func (a *App) GetHistory(id string) (session.Session, error) {
	if e := a.ready(); e != nil {
		return session.Session{}, e
	}
	return a.manager.GetHistory(id)
}
func (a *App) ExportSession(id, format string) (string, error) {
	if e := a.ready(); e != nil {
		return "", e
	}
	s, err := a.manager.Get(id)
	if err != nil {
		return "", err
	}
	var content []byte
	switch format {
	case "json":
		content, err = diag.ExportJSON(s)
	case "csv":
		content, err = diag.ExportCSV(s)
	case "html":
		content, err = diag.ExportHTML(s)
	default:
		return "", errors.New("仅支持 CSV、JSON 或 HTML 格式")
	}
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出诊断报告", DefaultFilename: "NetPulse-" + s.Kind + "-" + id[:8] + "." + format, Filters: []runtime.FileFilter{{DisplayName: strings.ToUpper(format) + " 报告", Pattern: "*." + format}}})
	if err != nil || path == "" {
		return "", err
	}
	if err = os.WriteFile(path, content, 0600); err != nil {
		return "", err
	}
	return path, nil
}
