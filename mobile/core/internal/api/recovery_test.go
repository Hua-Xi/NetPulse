package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/recovery"
	"netpulse.mobile/internal/site"
)

func TestMaterialRequestBoundToTheCatalogSession(t *testing.T) {
	const adapter = "bench0"
	const source = "10.1.2.5"
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	s := New("localhost", "local", st)
	defer s.Close()
	if e = s.net.SetNative(network.Links{Interfaces: []network.Interface{{Name: adapter, IP: source, Prefix: 24, NetworkID: "field", Transport: "ethernet"}}}); e != nil {
		t.Fatal(e)
	}
	raw := []byte("<Official>sample</Official>")
	digest := sha256.Sum256(raw)
	item := lanlink.Material{Kind: "xml", Name: "fixture.xml", Size: len(raw), MediaType: "application/xml", SHA256: hex.EncodeToString(digest[:]), ETag: "\"" + strings.Repeat("e", 64) + "\"", Vendor: "hikvision", Source: "operator-selected"}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/netpulse-link/pair":
			w.Write([]byte(strings.Repeat("a", 64)))
		case "/netpulse-link/recovery/xml":
			s.peer.clear() // changed while the authorized HTTP response is in flight
			w.Header().Set("Content-Type", item.MediaType)
			w.Header().Set("ETag", item.ETag)
			w.Write(raw)
		default:
			w.WriteHeader(404)
		}
	}))
	defer ts.Close()
	c, e := lanlink.Pair(context.Background(), ts.URL, "012345", netip.MustParsePrefix("127.0.0.2/8"))
	if e != nil {
		t.Fatal(e)
	}
	key, e := s.peerKey(adapter, source)
	if e != nil {
		t.Fatal(e)
	}
	s.peer.session = pairedSession{key: key, id: "fixture", client: c, expires: time.Now().Add(time.Minute)}
	for _, session := range []string{"old", "fixture"} {
		b, _ := json.Marshal(map[string]any{"adapter": adapter, "source": source, "item": item, "session": session})
		req := httptest.NewRequest("POST", "/api/link/recovery/xml", bytes.NewReader(b))
		out, e := s.recovery(req, "xml")
		if e == nil || out != nil {
			t.Fatal("disclosed old material")
		}
	}
}

func TestSelectedCameraLink(t *testing.T) {
	for _, tc := range []struct {
		label, adapter, src, transport string
		selected                       bool
	}{
		{"wired", "bench1", "10.9.8.7", "ethernet", true},
		{"wifi", "bench1", "169.254.1.1", "wifi", true},
		{"missing-name", "", "10.9.8.7", "ethernet", false},
		{"wrong-name", "bench0", "10.9.8.7", "ethernet", false},
		{"missing-source", "bench1", "", "wifi", false},
		{"ipv6", "bench1", "2001:db8::8", "wifi", false},
		{"any-address", "bench1", "0.0.0.0", "wifi", false},
		{"loopback", "bench1", "127.0.0.1", "wifi", false},
		{"multicast", "bench1", "224.0.0.1", "wifi", false},
		{"vpn", "bench1", "10.9.8.7", "vpn", false},
		{"cellular", "bench1", "10.9.8.7", "cellular", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			links := network.Links{Interfaces: []network.Interface{{Name: "bench1", IP: tc.src, Index: 321, NetworkID: "usb", Transport: tc.transport}}}
			link, err := selectedCameraLink(links, tc.adapter, tc.src)
			if (err == nil) != tc.selected {
				t.Fatalf("selection %v, err %v", link, err)
			}
			if tc.selected && link != (cameraLink{name: "bench1", index: 321, networkID: "usb"}) {
				t.Fatalf("selected wrong interface: %+v", link)
			}
		})
	}
}

