package playbook

import (
	"encoding/json"
	"testing"
)

func TestBuiltInTreesRoundTripAndEvidenceBranches(t *testing.T) {
	trees, err := BuiltinTrees()
	if err != nil || len(trees) != 3 {
		t.Fatalf("trees=%d: %v", len(trees), err)
	}
	for _, tree := range trees {
		raw, err := json.Marshal(tree)
		if err != nil {
			t.Fatal(err)
		}
		normalized, err := ParseTree(raw)
		if err != nil || normalized.Start != tree.Start {
			t.Fatal(normalized.Start, err)
		}
	}
	node := Node{Routes: []Route{{Status: "red", Match: "多 DHCP|Offer", Next: "rogue"}, {Next: "manual"}}}
	got, err := node.Follow("red", "多 DHCP 响应")
	if err != nil || got.Next != "rogue" {
		t.Fatal(got, err)
	}
	got, err = node.Follow("red", "未知")
	if err != nil || got.Next != "manual" {
		t.Fatal(got, err)
	}
}

func TestCardV2RetainsParamsObservationsAndHandoff(t *testing.T) {
	const raw = `{"schema":"netpulse.playbook/2","name":"跨端验收","start":"check","nodes":[
      {"id":"check","type":"probe","title":"检查网页","action":"http_check","params":{"url":"https://example.test","expectStatus":204,"timeoutSec":4,"note":"测试"},"routes":[{"next":"observe"}]},
      {"id":"observe","type":"choice","title":"核对灯号","instructions":"观察设备灯号","choices":[{"label":"一","next":"done"},{"label":"二","next":"done"},{"label":"三","next":"done"},{"label":"四","next":"done"},{"label":"五","next":"done"},{"label":"六","next":"done"}]},
      {"id":"done","type":"ending","title":"转交会诊","steps":["报告结果"],"ai_handoff":true}
    ]}`
	tree, err := ParseTree([]byte(raw))
	if err != nil || len(tree.Nodes) != 3 || tree.Nodes[0].Params.ExpectStatus != 204 || len(tree.Nodes[1].Choices) != 6 || !tree.Nodes[2].AIHandoff {
		t.Fatal(tree, err)
	}
	serialized, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseTree(serialized)
	if err != nil || back.Nodes[1].Instructions != "观察设备灯号" {
		t.Fatal(back, err)
	}
}
