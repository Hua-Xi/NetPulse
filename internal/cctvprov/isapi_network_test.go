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

func TestHikNetworkUsesISAPIAndPreservesOtherSettings(t *testing.T) {
	const address = "127.0.0.1"
	const path = hikNetworkInterfaces + "/2/ipAddress"
	const network = `<IPAddress version="2.0"><ipVersion>dual</ipVersion><addressingType>static</addressingType><ipAddress>127.0.0.1</ipAddress><subnetMask>255.255.0.0</subnetMask><unchanged>v6</unchanged></IPAddress>`
	for _, dhcp := range []bool{false, true} {
		var writes atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "" {
				if r.Method != http.MethodGet || r.URL.Path != hikNetworkInterfaces {
					t.Errorf("unauthenticated %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("WWW-Authenticate", `Digest realm="camera", nonce="test123", qop="auth"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.URL.Path == hikNetworkInterfaces {
				fmt.Fprint(w, `<NetworkInterfaceList><NetworkInterface><id>2</id><IPAddress><ipAddress>127.0.0.1</ipAddress></IPAddress><Link><MACAddress>02:1a:2b:3c:4d:5e</MACAddress></Link></NetworkInterface></NetworkInterfaceList>`)
				return
			}
			if r.URL.Path != path {
				t.Errorf("unexpected interface %s", r.URL.Path)
			}
			if r.Method == http.MethodGet {
				fmt.Fprint(w, network)
				return
			}
			writes.Add(1)
			data, _ := io.ReadAll(r.Body)
			mode := "static"
			wantIP := "192.168.1.25"
			if dhcp {
				mode, wantIP = "dynamic", address
			}
			for _, want := range []string{"<addressingType>" + mode + "</addressingType>", "<ipAddress>" + wantIP + "</ipAddress>", "<unchanged>v6</unchanged>"} {
				if !strings.Contains(string(data), want) {
					t.Errorf("missing %s", want)
				}
			}
			fmt.Fprint(w, `<ResponseStatus><statusCode>1</statusCode></ResponseStatus>`)
		}))
		d := Device{IP: address, MAC: "02:1a:2b:3c:4d:5e", BaseURL: srv.URL, Vendor: "hikvision"}
		change := Change{UseDHCP: dhcp}
		if !dhcp {
			change.StartIP, change.Mask = "192.168.1.25", "255.255.255.0"
		}
		err := applyOne(context.Background(), operation{d, change}, Credentials{User: "admin", Password: "synthetic"})
		srv.Close()
		if err != nil || writes.Load() != 1 {
			t.Fatalf("DHCP=%v wrote %d: %v", dhcp, writes.Load(), err)
		}
	}
}
