package lanlink

import (
	"encoding/json"
	"strings"
	"testing"

	"netpulse/internal/l2radar"
	"netpulse/internal/playbook"
)

func TestObservedDHCPFollowsPublishedTree(t *testing.T) {
	trees, err := playbook.BuiltinTrees()
	if err != nil {
		t.Fatal(err)
	}
	var raw []byte
	for _, tree := range trees {
		if tree.Start == "dhcp" {
			raw, err = json.Marshal(tree)
			break
		}
	}
	h := receiver(t, nil)
	if err != nil || h.Publish("playbook", raw) != nil {
		t.Fatal("missing sample tree", err)
	}
	q := ProbeRequest{Action: "dhcp_rogue", Node: "dhcp"}
	if _, err := h.delegatedCard(q, "old"); err == nil {
		t.Fatal("accepted stale shared tree")
	}
	card, err := h.delegatedCard(q, treeVersion(raw))
	if err != nil {
		t.Fatal(err)
	}
	r := l2radar.Report{State: "complete", Offers: []l2radar.Offer{{Server: "192.0.2.1"}, {Server: "192.0.2.2"}}}
	v := assess(q.Action, r)
	next, err := card.Follow(v.Status, v.Evidence)
	if err != nil || next.Next != "dual" {
		t.Fatalf("%+v %v", next, err)
	}
	r.Offers[1] = r.Offers[0]
	if got := assess(q.Action, r).Status; got != "green" {
		t.Fatal(got)
	}
	r.State = "unavailable"
	if got := assess(q.Action, r).Status; got != "yellow" {
		t.Fatal(got)
	}
	r.Offers = nil
	v = assess(q.Action, r)
	if !strings.Contains(v.Evidence, "未完成") || strings.Contains(v.Evidence, "未收到") {
		t.Fatalf("reported zero Offers for an incomplete observation: %+v", v)
	}
	q.Action = "radar"
	if _, err := h.delegatedCard(q, treeVersion(raw)); err == nil {
		t.Fatal("accepted mismatched card")
	}
}
