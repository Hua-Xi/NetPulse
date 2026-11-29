package cctvprov

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadBeforePreservesUnknown(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		act := r.Header.Get("Content-Type")
		switch {
		case strings.Contains(act, "GetDNS"):
			fmt.Fprint(w, `<GetDNSResponse><DNSInformation><FromDHCP>false</FromDHCP><DNSManual><Type>IPv4</Type><IPv4Address>10.0.0.2</IPv4Address></DNSManual></DNSInformation></GetDNSResponse>`)
		case strings.Contains(act, "GetNetworkInterfaces"):
			fmt.Fprint(w, `<GetNetworkInterfacesResponse><NetworkInterfaces token="wlan0"><IPv4><Config><Manual><Address>127.0.0.8</Address><PrefixLength>16</PrefixLength></Manual></Config></IPv4></NetworkInterfaces><NetworkInterfaces token="eth0"><IPv4><Config><FromDHCP><Address>127.0.0.1</Address><PrefixLength>24</PrefixLength></FromDHCP></Config></IPv4></NetworkInterfaces></GetNetworkInterfacesResponse>`)
		default:
			http.Error(w, "unsupported", 400)
		}
	}))
	defer s.Close()
	p, e := Preview([]Device{{IP: "127.0.0.1", BaseURL: s.URL}}, Change{StartIP: "192.168.5.200", Mask: "255.255.255.0", DNS: "192.168.5.1", NTP: "192.168.5.2"}, nil)
	if e != nil {
		t.Fatal(e)
	}
	v := ReadBefore(context.Background(), p, func(Device) (Credentials, error) { return Credentials{User: "test", Password: "fixture"}, nil })
	d := map[string]Diff{}
	for _, c := range v.Rows[0].Changes {
		d[c.Field] = c
	}
	if d["子网掩码"].Before != "255.255.255.0" || d["DNS"].Before != "10.0.0.2" || d["NTP"].Known || p.Rows[0].Changes[1].Known {
		t.Fatal(d)
	}
}
