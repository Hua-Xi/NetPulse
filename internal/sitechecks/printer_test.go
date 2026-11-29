package sitechecks

import (
	"netpulse/internal/printer"
	"netpulse/internal/scanner"
	"testing"
)

func TestPrinterAddressHistoryDoesNotHideTheNewIP(t *testing.T) {
	e := printer.Evidence{KnownMAC: map[string]string{}, CurrentMAC: map[string]string{}}
	seen := map[string]bool{}
	ambiguous := map[string]bool{}
	const mac = "02:00:00:00:00:03"
	mergePrinterScan(&e, []scanner.Host{{Address: "192.0.2.77", MAC: mac, State: "up"}}, seen, ambiguous)
	mergePrinterScan(&e, []scanner.Host{{Address: "192.0.2.25", MAC: mac, State: "up"}}, seen, ambiguous)
	if e.KnownMAC["192.0.2.25"] != mac || e.CurrentMAC["192.0.2.77"] != mac || e.CurrentMAC["192.0.2.25"] != "" {
		t.Fatal(e)
	}
	mergePrinterScan(&e, []scanner.Host{{Address: "192.0.2.88", MAC: "02:00:00:00:00:04", State: "up"}, {Address: "192.0.2.88", MAC: "02:00:00:00:00:05", State: "up"}}, seen, ambiguous)
	if !ambiguous["192.0.2.88"] || e.CurrentMAC["192.0.2.88"] != "" {
		t.Fatal("conflicting location accepted")
	}
}
