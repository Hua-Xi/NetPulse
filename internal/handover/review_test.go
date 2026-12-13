// SPDX-License-Identifier: GPL-3.0-only
package handover

import (
	"context"
	"encoding/json"
	"netpulse/internal/rectify"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func reviewStore(t *testing.T) *storage.Store {
	t.Helper()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
func TestFieldReview(t *testing.T) {
	db := reviewStore(t)
	ctx := context.Background()
	r, e := Collect(ctx, db, "验收", "")
	if e != nil || r.Review.HasContent || len(r.Review.Findings) != 0 {
		t.Fatal(r, e)
	}
	if e = SaveStage(ctx, db, "exit"); e == nil {
		t.Fatal("accepted exit without entry")
	}
	if _, e = Collect(ctx, db, "验收", "192.0.2.500/24"); e == nil {
		t.Fatal("invalid scope")
	}
	if _, e = db.Archive(ctx, []scanner.Host{{Address: "192.0.2.20", State: "up", MAC: "02:00:00:00:00:20", Name: "前门"}, {Address: "192.0.2.3", State: "up"}, {Address: "192.0.2.20", State: "up", Name: "旧点位", MAC: "02:00:00:00:00:21"}}, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		t.Fatal(e)
	}
	r, e = Collect(ctx, db, "验收", "192.0.2.5/24")
	if e != nil || !r.Review.HasContent || r.CIDR != "192.0.2.0/24" || len(r.Assets) != 3 || r.Assets[0].IP != "192.0.2.3" || len(r.Review.Findings) != 2 {
		t.Fatal(r.Review, e)
	}
	if !strings.Contains(r.Review.Findings[0].Issue, "名称") || !strings.Contains(r.Review.Findings[1].Issue, "地址") {
		t.Fatal(r.Review)
	}
}
func TestBoardPersistsInArchiveAndRejectsStaleEdits(t *testing.T) {
	db := reviewStore(t)
	ctx := context.Background()
	r, e := Collect(ctx, db, "东区", "")
	if e != nil {
		t.Fatal(e)
	}
	change := rectify.Edit{Revision: r.Board.Revision, Item: rectify.Item{Place: "=A3", Issue: "<b>光衰异常</b>", Stage: "retest", Owner: "张工"}}
	v, e := ChangeRectifications(ctx, db, change)
	if e != nil || len(v.Items) != 1 {
		t.Fatal(v, e)
	}
	if _, e = ChangeRectifications(ctx, db, change); e == nil {
		t.Fatal("stale update")
	}
	r, e = Collect(ctx, db, "东区", "")
	if e != nil || r.Board.Revision != v.Revision || !r.Review.HasContent {
		t.Fatal(r, e)
	}
	path := filepath.Join(t.TempDir(), "验收.zip")
	if e = Archive(ctx, db, "东区", "", path); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(path)
	f := unzip(t, b)
	if !strings.Contains(string(f["整改与复测.csv"]), "'=A3") || !strings.Contains(string(f["待核对清单.csv"]), "下一步建议") {
		t.Fatal("no protected CSV")
	}
	a := string(f["A4验收单.html"])
	if strings.Contains(a, "<b>光衰异常</b>") || !strings.Contains(a, "&lt;b&gt;光衰异常") || !strings.Contains(a, "整改后复验") {
		t.Fatal("unsafe or incomplete receipt")
	}
	if !strings.Contains(a, `<table class="issues">`) || !strings.Contains(a, "<td>张工</td><td>待复测</td>") ||
		!strings.Contains(a, "登记时间 "+fieldTime(v.Items[0].CreatedAt)) || !strings.Contains(a, "更新时间 "+fieldTime(v.Items[0].UpdatedAt)) {
		t.Fatal("验收单缺少完整的负责人、状态或时间")
	}
	if !strings.Contains(string(f["整改与复测.csv"]), "处理与复测说明,登记时间,更新时间") {
		t.Fatal("验收单排版不能更改导出表格的字段")
	}
	var manifest struct{ Files map[string]string }
	if e = json.Unmarshal(f["校验摘要.json"], &manifest); e != nil || manifest.Files["整改与复测.csv"] != fingerprint(f["整改与复测.csv"]) {
		t.Fatal("digest", e)
	}
	inner := unzip(t, f["工程台账.xlsx"])
	if !strings.Contains(string(inner["xl/workbook.xml"]), "整改与复测") || !strings.Contains(string(inner["xl/sharedStrings.xml"]), "张工") {
		t.Fatal("missing rows")
	}
}
func TestNewDeviceAtSameIPAndWeakEvidence(t *testing.T) {
	ctx := context.Background()
	db := reviewStore(t)
	save := func(id, tm string, hs []scanner.Host) {
		if e := db.SaveScan(ctx, scanner.Report{ID: id, Time: tm, Hosts: hs}); e != nil {
			t.Fatal(e)
		}
	}
	hosts := []scanner.Host{{Address: "192.0.2.2", State: "up", MAC: "02:00:00:00:00:02"}, {Address: "192.0.2.3", State: "up"}, {Address: "192.0.2.4", State: "up", Serial: "deviceA"}, {Address: "192.0.2.5", State: "up"}, {Address: "192.0.2.6", State: "down"}}
	save("one", time.Now().UTC().Format(time.RFC3339Nano), hosts)
	if e := SaveStage(ctx, db, "entry"); e != nil {
		t.Fatal(e)
	}
	hosts[0].MAC = "02-00-00-00-00-12"
	hosts[1].State = "flapping"
	hosts[2].Serial = "deviceB"
	hosts[3].CameraConflict = true
	save("two", time.Now().UTC().Format(time.RFC3339Nano), hosts)
	if e := SaveStage(ctx, db, "exit"); e != nil {
		t.Fatal(e)
	}
	r, e := Collect(ctx, db, "现场", "")
	if e != nil || len(r.Comparison) != 5 || len(r.Review.Findings) != 4 || r.Comparison[0].Result != identityWarning || r.Comparison[2].Result != identityWarning || r.Comparison[3].Result != identityWarning {
		t.Fatal(r.Review, r.Comparison, e)
	}
	if !strings.Contains(r.Review.Findings[1].Issue, "不稳定") {
		t.Fatal(r.Review)
	}
}
func TestStageOrderUsesInstants(t *testing.T) {
	ctx := context.Background()
	db := reviewStore(t)
	for k, at := range map[string]string{"entry": "2026-01-01T00:00:00Z", "exit": "2026-01-01T00:00:00.5Z"} {
		if e := db.PutDocument(ctx, "handover-stage", k, stageView{At: at, States: map[string]string{"192.0.2.3": "在线"}}); e != nil {
			t.Fatal(e)
		}
	}
	r, e := Collect(ctx, db, "现场", "")
	if e != nil || !r.Review.HasComparison || r.Comparison[0].Result != "两次均有响应" {
		t.Fatal(r.Comparison, e)
	}
}

func TestAssetPaperSeparatesLedgerAndExit(t *testing.T) {
	db := reviewStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	hosts := []scanner.Host{
		{Address: "192.0.2.2", State: "up", Name: "地库", MAC: "02:00:00:00:00:02"},
		{Address: "192.0.2.3", State: "up", Name: "南门", MAC: "02:00:00:00:00:03"},
		{Address: "192.0.2.4", State: "up", Name: "小区", MAC: "02:00:00:00:00:04"},
		{Address: "192.0.2.5", State: "up", Name: "西门", MAC: "02:00:00:00:00:05"},
	}
	if _, e := db.Archive(ctx, hosts, now.Format(time.RFC3339Nano)); e != nil {
		t.Fatal(e)
	}
	if e := SaveStage(ctx, db, "entry"); e != nil {
		t.Fatal(e)
	}
	before, e := Collect(ctx, db, "现场", "")
	if e != nil || before.Assets[0].ExitReading != "无有效基线" {
		t.Fatal(e, before.Assets)
	}
	if e := SaveStage(ctx, db, "exit"); e == nil {
		t.Fatal("old inventory accepted as fresh exit readings")
	}
	hosts[0].State = "down"
	hosts[1].State = "flapping"
	hosts[2].MAC = "02:00:00:00:00:14"
	if e := db.SaveScan(ctx, scanner.Report{ID: "new", Time: time.Now().UTC().Format(time.RFC3339Nano), Hosts: hosts[:3]}); e != nil {
		t.Fatal(e)
	}
	if e := SaveStage(ctx, db, "exit"); e != nil {
		t.Fatal(e)
	}
	r, e := Collect(ctx, db, "现场", "")
	if e != nil || len(r.Assets) != 4 {
		t.Fatal(e, r.Assets)
	}
	tables := sheets(r)
	html := string(acceptance(r))
	if len(tables) != 7 || len(tables[6].rows) != 5 || tables[6].name != "进离场对比" {
		t.Fatal("missing before/after table")
	}
	byAddress := map[string]string{"192.0.2.2": "无响应", "192.0.2.3": "响应不稳定", "192.0.2.4": "身份待核对", "192.0.2.5": "未记录"}
	for i, a := range r.Assets {
		want := byAddress[a.IP]
		if a.State != "在线" || a.SeenAt == "" || a.ExitReading != want || tables[0].rows[i+1][11] != want || !strings.Contains(html, want) {
			t.Fatal(a, want)
		}
	}
	if !strings.Contains(html, "台账留存状态与时间") || !strings.Contains(html, "离场地址读数") || !strings.Contains(html, fieldTime(now.Format(time.RFC3339Nano))) {
		t.Fatal("missing provenance on paper")
	}
	if strings.Contains(html, r.EntryAt) || fieldTime("garbage") != "时间待核对" {
		t.Fatal("timestamp display")
	}
}
