// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"net/netip"
	"netpulse.mobile/internal/lanbench"
	"netpulse.mobile/internal/nvrmetrics"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSentinelCompressedDayAndCorrelation(t *testing.T) {
	at := time.Unix(1800000000, 0)
	c := newCollector("site", "10.0.0.1", SentinelConfig{Targets: []Target{{"10.0.0.2", Access}, {"10.0.0.3", Core}}}, at)
	ok := Point{OK: true, RTT: 25}
	spike := Point{OK: true, RTT: 90}
	loss := Point{}
	for i := 0; i < 24*60*12; i++ {
		if c.observe(at, Frame{ok, ok}) {
			t.Fatal("normal sample persisted")
		}
		at = at.Add(5 * time.Second)
	}
	if len(c.Events) != 0 || c.Stats[0].P95 != 25 {
		t.Fatal(c.SentinelView)
	}
	c.observe(at, Frame{Point{OK: true, RTT: 80}, ok})
	c.observe(at.Add(time.Second), Frame{loss, ok})
	c.observe(at.Add(6*time.Second), Frame{ok, spike})
	e := c.Events[0]
	if len(e.Groups) != 2 || len(e.Sync) != 0 {
		t.Fatal("asynchronous groups", e)
	}
	c.observe(at.Add(11*time.Second), Frame{loss, spike})
	c.observe(at.Add(16*time.Second), Frame{Point{Unknown: true}, ok})
	if c.Events[0].Recovered != 0 {
		t.Fatal("unknown isn't recovery")
	}
	if !c.observe(at.Add(21*time.Second), Frame{ok, ok}) {
		t.Fatal("missing recovery checkpoint")
	}
	c.observe(at.Add(25*time.Second), Frame{loss, ok})
	if c.Total != 1 || c.Events[0].Peak != 90 || c.Events[0].PeakLoss != 50 || len(c.Events[0].Sync) != 1 || len(c.Events[0].Overlaps) != 1 || c.Events[0].Overlaps[0].First != at.Add(11*time.Second).UnixMilli() || c.Events[0].Start != at.Add(time.Second).UnixMilli() {
		t.Fatal(c.Events)
	}
	c.observe(at.Add(30*time.Second), Frame{ok, ok})
	c.observe(at.Add(time.Minute), Frame{loss, loss})
	if c.Total != 2 || c.Events[1].PeakLoss != 100 {
		t.Fatal(c.Events)
	}
}
func TestSentinelRestoreBoundedAndStop(t *testing.T) {
	root := t.TempDir()
	m := &Sentinel{}
	called := make(chan struct{}, 1)
	cfg := SentinelConfig{Targets: []Target{{"10.0.0.2", Access}}, Interval: 5}
	if err := m.Start(root, "site", "10.0.0.1", cfg, func(context.Context, string) Point { called <- struct{}{}; return Point{} }); err != nil {
		t.Fatal(err)
	}
	<-called
	deadline := time.Now().Add(2 * time.Second)
	for {
		v, _ := m.View(root, "site", "10.0.0.1")
		if v.Total == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no sample")
		}
		time.Sleep(time.Millisecond)
	}
	m.Stop(false)
	v, e := (&Sentinel{}).View(root, "site", "10.0.0.1")
	if e != nil || v.Running || v.Total != 1 || len(v.Events) != 1 || v.Events[0].Recovered != 0 {
		t.Fatal(v, e)
	}
	other, _ := m.View(root, "site", "10.1.0.1")
	if other.Started != 0 {
		t.Fatal("mixed sites")
	}
	files, _ := os.ReadDir(sentinelDir(root, "site"))
	if len(files) != 2 || filepath.Base(slot("", 1)) != filepath.Base(slot("", maxEvents+1)) {
		t.Fatal(files)
	}
}
func TestPlatformFormatsOwnershipAndHTML(t *testing.T) {
	csv := []byte("设备IP,点位名称,序列号,所属录像机,所属平台,密码\n10.0.0.2,<屋顶>,ABC123456,10.0.0.8,10.0.0.77,do-not-export\n10.0.0.6,历史点,DEF123456,,,\n")
	gbk, _ := simplifiedchinese.GBK.NewEncoder().Bytes(csv)
	for _, data := range [][]byte{csv, gbk} {
		v, e := ImportPlatform(data)
		if e != nil || len(v) != 2 || v[0].Name != "<屋顶>" {
			t.Fatal(v, e)
		}
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	files := map[string]string{"xl/workbook.xml": `<workbook xmlns:r="r"><sheets><sheet r:id="r1"/></sheets></workbook>`, "xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="worksheets/custom.xml"/></Relationships>`, "xl/sharedStrings.xml": `<sst><si><r><t>设备</t></r><r><t>IP</t></r></si></sst>`, "xl/worksheets/custom.xml": `<worksheet><sheetData><row><c r="C1" t="s"><v>0</v></c></row><row><c r="C2" t="inlineStr"><is><t>10.0.0.2</t></is></c></row></sheetData></worksheet>`}
	for k, v := range files {
		w, _ := z.Create(k)
		fmt.Fprint(w, v)
	}
	z.Close()
	v, e := ImportPlatform(b.Bytes())
	if e != nil || len(v) != 1 || v[0].IP != "10.0.0.2" {
		t.Fatal(v, e)
	}
	r := &Result{Verdict: "需核对", Observations: []ObservedDevice{{IP: "10.0.0.2", Kind: "摄像机"}, {IP: "10.0.0.3", Kind: "摄像机"}, {IP: "10.0.0.4", Kind: "电脑"}, {IP: "10.0.0.5", Kind: "摄像机", Open: []int{9100}}}, Recorders: []Recorder{{IP: "10.0.0.10", OnlineChannels: []string{"1"}, Streams: nvrmetrics.Summary{Depth: &nvrmetrics.Depth{Platforms: []nvrmetrics.Platform{{Protocol: "ISUP", State: "启用", Host: "10.0.0.7"}}}, Streams: []nvrmetrics.Stream{{ID: "1", IP: "10.0.0.2"}}}}}}
	m := Manager{network: reportRun{"site", "10.0.0.1", netip.MustParsePrefix("10.0.0.0/24").String(), 1000, r}}
	a, e := m.Platform("site", "10.0.0.1", csv)
	if e != nil || len(a.Rows) != 4 || slices.ContainsFunc(a.Rows, func(v Discrepancy) bool { return v.IP == "10.0.0.5" || v.IP == "10.0.0.4" }) {
		t.Fatal(a, e)
	}
	for _, masked := range []bool{false, true} {
		h, e := m.HTML("site", "10.0.0.1", masked, SentinelView{Started: 1000, Total: 1, Events: []Incident{{Devices: []string{"10.0.0.11"}}}}, lanbench.ClientStatus{})
		if e != nil || strings.Contains(h, "do-not-export") || strings.Contains(h, "http://") || strings.Contains(h, "https://") || strings.Contains(h, "<屋顶>") || strings.Contains(h, "ABC123456") == masked || strings.Contains(h, "&lt;屋顶&gt;") == masked || !strings.Contains(h, "10.0.0.11") {
			t.Fatal("report privacy, escaping or sentinel", e)
		}
	}
	if _, e = m.HTML("other", "10.0.0.1", false, SentinelView{}, lanbench.ClientStatus{}); e == nil {
		t.Fatal("report from another site")
	}
	if !isRecorderSeries("DS-7816NB-K2") || !isRecorderSeries("DS-8616") || isRecorderSeries("DS-2CD") {
		t.Fatal("recorder prefixes")
	}
	if _, e = ImportPlatform(make([]byte, MaxPlatformBytes+1)); e == nil || errors.Is(e, context.Canceled) {
		t.Fatal("input limit")
	}
}
