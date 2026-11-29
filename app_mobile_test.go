package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"netpulse/internal/remote"
	"os"
	"testing"
	"time"
)

// The desktop and a browser client use this computer's private address. No external device participates.
func TestDesktopPhonePairOnLocalAdapter(t *testing.T) {
	if os.Getenv("NETPULSE_TEST_LOCAL_PHONE") != "1" {
		t.Skip("手动开启本机网卡配对实测")
	}
	adapters, e := net.Interfaces()
	if e != nil {
		t.Fatal(e)
	}
	for _, nic := range adapters {
		if nic.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, _ := nic.Addrs()
		for _, v := range addresses {
			p, e := netip.ParsePrefix(v.String())
			if e != nil || !remote.LAN(p.Addr().String()) {
				continue
			}
			ip := p.Addr().String()
			a := &App{ctx: context.Background()}
			st, e := a.StartRemote(ip, ip, nic.Index)
			if e != nil {
				t.Fatal(e)
			}
			defer a.StopRemote()
			jar, _ := cookiejar.New(nil)
			tr := &http.Transport{Proxy: nil}
			defer tr.CloseIdleConnections()
			client := http.Client{Transport: tr, Jar: jar, Timeout: 4 * time.Second}
			pair, e := client.PostForm(st.URL+"/pair", url.Values{"pin": {st.PIN}})
			if e != nil {
				t.Fatal(e)
			}
			pair.Body.Close()
			if pair.StatusCode != 204 {
				t.Fatal(pair.StatusCode)
			}
			probe, e := client.Post(st.URL+"/action/ping", "text/plain", nil)
			if e != nil {
				t.Fatal(e)
			}
			probe.Body.Close()
			if probe.StatusCode != 204 {
				t.Fatal(probe.StatusCode)
			}
			r, e := client.Get(st.URL + "/state")
			if e != nil {
				t.Fatal(e)
			}
			var state remote.Snapshot
			e = json.NewDecoder(r.Body).Decode(&state)
			r.Body.Close()
			if e != nil || len(state.Ping) != 1 {
				t.Fatal(state, e)
			}
			a.StopRemote()
			if a.RemoteState().URL != "" {
				t.Fatal("listener still registered")
			}
			if _, e = client.Get(st.URL + "/state"); e == nil {
				t.Fatal("port still open")
			}
			return
		}
	}
	t.Skip("没有可绑定的局域网 IPv4 网卡")
}
