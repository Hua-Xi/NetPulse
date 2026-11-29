package printer

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestGuide(t *testing.T) {
	all := Search("")
	if len(all) != 25 {
		t.Fatal(len(all))
	}
	ids := map[string]bool{}
	for _, v := range all {
		u, e := url.Parse(v.Source)
		if ids[v.ID] || len(v.Check) < 3 || len(v.Action) < 3 || e != nil || u.Scheme != "https" {
			t.Fatal(v)
		}
		ids[v.ID] = true
	}
	for _, s := range strings.Fields("0x0000011b 0x00000709 0x00000bc4 0x0000052e 0x000006ba 0x0000007c 0x0000007a 0x000003e3 0x00000006 0x80070bcb 215 808 WSD") {
		if len(Search(strings.ToUpper(s))) == 0 {
			t.Fatal(s)
		}
	}
	if len(Search("nonsenseZZZ")) != 0 {
		t.Fatal("unexpected match")
	}
}
func sample(ctx context.Context, r *Report) error {
	r.OS = "Windows 10"
	r.Bits = "64"
	r.Queues = []Queue{{Name: "财务", PortType: "WSD", IP: "192.0.2.1", Jobs: 3}}
	r.Events = []Event{{ID: 215, Code: "0x80070bcb"}}
	return nil
}
func TestRoleBeforeProbeAndReceipts(t *testing.T) {
	for _, role := range []string{"client", "host", "direct"} {
		q := Request{Role: role, Queue: "财务", Target: "192.0.2.5", PeerOS: "Windows 7 SP1", PeerBits: "32 位", HostPage: "通过", ClientPage: "失败", Stage: "添加共享", Code: "0x00000709"}
		calls := 0
		probe := func(context.Context, string) []Port { calls++; return []Port{{9100, true}} }
		r, e := audit(context.Background(), q, Evidence{}, sample, probe)
		if e != nil || len(r.Matches) < 2 || !strings.Contains(r.Receipt, "Windows 7 SP1 32 位") || !strings.Contains(r.Receipt, "0x00000709") {
			t.Fatal(r, e)
		}
		if (calls == 1) != (role == "direct") {
			t.Fatalf("%s invoked probe %d times", role, calls)
		}
	}
}
func TestPrivacyAndRepairBoundaries(t *testing.T) {
	b, _ := json.Marshal(Evidence{Community: []byte("secret"), KnownMAC: map[string]string{"secret": "secret"}})
	if string(b) != "{}" {
		t.Fatal(string(b))
	}
	read, _ := os.ReadFile("read.ps1")
	s := strings.ToLower(string(read))
	for _, v := range []string{"select *", "get-printjob", ".document", ".owner", "snmpcommunity", "get-credential", ".message", ".toxml("} {
		if strings.Contains(s, v) {
			t.Fatal("collection", v)
		}
	}
	if !strings.Contains(s, "select name,timesubmitted from win32_printjob") {
		t.Fatal("missing metadata-only query")
	}
	x, _ := os.ReadFile("repair.ps1")
	for _, v := range []string{"set-itemproperty", "smb1", "guest", "win32spl", "remove-item", "rpcaut", "restrictdriver", "invoke-expression"} {
		if strings.Contains(strings.ToLower(string(x)), v) {
			t.Fatal(v)
		}
	}
	for _, r := range []RepairRequest{{Action: "clear_queue", Queue: "Q"}, {Action: "enable_guest", Queue: "Q", Confirmed: true}, {Action: "rebind_wsd", Queue: "Q", IP: "host;cmd", Confirmed: true}, {Action: "clear_queue", Queue: "\\\\host\\share", Confirmed: true}} {
		if Repair(context.Background(), r) == nil {
			t.Fatal(r)
		}
	}
}
func TestDrift(t *testing.T) {
	env := Evidence{KnownMAC: map[string]string{"192.0.2.1": "00-22-33-44-55-66"}, CurrentMAC: map[string]string{"192.0.2.9": "00:22:33:44:55:66"}}
	if v := drift("192.0.2.1", env); len(v) != 1 || !strings.Contains(v[0], "192.0.2.9") {
		t.Fatal(v)
	}
	env.CurrentMAC["192.0.2.1"] = "00:22:33:44:55:66"
	if len(drift("192.0.2.1", env)) > 0 {
		t.Fatal("same address reported")
	}
}
func TestRFC3805(t *testing.T) {
	cols := map[string]map[string]string{printerColumns[0]: {"1.1": "0"}, printerColumns[1]: {"1.1": "A4"}, printerColumns[2]: {"1.1": "3"}, printerColumns[4]: {"1.1": "2000"}, printerColumns[5]: {"1.1": "500", "1.2": "-3"}, printerColumns[6]: {"4": "8"}}
	got := strings.Join(decodeMIB(cols), " ")
	for _, v := range []string{"25%", "A4", "卡纸", "碳粉"} {
		if !strings.Contains(got, v) {
			t.Fatal(got)
		}
	}
	if strings.Contains(got, "-3") || len(decodeMIB(nil)) > 0 {
		t.Fatal("unavailable data")
	}
}
func TestInvalidInput(t *testing.T) {
	for _, q := range []Request{{Role: "bad"}, {Target: "192.0.2.0/24"}, {Target: "255.255.255.255"}, {Stage: "test\npass"}, {Code: "failure secret"}, {ClientPage: "random"}} {
		if _, e := Audit(context.Background(), q, Evidence{}); e == nil {
			t.Fatal(q)
		}
	}
}
