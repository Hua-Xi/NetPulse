package cctv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"netpulse.mobile/internal/cctvguard"
	"netpulse.mobile/internal/nvr"
	"netpulse.mobile/internal/site"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func call(t *testing.T, s *Service, path string, p any) (any, error) {
	t.Helper()
	body, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	return s.Handle(httptest.NewRequest("POST", "/api/cctv/"+path, bytes.NewReader(body)), path)
}
func local() *Service { s := New(); s.allowLocal = true; cctvguard.Unlock("127.0.0.1"); return s }
func jpegBody(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if e := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3)), nil); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestSOAPCamera(t *testing.T) {
	photo := jpegBody(t)
	var flip atomic.Bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/snap" {
			w.Write(photo)
			return
		}
		b, _ := io.ReadAll(r.Body)
		if bytes.Contains(b, []byte("camera-secret")) || !bytes.Contains(b, []byte("PasswordDigest")) {
			t.Error("invalid WSSE")
		}
		body := string(b)
		resp := ""
		switch {
		case strings.Contains(body, "<m:GetCapabilities>"):
			resp = fmt.Sprintf("<GetCapabilitiesResponse><Capabilities><Media><XAddr>%s/media</XAddr></Media><Imaging><XAddr>%s/img</XAddr></Imaging><PTZ><XAddr>%s/ptz</XAddr></PTZ></Capabilities></GetCapabilitiesResponse>", server.URL, server.URL, server.URL)
		case strings.Contains(body, "<m:GetProfiles>"):
			resp = `<GetProfilesResponse><Profiles token="profile1"><VideoSourceConfiguration token="sourceCfg"><SourceToken>src</SourceToken></VideoSourceConfiguration></Profiles></GetProfilesResponse>`
		case strings.Contains(body, "<m:GetSnapshotUri>"):
			resp = "<GetSnapshotUriResponse><MediaUri><Uri>" + server.URL + "/snap</Uri></MediaUri></GetSnapshotUriResponse>"
		case strings.Contains(body, "<m:RelativeMove>"):
			if !strings.Contains(body, `x="-0.1"`) {
				t.Error("zoom distance")
			}
			resp = "<RelativeMoveResponse/>"
		case strings.Contains(body, "<m:SetImagingSettings>"):
			if !strings.Contains(body, "AUTO") {
				t.Error("missing focus")
			}
			resp = "<SetImagingSettingsResponse/>"
		case strings.Contains(body, "<m:GetVideoSourceConfiguration>"):
			resp = `<m:GetVideoSourceConfigurationResponse><m:Configuration token="sourceCfg"><tt:Extension><tt:Rotate><tt:Mode>OFF</tt:Mode><tt:Degree>0</tt:Degree></tt:Rotate></tt:Extension><v:Custom>keep</v:Custom></m:Configuration></m:GetVideoSourceConfigurationResponse>`
		case strings.Contains(body, "<m:SetVideoSourceConfiguration>"):
			if !strings.Contains(body, ">180</tt:Degree>") || !strings.Contains(body, "<v:Custom>keep") || !strings.Contains(body, `xmlns:v="urn:vendor"`) {
				t.Error("configuration damaged")
			}
			flip.Store(true)
			resp = "<SetVideoSourceConfigurationResponse/>"
		default:
			t.Errorf("unexpected ONVIF operation %s", r.URL.Path)
		}
		fmt.Fprint(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:m="http://www.onvif.org/ver10/media/wsdl" xmlns:tt="http://www.onvif.org/ver10/schema" xmlns:v="urn:vendor"><s:Body>`+resp+"</s:Body></s:Envelope>")
	}))
	defer server.Close()
	s := local()
	d := Device{URL: server.URL, Vendor: "onvif", User: "camera-user", Password: "camera-secret"}
	v, e := call(t, s, "snapshot", map[string]any{"device": d})
	if e != nil || !strings.HasPrefix(fmt.Sprint(v), "map[image:data:image/jpeg;base64,") {
		t.Fatalf("snapshot %v", e)
	}
	for _, action := range []string{"zoomOut", "focus", "flip"} {
		if _, e := call(t, s, "lens", map[string]any{"device": d, "action": action, "confirmed": true}); e != nil {
			t.Fatal(action, e)
		}
	}
	if !flip.Load() {
		t.Fatal("missing rotate")
	}
}
func TestVendorInventory(t *testing.T) {
	var vendor atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Errorf("write in inventory")
		}
		switch r.URL.Path {
		case "/ISAPI/ContentMgmt/InputProxy/channels/status":
			fmt.Fprint(w, "<InputProxyChannelStatusList><InputProxyChannelStatus><id>4</id><online>false</online><name>门口</name></InputProxyChannelStatus></InputProxyChannelStatusList>")
		case "/ISAPI/ContentMgmt/InputProxy/channels":
			fmt.Fprint(w, `<InputProxyChannelList><InputProxyChannel><id>4</id><sourceInputPortDescriptor><ipAddress>10.0.2.2</ipAddress></sourceInputPortDescriptor></InputProxyChannel></InputProxyChannelList>`)
		case "/ISAPI/Streaming/channels":
			fmt.Fprint(w, `<StreamingChannelList><StreamingChannel><id>401</id><Video><videoCodecType>H.264</videoCodecType><constantBitRate>6000</constantBitRate></Video></StreamingChannel></StreamingChannelList>`)
		case "/ISAPI/ContentMgmt/Storage/hdd":
			fmt.Fprint(w, "<hddList><hdd><id>1</id><status>ok</status><capacity>1000</capacity><freeSpace>120</freeSpace></hdd></hddList>")
		case "/cgi-bin/configManager.cgi":
			fmt.Fprint(w, "table.ChannelTitle[0].Name=门口\n")
		case "/cgi-bin/LogicDeviceManager.cgi":
			fmt.Fprint(w, "states[0].channel=0\nstates[0].connectionState=Connected\n")
		case "/cgi-bin/storageDevice.cgi":
			fmt.Fprint(w, "list[0].Name=/dev/sda\nlist[0].State=Running\nlist[0].Detail[0].TotalBytes=10000\nlist[0].Detail[0].FreeBytes=120\n")
		case "/ISAPI/System/Network/EHome", "/ISAPI/System/Network/ISUP", "/ISAPI/System/Network/GB28181Service", "/ISAPI/System/Network/EZVIZ", "/ISAPI/ContentMgmt/record/tracks", "/ISAPI/System/time", "/cgi-bin/global.cgi":
			w.WriteHeader(http.StatusNotFound)
		default:
			t.Errorf("wrong path %s", r.URL.Path)
		}
		vendor.Add(1)
	}))
	defer server.Close()
	s := local()
	for _, v := range []string{"hikvision", "dahua"} {
		r, e := call(t, s, "nvr", map[string]any{"device": Device{URL: server.URL, Vendor: v}})
		if e != nil {
			t.Fatal(e)
		}
		data := r.(nvr.Report)
		if len(data.Channels) != 1 || data.Channels[0].Name != "门口" || len(data.Disks) != 1 || data.Disks[0].Free == "" || (v == "dahua" && data.Channels[0].Status != "在线") || (v == "hikvision" && data.Channels[0].Status != "离线") {
			t.Fatal(data)
		}
	}
	if vendor.Load() != 19 {
		t.Fatal(vendor.Load())
	}
}
func TestLockoutSerializesPolling(t *testing.T) {
	var requests, creds atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if _, _, ok := r.BasicAuth(); ok {
			creds.Add(1)
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
		w.WriteHeader(401)
	}))
	defer server.Close()
	s := local()
	d := Device{URL: server.URL, Vendor: "dahua", User: "operator", Password: "secret"}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := call(t, s, "snapshot", map[string]any{"device": d}); e == nil {
				t.Error("auth should fail")
			}
		}()
	}
	wg.Wait()
	if requests.Load() != 2 || creds.Load() != 1 {
		t.Fatal(requests.Load(), creds.Load())
	}
	if _, e := cctvguard.Acquire(context.Background(), "127.0.0.1"); e == nil {
		t.Fatal("RTSP guard bypass")
	}
	if _, e := call(t, s, "unlock", map[string]any{"device": d}); e == nil {
		t.Error("unconfirmed unlock")
	}
	if _, e := call(t, s, "unlock", map[string]any{"device": d, "confirmed": true}); e != nil {
		t.Fatal(e)
	}
}
func TestPreviewApplyPreservesConfigAndSecrets(t *testing.T) {
	const secret = "camera-secret-753"
	const user = "u-field-753"
	var writes atomic.Int32
	var current atomic.Value
	current.Store("原名")
	var bodyPut atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok {
			w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
			w.WriteHeader(401)
			return
		}
		if u != user || p != secret {
			t.Error("wrong credentials")
		}
		switch r.Method {
		case "GET":
			fmt.Fprintf(w, "<DeviceInfo><deviceName>%s</deviceName><custom>preserve</custom></DeviceInfo>", current.Load())
		case "PUT":
			b, _ := io.ReadAll(r.Body)
			bodyPut.Store(string(b))
			writes.Add(1)
			fmt.Fprint(w, "<ResponseStatus><statusCode>1</statusCode></ResponseStatus>")
		default:
			t.Error("wrong method")
		}
	}))
	defer server.Close()
	s := local()
	store, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	d := Device{URL: server.URL, Vendor: "hikvision", User: user, Password: secret}
	preview := func() string {
		v, e := call(t, s, "preview", map[string]any{"changes": []change{{d, "name", "A&B"}}})
		if e != nil {
			t.Fatal(e)
		}
		buf, _ := json.Marshal(v)
		if bytes.Contains(buf, []byte(secret)) || bytes.Contains(buf, []byte(user)) || !bytes.Contains(buf, []byte("原名")) {
			t.Fatal("preview leaked secrets or lacked before value")
		}
		return v.(map[string]any)["id"].(string)
	}
	id := preview()
	if _, e := call(t, s, "apply", map[string]any{"id": id}); e == nil || writes.Load() != 0 {
		t.Fatal("write before confirmation")
	}
	accept := func(id string) []result {
		v, e := call(t, s, "apply", map[string]any{"id": id, "confirmed": true})
		if e != nil {
			t.Fatal(e)
		}
		return v.(map[string]any)["results"].([]result)
	}
	if !accept(id)[0].OK || writes.Load() != 1 || !strings.Contains(bodyPut.Load().(string), "<deviceName>A&amp;B</deviceName><custom>preserve</custom>") {
		t.Fatal("bad PUT")
	}
	if _, e := call(t, s, "apply", map[string]any{"id": id, "confirmed": true}); e == nil {
		t.Fatal("replayed plan")
	}
	id = preview()
	current.Store("changed")
	if accept(id)[0].OK || writes.Load() != 1 {
		t.Fatal("overwrote changed value")
	}
	data := store.Export()
	if bytes.Contains(data, []byte(secret)) || bytes.Contains(data, []byte(user)) {
		t.Fatal("交接包包含设备凭据")
	}
}
func TestDahuaSetConfig(t *testing.T) {
	var written atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch q.Get("action") {
		case "getConfig":
			fmt.Fprint(w, "table.ChannelTitle[1].Name=原点位\n")
		case "setConfig":
			if q.Get("ChannelTitle[1].Name") != "西门&车库" {
				t.Error("config encoding")
			}
			written.Store(true)
			fmt.Fprint(w, "OK")
		default:
			t.Error("wrong action")
		}
	}))
	defer server.Close()
	s := local()
	c := Device{URL: server.URL, Vendor: "dahua", Channel: 2}
	v, e := call(t, s, "preview", map[string]any{"changes": []change{{c, "osd", "西门&车库"}}})
	if e != nil {
		t.Fatal(e)
	}
	if written.Load() {
		t.Fatal("premature write")
	}
	v, e = call(t, s, "apply", map[string]any{"id": v.(map[string]any)["id"], "confirmed": true})
	if e != nil || !written.Load() {
		t.Fatal(e, v)
	}
}
func TestRejectedEndpoints(t *testing.T) {
	for _, url := range []string{"http://127.0.0.1", "http://user:password@192.168.0.2", "https://example.org", "ftp://192.168.1.4"} {
		d := Device{URL: url, Vendor: "dahua"}
		if _, e := d.open(false); e == nil {
			t.Fatal(url)
		}
	}
}
func TestDahuaUnsupportedStateIsUnknown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cgi-bin/configManager.cgi":
			fmt.Fprint(w, "table.ChannelTitle[0].Name=大门")
		case "/cgi-bin/storageDevice.cgi":
			fmt.Fprint(w, "list[0].State=Normal")
		default:
			fmt.Fprint(w, "Error\nNot supported")
		}
	}))
	defer server.Close()
	s := local()
	v, e := call(t, s, "nvr", map[string]any{"device": Device{URL: server.URL, Vendor: "dahua"}})
	if e != nil {
		t.Fatal(e)
	}
	report := v.(nvr.Report)
	if report.Channels[0].Status != "未知" || len(report.Warnings) == 0 {
		t.Fatal(report)
	}
}
func TestUnreachableSnapshotCannotForwardCredentials(t *testing.T) {
	var tries atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { tries.Add(1) }))
	defer other.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) }))
	defer server.Close()
	c, e := (Device{URL: server.URL, User: "operator", Password: "secret", Vendor: "hikvision"}).open(true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.snapshot(context.Background()); e == nil {
		t.Fatal("redirect accepted")
	}
	if _, e = c.request(context.Background(), "GET", other.URL, "", nil, 64); e == nil {
		t.Fatal("external URL accepted")
	}
	if tries.Load() != 0 {
		t.Fatal(tries.Load())
	}
}
func TestExplicitLockedChallengeStopsImmediately(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("WWW-Authenticate", `Basic realm="c"`)
		w.WriteHeader(401)
		fmt.Fprint(w, "<status>userLocked</status>")
	}))
	defer srv.Close()
	s := local()
	d := Device{URL: srv.URL, User: "u", Password: "p", Vendor: "dahua"}
	for i := 0; i < 2; i++ {
		if _, e := call(t, s, "snapshot", map[string]any{"device": d}); e == nil {
			t.Error("blocked")
		}
	}
	if attempts.Load() != 1 {
		t.Fatal(attempts.Load())
	}
	cctvguard.Unlock("127.0.0.1")
}
func TestEmptyVendorXML(t *testing.T) {
	b, e := modify([]byte(`<config><name x="y"/><other>keep</other></config>`), "config", "name", "A&B")
	if e != nil || string(b) != `<config><name x="y">A&amp;B</name><other>keep</other></config>` {
		t.Fatal(string(b), e)
	}
}
func TestDigestChallengeUsesRequestURI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.Header.Get("Authorization")
		if v == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="camera", nonce="n1", qop="auth", algorithm=SHA-256`)
			w.WriteHeader(401)
			return
		}
		m := map[string]string{}
		for _, pair := range pairs.FindAllStringSubmatch(v, -1) {
			s := pair[2]
			if s == "" {
				s = pair[3]
			}
			m[pair[1]] = s
		}
		hash := func(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
		expected := hash(hash("u:camera:p") + ":n1:" + m["nc"] + ":" + m["cnonce"] + ":auth:" + hash("GET:"+r.URL.RequestURI()))
		if m["response"] != expected || m["uri"] != r.URL.RequestURI() || m["nc"] != "00000001" {
			t.Error("invalid digest")
		}
		fmt.Fprint(w, "OK")
	}))
	defer srv.Close()
	c, e := (Device{URL: srv.URL, Vendor: "dahua", User: "u", Password: "p"}).open(true)
	if e != nil {
		t.Fatal(e)
	}
	b, e := c.request(context.Background(), "GET", "/cgi-bin/test?channel=2", "", nil, 1024)
	if e != nil || string(b) != "OK" {
		t.Fatal(string(b), e)
	}
}

