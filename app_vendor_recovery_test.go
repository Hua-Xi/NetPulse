package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
)

func TestRecoveryMaterialsRetainOriginalBytes(t *testing.T) {
	qr, err := qrcode.NewQRCodeWriter().EncodeWithoutHint("NETPULSE-SYNTHETIC-QR", gozxing.BarcodeFormat_QR_CODE, 144, 144)
	if err != nil {
		t.Fatal(err)
	}
	var pngBuf, jpegBuf, other bytes.Buffer
	if err = png.Encode(&pngBuf, qr); err != nil {
		t.Fatal(err)
	}
	if err = jpeg.Encode(&jpegBuf, qr, nil); err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(&other, image.NewGray(image.Rect(0, 0, 40, 40))); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		vendor, kind, name string
		raw                []byte
		ok                 bool
	}{
		{"dahua", "xml", "ExportFile.xml", []byte("\xef\xbb\xbf<Recovery>TEST</Recovery>\r\n"), true},
		{"dahua", "xml", "Result.xml", []byte("<Response>Fixture</Response>"), true},
		{"dahua", "xml", "wrong.xml", []byte("<ProbeMatch><DeviceSN>test</DeviceSN></ProbeMatch>"), false},
		{"vigi", "xml", "wrong.xml", []byte("<Recovery/>"), false},
		{"dahua", "xml", "../Result.xml", []byte("<Response/>"), false},
		{"uniview", "qr", "request.jpg", jpegBuf.Bytes(), true},
		{"vigi", "qr", "camera.png", pngBuf.Bytes(), true},
		{"xm", "qr", "request.png", pngBuf.Bytes(), true},
		{"mercury", "qr", "request.png", pngBuf.Bytes(), false},
		{"vigi", "qr", "photo.png", other.Bytes(), false},
		{"vigi", "qr", "wrong.jpg", pngBuf.Bytes(), false},
		{"vigi", "qr", "empty.png", nil, false},
		{"vigi", "qr", "big.png", make([]byte, vendorImageLimit+1), false},
	} {
		m, err := checkRecoveryMaterial(tc.vendor, tc.kind, tc.name, tc.raw)
		if (err == nil) != tc.ok {
			t.Fatalf("%s/%s: %v", tc.vendor, tc.name, err)
		}
		if !tc.ok {
			continue
		}
		sum := sha256.Sum256(tc.raw)
		raw, err := base64.StdEncoding.DecodeString(m.Payload)
		if err != nil || !bytes.Equal(raw, tc.raw) || m.Digest != hex.EncodeToString(sum[:]) || m.Name != tc.name {
			t.Fatalf("%s did not round trip", tc.name)
		}
	}
}

func TestVendorDiscoveryPromotesOnlySelectedUnambiguousHost(t *testing.T) {
	r := scanner.Report{Hosts: []scanner.Host{{Address: "192.0.2.11", MAC: "02:00:00:00:00:01", State: "flapping"}, {Address: "192.0.2.12", State: "unknown"}}}
	rows := []discovery.Device{{IP: "192.0.2.11", Vendor: "宇视", Model: "Test", Protocols: []string{"Uniview"}}, {IP: "192.0.2.12", MAC: "02:00:00:00:00:20"}, {IP: "192.0.2.12", MAC: "02:00:00:00:00:21"}, {IP: "192.0.2.50", Vendor: "雄迈"}}
	mergeLiveCameras(&r, rows)
	if len(r.Hosts) != 2 || r.Hosts[0].State != "up" || r.Hosts[0].MAC != "02:00:00:00:00:01" || r.Hosts[0].Camera == nil || r.Hosts[0].Camera.Vendor != "宇视" || !r.Hosts[1].CameraConflict || r.Hosts[1].Camera != nil || r.Hosts[1].State != "unknown" {
		t.Fatal(r.Hosts)
	}
}
