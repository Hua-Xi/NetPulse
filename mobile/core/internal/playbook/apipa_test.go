// SPDX-License-Identifier: GPL-3.0-only
package playbook

import "testing"

func TestAPIPATreeSeparatesCompletedDHCPAndUnmeasured(t *testing.T) {
	raw, err := examples.ReadFile("examples/04-apipa-169.netpulse-playbook.json")
	if err != nil {
		t.Fatal(err)
	}
	tree, err := ParseTree(raw)
	if err != nil || tree.Name != "169.254 自动地址排查" || tree.Schema != "netpulse.playbook/2" {
		t.Fatal(tree.Name, err)
	}
	var offer Node
	for _, n := range tree.Nodes {
		if n.ID == "offer" {
			offer = n
		}
	}
	for _, c := range []struct{ status, evidence, want string }{
		{"yellow", "未测 · 尚未配对", "offer_evidence"},
		{"yellow", "本轮 DHCP 未完成 · 网卡断开", "offer_evidence"},
		{"yellow", "本次未收到 DHCP Offer", "zero_offer"},
		{"green", "发现 DHCP Offer：1 / 192.0.2.1", "offer_seen"},
		{"red", "多 DHCP 响应，请核对授权服务器", "offer_seen"},
	} {
		step, e := offer.Follow(c.status, c.evidence)
		if e != nil || step.Next != c.want {
			t.Fatal(c, step, e)
		}
	}
}
