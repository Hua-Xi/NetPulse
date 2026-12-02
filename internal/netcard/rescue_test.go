package netcard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type mockRescue struct {
	*executorMock
	operations []RescueRequest
	active     map[Address]uint64
	serial     uint64
	failedIP   string
}

func (m *mockRescue) details(context.Context, Adapter) (RescueState, error) {
	return RescueState{Category: "Public", Firewall: []string{"icmp"}}, nil
}
func (m *mockRescue) command(_ context.Context, _ Adapter, r RescueRequest) error {
	m.operations = append(m.operations, r)
	return nil
}
func (m *mockRescue) aliasStamp(_ Adapter, x Address) (uint64, error) { return m.active[x], nil }
func (m *mockRescue) addAlias(_ context.Context, _ Adapter, x Address) (ownedAlias, error) {
	m.serial++
	if m.active[x] != 0 {
		return ownedAlias{}, errors.New("already exists")
	}
	m.active[x] = m.serial
	entry := ownedAlias{x, m.serial}
	if x.IP == m.failedIP {
		return entry, errors.New("地址冲突")
	}
	return entry, nil
}
func (m *mockRescue) deleteAlias(_ Adapter, x ownedAlias) error {
	if m.active[x.Address] != x.Stamp {
		return errors.New("地址已变更")
	}
	delete(m.active, x.Address)
	return nil
}
func rescueSetup(t *testing.T) (*Service, *mockRescue) {
	s, base := setup(t)
	m := &mockRescue{executorMock: base, active: map[Address]uint64{}}
	s.Exec = m
	m.inv.Adapters[0].DHCP = true
	return s, m
}
func TestRescueConfirmPrivilegeBindingAndPresets(t *testing.T) {
	s, m := rescueSetup(t)
	ctx := context.Background()
	base := RescueRequest{Index: 7, ID: "nic-1", Preset: "icmp"}
	for _, action := range []string{"release", "renew", "clearARP", "flushDNS", "netbios", "enable", "disable", "tcpip", "winsock", "powerOff", "private", "public", "firewallAdd", "firewallRemove"} {
		r := base
		r.Action = action
		if err := s.Rescue(ctx, s.Store, r, false); err == nil {
			t.Fatalf("unconfirmed %s", action)
		}
		m.inv.Admin = false
		if err := s.Rescue(ctx, s.Store, r, true); err == nil {
			t.Fatalf("non-admin %s", action)
		}
		m.inv.Admin = true
		if err := s.Rescue(ctx, s.Store, r, true); err != nil {
			t.Fatal(action, err)
		}
	}
	if len(m.operations) != 14 {
		t.Fatal(m.operations)
	}
	for _, r := range []RescueRequest{{Action: "disable", Index: 7, ID: "stale"}, {Action: "firewallAdd", Index: 7, ID: "nic-1", Preset: "*"}, {Action: "custom"}} {
		if s.Rescue(ctx, s.Store, r, true) == nil {
			t.Fatal(r)
		}
	}
	m.inv.Adapters[0].DHCP = false
	for _, action := range []string{"release", "renew"} {
		base.Action = action
		if s.Rescue(ctx, s.Store, base, true) == nil {
			t.Fatal(action)
		}
	}
	m.inv.Adapters = nil
	if s.Rescue(ctx, s.Store, RescueRequest{Action: "flushDNS"}, true) != nil {
		t.Fatal("system-wide action requires adapter")
	}
}
func TestRescueRoutesMatchOriginNetworkAndInterface(t *testing.T) {
	s, m := rescueSetup(t)
	ctx := context.Background()
	const dst = "192.0.2.0/24"
	const hop = "198.51.100.1"
	m.inv.Routes = []Route{{Index: 7, Protocol: "NetMgmt", Destination: "0.0.0.0/0", NextHop: hop}, {Index: 8, Protocol: "NetMgmt", Destination: dst, NextHop: hop}, {Index: 7, Protocol: "Dhcp", Destination: dst, NextHop: hop}, {Index: 7, Protocol: "NetMgmt", Destination: "2001:db8::/64"}}
	req := RescueRequest{Action: "routeRemove", Index: 7, ID: "nic-1", Destination: dst, NextHop: hop}
	call := func(r RescueRequest) error { return s.Rescue(ctx, s.Store, r, true) }
	if call(req) == nil {
		t.Fatal("foreign routes matched")
	}
	for _, v := range []string{"0.0.0.0/0", "1.1.1.1/0", "192.0.2.1/24", "192.0.2.0/24;whoami", "::/0"} {
		bad := req
		bad.Destination = v
		for _, act := range []string{"routeAdd", "routeRemove"} {
			bad.Action = act
			if call(bad) == nil {
				t.Fatal(bad)
			}
		}
	}
	add := req
	add.Action = "routeAdd"
	if err := call(add); err != nil {
		t.Fatal(err)
	}
	m.inv.Routes = append(m.inv.Routes, Route{Index: 7, Protocol: "NetMgmt", Destination: dst, NextHop: hop})
	if call(add) == nil {
		t.Fatal("duplicate")
	}
	st, err := s.RescueState(ctx, s.Store, 7, "nic-1")
	if err != nil || len(st.Routes) != 1 || st.Category != "Public" || !slices.Equal(st.Firewall, []string{"icmp"}) {
		t.Fatal(st, err)
	}
	if err := call(req); err != nil {
		t.Fatal(err)
	}
}
func TestRescueAliasesRetainPrimaryAndDHCPAndRespectOwnership(t *testing.T) {
	s, m := rescueSetup(t)
	ctx := context.Background()
	a := Address{IP: "192.168.1.250", Prefix: 24}
	b := Address{IP: "192.168.0.250", Prefix: 24}
	req := RescueRequest{ID: "nic-1", Index: 7, Action: "aliasAdd", Addresses: []Address{a, b}}
	call := func() error { return s.Rescue(ctx, s.Store, req, true) }
	m.failedIP = b.IP
	if call() == nil || len(m.active) != 0 {
		t.Fatal("partial add did not roll back", m.active)
	}
	req.Addresses = []Address{{IP: "192.0.2.20", Prefix: 24}}
	if call() == nil {
		t.Fatal("primary claimed")
	}
	m.failedIP = ""
	req.Addresses = []Address{a, b}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 0 || len(m.operations) != 0 || !m.inv.Adapters[0].DHCP || len(m.active) != 2 {
		t.Fatal("changed profile", m)
	}
	req.Action = "aliasRemove"
	req.Addresses = []Address{a, {IP: "198.51.100.38", Prefix: 24}}
	if call() == nil || len(m.active) != 2 {
		t.Fatal("partial foreign removal")
	}
	m.active[a]++ // External removal/recreation of the same address must discard ownership.
	view, err := s.RescueState(ctx, s.Store, 7, "nic-1")
	if err != nil || !slices.Equal(view.Aliases, []Address{b}) {
		t.Fatal(view, err)
	}
	req.Action = "aliasClear"
	if err := call(); err != nil || len(m.active) != 1 || m.active[a] == 0 {
		t.Fatal(err, m.active)
	}
}
func TestRescueTranslatedErrors(t *testing.T) {
	for _, v := range []struct{ in, out string }{{"NETPULSE_DHCP", "租约"}, {"access denied", "权限"}, {"NETPULSE_POWER", "省电"}, {"NETPULSE_PROFILE", "域策略"}, {"NETPULSE_FIREWALL", "防火墙"}} {
		if !strings.Contains(rescueError(errors.New(v.in)).Error(), v.out) {
			t.Fatal(v)
		}
	}
}
