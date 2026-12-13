// SPDX-License-Identifier: GPL-3.0-only
package rectify

import (
	"strings"
	"testing"
)

func TestReviewRequiresEvidenceAndCurrentVersion(t *testing.T) {
	b := New("A", nil)
	item := Item{Place: "  入口  ", Issue: "间歇性黑屏", Stage: "open"}
	change := Edit{Revision: b.Revision, Item: item}
	if _, err := New("B", nil).Apply(change); err == nil {
		t.Fatal("cross-site write")
	}
	rows, e := b.Apply(change)
	if e != nil || len(rows) != 1 || rows[0].ID == "" || rows[0].Place != "入口" || len(b.Items) != 0 {
		t.Fatal(rows, e)
	}
	b = New("A", rows)
	if _, e = b.Apply(change); e == nil {
		t.Fatal("stale duplicate write")
	}
	change.Revision = b.Revision
	change.Item = rows[0]
	change.Item.Stage = "done"
	if _, e = b.Apply(change); e == nil {
		t.Fatal("no retest evidence")
	}
	change.Item.Proof = "更换水晶头，连续观察 10 分钟正常"
	finished, e := b.Apply(change)
	if e != nil || finished[0].Label() != "已复测通过" || finished[0].CreatedAt != rows[0].CreatedAt || rows[0].Stage != "open" {
		t.Fatal(finished, e)
	}
	b = New("A", finished)
	change.Revision = b.Revision
	change.Remove = true
	if out, e := b.Apply(change); e != nil || len(out) != 0 {
		t.Fatal(out, e)
	}
}
func TestRejectInvalidAndSensitive(t *testing.T) {
	b := New("A", nil)
	for _, i := range []Item{
		{Place: " ", Issue: "问题", Stage: "open"},
		{Place: "门口", Issue: "密码：测试样本", Stage: "retest"},
		{Place: "门口", Issue: "画面", Stage: "done", Proof: " \t "},
		{Place: "门口", Issue: "画面", Stage: "unknown"},
		{Place: "门口", Issue: "画面", Stage: "retest", Owner: strings.Repeat("甲", 41)},
		{Place: "门口", Issue: "画面", Stage: "open", Proof: "rtsp://u:p@10.0.0.1"},
	} {
		if _, err := b.Apply(Edit{Revision: b.Revision, Item: i}); err == nil {
			t.Fatal("accepted", i)
		}
	}
}
