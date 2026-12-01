package cctvprov

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRebootAndDHCP(t *testing.T) {
	for _, vendor := range []string{"onvif", "hikvision", "dahua"} {
		t.Run(vendor, func(t *testing.T) {
			var writes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if vendor == "onvif" {
					b, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(b), "<SystemReboot ") || !strings.Contains(string(b), "UsernameToken") {
						t.Error("missing authenticated SOAP reboot")
					}
					writes.Add(1)
					fmt.Fprint(w, "<SystemRebootResponse/>")
					return
				}
				if strings.Contains(r.URL.String(), "deviceInfo") || r.URL.Query().Get("action") == "getSystemInfo" {
					w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
					w.WriteHeader(401)
					return
				}
				u, p, ok := r.BasicAuth()
				if !ok || u != "admin" || p != "valid-secret" {
					t.Error("missing credentials")
				}
				writes.Add(1)
				if vendor == "hikvision" {
					if r.Method != "PUT" || r.URL.Path != "/ISAPI/System/reboot" {
						t.Error(r.URL.Path)
					}
					fmt.Fprint(w, "<ResponseStatus><statusCode>1</statusCode></ResponseStatus>")
				} else {
					if r.Method != "GET" || r.URL.Query().Get("action") != "reboot" {
						t.Error(r.URL.Path)
					}
					fmt.Fprint(w, "OK")
				}
			}))
			defer srv.Close()
			dev := Device{Vendor: vendor, IP: "127.0.0.1", BaseURL: srv.URL}
			if _, err := Preview([]Device{dev}, Change{Reboot: true, UseDHCP: true}, nil); err == nil {
				t.Fatal("mixed reboot accepted")
			}
			p, err := Preview([]Device{dev}, Change{Reboot: true}, nil)
			if err != nil || writes.Load() != 0 {
				t.Fatal(err)
			}
			rows, err := Apply(context.Background(), p, func(Device) (Credentials, error) { return Credentials{User: "admin", Password: "valid-secret"}, nil }, func(Result) error { return nil })
			if err != nil || len(rows) != 1 || !rows[0].OK || len(rows[0].Applied) != 1 || writes.Load() != 1 {
				t.Fatal(rows, err)
			}
		})
	}
	var dhcp atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		dhcp.Store(strings.Contains(string(b), "<tt:DHCP>true</tt:DHCP>") && !strings.Contains(string(b), "<tt:Manual>"))
		fmt.Fprint(w, "<SetNetworkInterfacesResponse/>")
	}))
	defer srv.Close()
	dev := Device{IP: "127.0.0.1", BaseURL: srv.URL, Interface: "eth1"}
	if err := applyOne(context.Background(), operation{dev, Change{UseDHCP: true}}, Credentials{User: "admin", Password: "test"}); err != nil || !dhcp.Load() {
		t.Fatal(err)
	}
}

func TestVendorReboot401StopsFurtherRequests(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
		w.WriteHeader(401)
	}))
	defer srv.Close()
	dev := Device{Vendor: "hikvision", IP: "127.0.0.1", BaseURL: srv.URL}
	defer ResetLogin(dev.IP, true)
	for i := 0; i < 2; i++ {
		if rebootDevice(context.Background(), dev, Credentials{User: "admin", Password: "wrong"}) == nil {
			t.Fatal("accepted failed auth")
		}
	}
	if hits.Load() != 2 || !Blocked(dev.IP) {
		t.Fatal(hits.Load())
	}
}
