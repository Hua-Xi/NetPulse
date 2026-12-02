// SPDX-License-Identifier: GPL-3.0-only
package netcard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAPIPAOriginRequiresCorroboration(t *testing.T) {
	a := Adapter{DHCP: true}
	const emergency = "169.254.250.250"
	for _, test := range []struct {
		ip, prefix, suffix, state string
		dhcp                      bool
		want                      string
	}{
		{emergency, "WellKnown", "Link", "Preferred", true, "automatic"},
		{emergency, "Manual", "Manual", "Preferred", true, "manual"},
		{emergency, "", "", "", true, "unknown"},
		{emergency, "WellKnown", "Unknown", "Preferred", true, "unknown"},
		{emergency, "WellKnown", "Link", "Preferred", false, "unknown"},
		{emergency, "WellKnown", "Link", "Tentative", true, "unknown"},
		{"192.168.1.12", "Manual", "Manual", "Preferred", false, ""},
	} {
		a.DHCP = test.dhcp
		row := IPv4Evidence{IP: test.ip, Prefix: 16, PrefixOrigin: test.prefix, SuffixOrigin: test.suffix, AddressState: test.state}
		if got := classify169(a, row, nil); got != test.want {
			t.Fatalf("%+v got %s", test, got)
		}
	}
	leased := Adapter{DHCP: true, IPv4Evidence: []IPv4Evidence{{IP: "10.0.0.8", PrefixOrigin: "Dhcp", AddressState: "Preferred"}}}
	if got := classify169(leased, IPv4Evidence{IP: emergency, Prefix: 16, PrefixOrigin: "WellKnown", SuffixOrigin: "Link", AddressState: "Preferred"}, nil); got != "unknown" {
		t.Fatalf("reported missing DHCP while a live lease coexists: %s", got)
	}
	ctx := context.Background()
	s, r := rescueSetup(t)
	address := Address{IP: emergency, Prefix: 16}
	r.inv.Adapters[0].LiveAddresses = []string{emergency, "169.254.1.11"}
	r.inv.Adapters[0].IPv4Evidence = []IPv4Evidence{{IP: emergency, Prefix: 16, PrefixOrigin: "Manual", SuffixOrigin: "Manual"}}
	r.active[address] = 12
	err := s.Store.PutDocument(ctx, engineeringOwnership, "nic-1", []ownedAlias{{Address: address, Stamp: 12}})
	if err != nil {
		t.Fatal(err)
	}
	read := func() []IPv4Evidence {
		res, err := s.Inventory169(ctx, s.Store)
		if err != nil {
			t.Fatal(err)
		}
		return res.Adapters[0].IPv4Evidence
	}
	if rows := read(); rows[0].Classification != "engineering" || rows[1].Classification != "unknown" {
		t.Fatal(rows)
	}
	r.active[address]++ // External ownership has changed, even though the IP is identical.
	if got := read()[0].Classification; got != "manual" {
		t.Fatal(got)
	}
}

type mockAPIPA struct {
	*mockRescue
	failRenew bool
}

func (m *mockAPIPA) command(_ context.Context, a Adapter, r RescueRequest) error {
	if r.Index != a.Index || r.ID != a.ID {
		return ErrAdapterChanged
	}
	m.operations = append(m.operations, r)
	switch r.Action {
	case "release":
		m.inv.Adapters[0].IPv4Evidence = nil
		m.inv.Adapters[0].LiveAddresses = nil
	case "renew":
		if m.failRenew {
			return errors.New("NETPULSE_DHCP")
		}
		m.inv.Adapters[0].LiveAddresses = []string{"192.0.2.2"}
	default:
		return errors.New("unexpected command")
	}
	return nil
}
func TestAPIPARenewSequencePartialAndPrerollGuards(t *testing.T) {
	s, r := rescueSetup(t)
	m := &mockAPIPA{mockRescue: r}
	s.Exec = m
	ctx := context.Background()
	r.inv.Adapters = append(r.inv.Adapters, Adapter{ID: "other", Index: 9, LiveAddresses: []string{"169.254.123.1"}})
	source := IPv4Evidence{IP: "169.254.2.20", Prefix: 16, PrefixOrigin: "WellKnown", SuffixOrigin: "Link", AddressState: "Preferred"}
	setAuto := func() {
		r.inv.Adapters[0].IPv4Evidence = []IPv4Evidence{source}
		r.inv.Adapters[0].LiveAddresses = []string{source.IP}
	}
	setAuto()
	refresh := func(id string, confirm bool) (string, error) { return s.RefreshAPIPADHCP(ctx, s.Store, 7, id, confirm) }
	if _, err := refresh("old", true); err == nil {
		t.Fatal("stale adapter")
	}
	if _, err := refresh("nic-1", false); err == nil {
		t.Fatal("unconfirmed")
	}
	r.inv.Admin = false
	if _, err := refresh("nic-1", true); err == nil {
		t.Fatal("non-admin")
	}
	r.inv.Admin = true
	r.inv.Adapters[0].IPv4Evidence = nil
	if _, err := refresh("nic-1", true); err == nil {
		t.Fatal("unknown origin")
	}
	if len(m.operations) != 0 {
		t.Fatal("write with missing evidence", m.operations)
	}
	setAuto()
	m.failRenew = true
	if _, err := refresh("nic-1", true); err == nil || !strings.Contains(err.Error(), "已执行释放租约") || !strings.Contains(err.Error(), "重新获取租约失败") || !strings.Contains(err.Error(), "回读活动 IPv4 未获取") {
		t.Fatalf("partial result %v", err)
	}
	setAuto()
	m.failRenew = false
	msg, err := refresh("nic-1", true)
	if err != nil || !strings.Contains(msg, "192.0.2.2") {
		t.Fatal(msg, err)
	}
	var steps []string
	for _, r := range m.operations {
		if r.ID != "nic-1" || r.Index != 7 {
			t.Fatal(r)
		}
		steps = append(steps, r.Action)
	}
	if !slices.Equal(steps, []string{"release", "renew", "release", "renew"}) {
		t.Fatal(steps)
	}
}
