package api

import (
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"strings"
)

type observedID struct {
	IP, MAC, Serial string
	Conflict        bool
}

func observedIdentity(d network.Device) observedID {
	v := observedID{IP: d.IP, MAC: site.UnicastMAC(d.MAC), Serial: strings.TrimSpace(d.Serial), Conflict: d.IdentityAmbiguous}
	if d.MACFromNeighbor {
		v.MAC = ""
	}
	// Discovery may supply a full serial but no MAC. Ignore the ARP hint
	// while still allowing an unambiguous serial to identify this device.
	if v.MAC == "" && v.Serial != "" {
		v.Conflict = false
	}
	return v
}
func (v observedID) Key() string {
	if v.MAC != "" {
		return v.IP + "|" + v.MAC
	}
	return v.IP + "|" + v.Serial
}

type identityIndex struct {
	mac, serial                        map[string]observedID
	unsafeMAC, unsafeSerial, unknownIP map[string]bool
}

func indexIdentities(rows []observedID) identityIndex {
	x := identityIndex{map[string]observedID{}, map[string]observedID{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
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
			if old.MAC != "" && v.MAC != "" && old.MAC != v.MAC || old.IP != "" && old.IP != v.IP && (old.MAC == "" || v.MAC == "") {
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
func (x identityIndex) lookup(v observedID) (observedID, bool, bool) {
	m, byMAC := x.mac[v.MAC]
	s, bySerial := x.serial[v.Serial]
	if x.unsafeMAC[v.MAC] || x.unsafeSerial[v.Serial] ||
		byMAC && v.Serial != "" && m.Serial != "" && m.Serial != v.Serial ||
		bySerial && v.MAC != "" && s.MAC != "" && s.MAC != v.MAC {
		return observedID{}, false, true
	}
	if byMAC {
		return m, true, false
	}
	if bySerial {
		return s, true, false
	}
	return observedID{}, false, x.unknownIP[v.IP]
}

// Baseline membership follows hardware across address changes. Only two
// consecutive, completed post-baseline sightings qualify as continuously visible.
func arrivalLabels(base, previous, current []observedID) map[string]string {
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
