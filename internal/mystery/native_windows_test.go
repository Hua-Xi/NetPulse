package mystery

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWindowsReadOnlyOfficeEvidence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r := local(ctx, Request{Mode: "all", ErrorCode: "1219"})
	keys := map[string]bool{}
	for _, f := range r.Findings {
		if f.Detail == "" {
			t.Fatal(f.Title)
		}
		keys[f.Title] = true
		if f.Title == "已有共享连接" && !strings.Contains(f.Detail, "1219") {
			t.Fatal(f)
		}
	}
	for _, title := range []string{"活动网络", "来宾访问", "共享签名", "空密码限制", "已有共享连接"} {
		if !keys[title] {
			t.Fatal(title)
		}
	}
	t.Logf("%d local findings, %d share mappings", len(r.Findings), len(r.Sessions))
}
