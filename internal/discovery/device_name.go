package discovery

import "strings"

// ServiceName identifies a service type in a DNS-SD enumeration.
func ServiceName(name string) bool {
	name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	return strings.HasPrefix(name, "_") && (strings.HasSuffix(name, "._tcp.local") || strings.HasSuffix(name, "._udp.local"))
}

// CleanDeviceName keeps ordinary hostnames and extracts the product advertised
// after the UPnP token in an SSDP Server header.
func CleanDeviceName(value string) string {
	value = strings.TrimSpace(value)
	if ServiceName(value) {
		return ""
	}
	words := strings.Fields(value)
	for i, word := range words {
		if !strings.HasPrefix(strings.ToLower(word), "upnp/") || i+1 >= len(words) {
			continue
		}
		product := strings.Join(words[i+1:], " ")
		if j := strings.LastIndexByte(product, '/'); j > 0 && j+1 < len(product) && strings.Trim(product[j+1:], "0123456789.") == "" {
			return product[:j]
		}
		return product
	}
	return value
}

func cleanDevice(d Device) (Device, bool) {
	if ServiceName(d.Model) && d.MAC == "" && len(d.Protocols) == 1 && strings.EqualFold(d.Protocols[0], "mDNS") {
		return Device{}, false
	}
	if normalized := mac(d.MAC); normalized != "" {
		d.MAC = normalized
	}
	d.Model = CleanDeviceName(d.Model)
	return d, true
}
