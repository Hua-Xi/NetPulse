package cctvprov

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPreviewAndConflicts(t *testing.T) {
	ds := []Device{{IP: "192.168.4.10", MAC: "74:39:89:00:11:22"}, {IP: "192.168.4.11"}}
	c := Change{StartIP: "192.168.4.100", Mask: "255.255.255.0", CSV: "IP/MAC,点位名称\n74-39-89-00-11-22,楼梯口\n192.168.4.11,东门"}
	p, e := Preview(ds, c, nil)
	if e != nil || p.ops[1].change.StartIP != "192.168.4.101" || p.ops[0].change.Name != "楼梯口" {
		t.Fatal(p, e)
	}
	for _, start := range []string{"192.168.4.254", "192.168.4.11", "192.168.4.99", "0"} {
		bad := c
		bad.StartIP = start
		if _, e := Preview(ds, bad, map[string]bool{"192.168.4.100": true}); e == nil {
			t.Error(start)
		}
	}
	for _, input := range []string{"a,b,c", "notip,name", "192.168.4.10,name\n192.168.4.10,other"} {
		bad := c
		bad.CSV = input
		if _, e := Preview(ds, bad, nil); e == nil {
			t.Error(input)
		}
	}
	d := ds[0]
	d.SubRTSP = "rtsp://admin:secret@192.168.4.10/main"
	if _, e := Preview([]Device{d}, c, nil); e == nil {
		t.Fatal("userinfo accepted")
	}
	encoded, _ := json.Marshal(Credentials{"admin", "hidden-key", "new-key"})
	if string(encoded) != "{}" {
		t.Fatal("credentials exported")
	}
	jsonPlan, _ := json.Marshal(p)
	var untrusted Plan
	json.Unmarshal(jsonPlan, &untrusted)
	if _, e := Apply(context.Background(), untrusted, nil, nil); e == nil {
		t.Fatal("deserialized plan trusted")
	}
}
func TestMockProvision(t *testing.T) {
	for _, vendor := range []string{"onvif", "hikvision", "dahua"} {
		t.Run(vendor, func(t *testing.T) {
			var hits []string
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				hits = append(hits, r.Method+" "+r.URL.Path)
				if vendor == "dahua" {
					if r.URL.Query().Get("ChannelTitle[0].Name") != "东门" || r.URL.Query().Get("VideoWidget[0].TimeTitle.EncodeBlend") != "false" {
						t.Error(r.URL.Query())
					}
					fmt.Fprint(w, "OK")
					return
				}
				if vendor == "hikvision" {
					if r.Method == "GET" {
						fmt.Fprint(w, "<VideoOverlay><channelNameOverlay><name>门</name></channelNameOverlay><dateTimeOverlay><enabled>true</enabled></dateTimeOverlay><vendorExt>keep</vendorExt></VideoOverlay>")
					} else {
						if !strings.Contains(string(b), "<name>东门</name>") || !strings.Contains(string(b), "<vendorExt>keep</vendorExt>") {
							t.Error(string(b))
						}
						fmt.Fprint(w, "<ResponseStatus><statusCode>1</statusCode></ResponseStatus>")
					}
					return
				}
				action := r.Header.Get("Content-Type")
				if !strings.Contains(action, "SetDNS") || !strings.Contains(string(b), "<tt:IPv4Address>192.168.4.1") || strings.Contains(string(b), "secret123") {
					t.Error("bad WS request")
				}
				fmt.Fprint(w, "<Envelope><Body><SetDNSResponse/></Body></Envelope>")
			}))
			defer s.Close()
			off := false
			c := Change{Name: "东门", TimeOSD: &off}
			if vendor == "onvif" {
				c = Change{DNS: "192.168.4.1"}
			}
			d := Device{IP: "127.0.0.1", BaseURL: s.URL, Vendor: vendor}
			p, e := Preview([]Device{d}, c, nil)
			if e != nil {
				t.Fatal(e)
			}
			p.Rows = nil
			var logged []Result
			rs, e := Apply(context.Background(), p, func(Device) (Credentials, error) { return Credentials{"admin", "secret123", ""}, nil }, func(r Result) error { logged = append(logged, r); return nil })
			if e != nil || !rs[0].OK || len(hits) == 0 || len(logged) != 1 {
				t.Fatal(rs, e)
			}
			b, _ := json.Marshal(logged)
			if bytes.Contains(b, []byte("secret123")) {
				t.Fatal("logged secret")
			}
		})
	}
}
func TestRecoveryZip(t *testing.T) {
	file := RecoveryFile{"192.168.1.5", "CAM-123", []byte("<Challenge>opaque-bytes</Challenge>")}
	var b bytes.Buffer
	if e := PackRecovery(&b, []RecoveryFile{file}); e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if e != nil || z.File[0].Name != "192.168.1.5/CAM-123.xml" {
		t.Fatal(e)
	}
	file.Serial = "../invalid"
	if PackRecovery(io.Discard, []RecoveryFile{file}) == nil {
		t.Fatal("traversal")
	}
	file.Serial = "ok"
	file.XML = []byte("<x/><y/>")
	if PackRecovery(io.Discard, []RecoveryFile{file}) == nil {
		t.Fatal("invalid xml")
	}
}
func TestRefuseRedirectAndFault(t *testing.T) {
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request at another host") }))
	defer second.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, second.URL, 307)
			return
		}
		fmt.Fprint(w, "<Envelope><Fault>secret123</Fault></Envelope>")
	}))
	defer s.Close()
	d := Device{IP: "127.0.0.1", BaseURL: s.URL}
	if _, e := Fetch(context.Background(), d, Credentials{}, "GET", "/redirect", "", nil, 100); e == nil {
		t.Fatal("followed redirect")
	}
	if _, e := soap(context.Background(), d, Credentials{}, "/", devNS, "SetDNS", ""); e == nil || strings.Contains(e.Error(), "secret123") {
		t.Fatal(e)
	}
}