func TestLocalSADPRecoveryOnlyReturnsSelectedLink(t *testing.T) {
	const source, adapter, mac = "10.8.7.6", "bench1", "02-AA-BB-CC-DD-11"
	st, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("localhost", "local", st)
	defer s.Close()
	setLink := func(id string, index int) {
		t.Helper()
		err := s.net.SetNative(network.Links{Interfaces: []network.Interface{{Name: adapter, IP: source, Prefix: 24, Transport: "wifi", NetworkID: id, Index: index}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	challenge := cctv.SADPWireResult{
		QRText:           base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 130)),
		QuestionsKnown:   true,
		EnabledQuestions: []int{2},
	}
	serial := strings.Repeat("A", 27) + "D12345678"
	for _, tc := range []struct {
		label, reqSrc, afterID string
		afterIndex             int
		failRead               bool
		wantReturn             bool
	}{
		{"same-link", source, "field", 321, false, true},
		{"getcode-model-from-discovery", source, "field", 321, false, true},
		{"getencryptstring-model-and-serial-from-discovery", source, "field", 321, false, true},
		{"source-mismatch", "10.8.7.9", "field", 321, false, false},
		{"network-replaced", source, "new", 321, false, false},
		{"index-changed", source, "field", 2, false, false},
		{"wire-failure", source, "field", 321, true, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			setLink("field", 321)
			wireReply := challenge
			wantQR := challenge.QRText
			raw := challenge.QRText
			model := "DS-K1T6QT-F71AM"
			switch tc.label {
			case "getcode-model-from-discovery":
				raw = "CAAAAAAAAAAAAAAAAAAAAAAA"
				wireReply.QRText, wireReply.Challenge, wireReply.RequestType = raw, raw, "getcode"
				wantQR = "https://support.hikvision.com/online?code=B:" + model + "**" + raw
			case "getencryptstring-model-and-serial-from-discovery":
				model = "DS-2CD3T46WD-I3"
				wireReply.Challenge, wireReply.RequestType = raw, "getencryptstring"
				wantQR = "https://support.hikvision.com/online?code=" + model + "**" + raw + serial
			}
			body, _ := json.Marshal(map[string]string{"adapter": adapter, "source": tc.reqSrc,
				"mac": mac, "serial": serial, "model": model})
			req := httptest.NewRequest(http.MethodPost, "/api/cctv/sadp-recovery", bytes.NewReader(body))
			called := false
			out, err := s.localSADPRecovery(req, func(ctx context.Context, nic *net.Interface, target string, local net.IP) (cctv.SADPWireResult, error) {
				called = true
				if ctx != req.Context() || nic.Name != adapter || nic.Index != 321 || target != mac || !local.Equal(net.ParseIP(source)) {
					t.Fatalf("incorrect wire target: %v %q", nic, target)
				}
				setLink(tc.afterID, tc.afterIndex)
				if tc.failRead {
					return challenge, errors.New("模拟设备拒绝")
				}
				return wireReply, nil
			})
			if called != (tc.reqSrc == source) {
				t.Fatalf("wire invoked: %v", called)
			}
			if !tc.wantReturn {
				if err == nil || out != nil {
					t.Fatalf("unexpected response: %v, %v", out, err)
				}
				return
			}
			resp, ok := out.(cctv.SADPWireResult)
			if err != nil || !ok || resp.QRText != wantQR || !resp.QuestionsKnown || len(resp.EnabledQuestions) != 1 || resp.EnabledQuestions[0] != 2 {
				t.Fatalf("wrong response: %v, %v", out, err)
			}
			if resp.Challenge != wireReply.Challenge {
				t.Fatal("QR formatting altered the original challenge")
			}
			if resp.XML400 == nil || resp.XML400.Name != "D12345678.xml" || string(resp.XML400.Data) != raw+serial {
				t.Fatal("incorrect 400 XML response")
			}
		})
	}
}

func TestLocalSADPWriteChecksMethodLinkAndAuthorization(t *testing.T) {
	st, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("localhost", "local", st)
	defer s.Close()
	const source, adapter = "10.8.7.6", "bench1"
	if err := s.net.SetNative(network.Links{Interfaces: []network.Interface{
		{Name: adapter, IP: source, Prefix: 24, Transport: "wifi", NetworkID: "field", Index: 321},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, op, ip, password, code string
		ok                             bool
	}{
		{"POST", "reset", source, "Demo123!", "AABB1234", true},
		{"POST", "activate", source, "Demo123!", "", true},
		{"POST", "reset", source, "Demo123!", "", false},
		{"POST", "reset", source, "short", "AABB1234", false},
		{"POST", "activate", source, "Demo123!", "AABB1234", false},
		{"GET", "activate", source, "Demo123!", "", false},
		{"POST", "activate", "10.8.7.7", "Demo123!", "", false},
	} {
		data, _ := json.Marshal(map[string]string{
			"adapter": adapter, "source": tc.ip, "mac": "aa-bb-cc-dd-ee-ff",
			"password": tc.password, "code": tc.code,
		})
		req := httptest.NewRequest(tc.method, "/api/cctv/sadp-"+tc.op, bytes.NewReader(data))
		called := false
		_, err := s.localSADPWrite(req, tc.op, func(_ context.Context, nic *net.Interface, mac string, src net.IP, op, password, code string) error {
			called = true
			if nic.Index != 321 || nic.Name != adapter || !src.Equal(net.ParseIP(source)) ||
				mac != "aa-bb-cc-dd-ee-ff" || op != tc.op || password != tc.password || code != tc.code {
				t.Fatal("wrong device operation passed to wire")
			}
			return nil
		})
		if called != tc.ok || (err == nil) != tc.ok {
			t.Fatalf("%s %s: called=%v, err=%v", tc.method, tc.op, called, err)
		}
	}
}

func TestCheckXMLUsesSelectedSerialToResolveUnpaddedMaterial(t *testing.T) {
	const serial = "UNKNOWN-MODEL-D62346169"
	code := strings.Repeat("A", 176)
	for _, param := range []string{"", serial, "WRONG-MODEL-D62346169"} {
		r := httptest.NewRequest("POST", "/api/link/recovery/check-xml?serial="+param, strings.NewReader(code+serial))
		result, err := new(Server).recovery(r, "check-xml")
		if param != serial {
			if err == nil {
				t.Fatal("accepted ambiguous or mismatching serial")
			}
			continue
		}
		preview, ok := result.(recovery.RecoveryPreview)
		if err != nil || !ok || preview.Serial != serial || preview.Challenge != code || preview.Size != len(code+serial) {
			t.Fatal(preview, err)
		}
	}
}

func TestLocalSADPReceiptRequiresConfirmedAndReturnsExplicitStatus(t *testing.T) {
	st, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("localhost", "local", st)
	defer s.Close()
	const source, adapter = "10.8.7.6", "bench1"
	if err := s.net.SetNative(network.Links{Interfaces: []network.Interface{
		{Name: adapter, IP: source, Prefix: 24, Transport: "wifi", Index: 321},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		confirmed bool
		result    error
		status    string
	}{
		{false, nil, ""}, {true, nil, "success"},
		{true, cctv.ErrSADPReceiptRejected, "rejected"}, {true, fmt.Errorf("%w：超时未收到设备回包", cctv.ErrSADPReceiptUnconfirmed), "unconfirmed"},
	} {
		raw, _ := json.Marshal(map[string]any{"Adapter": adapter, "Source": source, "MAC": "aa-bb-cc-dd-ee-ff",
			"Serial": "TEST", "Password": "Demo1234", "Receipt": []byte("fixture"), "Confirmed": tc.confirmed})
		r := httptest.NewRequest(http.MethodPost, "/api/cctv/sadp-receipt-reset", bytes.NewReader(raw))
		calls := 0
		got, err := s.localSADPReceiptReset(r, func(_ context.Context, n *net.Interface, mac string, ip net.IP, serial, password string, data []byte) error {
			calls++
			if n.Index != 321 || mac != "aa-bb-cc-dd-ee-ff" || !ip.Equal(net.ParseIP(source)) || serial != "TEST" || password != "Demo1234" || string(data) != "fixture" {
				t.Fatal("unexpected parameters for selected device")
			}
			return tc.result
		})
		if !tc.confirmed {
			if err == nil || calls != 0 {
				t.Fatal("unconfirmed request reached device")
			}
			continue
		}
		if err != nil || calls != 1 || got.(map[string]string)["status"] != tc.status {
			t.Fatalf("want %s, got %v and error %v, %d calls", tc.status, got, err, calls)
		}
		if tc.result != nil && got.(map[string]string)["detail"] != tc.result.Error() {
			t.Fatalf("receipt detail was lost: %v", got)
		}
	}
}
