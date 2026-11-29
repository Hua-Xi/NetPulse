package diag

import (
	"encoding/json"
	"os"
	"testing"
)

func TestOfflineGlossaryAndPortFiles(t *testing.T) {
	data, err := os.ReadFile("../../data/glossary_zh.json")
	if err != nil {
		t.Fatal(err)
	}
	var terms map[string]struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err = json.Unmarshal(data, &terms); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"intervalMs", "timeoutMs", "size", "ttl", "tos", "df", "source", "reverseDns", "autoTcpFallback", "keyword", "dnsName", "dnsType", "udpPayload", "count", "maxHops", "concurrency", "minMTU", "maxMTU", "startSize", "endSize", "step"} {
		if terms[name].Title == "" || terms[name].Description == "" {
			t.Errorf("missing glossary entry %s", name)
		}
	}
	data, err = os.ReadFile("../../data/ports_zh.json")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatal("invalid offline ports JSON")
	}
}