func TestReplacementKeepsTemporaryAddressOnTemplateFailure(t *testing.T) {
	var ipWrites atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ISAPI/System/deviceInfo":
			if r.Method == "PUT" {
				http.Error(w, "write rejected", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, "<DeviceInfo><deviceName>备用机</deviceName></DeviceInfo>")
		case "/ISAPI/System/Network/interfaces/1/ipAddress":
			if r.Method == "PUT" {
				ipWrites.Add(1)
			}
			fmt.Fprint(w, "<IPAddress><addressingType>static</addressingType><ipAddress>192.168.1.90</ipAddress></IPAddress>")
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	service := local()
	d := Device{URL: server.URL, Vendor: "hikvision"}
	plan, err := call(t, service, "preview", map[string]any{
		"replacement": true,
		"changes":     []change{{d, "name", "门岗"}, {d, "ip", "192.168.1.20"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := call(t, service, "apply", map[string]any{"id": plan.(map[string]any)["id"], "confirmed": true})
	if err != nil {
		t.Fatal(err)
	}
	results := got.(map[string]any)["results"].([]result)
	if ipWrites.Load() != 0 || len(results) != 2 || results[0].OK || results[1].OK || !strings.Contains(results[1].Error, "临时 IP") {
		t.Fatalf("IP writes=%d, results=%+v", ipWrites.Load(), results)
	}
}

func TestRebootConfirmationAndSingleVendorWrite(t *testing.T) {
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ISAPI/System/deviceInfo":
			if r.Header.Get("Authorization") != "" || r.Method != "GET" {
				t.Error("expected a read-only challenge")
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
			w.WriteHeader(401)
		case "/ISAPI/System/reboot":
			user, password, ok := r.BasicAuth()
			if !ok || user != "admin" || password != "test" || r.Method != "PUT" {
				t.Error("expected authenticated write")
			}
			writes.Add(1)
			fmt.Fprint(w, "<ResponseStatus><statusCode>1</statusCode></ResponseStatus>")
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	svc := local()
	d := Device{URL: server.URL + "/", Vendor: "hikvision", User: "admin", Password: "test"}
	if _, err := call(t, svc, "reboot", map[string]any{"devices": []Device{d}}); err == nil {
		t.Fatal("missing confirmation accepted")
	}
	response, err := call(t, svc, "reboot", map[string]any{"devices": []Device{d, d}, "confirmed": true})
	if err != nil {
		t.Fatal(err)
	}
	rows := response.(map[string]any)["results"].([]result)
	if len(rows) != 1 || !rows[0].OK || writes.Load() != 1 {
		t.Fatal(rows, writes.Load())
	}
}

func TestRebootDahuaAndONVIFWire(t *testing.T) {
	for _, vendor := range []string{"dahua", "onvif"} {
		t.Run(vendor, func(t *testing.T) {
			var writes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if vendor == "dahua" {
					if r.URL.Path != "/cgi-bin/magicBox.cgi" {
						t.Error(r.URL.Path)
						w.WriteHeader(404)
						return
					}
					switch r.URL.Query().Get("action") {
					case "getSystemInfo":
						w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
						w.WriteHeader(401)
					case "reboot":
						u, p, ok := r.BasicAuth()
						if !ok || u != "admin" || p != "test" || r.Method != "GET" {
							t.Error("request not authorized")
						}
						writes.Add(1)
						fmt.Fprint(w, "OK")
					default:
						t.Error("unexpected action")
						w.WriteHeader(404)
					}
					return
				}
				body, _ := io.ReadAll(r.Body)
				if r.URL.Path != "/onvif/device_service" || r.Method != "POST" || !bytes.Contains(body, []byte("SystemReboot")) ||
					!bytes.Contains(body, []byte("UsernameToken")) {
					t.Error("unexpected ONVIF request")
					w.WriteHeader(400)
					return
				}
				writes.Add(1)
				fmt.Fprint(w, `<Envelope><Body><SystemRebootResponse><Message>OK</Message></SystemRebootResponse></Body></Envelope>`)
			}))
			defer srv.Close()
			d := Device{URL: srv.URL, Vendor: vendor, User: "admin", Password: "test"}
			reply, err := call(t, local(), "reboot", map[string]any{"confirmed": true, "devices": []Device{d}})
			if err != nil {
				t.Fatal(err)
			}
			rows := reply.(map[string]any)["results"].([]result)
			if len(rows) != 1 || !rows[0].OK || writes.Load() != 1 {
				t.Fatal(rows, writes.Load())
			}
		})
	}
}

func TestHikDHCPUsesISAPIPlanAndPreservesAddress(t *testing.T) {
	const saved = `<IPAddress><addressingType>dynamic</addressingType><ipAddress>192.168.1.90</ipAddress><subnetMask>255.255.255.0</subnetMask><ipVersion>dual</ipVersion></IPAddress>`
	var writes atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != hikIPAddressPath {
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		if r.Method == http.MethodGet {
			fmt.Fprint(w, saved)
			return
		}
		writes.Add(1)
		b, _ := io.ReadAll(r.Body)
		if string(b) != strings.Replace(saved, "dynamic", "static", 1) {
			t.Errorf("incorrect network payload %q", b)
		}
		fmt.Fprint(w, `<ResponseStatus><statusCode>1</statusCode></ResponseStatus>`)
	}))
	defer server.Close()
	service := local()
	d := Device{URL: server.URL, Vendor: "hikvision"}
	plan, err := call(t, service, "preview", map[string]any{"changes": []change{{d, "dhcp", "static"}}})
	if err != nil || writes.Load() != 0 {
		t.Fatal(plan, err)
	}
	id := plan.(map[string]any)["id"].(string)
	out, err := call(t, service, "apply", map[string]any{"id": id, "confirmed": true})
	if err != nil || writes.Load() != 1 || !out.(map[string]any)["results"].([]result)[0].OK {
		t.Fatal(out, err)
	}
}

func TestNVRSingleCredentialAttempt(t *testing.T) {
	cctvguard.Unlock("127.0.0.1")
	defer cctvguard.Unlock("127.0.0.1")
	for _, status := range []int{401, 403} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			cctvguard.Unlock("127.0.0.1")
			var attempts, requests atomic.Int32
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if _, _, ok := r.BasicAuth(); ok {
					attempts.Add(1)
					w.WriteHeader(status)
					return
				}
				w.Header().Set("WWW-Authenticate", `Basic realm="read-only"`)
				w.WriteHeader(http.StatusUnauthorized)
			}))
			defer h.Close()
			_, err := call(t, local(), "nvr", map[string]any{"device": Device{URL: h.URL, Vendor: "hikvision", User: "site", Password: "wrong"}})
			if err == nil || attempts.Load() != 1 || requests.Load() != 2 {
				t.Fatalf("%v credentials=%d requests=%d", err, attempts.Load(), requests.Load())
			}
		})
	}
}
