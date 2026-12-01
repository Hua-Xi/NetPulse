package cctv

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadDeviceRecoveryQR(t *testing.T) {
	for _, tc := range []struct {
		name, challenge, cap, reply string
		ok                          bool
		hits                        int
	}{
		{"authenticated", `Digest realm="camera", nonce="test", qop="auth"`, "true", `{"SecurityEmailQrCode":{"SecurityInformation":[{"qrCode":"OFFICIAL+payload/01","emailAddress":"hidden@test"}]}}`, true, 4},
		{"wrong capability", `Digest realm="camera", nonce="test"`, "false", "", false, 2},
		{"unprotected", "", "true", "", false, 1},
		{"cleartext basic", `Basic realm="camera"`, "true", "", false, 1},
		{"no code", `Digest realm="camera", nonce="test"`, "true", `{"SecurityEmailQrCode":{"SecurityInformation":[]}}`, false, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" {
					t.Errorf("method %s", r.Method)
				}
				if tc.challenge != "" && r.Header.Get("Authorization") == "" {
					w.Header().Set("WWW-Authenticate", tc.challenge)
					w.WriteHeader(401)
					return
				}
				switch r.URL.RequestURI() {
				case "/ISAPI/Security/capabilities":
					w.Write([]byte("<SecurityCap><isSupportSecurityEmail>" + tc.cap + "</isSupportSecurityEmail></SecurityCap>"))
				case "/ISAPI/Security/email/qrCode?format=json":
					w.Write([]byte(tc.reply))
				default:
					t.Errorf("unexpected %s", r.URL)
				}
			}))
			defer ts.Close()
			c, err := (Device{Vendor: "hikvision", URL: ts.URL, User: "admin", Password: "fixture"}).open(true)
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.recoveryQR(context.Background())
			if (err == nil) != tc.ok || calls != tc.hits {
				t.Fatalf("calls %d, error %v", calls, err)
			}
			if tc.ok && (len(got) != 1 || got["code"] != "OFFICIAL+payload/01" || strings.Contains(got["code"], "hidden")) {
				t.Fatal(got)
			}
		})
	}
}
