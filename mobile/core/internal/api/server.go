package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/cctvrtsp"
	"netpulse.mobile/internal/cctvwall"
	"netpulse.mobile/internal/discovery"
	estimate "netpulse.mobile/internal/estimate"
	"netpulse.mobile/internal/fiber"
	"netpulse.mobile/internal/fieldserv"
	"netpulse.mobile/internal/ghostloss"
	"netpulse.mobile/internal/knowledge"
	"netpulse.mobile/internal/l3inventory"
	"netpulse.mobile/internal/lanbench"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/networkinput"
	"netpulse.mobile/internal/p2pdrop"
	"netpulse.mobile/internal/rectify"
	"netpulse.mobile/internal/remote"
	"netpulse.mobile/internal/rootprobe"
	"netpulse.mobile/internal/routeload"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/switchcli"
	"netpulse.mobile/internal/toolbox"
	"netpulse.mobile/internal/topology"
	"netpulse.mobile/internal/watchdiag"
	"strings"
	"time"
)

type Server struct {
	sentinel       watchdiag.Sentinel
	watchDiag      watchdiag.Manager
	lanBench       lanbench.Manager
	routeLoad      routeload.Service
	captureFile    captureArchive
	wall           cctvwall.Manager
	l3             l3inventory.Manager
	drop           p2pdrop.Service
	capture, power taskManager
	surveys        surveySessions
	bench          benchPage
	peer           mobilePeer
	root           rootprobe.Supervisor
	fabric         fabricSessions
	batchPing      ghostloss.Batch
	measure        *measureService
	share          fieldserv.Service
	lamp           toolbox.Lamp
	host, token    string
	store          *site.Store
	net            network.Network
	jobs           chan struct{}
	scans          chan struct{}
	switches       *switchcli.Manager
	cameras        *cctv.Service
}

