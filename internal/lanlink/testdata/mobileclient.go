// Optional interoperability driver: compile inside a cmd subdirectory of the
// supplied, unmodified NetPulse-Mobile-1.2.1 core module. Pass the resulting
// binary to TestMobile121Exchange through NETPULSE_MOBILE121_EXCHANGE.
package main

import (
	"context"
	"log"
	"net/netip"
	"netpulse.mobile/internal/lanlink"
	"os"
)

func main() {
	var in []byte
	var e error
	if os.Args[4] == "push" {
		in, e = os.ReadFile(os.Args[5])
		if e != nil {
			log.Fatal(e)
		}
	}
	got, e := lanlink.Exchange(context.Background(), os.Args[1], os.Args[2], os.Args[3], in, netip.MustParsePrefix("127.0.0.2/24"))
	if e != nil {
		log.Fatal(e)
	}
	os.Stdout.Write(got)
}
