package playbook

import (
	"bytes"
	"context"
	"encoding/json"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"testing"
)

func example(t *testing.T) Tree {
	t.Helper()
	all, e := BuiltinTrees()
	if e != nil || len(all) != 4 {
		t.Fatalf("examples: %v %d", e, len(all))
	}
	return all[0]
}
func TestCommunityRoutes(t *testing.T) {
	tree := example(t)
	for _, c := range []struct{ level, msg, next string }{{"red", "多 DHCP 响应", "dual"}, {"red", "网关没回包", "cloud"}, {"yellow", "没有响应", "cloud"}} {
		o, e := tree.Nodes[0].Follow(c.level, c.msg)
		if e != nil || o.Next != c.next || o.Evidence != c.msg {
			t.Fatalf("observation: %+v %v", o, e)
		}
	}
}
func TestCommunityRejectsInvalidGraphs(t *testing.T) {
	tests := map[string]func(*Tree){
		"shell":          func(b *Tree) { b.Nodes[0].Action = "powershell" },
		"cycle":          func(b *Tree) { b.Nodes[0].Routes[0].Next = b.Start },
		"unreachable":    func(b *Tree) { b.Start = "dual" },
		"missing":        func(b *Tree) { b.Nodes[0].Routes[0].Next = "missing" },
		"duplicate":      func(b *Tree) { b.Nodes = append(b.Nodes, b.Nodes[0]) },
		"regex":          func(b *Tree) { b.Nodes[0].Routes[0].Match = "(?=lookahead)" },
		"fallback":       func(b *Tree) { b.Nodes[0].Routes[1].Status = "green" },
		"unknown status": func(b *Tree) { b.Nodes[0].Routes[0].Status = "ok" },
		"hidden action":  func(b *Tree) { b.Nodes[1].Action = "scan" },
		"choice count": func(b *Tree) {
			for i, n := range b.Nodes {
				if n.Type == "choice" {
					b.Nodes[i].Choices = nil
				}
			}
		},
		"max nodes": func(b *Tree) { b.Nodes = make([]Node, 49) },
	}
	for name, breakIt := range tests {
		t.Run(name, func(t *testing.T) {
			b := example(t)
			breakIt(&b)
			if b.Validate() == nil {
				t.Fatal("accepted invalid tree")
			}
		})
	}
}
func TestCommunityImportBoundsAndPersistence(t *testing.T) {
	b := example(t)
	b.Name = "车间摄像头"
	raw, _ := json.Marshal(b)
	for _, bad := range [][]byte{append(bytes.Clone(raw), []byte(" {}")...), []byte(strings.Repeat(" ", MaxTreeBytes+1)), bytes.Replace(raw, []byte(`"schema":`), []byte(`"script":"x","schema":`), 1)} {
		if _, e := ParseTree(bad); e == nil {
			t.Fatal("bad import accepted")
		}
	}
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	if _, e = SaveTree(ctx, db, raw); e != nil {
		t.Fatal(e)
	}
	if _, e = SaveTree(ctx, db, raw); e == nil {
		t.Fatal("silently overwritten")
	}
	trees, e := Trees(ctx, db)
	if e != nil || len(trees) != 5 || trees[4].Name != b.Name {
		t.Fatalf("restore: %v", e)
	}
}

func TestAPIPABuiltinOffersAndRecoveryPaths(t *testing.T) {
	books, err := BuiltinTrees()
	if err != nil {
		t.Fatal(err)
	}
	var tree Tree
	for _, book := range books {
		if book.Name == "169.254 自动地址排查" {
			tree = book
		}
	}
	if tree.Schema != "netpulse.playbook/2" {
		t.Fatal("missing v2 APIPA builtin")
	}
	cards := make(map[string]Node)
	for _, n := range tree.Nodes {
		cards[n.ID] = n
	}
	for _, tc := range []struct{ status, evidence, want string }{
		{"yellow", "等待时间内没有收到匹配的 Offer。仍需核对。", "zero_offer"},
		{"yellow", "本次未收到 DHCP Offer", "zero_offer"},
		{"yellow", "UDP 68 被系统 DHCP 客户端占用", "offer_evidence"},
		{"yellow", "探针未完成", "offer_evidence"},
		{"yellow", "本次未收到 DHCP Offer / 广播发送失败", "offer_evidence"},
		{"green", "收到一台 DHCP 回包：192.0.2.1", "offer_seen"},
		{"red", "多 DHCP 响应，请核对授权服务器", "offer_seen"},
		{"green", "发现 DHCP Offer：1", "offer_seen"},
		{"yellow", "发现 DHCP Offer：0 / 缺少权限", "offer_evidence"},
	} {
		obs, err := cards["offer"].Follow(tc.status, tc.evidence)
		if err != nil || obs.Next != tc.want {
			t.Errorf("evidence %q: %+v, %v", tc.evidence, obs, err)
		}
	}
	for _, path := range [][]string{
		{"local", "link_light", "lease", "offer_source", "offer", "zero_offer", "direct", "direct_end"},
		{"offer_evidence", "zero_offer", "vlan", "static_check", "static_down"},
		{"zero_offer", "upstream", "static_check", "record"},
		{"zero_offer", "wire", "link_pending"},
		{"offer_seen", "pool", "static_check", "static_up"},
		{"offer_seen", "policy", "static_check", "static_down"},
		{"offer_seen", "stack", "restored"},
		{"offer_evidence", "unmeasured", "record"},
	} {
		for i := 0; i+1 < len(path); i++ {
			n, dest := cards[path[i]], path[i+1]
			found := false
			for _, c := range n.Choices {
				found = found || c.Next == dest
			}
			for _, r := range n.Routes {
				found = found || r.Next == dest
			}
			if !found {
				t.Fatalf("broken APIPA route %v at %s", path, n.ID)
			}
		}
	}

	db, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	raw, err := json.Marshal(tree)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateTree(context.Background(), db, raw); err == nil {
		t.Fatal("accepted overwrite of built-in APIPA tree")
	}
}
