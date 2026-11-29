package envcheck

import (
	"net/url"
	"strings"
	"unicode"
)

func safeProxyAddress(s string) string {
	var addresses []string
	for _, entry := range strings.Split(s, ";") {
		host := entry
		if scheme, rest, ok := strings.Cut(entry, "="); ok {
			switch strings.ToLower(strings.TrimSpace(scheme)) {
			case "http", "https", "ftp", "socks", "socks5":
				host = rest
			}
		}
		host = strings.TrimSpace(host)
		if !strings.Contains(host, "://") {
			host = "http://" + host
		}
		u, e := url.Parse(host)
		if e == nil && u.Hostname() != "" && len(u.Host) < 256 && strings.IndexFunc(u.Host, unicode.IsControl) < 0 {
			addresses = append(addresses, u.Host)
		}
	}
	return strings.Join(addresses, " / ")
}
