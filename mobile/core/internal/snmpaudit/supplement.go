package snmpaudit

import (
	"context"
	"math"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

const duplexOID = "1.3.6.1.2.1.10.7.2.1.19"
const entityName = "1.3.6.1.2.1.47.1.1.1.1.7"
const sensorEntry = "1.3.6.1.2.1.99.1.1.1."
const localPortEntry = "1.0.8802.1.1.2.1.3.7.1."
const remoteEntry = "1.0.8802.1.1.2.1.4.1.1."
const remoteManagement = "1.0.8802.1.1.2.1.4.2.1.3"

type SystemInfo struct {
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	ObjectID      string   `json:"objectId"`
	UptimeSeconds *float64 `json:"uptimeSeconds,omitempty"`
}

type Temperature struct {
	Index   string  `json:"index"`
	Name    string  `json:"name"`
	Celsius float64 `json:"celsius"`
}

type Neighbor struct {
	LocalPort    string `json:"localPort"`
	RemotePort   string `json:"remotePort"`
	Name         string `json:"name"`
	MAC          string `json:"mac"`
	ManagementIP string `json:"managementIp"`
}

func displayText(s string, key []byte) string {
	s = strings.ReplaceAll(s, string(key), "[已隐藏]")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, s))
}

func supplement(ctx context.Context, r *Report, walk walkFn, key []byte) error {
	data := tables{}
	read := func(roots ...string) error {
		for _, root := range roots {
			v, err := walk(ctx, root)
			if err != nil {
				return err
			}
			data[root] = v
		}
		return nil
	}
	const sys = "1.3.6.1.2.1.1."
	if err := read(sys+"1", sys+"2", sys+"3", sys+"5"); err != nil {
		return err
	}
	r.System.Name = displayText(data[sys+"5"]["0"].text(), key)
	r.System.Description = displayText(data[sys+"1"]["0"].text(), key)
	if val := data[sys+"2"]["0"]; val.tag == 6 {
		r.System.ObjectID, _ = oidString(val.b)
	}
	if val := data[sys+"3"]["0"]; val.tag == 0x43 {
		if n, ok := val.number(); ok {
			r.System.UptimeSeconds = rounded(float64(n) / 100)
		}
	}

	if err := read(sensorEntry + "1"); err != nil {
		return err
	}
	for _, v := range data[sensorEntry+"1"] {
		n, _ := v.number()
		if n != 8 {
			continue
		}
		if err := read(sensorEntry+"2", sensorEntry+"3", sensorEntry+"4", sensorEntry+"5", entityName); err != nil {
			return err
		}
		r.Temperature = readTemperatures(data, key)
		break
	}
	if err := read(remoteEntry + "5"); err != nil {
		return err
	}
	if len(data[remoteEntry+"5"]) == 0 {
		return nil
	}
	if err := read(remoteEntry+"4", remoteEntry+"6", remoteEntry+"7", remoteEntry+"9", remoteManagement, localPortEntry+"2", localPortEntry+"3", localPortEntry+"4"); err != nil {
		return err
	}
	r.Neighbors = neighbors(data, key)
	return nil
}

func readTemperatures(data tables, key []byte) []Temperature {
	rows := []Temperature{}
	for idx, v := range data[sensorEntry+"1"] {
		typ, _ := v.number()
		// ENTITY-SENSOR-MIB entPhySensorType=celsius(8), operStatus=ok(1).
		if typ != 8 || data.n(sensorEntry+"5", idx) != 1 {
			continue
		}
		scale := data.n(sensorEntry+"2", idx)
		prec, ok := data[sensorEntry+"3"][idx].signed()
		raw, hasRaw := data[sensorEntry+"4"][idx].signed()
		if !ok || !hasRaw || scale < 1 || scale > 17 || prec < -8 || prec > 9 {
			continue
		}
		c := float64(raw) * math.Pow10(3*(int(scale)-9)-int(max(prec, 0)))
		if c < -100 || c > 250 {
			continue
		}
		rows = append(rows, Temperature{idx, displayText(data[entityName][idx].text(), key), *rounded(c)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Index < rows[j].Index })
	return rows
}

// The management address lives in the LLDP table index:
// timeMark.localPort.remIndex.IANA-family.length.bytes...
func lldpIP(index string) (string, string) {
	parts := strings.Split(index, ".")
	if len(parts) < 5 {
		return "", ""
	}
	family, length := parts[3], len(parts)-5
	if !(family == "1" && length == 4 || family == "2" && length == 16) || parts[4] != strconv.Itoa(length) {
		return "", ""
	}
	b := make([]byte, length)
	for i, part := range parts[5:] {
		v, err := strconv.ParseUint(part, 10, 8)
		if err != nil {
			return "", ""
		}
		b[i] = byte(v)
	}
	ip, _ := netip.AddrFromSlice(b)
	if !(ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return "", ""
	}
	return strings.Join(parts[:3], "."), ip.String()
}

func neighbors(data tables, key []byte) []Neighbor {
	addresses := map[string]string{}
	for index := range data[remoteManagement] {
		k, ip := lldpIP(index)
		if ip != "" && (addresses[k] == "" || ip < addresses[k]) {
			addresses[k] = ip
		}
	}
	rows := []Neighbor{}
	for k, id := range data[remoteEntry+"5"] {
		parts := strings.Split(k, ".")
		if len(parts) != 3 || id.tag != 4 {
			continue
		}
		local := parts[1]
		n := Neighbor{Name: displayText(data[remoteEntry+"9"][k].text(), key), ManagementIP: addresses[k]}
		if data.n(remoteEntry+"4", k) == 4 && len(id.b) == 6 && id.b[0]&1 == 0 {
			s := net.HardwareAddr(id.b).String()
			if s != "00:00:00:00:00:00" {
				n.MAC = s
			}
		}
		n.LocalPort = displayText(data[localPortEntry+"4"][local].text(), key)
		if n.LocalPort == "" && data.n(localPortEntry+"2", local) != 3 {
			n.LocalPort = displayText(data[localPortEntry+"3"][local].text(), key)
		}
		if n.LocalPort == "" {
			n.LocalPort = "LLDP " + local
		}
		remote := data[remoteEntry+"7"][k]
		if data.n(remoteEntry+"6", k) == 3 && remote.tag == 4 && len(remote.b) == 6 {
			n.RemotePort = net.HardwareAddr(remote.b).String()
		} else {
			n.RemotePort = displayText(remote.text(), key)
		}
		if n.Name != "" || n.MAC != "" || n.ManagementIP != "" {
			rows = append(rows, n)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.LocalPort != b.LocalPort {
			return a.LocalPort < b.LocalPort
		}
		if a.MAC != b.MAC {
			return a.MAC < b.MAC
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.RemotePort < b.RemotePort
	})
	return rows[:min(len(rows), 512)]
}
