package discovery

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
)

// Identity contains only identifiers actually observed in this completed scan.
type Identity struct {
	Conflict bool   `json:"conflict,omitempty"`
	IP       string `json:"ip"`
	MAC      string `json:"mac,omitempty"`
	Serial   string `json:"serial,omitempty"`
}

func DeviceIdentity(d Device) Identity {
	return Identity{Conflict: len(d.ConflictingSerials) > 0, IP: d.IP, MAC: mac(d.MAC), Serial: strings.TrimSpace(d.Serial)}
}
func (v Identity) Key() string {
	if v.MAC != "" {
		return v.IP + "|" + v.MAC
	}
	return v.IP + "|" + v.Serial
}

// Catch an interface or subnet change even if Windows recycles the same interface index.
func AdapterScope(a Adapter) string {
	prefixes := append([]string(nil), a.Prefixes...)
	sort.Strings(prefixes)
	return fmt.Sprintf("%d|%s|%s|%s", a.Index, a.Name, a.Hardware, strings.Join(prefixes, ","))
}
func BatchScope(c Config, adapters []Adapter) string {
	for _, a := range adapters {
		if a.Index == c.Index {
			return fmt.Sprintf("l2-%x", sha256.Sum256([]byte(fmt.Sprintf("%s|%t|%t", AdapterScope(a), c.Passive, c.Neighbors))))
		}
	}
	return ""
}

type ArrivalView struct {
	Available  bool              `json:"available"`
	BaselineAt string            `json:"baselineAt,omitempty"`
	Labels     map[string]string `json:"labels,omitempty"`
}

type identityIndex struct {
	mac, serial                        map[string]Identity
	unsafeMAC, unsafeSerial, unknownIP map[string]bool
}

func indexIdentities(rows []Identity) identityIndex {
	x := identityIndex{map[string]Identity{}, map[string]Identity{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, v := range rows {
		if v.Conflict {
			if v.MAC != "" {
				x.unsafeMAC[v.MAC] = true
			}
			if v.Serial != "" {
				x.unsafeSerial[v.Serial] = true
			}
		}
		if v.MAC != "" {
			old := x.mac[v.MAC]
			if old.Serial != "" && v.Serial != "" && old.Serial != v.Serial {
				x.unsafeMAC[v.MAC] = true
			}
			if old.Serial == "" || v.Serial != "" {
				x.mac[v.MAC] = v
			}
		}
		if v.Serial != "" {
			old := x.serial[v.Serial]
			if old.MAC != "" && v.MAC != "" && old.MAC != v.MAC {
				x.unsafeSerial[v.Serial] = true
			}
			if old.MAC == "" || v.MAC != "" {
				x.serial[v.Serial] = v
			}
		}
		if v.MAC == "" && v.Serial == "" {
			x.unknownIP[v.IP] = true
		}
	}
	return x
}
func (x identityIndex) lookup(v Identity) (Identity, bool, bool) {
	m, byMAC := x.mac[v.MAC]
	s, bySerial := x.serial[v.Serial]
	if x.unsafeMAC[v.MAC] || x.unsafeSerial[v.Serial] ||
		byMAC && v.Serial != "" && m.Serial != "" && m.Serial != v.Serial ||
		bySerial && v.MAC != "" && s.MAC != "" && s.MAC != v.MAC {
		return Identity{}, false, true
	}
	if byMAC {
		return m, true, false
	}
	if bySerial {
		return s, true, false
	}
	return Identity{}, false, x.unknownIP[v.IP]
}

// Baseline membership follows hardware across address changes. Only two
// consecutive, completed post-baseline sightings qualify as continuously visible.
func ArrivalLabels(base, previous, current []Identity) map[string]string {
	first, last, now := indexIdentities(base), indexIdentities(previous), indexIdentities(current)
	labels := map[string]string{}
	for _, v := range current {
		origin, known, staleConflict := first.lookup(v)
		_, again, lastConflict := last.lookup(v)
		switch {
		case v.Conflict || v.MAC == "" && v.Serial == "" || staleConflict || lastConflict || now.unsafeMAC[v.MAC] || now.unsafeSerial[v.Serial]:
			labels[v.Key()] = "身份待核对"
		case known && origin.IP != v.IP:
			labels[v.Key()] = "地址变化"
		case !known && again:
			labels[v.Key()] = "持续可见"
		case !known:
			labels[v.Key()] = "刚接入"
		}
	}
	return labels
}