func New(host, token string, s *site.Store) *Server {
	server := &Server{
		host: host, token: token, store: s,
		switches: switchcli.New(s.Directory()), cameras: cctv.New(),
		jobs: make(chan struct{}, 8), scans: make(chan struct{}, 1),
	}
	server.measure = newMeasureService(s, &server.net)
	server.switches.SetResolver(server.net.Resolve)
	server.routeLoad.SetResolver(server.net.Resolve)
	return server
}
func (s *Server) Close() {
	s.wall.Stop()
	s.l3.Close()
	s.drop.Stop()
	s.capture.stop(true)
	s.captureFile.close()
	s.power.stop(true)
	s.bench.stop(true)
	s.lanBench.Close()
	s.routeLoad.Close()
	s.sentinel.Stop(true)
	s.watchDiag.Close()
	s.peer.clear()
	s.root.Close()
	s.share.Close()
	s.lamp.Close()
	s.measure.Close()
	s.batchPing.Close()
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, message string) {
	reply(w, status, map[string]string{"error": message})
}
func (s *Server) local(r *http.Request) bool {
	if r.Host != s.host {
		return false
	}
	origin := r.Header.Values("Origin")
	local := "http://" + s.host
	if len(origin) > 0 {
		return len(origin) == 1 && origin[0] == local
	}
	if ref := r.Referer(); ref != "" {
		u, e := url.Parse(ref)
		return e == nil && u.User == nil && u.Scheme == "http" && u.Host == s.host
	}
	// Native direct reads carry a token and exact Host; cross-site JS cannot set that header without CORS.
	return r.Method == http.MethodGet
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if (r.URL.Path == "/health" || r.URL.Path == "/api/health") && r.Method == "GET" {
		reply(w, 200, map[string]bool{"ok": true})
		return
	}
	if id, ok := strings.CutPrefix(r.URL.Path, "/api/cctv/live/media/"); ok && s.local(r) {
		s.wall.Media(w, r, id)
		return
	}
	if !s.local(r) || subtle.ConstantTimeCompare([]byte(s.token), []byte(r.Header.Get("X-NetPulse-Token"))) != 1 {
		fail(w, 403, "本地连接校验失败")
		return
	}
	select {
	case s.jobs <- struct{}{}:
		defer func() { <-s.jobs }()
	default:
		fail(w, 429, "工作台正忙，请稍后再试")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	if path == r.URL.Path {
		fail(w, 404, "没有该接口")
		return
	}
	method := "POST"
	switch path {
	case "watchdiag/status", "lanbench/status", "routeload/status", "cctv/live/status", "batch-ping/status", "activities", "root/capture-status", "root/capture-result", "assist/catalog", "trees", "trees/library", "root/status", "measure/status", "measure/records", "fieldtools/status", "interfaces", "specs", "manual", "ipam", "export", "map/status", "cctv/rtsp-tips":
		method = "GET"
	case "project", "map", "rectifications", "project/previous":
		if r.Method == "GET" {
			method = "GET"
		}
	}
	if method != r.Method {
		w.Header().Set("Allow", method)
		fail(w, 405, "请求方法无效")
		return
	}
	if path == "scan" || path == "discover" || path == "ipam/occupancy" || strings.HasPrefix(path, "cctv/sadp-") {
		select {
		case s.scans <- struct{}{}:
			defer func() { <-s.scans }()
		default:
			fail(w, 429, "已有设备扫描或 SADP 操作进行中")
			return
		}
	}
	limit := int64(128 << 10)
	if path == "cctv/sadp-receipt-reset" || path == "cctv/sadp-experimental-receipt-reset" || path == "cctv/sadp-400-zip" {
		limit = 192 << 10
	}
	if path == "watchfield/platform" {
		limit = 12 << 20
	}
	if path == "rectifications" || path == "rectifications/preview" {
		limit = 8 << 20
	}
	if path == "trees/import-files" || path == "trees/library/merge" {
		limit = 6 << 20
	}
	if path == "import" || path == "sor" || path == "map" {
		limit = site.Limit
	}
	if path == "fieldtools/share/file" || path == "link" || path == "root/run" {
		limit = 32 << 20
	}
	if r.ContentLength > limit {
		fail(w, 413, "请求超过大小上限")
		return
	}
	// Allow a bounded sequence of device reads to finish before the WebView times out.
	var budget time.Duration
	switch path {
	case "root/toggle":
		budget = 125 * time.Second
	case "scan":
		// Give the 55-second scan time to return its results and update the site ledger.
		budget = 60 * time.Second
	case "cctv/preview", "cctv/apply", "cctv/reboot", "root/run":
		budget = 3 * time.Minute
	case "fabric/audit", "fabric/trace":
		budget = 95 * time.Second
	}
	if budget > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), budget)
		defer cancel()
		r = r.WithContext(ctx)
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(budget + 5*time.Second))
	}
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	v, e := s.handle(r, path)
	if e != nil {
		var size *http.MaxBytesError
		if errors.Is(e, site.ErrMapConflict) {
			fail(w, http.StatusConflict, e.Error())
		} else if errors.Is(e, context.DeadlineExceeded) {
			fail(w, http.StatusGatewayTimeout, "等待设备响应超时，请核对网络与目标状态")
		} else if errors.Is(e, context.Canceled) {
			fail(w, http.StatusRequestTimeout, "请求已取消")
		} else if errors.As(e, &size) {
			fail(w, 413, "请求超过大小上限")
		} else {
			fail(w, 400, e.Error())
		}
		return
	}
	if v == nil {
		fail(w, 404, "没有该接口")
		return
	}
	if raw, ok := v.(json.RawMessage); ok {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
		return
	}
	reply(w, 200, v)
}
func parse(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		var size *http.MaxBytesError
		if errors.As(e, &size) {
			return e
		}
		return errors.New("请求数据格式有误，请核对选项后重试")
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return errors.New("请求中含多余数据")
	}
	return nil
}
func (s *Server) handle(r *http.Request, path string) (any, error) {
	if op, ok := strings.CutPrefix(path, "cctv/live/"); ok {
		return s.live(r, op)
	}
	if strings.HasPrefix(path, "l3/") {
		return s.handleL3(r, strings.TrimPrefix(path, "l3/"))
	}
	if strings.HasPrefix(path, "drop/") {
		return s.dropCommand(r, strings.TrimPrefix(path, "drop/"))
	}
	ok := map[string]bool{"ok": true}
	q := r.URL.Query()
	ctx := r.Context()
	if path == "native-bench-pause" {
		s.bench.stop(false)
		return ok, nil
	}
	if sub, found := strings.CutPrefix(path, "power/"); found {
		if sub == "start" || sub == "status" || sub == "stop" {
			return s.powerTask(r, sub)
		}
		return s.powerRead(r, sub)
	}
	if sub, found := strings.CutPrefix(path, "watchfield/"); found {
		return s.watchField(r, sub)
	}
	if sub, found := strings.CutPrefix(path, "watchdiag/"); found {
		return s.watchDiagRequest(r, sub)
	}
	if sub, found := strings.CutPrefix(path, "routeload/"); found {
		return s.routeLoadRequest(r, sub)
	}
	if sub, found := strings.CutPrefix(path, "lanbench/"); found {
		return s.lanBenchRequest(r, sub)
	}
	if sub, found := strings.CutPrefix(path, "sessionbench/"); found {
		return s.benchRequest(r, sub)
	}
	if strings.HasPrefix(path, "root/") {
		return s.handleRoot(r, path)
	}
	if path == "trees" || strings.HasPrefix(path, "trees/") {
		return s.handleTrees(r, path)
	}
	if sub, ok := strings.CutPrefix(path, "link/recovery/"); ok {
		return s.recovery(r, sub)
	}
	if sub, ok := strings.CutPrefix(path, "fabric/"); ok {
		return s.handleFabric(r, sub)
	}
	if sub, ok := strings.CutPrefix(path, "assist/"); ok {
		return s.handleAssist(r, sub)
	}
	if sub, ok := strings.CutPrefix(path, "measure/"); ok {
		return s.measure.handle(r, sub)
	}
	if sub, ok := strings.CutPrefix(path, "fieldtools/"); ok {
		return s.fieldToolsRequest(r, sub)
	}
	if strings.HasPrefix(path, "switch/") {
		return s.switches.Handle(r, path)
	}
	if sub, found := strings.CutPrefix(path, "remote/"); found {
		return remote.Handle(r, sub)
	}
	if sub, found := strings.CutPrefix(path, "cctv/"); found {
		if sub == "sadp-recovery" {
			return s.localSADPRecovery(r, cctv.ReadSADPWire)
		}
		if sub == "sadp-receipt-reset" {
			return s.localSADPReceiptReset(r, cctv.WriteSADPPlainReceipt)
		}
		if sub == "sadp-experimental-receipt-reset" {
			return s.localSADPReceiptReset(r, cctv.WriteSADPReceipt)
		}
		if sub == "sadp-400-zip" {
			return sadp400Zip(r)
		}
		if sub == "sadp-reset" || sub == "sadp-activate" {
			return s.localSADPWrite(r, strings.TrimPrefix(sub, "sadp-"), cctv.WriteSADPWire)
		}
		if sub == "rtsp" || sub == "rtsp-tips" {
			return cctvrtsp.Handle(r, sub)
		}
		return s.cameras.Handle(r, sub)
	}
	switch path {
	case "link":
		return s.link(r)
	case "activities":
		if r.URL.Query().Get("details") == "1" {
			return s.activityDetails(), nil
		}
		field := s.fieldStatus()
		s.measure.mu.Lock()
		active := map[string]bool{
			"share": field.Share.Running, "morse": field.Morse,
			"lan": s.measure.lan.Running || s.measure.speed.Running, "ghost": s.measure.ghost.Running, "batch": s.batchPing.Status().Running,
		}
		s.measure.mu.Unlock()
		active["capture"] = s.capture.snapshot().Running
		active["power"] = s.power.snapshot().Running
		active["bench"] = s.bench.manager.ProbeStatus().Running
		link := s.lanBench.Activity()
		_, active["overnight"] = s.sentinel.Activity()
		active["watchdiag"] = s.watchDiag.Status().Running
		active["lanbench"] = link.Client.Running
		active["lanbench-rx"] = link.Listener != nil
		load := s.routeLoad.View(nil, "")
		active["routeload"] = load.Client.Running
		active["routeload-rx"] = load.Listener != nil
		active["sink"] = s.bench.manager.SinkStatus().Running
		active["drop"] = s.drop.View().Active
		active["video"] = s.wall.Status().Active
		active["l3"] = s.l3.Status().Running
		return active, nil
	case "map", "map/status", "map/probe":
		return s.mapRequest(r, path)
	case "native-network":
		var v network.Links
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		return ok, s.net.SetNative(v)
	case "batch-ping/start":
		var input struct{ IPs string }
		if err := parse(r, &input); err != nil {
			return nil, err
		}
		return ok, s.batchPing.Start(input.IPs)
	case "batch-ping/status":
		return s.batchPing.Status(), nil
	case "activities/stop":
		var req struct{ Kind string }
		if e := parse(r, &req); e != nil {
			return nil, e
		}
		switch req.Kind {
		case "batch":
			s.batchPing.Stop()
		case "share":
			s.share.StopShare()
		case "morse":
			s.lamp.Stop()
		case "ghost":
			s.measure.stop(&s.measure.ghost)
		case "speed":
			s.measure.stop(&s.measure.speed)
		case "lan-server":
			s.measure.stop(&s.measure.lan)
		case "lan":
			s.measure.stop(&s.measure.lan)
			s.measure.stop(&s.measure.speed)
		case "capture":
			s.capture.stop(false)
		case "power":
			s.power.stop(false)
		case "bench":
			s.bench.manager.StopProbe()
		case "sink":
			s.bench.manager.StopSink()
		case "overnight":
			s.sentinel.Stop(false)
		case "watchdiag", "watchdiag-segment":
			s.watchDiag.Stop()
		case "lanbench":
			s.lanBench.Stop()
		case "lanbench-rx":
			s.lanBench.StopReceiver()
		case "routeload":
			s.routeLoad.Stop()
		case "routeload-rx":
			s.routeLoad.StopReceiver()
		case "drop":
			s.drop.Stop()
		case "video":
			s.wall.Stop()
		case "l3":
			s.l3.Stop()
		default:
			return nil, errors.New("未知后台任务")
		}
		return ok, nil
	case "batch-ping/stop":
		s.batchPing.Stop()
		return ok, nil
	case "interfaces":
		return s.net.Links(), nil
	case "probe":
		var v struct {
			Host, Adapter, IP, NetworkID string
			Port                         int
		}
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		if v.Adapter != "" || v.IP != "" {
			return s.probePinnedAddress(ctx, v.Host, v.Port, v.Adapter, v.IP, v.NetworkID)
		}
		return s.net.Probe(ctx, v.Host, v.Port)
	case "diagnose":
		var v struct {
			URL, Gateway, DNS string
			DNSServers        []string
		}
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		if q.Get("selectedLink") == "1" {
			return s.net.DiagnoseOnLink(ctx, v.URL, networkinput.Normalize(v.Gateway), networkinput.Normalize(v.DNS), v.DNSServers)
		}
		return s.net.Diagnose(ctx, v.URL, networkinput.Normalize(v.Gateway), networkinput.Normalize(v.DNS))
	case "survey/baseline", "survey/roster":
		return s.surveyReview(r, path)
	case "discover", "scan":
		s.surveys.invalidate()
		project, gen := s.store.Snapshot()
		links := s.net.Links()
		var v struct{ IP, Adapter, CIDR, NetworkID string }
		if err := parse(r, &v); err != nil {
			return nil, err
		}
		link, err := surveyLink(links, path, v.Adapter, v.IP)
		if err != nil {
			return nil, err
		}
		if v.NetworkID != "" && link.NetworkID != v.NetworkID {
			return nil, errors.New("所选网卡的网络已切换，请重新读取网卡")
		}
		networkKey := surveyNetworkKey(links, link)
		var report network.Report
		if path == "scan" {
			var local <-chan []network.Device
			if link.Name != "" {
				results := make(chan []network.Device, 1)
				local = results
				go func() {
					var nic *net.Interface
					if link.Index > 0 {
						nic = &net.Interface{Name: link.Name, Index: link.Index}
					}
					found, _ := discovery.RunOnInterface(ctx, link.IP, nic)
					results <- found.Devices
				}()
			}
			if link.Name == "" {
				report, err = network.ScanWithKnown(ctx, v.CIDR, knownScanIPs(project))
			} else {
				report, err = network.ScanOnLink(ctx, v.CIDR, scopedKnownIPs(project, networkKey), link)
			}
			if err == nil {
				var lan []network.Device
				if local != nil {
					select {
					case lan = <-local:
					case <-ctx.Done():
					}
				}
				fillScanIdentity(ctx, &report, lan, link.IP)
			}
		} else {
			var nic *net.Interface
			if link.Index > 0 {
				nic = &net.Interface{Name: link.Name, Index: link.Index}
			}
			report, err = discovery.RunOnInterface(ctx, link.IP, nic)
			report.Adapter, report.IP = link.Name, link.IP
			report.Scope = link.IP
			report.Completed = len(report.Warnings) == 0
		}
		if err != nil {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if link.Name != "" {
			current, err := surveyLink(s.net.Links(), path, link.Name, link.IP)
			if err != nil || current.NetworkID != link.NetworkID || current.Index != link.Index || current.Prefix != link.Prefix || current.Gateway != link.Gateway {
				return nil, errors.New("扫描期间网卡或现场网络已切换，请重新扫描")
			}
		} else if topology.NetworkKey(s.net.Links()) != networkKey {
			return nil, errors.New("扫描期间网络已切换，请在当前网络重新扫描")
		}
		report.Changes = surveyChanges(project.Scans, report, path, networkKey)
		var ds []site.Device
		for _, d := range report.Devices {
			if d.State == "online" || d.State == "neighbor" {
				state := d.State
				if state == "online" {
					state = "up"
				}
				ds = append(ds, site.Device{Source: inventoryDiscoverySource(d), LinkIPv6: d.LinkIPv6, LinkPort: d.LinkPort, IP: d.IP, MAC: d.MAC, Vendor: d.Vendor, Name: d.Name, Model: d.Model, Serial: d.Serial, State: state, Kind: d.Kind})
			}
		}
		if err = s.observeFabricSurvey(gen, ds, path, report.Scope, report, networkKey); err != nil {
			return nil, err
		}
		if report.Completed && link.Name != "" {
			if err = s.surveys.record(gen, project, link, networkKey, path, &report); err != nil {
				return nil, err
			}
		}
		return report, nil
	case "rectifications/preview", "rectifications/export":
		var file struct{ Revision, Data string }
		if e := parse(r, &file); e != nil {
			return nil, e
		}
		if path == "rectifications/preview" {
			board, e := s.store.Rectifications()
			if e != nil {
				return nil, e
			}
			return board.Preview(file.Revision, file.Data)
		}
		p, board, e := s.store.HandoverSnapshot()
		if e != nil {
			return nil, e
		}
		raw, e := board.Export(p.Project.Name, file.Revision)
		if e != nil {
			return nil, e
		}
		return map[string][]byte{"base64": []byte(raw)}, nil
	case "rectifications":
		if r.Method == "GET" {
			return s.store.Rectifications()
		}
		var edit rectify.Edit
		if e := parse(r, &edit); e != nil {
			return nil, e
		}
		return s.store.ChangeRectification(edit)
	case "project/previous":
		if r.Method == "GET" {
			return s.store.Previous()
		}
		var op struct{ Revision, Action, Name string }
		if e := parse(r, &op); e != nil {
			return nil, e
		}
		project, e := s.store.SwitchProject(op.Revision, op.Action, op.Name)
		if e != nil {
			return nil, e
		}
		s.resetFieldSessions()
		return project, nil
	case "project":
		if r.Method == "GET" {
			p, _ := s.store.Snapshot()
			return p.Project, nil
		}
		var v struct{ Name, SiteNote string }
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		return s.store.Update(func(p *site.Package) error {
			p.Project.Name = strings.TrimSpace(v.Name)
			p.Project.SiteNote = v.SiteNote
			return nil
		})
	case "export":
		return s.store.Export(), nil
	case "import":
		p, e := site.Decode(r.Body)
		if e != nil {
			return nil, e
		}
		if e = s.store.Import(p); e != nil {
			return nil, e
		}
		s.resetFieldSessions()
		return p.Project, nil
	case "ipam/occupancy":
		return s.checkOccupancy(ctx, r)
	case "reservation":
		var v site.Reservation
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		v.IP = networkinput.Normalize(v.IP)
		return ok, s.store.Reserve(v)
	case "ipam":
		p, _ := s.store.Snapshot()
		return p.IPAM(networkinput.Normalize(q.Get("cidr")), s.net.Links().Interfaces...)
	case "manual":
		return knowledge.SearchManual(q.Get("vendor"), q.Get("q")), nil
	case "translate":
		var v struct{ Text string }
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		type row struct {
			Line string `json:"line"`
			knowledge.LogTranslation
		}
		rows := []row{}
		if len(v.Text) > 65536 {
			return nil, errors.New("日志最多 64 KiB")
		}
		for _, line := range strings.Split(v.Text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if len(rows) >= 256 {
				return nil, errors.New("单次最多翻译 256 行")
			}
			t := knowledge.TranslateLog(line)
			if !t.Matched {
				t.Title = "词典未收录"
				t.Action = "请核对设备型号、告警编号和上下文"
			}
			rows = append(rows, row{line, t})
		}
		return rows, nil
	case "specs":
		return fiber.Specs(), nil
	case "power":
		var v fiber.PowerInput
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		return fiber.Calculate(v)
	case "sor":
		return fiber.ParseSOR(r.Body)
	case "estimate":
		var v estimate.Installation
		if e := parse(r, &v); e != nil {
			return nil, e
		}
		return estimate.Size(v)
	}
	return nil, nil
}

func (s *Server) resetFieldSessions() {
	s.batchPing.Stop()
	s.capture.clear()
	s.captureFile.close()
	s.power.clear()
}
