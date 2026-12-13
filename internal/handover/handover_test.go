package handover

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"io"
	"math"
	"netpulse/internal/cctv"
	"netpulse/internal/nvr"
	"netpulse/internal/scanner"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func unzip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]byte{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		out[f.Name], e = io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	return out
}
func TestCustomerWorkbook(t *testing.T) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	r := snmpaudit.Report{Target: "192.0.2.4", Ports: []snmpaudit.Port{{Index: "1", Name: "Ge1", Up: true, Speed: 1000}}}
	if e = SaveSNMP(ctx, db, r); e != nil {
		t.Fatal(e)
	}
	if e = SaveCameras(ctx, db, []cctv.Result{{Endpoint: "rtsp://admin:credential-sentinel@192.0.2.9/example", Metrics: cctv.Metrics{Packets: 3, FPS: 24}}}); e != nil {
		t.Fatal(e)
	}
	if e = SaveNVR(ctx, db, "192.0.2.8", nvr.Report{Channels: []nvr.Channel{{ID: "2", Name: "password=credential-sentinel", State: "在线"}}}); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Archive(ctx, []scanner.Host{{Address: "192.0.2.9", Name: "=2+2", State: "up"}}, time.Now().Format(time.RFC3339Nano)); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "交付.zip")
	if e = Archive(ctx, db, "测试", "192.0.2.0/24", path); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(path)
	f := unzip(t, b)
	if !strings.Contains(string(f["点位标签.csv"]), "'=2+2") {
		t.Fatal("CSV formula guard")
	}
	var m struct {
		Files  map[string]string
		SHA256 string
	}
	if e = json.Unmarshal(f["校验摘要.json"], &m); e != nil {
		t.Fatal(e)
	}
	for k, h := range m.Files {
		if fingerprint(f[k]) != h {
			t.Fatal(k)
		}
	}
	canonical, _ := json.Marshal(m.Files)
	if fingerprint(canonical) != m.SHA256 {
		t.Fatal("manifest digest")
	}
	h := string(f["A4验收单.html"])
	i := strings.Index(h, "<footer>")
	if i < 0 || !strings.Contains(h[i:], fingerprint([]byte(h[:i]))) {
		t.Fatal("footer digest")
	}
	inner := unzip(t, f["工程台账.xlsx"])
	for k, part := range inner {
		if bytes.Contains(part, []byte("credential-sentinel")) {
			t.Fatal("secret in workbook", k)
		}
		d := xml.NewDecoder(bytes.NewReader(part))
		for {
			_, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Fatal(k, e)
			}
		}
	}
	for _, title := range []string{"资产与点位台账", "IPAM 254格分配", "交换机端口与光衰PoE", "监控RTSP与NVR体检"} {
		if !strings.Contains(string(inner["xl/workbook.xml"]), title) {
			t.Fatal(title)
		}
	}
	if bytes.Count(inner["xl/worksheets/sheet2.xml"], []byte("<row ")) != 255 || !bytes.Contains(inner["xl/sharedStrings.xml"], []byte("Ge1")) {
		t.Fatal("missing cells")
	}
	for k, v := range f {
		if bytes.Contains(v, []byte("credential-sentinel")) {
			t.Fatal("secret in outer", k)
		}
	}
}
func TestSizing(t *testing.T) {
	v := Input{Cameras: 100, Days: 10, Mbps: 10, RAID: "raid5", Domes: 8, BudgetW: 300}
	r, e := Calculate(v)
	if e != nil || !r.GigOver || r.TenGigOver || !r.PoEWarning || r.PoEPercent != 80 || r.StorageTB != 108 || r.Disks4 != 28 || r.Disks8 != 15 || r.Disks16 != 8 {
		t.Fatal(r, e)
	}
	v.RAID = "raid1"
	r, _ = Calculate(v)
	if r.Disks4 != 54 {
		t.Fatal(r)
	}
	v.Mbps = math.NaN()
	if _, e = Calculate(v); e == nil {
		t.Fatal("NaN")
	}
}
func TestBoundEvidence(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ip, sw := "192.0.2.1", "192.0.2.2"
	n := uint64(1)
	for _, e := range []error{SavePing(ctx, db, ip, 35), SaveCameras(ctx, db, []cctv.Result{{Endpoint: "rtsp://" + ip, Metrics: cctv.Metrics{Packets: 2, Loss: 3, FPS: 16}}}), SaveSNMP(ctx, db, snmpaudit.Report{Target: sw, Ports: []snmpaudit.Port{{Index: "7", Faults: []snmpaudit.Fault{{Name: "CRC", Count: 2, Growth: &n}}}}})} {
		if e != nil {
			t.Fatal(e)
		}
	}
	a, e := Evidence(ctx, db, ip, sw, "7", "")
	if e != nil || !strings.Contains(a.Conclusion, "端口和视频") {
		t.Fatal(a, e)
	}
	a, e = Evidence(ctx, db, ip, sw, "8", "")
	if e != nil || !strings.Contains(a.Conclusion, "证据还不够") {
		t.Fatal(a, e)
	}
	if e = db.PutDocument(ctx, "handover-ping", ip, sample[float64]{time.Now().Add(-time.Hour), 35}); e != nil {
		t.Fatal(e)
	}
	a, e = Evidence(ctx, db, ip, sw, "7", "")
	if e != nil || a.Ping != "近五分钟无实测" {
		t.Fatal(a, e)
	}
}
func TestStageNeedsNewEvidence(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	scan := func(id string, states []string) {
		t.Helper()
		r := scanner.Report{ID: id, Time: time.Now().UTC().Format(time.RFC3339Nano)}
		for i, ip := range []string{"192.0.2.1", "192.0.2.2", "192.0.2.3"} {
			r.Hosts = append(r.Hosts, scanner.Host{Address: ip, State: states[i]})
		}
		if e := db.SaveScan(ctx, r); e != nil {
			t.Fatal(e)
		}
	}
	scan("a", []string{"up", "down", "down"})
	if e = SaveStage(ctx, db, "entry"); e != nil {
		t.Fatal(e)
	}
	if e = SaveStage(ctx, db, "exit"); e == nil {
		t.Fatal("accepted stale readings")
	}
	scan("b", []string{"down", "up", "down"})
	if e = SaveStage(ctx, db, "exit"); e != nil {
		t.Fatal(e)
	}
	r, e := Collect(ctx, db, "现场", "")
	if e != nil || len(r.Comparison) != 3 || r.Comparison[0].Result != "进场有响应，离场无响应" || r.Comparison[1].Result != "离场有响应" || r.Comparison[2].Result != "两次均无响应" {
		t.Fatal(r, e)
	}
}
