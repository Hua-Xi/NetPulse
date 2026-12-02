package lanlink

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRecoveryExplicitPeerOnlyAndRevocation(t *testing.T) {
	h := receiver(t, nil)
	xml := []byte("\xef\xbb\xbf<?xml version=\"1.0\"?><Recovery><Serial>Bench123</Serial></Recovery>\r\n")
	var img bytes.Buffer
	qr, err := qrcode.NewQRCodeWriter().EncodeWithoutHint("fixture", gozxing.BarcodeFormat_QR_CODE, 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if e := png.Encode(&img, qr); e != nil {
		t.Fatal(e)
	}
	st := h.Status()
	who := RecoveryOrigin{Vendor: "hikvision", VendorLabel: "海康威视", Source: "operator-selected", IP: "192.168.1.14", Serial: "Bench123"}
	share := func(kind string, data []byte, peer string) error {
		return h.PublishRecovery(kind, who, data, st.Origin, peer, st.PIN)
	}
	if share("xml", xml, "") == nil {
		t.Fatal("shared before pairing")
	}
	tok := pair(t, h)
	if share("xml", xml, "192.168.1.22") == nil {
		t.Fatal("wrong peer")
	}
	if share("xml", []byte("<ProbeMatch/>"), peer) == nil || share("qr", xml, peer) == nil {
		t.Fatal("non-recovery document")
	}
	if e := share("xml", xml, peer); e != nil {
		t.Fatal(e)
	}
	if e := share("qr", img.Bytes(), peer); e != nil {
		t.Fatal(e)
	}
	if len(h.Status().Recovery) != 2 {
		t.Fatal("no desktop revoke indication")
	}
	path := "/netpulse-link/recovery"
	for _, pairing := range []struct{ peer, token string }{{peer, "bogus"}, {"192.168.1.13", tok}} {
		if w := request(h, "GET", path+"/xml", pairing.token, nil, pairing.peer, ""); w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	if w := request(h, "PUT", path+"/xml", tok, xml, peer, ""); w.Code != 405 {
		t.Fatal(w.Code)
	}
	w := request(h, "GET", path, tok, nil, peer, "")
	var list struct{ Documents []RecoveryItem }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Documents) != 2 || !strings.Contains(w.Body.String(), "Bench123") {
		t.Fatal(w.Code, w.Body)
	}
	for _, item := range list.Documents {
		expected := xml
		if item.Kind == "qr" {
			expected = img.Bytes()
		}
		w = request(h, "GET", path+"/"+item.Kind, tok, nil, peer, "", item.ETag)
		if w.Code != 200 || w.Header().Get("ETag") != item.ETag || !strings.HasPrefix(item.Name, "NetPulse-hikvision-operator-selected.") || item.RecoveryOrigin != who || item.SHA256 != fmt.Sprintf("%x", sha256.Sum256(expected)) || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != item.MediaType || !bytes.Equal(w.Body.Bytes(), expected) {
			t.Fatal(item.Kind, w.Code)
		}
	}
	files, e := os.ReadDir(h.dir)
	if e != nil || len(files) != 0 {
		t.Fatal("recovery data persisted", files, e)
	}
	old := list.Documents[0]
	if w = request(h, "GET", path+"/xml", tok, nil, peer, ""); w.Code != 428 {
		t.Fatal("unversioned download accepted")
	}
	next := bytes.Replace(xml, []byte("Bench123"), []byte("Other123"), 1)
	if e := share("xml", next, peer); e != nil {
		t.Fatal(e)
	}
	if w = request(h, "GET", path+"/xml", tok, nil, peer, "", old.ETag); w.Code != 412 {
		t.Fatal("same-length replacement served under stale ETag")
	}
	fresh := h.Status().Recovery[0]
	if fresh.SHA256 == old.SHA256 {
		t.Fatal("hash unchanged")
	}
	who.Serial = "Other123"
	if e := share("xml", next, peer); e != nil {
		t.Fatal(e)
	}
	if w = request(h, "GET", path+"/xml", tok, nil, peer, "", fresh.ETag); w.Code != 412 {
		t.Fatal("same bytes but changed identity accepted")
	}
	fresh = h.Status().Recovery[0]
	h.RevokeRecovery()
	w = request(h, "GET", path+"/xml", tok, nil, peer, "", fresh.ETag)
	if w.Code != 412 {
		t.Fatal("revoke failed")
	}
	if e := share("qr", img.Bytes(), peer); e != nil {
		t.Fatal(e)
	}
	h.until = time.Now().Add(-time.Second)
	if w = request(h, "GET", path+"/qr", tok, nil, peer, ""); w.Code != 403 {
		t.Fatal("expired file survived")
	}
	if e := share("xml", xml, peer); e == nil {
		t.Fatal("expired session accepted a new share")
	}
}
