package cctvprov

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDocumentedRecoveryQR(t *testing.T) {
	const cred = "sample-QR-from-device"
	for _, tc := range []struct {
		name, cap, qr string
		want          bool
	}{
		{"supported", "true", `{"SecurityEmailQrCode":{"SecurityInformation":[{"qrCode":"sample-QR-from-device"}]}}`, true},
		{"unsupported", "false", "", false},
		{"unknown-field", "true", `{"Code":"do-not-render-arbitrary-fields"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var qrCalls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") == "" {
					w.Header().Set("WWW-Authenticate", `Digest realm="test", nonce="once", qop="auth"`)
					w.WriteHeader(401)
					return
				}
				switch r.URL.RequestURI() {
				case recoveryCap:
					fmt.Fprintf(w, "<SecurityCap><isSupportSecurityEmail>%s</isSupportSecurityEmail></SecurityCap>", tc.cap)
				case recoveryQR:
					qrCalls.Add(1)
					fmt.Fprint(w, tc.qr)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
				}
			}))
			defer s.Close()
			v, e := RecoveryQR(context.Background(), Device{IP: "127.0.0.1", BaseURL: s.URL}, Credentials{User: "admin", Password: "test"})
			if tc.want && (v != cred || e != nil) || !tc.want && (e == nil || v != "") || tc.cap == "false" && qrCalls.Load() != 0 {
				t.Fatal(v, e)
			}
		})
	}
}

func TestDahuaWriteAuthenticatedAndBoundToMAC(t *testing.T) {
	var writes atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("action") == "setConfig" {
			writes.Add(1)
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Digest ") || q.Get("Network.eth1.IPAddress") != "192.0.2.23" || q.Get("Network.eth1.DhcpEnable") != "false" {
				t.Error("unexpected write")
			}
			fmt.Fprint(w, "OK")
			return
		}
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Digest realm="test", nonce="once", qop="auth"`)
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, "table.Network.eth1.PhysicalAddress=02:11:22:33:44:55\r\ntable.Network.eth1.IPAddress=127.0.0.1\r\n")
	}))
	defer s.Close()
	d := Device{IP: "127.0.0.1", MAC: "02:11:22:33:44:55", BaseURL: s.URL, Vendor: "dahua"}
	cr := Credentials{User: "admin", Password: "test"}
	c := Change{StartIP: "192.0.2.23", Mask: "255.255.255.0"}
	if e := dahuaSetNetwork(context.Background(), d, cr, c); e != nil {
		t.Fatal(e)
	}
	d.MAC = "02:11:22:33:44:99"
	if e := dahuaSetNetwork(context.Background(), d, cr, c); e == nil || writes.Load() != 1 {
		t.Fatal("unexpected write to different MAC")
	}
}
