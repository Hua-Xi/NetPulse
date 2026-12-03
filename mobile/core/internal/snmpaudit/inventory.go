package snmpaudit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

type InventoryNeighbor struct{ IP, MAC, Interface, Port, Network, VLAN string }
type Inventory struct {
	PublicReadable bool
	Routes         []string
	Neighbors      []InventoryNeighbor
}

const (
	routeMask      = "1.3.6.1.2.1.4.21.1.11"
	cidrRoute      = "1.3.6.1.2.1.4.24.4.1.2"
	arpPhys        = "1.3.6.1.2.1.4.22.1.2"
	ifDesc         = "1.3.6.1.2.1.2.2.1.2"
	portPVID       = "1.3.6.1.2.1.17.7.1.4.5.1.1"
	fdbPort        = "1.3.6.1.2.1.17.4.3.1.2"
	bridgeIf       = "1.3.6.1.2.1.17.1.4.1.2"
	lldpRemoteName = "1.0.8802.1.1.2.1.4.1.1.9"
	lldpLocalDesc  = "1.0.8802.1.1.2.1.3.7.1.4"
)

func ReadInventory(parent context.Context, target, community string, ports bool) (Inventory, error) {
	ip, e := address(target)
	if e != nil {
		return Inventory{}, e
	}
	addr, _ := netip.ParseAddr(ip)
	if !addr.Is4() || (!addr.IsPrivate() && !addr.IsLinkLocalUnicast()) {
		return Inventory{}, errors.New("请选择现场的核心交换机管理地址")
	}
	key := []byte(community)
	if len(key) == 0 || len(key) > 128 || bytes.ContainsAny(key, "\x00\r\n") {
		return Inventory{}, errors.New("请输入有效只读团体名")
	}
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	var dial net.Dialer
	conn, e := dial.DialContext(ctx, "udp4", net.JoinHostPort(ip, "161"))
	if e != nil {
		return Inventory{}, e
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c := client{conn: conn, key: key, id: nextID(), version: 1}
	roots := []string{routeMask, cidrRoute, arpPhys, ifDesc}
	if ports {
		roots = append(roots, fdbPort, bridgeIf, lldpLocalDesc, lldpRemoteName)
	}
	columns := map[string]column{}
	for _, root := range roots {
		data, err := c.walk(ctx, root)
		if err != nil {
			return Inventory{}, err
		}
		columns[root] = data
	}
	if ports {
		if rows, err := c.walk(ctx, portPVID); err == nil {
			columns[portPVID] = rows
		}
	}
	out := inventoryFromColumns(columns)
	if community == "public" && ctx.Err() == nil {
		const sysDescr = "1.3.6.1.2.1.1.1.0"
		c.id = nextID()
		deadline := time.Now().Add(800 * time.Millisecond)
		if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
			deadline = limit
		}
		if conn.SetDeadline(deadline) == nil {
			packet := sequence(48, integer(1), tlv(4, key), sequence(0xa0, integer(c.id), integer(0), integer(0), sequence(48, sequence(48, oidBytes(sysDescr), tlv(5, nil)))))
			if _, err := conn.Write(packet); err == nil {
				var buffer [8192]byte
				if n, err := conn.Read(buffer[:]); err == nil {
					values, err := response(buffer[:n], key, c.id, c.version)
					out.PublicReadable = err == nil && len(values) == 1 && values[0].name == sysDescr && values[0].value.tag == 4
				}
			}
		}
	}
	return out, nil
}
func inventoryFromColumns(cols map[string]column) Inventory {
	r := Inventory{}
	var prefixes []netip.Prefix
	unique := map[string]bool{}
	for _, oid := range []string{routeMask, cidrRoute} {
		for key, v := range cols[oid] {
			parts := strings.Split(key, ".")
			if len(parts) < 4 || len(v.b) != 4 || v.tag != 0x40 {
				continue
			}
			a, e := netip.ParseAddr(strings.Join(parts[:4], "."))
			ones, bits := net.IPMask(v.b).Size()
			if e != nil || !a.Is4() || bits != 32 || ones == 0 || !a.IsPrivate() {
				continue
			}
			p := netip.PrefixFrom(a, ones).Masked()
			if !unique[p.String()] {
				prefixes = append(prefixes, p)
				unique[p.String()] = true
				r.Routes = append(r.Routes, p.String())
			}
		}
	}
	sort.Slice(prefixes, func(i, j int) bool { return prefixes[i].Bits() > prefixes[j].Bits() })
	sort.Strings(r.Routes)
	// Join LLDP by an exact local-port description. LLDP local port numbers need not be ifIndexes.
	adjacent := map[string][]string{}
	for index, remote := range cols[lldpRemoteName] {
		fields := strings.Split(index, ".")
		if len(fields) == 3 {
			label := cols[lldpLocalDesc][fields[1]].text()
			if label != "" && remote.text() != "" {
				adjacent[label] = append(adjacent[label], remote.text())
			}
		}
	}
	for k, v := range cols[arpPhys] {
		index, raw, ok := strings.Cut(k, ".")
		a, e := netip.ParseAddr(raw)
		if !ok || e != nil || !a.Is4() || (!a.IsPrivate() && !a.IsLinkLocalUnicast()) || v.tag != 4 || len(v.b) != 6 || v.b[0]&1 != 0 || bytes.Equal(v.b, make([]byte, 6)) {
			continue
		}
		label := cols[ifDesc][index].text()
		if label == "" {
			label = "ifIndex " + index
		}
		n := InventoryNeighbor{IP: raw, MAC: net.HardwareAddr(v.b).String(), Interface: label}
		for _, p := range prefixes {
			if p.Contains(a) {
				n.Network = p.String()
				break
			}
		}
		suffix := make([]string, 6)
		for i, b := range v.b {
			suffix[i] = strconv.Itoa(int(b))
		}
		if bp, ok := cols[fdbPort][strings.Join(suffix, ".")].number(); ok && bp > 0 {
			n.Port = fmt.Sprintf("桥端口 %d", bp)
			if pvid, ok := cols[portPVID][strconv.FormatUint(bp, 10)].number(); ok && pvid > 0 && pvid < 4095 {
				n.VLAN = fmt.Sprintf("端口 PVID %d", pvid)
			}
			if idx, ok := cols[bridgeIf][strconv.FormatUint(bp, 10)].number(); ok {
				if name := cols[ifDesc][strconv.FormatUint(idx, 10)].text(); name != "" {
					n.Port = name
					if peers := adjacent[name]; len(peers) > 0 {
						sort.Strings(peers)
						n.Port += " · LLDP " + strings.Join(peers, " / ")
					}
				}
			}
		}
		r.Neighbors = append(r.Neighbors, n)
	}
	sort.Slice(r.Neighbors, func(i, j int) bool {
		return netip.MustParseAddr(r.Neighbors[i].IP).Less(netip.MustParseAddr(r.Neighbors[j].IP))
	})
	return r
}
