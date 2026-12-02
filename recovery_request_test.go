package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"netpulse/internal/lanlink"
	"netpulse/internal/storage"
)

func TestHikQRImportChecksSymbolAndKeepsPNG(t *testing.T) {
	symbol, err := qrcode.NewQRCodeWriter().EncodeWithoutHint("NETPULSE-TEST", gozxing.BarcodeFormat_QR_CODE, 176, 176)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		img image.Image
		ok  bool
	}{{symbol, true}, {image.NewGray(image.Rect(0, 0, 65, 65)), false}} {
		var b bytes.Buffer
		if err := png.Encode(&b, tc.img); err != nil {
			t.Fatal(err)
		}
		original := b.Bytes()
		got, err := checkedRecoveryPNG(base64.StdEncoding.EncodeToString(original))
		if tc.ok != (err == nil) || tc.ok && !bytes.Equal(original, got) {
			t.Fatal("unexpected PNG classification or bytes", err)
		}
	}
	for kind, label := range map[string]string{"wire": "SADP设备重置", "sdk": "SDK请求串", "email": "ISAPI", "manual": "手工", "original": "操作员", "unspecified": "摄像头找回"} {
		title, err := recoveryPNGTitle(kind)
		if err != nil || !strings.Contains(title, label) || strings.Contains(title, "官方") {
			t.Error(kind, title, err)
		}
	}
	if _, err := recoveryPNGTitle("../untrusted"); err == nil {
		t.Fatal("custom title accepted")
	}
}

func TestCameraSADPRequiresOneInterface(t *testing.T) {
	a := &App{ctx: context.Background()}
	m, err := a.CameraSADPRequest(0, "02-00-00-00-00-01", "192.0.2.10", "")
	if err == nil || !strings.Contains(err.Error(), "网卡") || m.QRText != "" || m.XML != "" {
		t.Fatal("missing interface should stop before querying devices", err)
	}
}

func TestShareWireQRRequiresExplicitPairedPublication(t *testing.T) {
	const peer = "127.0.0.2"
	receiver, err := lanlink.New("127.0.0.1:31234", t.TempDir(), netip.MustParsePrefix("127.0.0.1/24"), nil)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{ctx: context.Background()}
	a.link.receiver = receiver
	s := receiver.Status()
	symbol, err := qrcode.NewQRCodeWriter().EncodeWithoutHint("U3ludGhldGljIFNBRFA=", gozxing.BarcodeFormat_QR_CODE, 512, 512)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, symbol); err != nil {
		t.Fatal(err)
	}
	selection := LinkRecoverySelection{
		Vendor: "hikvision", Kind: "qr", Source: "device-response", IP: "192.0.2.10", Serial: "UnitTest",
		Payload: base64.StdEncoding.EncodeToString(buf.Bytes()),
	}
	if err = a.ShareRecoveryLANLink(selection, s.Origin, peer, s.PIN); err == nil {
		t.Fatal("published before pairing")
	}
	req := httptest.NewRequest("POST", s.Origin+"/netpulse-link/pair", nil)
	req.RemoteAddr = peer + ":1234"
	req.Header.Set("X-NetPulse-PIN", s.PIN)
	res := httptest.NewRecorder()
	receiver.ServeHTTP(res, req)
	if res.Code != 200 || len(receiver.Status().Recovery) != 0 {
		t.Fatal("pairing should not publish anything", res.Code)
	}
	if err = a.ShareRecoveryLANLink(selection, s.Origin, peer, s.PIN); err != nil {
		t.Fatal(err)
	}
	items := receiver.Status().Recovery
	if len(items) != 1 || items[0].Source != "device-response" || items[0].Serial != selection.Serial || items[0].Kind != "qr" {
		t.Fatal("incorrect shared document metadata")
	}
	pull := httptest.NewRequest("GET", s.Origin+"/netpulse-link/recovery/qr", nil)
	pull.RemoteAddr = req.RemoteAddr
	pull.Header.Set("X-NetPulse-Link", res.Body.String())
	pull.Header.Set("If-Match", items[0].ETag)
	out := httptest.NewRecorder()
	receiver.ServeHTTP(out, pull)
	if out.Code != 200 || !bytes.Equal(out.Body.Bytes(), buf.Bytes()) {
		t.Fatal("phone did not receive the exact PNG")
	}
	a.RevokeRecoveryLANLink()
	if len(receiver.Status().Recovery) != 0 {
		t.Fatal("revocation left a shared document")
	}
}

func TestCameraResetAndMaterialRequestsExcludeEachOther(t *testing.T) {
	a := &App{ctx: context.Background()}
	a.cameraRecoveryMu.Lock()
	defer a.cameraRecoveryMu.Unlock()
	if _, err := a.CameraSADPReset(0, "", "", "", "", ""); err == nil || !strings.Contains(err.Error(), "正在进行") {
		t.Fatal("reset must not overlap a fresh challenge", err)
	}
	_, err := a.CameraSADPRequest(0, "", "", "")
	if err == nil || !strings.Contains(err.Error(), "正在进行") {
		t.Fatal("must not reissue a challenge during a reset", err)
	}
}

func TestCameraResetAuditOmitsOperatorInputs(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{ctx: context.Background(), store: db}
	// An invalid interface returns before any network I/O.
	_, err = a.CameraSADPReset(0, "bad", "192.0.2.35", "FixtureSerial", "00005432", "TestOnly123!")
	if err == nil {
		t.Fatal("invalid target accepted")
	}
	rows, err := a.SensitiveEvents()
	if err != nil || len(rows) != 1 || rows[0].Kind != "camera-reset-receipt" || rows[0].OK || rows[0].Summary != "确认海康设备的密码重置回执" {
		t.Fatal("unexpected audit record", err)
	}
}
