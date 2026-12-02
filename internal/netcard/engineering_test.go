// SPDX-License-Identifier: GPL-3.0-only
package netcard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// Model Windows' live manual addresses separately from the catalog's owned rows.
type engineeringMock struct {
	*mockRescue
	touched          []string
	dropOnModeChange bool
}

func (m *engineeringMock) command(ctx context.Context, a Adapter, r RescueRequest) error {
	if a.ID != r.ID || a.Index != r.Index {
		return ErrAdapterChanged
	}
	m.touched = append(m.touched, a.ID)
	m.operations = append(m.operations, r)
	switch r.Action {
	case "engineeringStatic", "engineeringDHCP":
		m.inv.Adapters[0].DHCP = r.Action == "engineeringDHCP"
	default:
		return errors.New("unexpected changes beyond IPv4 mode")
	}
	if m.dropOnModeChange {
		m.inv.Adapters[0].Addresses = nil
		m.inv.Adapters[0].LiveAddresses = nil
		clear(m.active)
	}
	return nil
}
func (m *engineeringMock) addAlias(ctx context.Context, a Adapter, x Address) (ownedAlias, error) {
	m.touched = append(m.touched, a.ID)
	entry, err := m.mockRescue.addAlias(ctx, a, x)
	if entry.Stamp != 0 {
		m.inv.Adapters[0].Addresses = append(m.inv.Adapters[0].Addresses, x)
		m.inv.Adapters[0].LiveAddresses = append(m.inv.Adapters[0].LiveAddresses, x.IP)
	}
	return entry, err
}
func (m *engineeringMock) deleteAlias(a Adapter, x ownedAlias) error {
	m.touched = append(m.touched, a.ID)
	if m.active[x.Address] == 0 {
		return nil
	}
	if err := m.mockRescue.deleteAlias(a, x); err != nil {
		return err
	}
	m.inv.Adapters[0].Addresses = slices.DeleteFunc(m.inv.Adapters[0].Addresses, func(y Address) bool { return sameAddress(x.Address, y) })
	m.inv.Adapters[0].LiveAddresses = slices.DeleteFunc(m.inv.Adapters[0].LiveAddresses, func(y string) bool { return y == x.IP })
	return nil
}
func TestEngineeringProfilesPreserveForeignAliasesAndAdapter(t *testing.T) {
	ctx := context.Background()
	s, r := rescueSetup(t)
	m := &engineeringMock{mockRescue: r, dropOnModeChange: true}
	s.Exec = m
	original := Address{IP: "192.0.2.21", Prefix: 24, Skip: true}
	m.inv.Adapters[0].Addresses = append(m.inv.Adapters[0].Addresses, original)
	m.inv.Adapters[0].LiveAddresses = append(m.inv.Adapters[0].LiveAddresses, original.IP)
	m.inv.Adapters = append(m.inv.Adapters, Adapter{Index: 9, ID: "untouched", LiveAddresses: []string{"10.0.0.1"}})
	profiles, err := EngineeringProfiles(ctx, s.Store)
	if err != nil || len(profiles) != 3 || profiles[1].Addresses[0] != (Address{IP: "169.254.250.250", Prefix: 16}) {
		t.Fatal(profiles, err)
	}
	apply := func(p EngineeringProfile) (string, error) {
		return s.ApplyEngineeringProfile(ctx, s.Store, 7, "nic-1", p, true)
	}
	msg, err := apply(profiles[1])
	if err != nil || !strings.Contains(msg, "169.254.250.250/16") || !slices.Contains(m.inv.Adapters[0].Addresses, original) {
		t.Fatal(msg, err, m.inv)
	}
	msg, err = apply(profiles[0])
	if err != nil || strings.Contains(msg, "169.254.250.250/16") || !strings.Contains(msg, "192.168.1.250/24") {
		t.Fatal(msg, err)
	}
	msg, err = apply(profiles[2])
	if err != nil || !strings.Contains(msg, "DHCP") || strings.Contains(msg, "192.168.1.250/24") || !slices.Contains(m.inv.Adapters[0].Addresses, original) {
		t.Fatal(msg, err, m.inv)
	}
	for _, id := range m.touched {
		if id != "nic-1" {
			t.Fatal(id)
		}
	}
}
func TestEngineeringCustomSlotsAndPartialReadback(t *testing.T) {
	ctx := context.Background()
	s, r := rescueSetup(t)
	m := &engineeringMock{mockRescue: r}
	s.Exec = m
	p := EngineeringProfile{Key: "site-4", Name: "客户工地", Addresses: []Address{{IP: "172.16.1.250", Prefix: 24}, {IP: "10.0.0.9", Prefix: 24}}}
	if err := s.SaveEngineeringProfile(ctx, s.Store, p, true); err == nil {
		t.Fatal("fourth slot accepted")
	}
	p.Key = "site-2"
	if err := s.SaveEngineeringProfile(ctx, s.Store, p, false); err == nil {
		t.Fatal("unconfirmed write")
	}
	if err := s.SaveEngineeringProfile(ctx, s.Store, p, true); err != nil {
		t.Fatal(err)
	}
	profiles, err := EngineeringProfiles(ctx, s.Store)
	if err != nil || len(profiles) != 4 || profiles[3].Name != p.Name {
		t.Fatal(profiles, err)
	}
	for _, guard := range []struct {
		id        string
		confirmed bool
		profile   EngineeringProfile
	}{
		{"stale", true, p}, {"nic-1", false, p}, {"nic-1", true, EngineeringProfile{Key: p.Key, Name: "different"}},
	} {
		if _, err := s.ApplyEngineeringProfile(ctx, s.Store, 7, guard.id, guard.profile, guard.confirmed); err == nil {
			t.Fatal(guard)
		}
	}
	if len(m.touched) > 0 {
		t.Fatal(m.touched)
	}
	m.failedIP = p.Addresses[1].IP
	if _, err := s.ApplyEngineeringProfile(ctx, s.Store, 7, "nic-1", p, true); err == nil || !strings.Contains(err.Error(), "静态 IPv4") || !strings.Contains(err.Error(), "172.16.1.250/24") || !strings.Contains(err.Error(), "10.0.0.9/24 未在回读中生效") {
		t.Fatal(err)
	}
	m.failedIP = ""
	if _, err := s.ApplyEngineeringProfile(ctx, s.Store, 7, "nic-1", p, true); err != nil {
		t.Fatal("retry", err)
	}
	// Outside software replaces the first address. The next profile leaves its new instance alone.
	m.active[p.Addresses[0]]++
	if _, err := s.ApplyEngineeringProfile(ctx, s.Store, 7, "nic-1", profiles[2], true); err != nil {
		t.Fatal(err)
	}
	if !includesAddress(m.inv.Adapters[0].Addresses, p.Addresses[0]) || includesAddress(m.inv.Adapters[0].Addresses, p.Addresses[1]) {
		t.Fatal(m.inv.Adapters[0])
	}
}
