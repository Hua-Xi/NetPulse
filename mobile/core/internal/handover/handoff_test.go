package handover

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"netpulse.mobile/internal/rectify"
	"netpulse.mobile/internal/site"
	"strings"
	"testing"
)

func TestFourRealSheets(t *testing.T) {
	p := site.Package{Project: site.Project{ID: "A"}, Assets: []site.Asset{{Device: site.Device{IP: "10.3.1.12", MAC: "00:01:02:03:04:05", Name: "fixture-secret-host", State: "online"}}}, Reservations: []site.Reservation{{IP: "10.3.1.2", Note: "password=top-secret"}}, Graph: site.Graph{Nodes: map[string]site.Node{"switch-asset": {Label: "private cabinet", IP: "10.3.1.3"}}}}
	v := Export{SiteID: "A", CIDR: "10.3.1.0/24", Cameras: []CameraRow{{1, "10.3.1.12", "onvif", 2}}, Measurements: []Observation{{"光功率", "实测损耗 2.8 dB", "12:01"}}}
	for _, share := range []bool{false, true} {
		v.Share = share
		file, e := Book(p, v)
		if e != nil {
			t.Fatal(e)
		}
		zr, e := zip.NewReader(bytes.NewReader(file), int64(len(file)))
		if e != nil {
			t.Fatal(e)
		}
		docs := map[string]string{}
		for _, f := range zr.File {
			r, _ := f.Open()
			xmlBytes, e := io.ReadAll(r)
			r.Close()
			if e != nil {
				t.Fatal(e)
			}
			d := xml.NewDecoder(bytes.NewReader(xmlBytes))
			for {
				_, e = d.Token()
				if e == io.EOF {
					break
				}
				if e != nil {
					t.Fatalf("%s %v", f.Name, e)
				}
			}
			docs[f.Name] = string(xmlBytes)
		}
		if strings.Count(docs["xl/workbook.xml"], "<sheet ") != 4 || strings.Count(docs["xl/worksheets/sheet1.xml"], "<row ") != 256 {
			t.Fatal("unexpected workbook shape")
		}
		for _, name := range []string{"设备与IPAM", "监控点位", "光纤损耗", "拓扑摘要"} {
			if !strings.Contains(docs["xl/workbook.xml"], name) {
				t.Fatal(name)
			}
		}
		cells := docs["xl/sharedStrings.xml"]
		if !strings.Contains(cells, "实测损耗 2.8 dB") || !strings.Contains(cells, "onvif") || strings.Contains(cells, "top-secret") {
			t.Fatalf("missing data or credential")
		}
		for _, id := range []string{"10.3.1.12", "fixture-secret-host", "private cabinet"} {
			if strings.Contains(cells, id) == share {
				t.Fatal("external masking", id, share)
			}
		}
	}
	v.SiteID = "other"
	if _, e := Book(p, v); e == nil {
		t.Fatal("stale site")
	}
}

func TestLocalFollowUpSheetProtectsFreeText(t *testing.T) {
	items := []rectify.Item{{Stage: "done", Place: "东门机房", Owner: "现场甲", Proof: "实测三分钟", Issue: "图像不清晰"}}
	for _, v := range []Export{{}, {Share: true}, {Masked: true}} {
		b, e := BookWithIssues(site.Package{}, v, items)
		if e != nil {
			t.Fatal(e)
		}
		z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if e != nil {
			t.Fatal(e)
		}
		var text string
		for _, f := range z.File {
			rc, e := f.Open()
			if e != nil {
				t.Fatal(e)
			}
			raw, e := io.ReadAll(rc)
			rc.Close()
			if e != nil {
				t.Fatal(e)
			}
			text += string(raw)
		}
		if !strings.Contains(text, "整改与复测") || !strings.Contains(text, "已复测通过") {
			t.Fatal("missing evidence")
		}
		for _, field := range []string{"东门机房", "现场甲", "实测三分钟", "图像不清晰"} {
			if strings.Contains(text, field) == (v.Share || v.Masked) {
				t.Fatal("unexpected disclosure or data loss", field)
			}
		}
	}
}
