package playbook

import (
	"encoding/json"
	"testing"
)

func TestV2ParametersAndOptions(t *testing.T) {
	if len(allowedActions) != 22 {
		t.Fatalf("tools %d", len(allowedActions))
	}
	tr := Tree{Schema: "netpulse.playbook/2", Name: "试跑", Start: "a", Nodes: []Node{{ID: "a", Type: "probe", Title: "网页", Action: "http_check", Params: &Params{URL: "https://example.org/", ExpectStatus: 204, Match: "正常", TimeoutSec: 3, Note: "门口"}, Routes: []Route{{Next: "b"}}}, {ID: "b", Type: "choice", Title: "亮灯吗", Instructions: "查看端口指示灯", Choices: []Choice{{"红", "c"}, {"黄", "c"}, {"绿", "c"}, {"蓝", "c"}, {"不亮", "c"}, {"闪烁", "c"}}}, {ID: "c", Type: "ending", Title: "完成", AIHandoff: true, Steps: []string{"查线"}}}}
	buf, _ := json.Marshal(tr)
	parsed, e := ParseTree(buf)
	if e != nil || parsed.Nodes[0].Params.ExpectStatus != 204 || !parsed.Nodes[2].AIHandoff {
		t.Fatal(parsed, e)
	}
	for _, p := range []Params{{Port: 65536}, {ExpectStatus: 90}, {Size: 9999}, {TimeoutSec: 31}, {Match: "("}, {URL: "https://user:token@example.org/secret"}} {
		if (Node{Type: "probe", Action: "http_check", Params: &p}).ValidateCard() == nil {
			t.Fatalf("accepted %#v", p)
		}
	}
}
func TestScanLimitsBeforeExecution(t *testing.T) {
	for _, ip := range []string{"10.0.0.0/8", "203.0.113.0/24", "224.0.0.1", "127.0.0.1,10.0.0.1"} {
		if (Node{Type: "probe", Action: "scan", Params: &Params{Target: ip}}).ValidateCard() == nil {
			t.Fatal(ip)
		}
	}
}
