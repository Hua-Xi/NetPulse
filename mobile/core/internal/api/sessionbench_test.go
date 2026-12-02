// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"netpulse.mobile/internal/network"
)

func TestBenchPageOwnershipAndCapacity(t *testing.T) {
	s := new(Server)
	defer s.bench.stop(true)
	invoke := func(path string, body any) (any, error) {
		b, _ := json.Marshal(body)
		return s.benchRequest(httptest.NewRequest("POST", "/", bytes.NewReader(b)), path)
	}
	open := func() string {
		v, e := invoke("open", map[string]string{})
		if e != nil {
			t.Fatal(e)
		}
		return v.(map[string]string)["view"]
	}
	first, second := open(), open()
	if first == second {
		t.Fatal("same view after reopening")
	}
	if _, e := invoke("close", map[string]string{"view": first}); e == nil {
		t.Fatal("old page could close new view")
	}
	if _, e := invoke("status", map[string]string{"view": second}); e != nil {
		t.Fatal(e)
	}
	if _, e := invoke("sink", map[string]any{"view": second, "adapter": "bogus", "source": "0.0.0.0", "basePort": 19100, "ports": 1}); e == nil {
		t.Fatal("could bind wildcard")
	}
	s.bench.stop(false)
	if _, e := invoke("probe", map[string]string{"view": second}); e == nil {
		t.Fatal("page still active after native pause")
	}
	if _, e := invoke("estimate", map[string]any{"baseline": 1000, "value": 100, "mode": "used", "baselineScope": "a", "scope": "b"}); e == nil {
		t.Fatal("mixed sites accepted")
	}
	if _, e := invoke("simulate", map[string]int{"target": 2000, "limit": 1000, "step": 100}); e != nil {
		t.Fatal(e)
	}
}

func TestBenchRejectsUnselectedSources(t *testing.T) {
	links := network.Links{Interfaces: []network.Interface{{Name: "wlan0", IP: "192.168.0.3", Transport: "wifi", Gateway: "192.168.0.1"}}}
	n, err := benchLocal(links, "wlan0", "192.168.0.3")
	if err != nil || n.Gateway != "192.168.0.1" {
		t.Fatalf("selected: %v, %v", n, err)
	}
	for _, pair := range [][2]string{{"eth0", "192.168.0.3"}, {"wlan0", "192.168.0.4"}, {"wlan0", "1.2.3.4"}} {
		if _, err := benchLocal(links, pair[0], pair[1]); err == nil {
			t.Fatal("unselected source accepted")
		}
	}
}
