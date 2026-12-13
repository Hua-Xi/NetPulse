// SPDX-License-Identifier: GPL-3.0-only
package ai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandoffIsSeparateFromConversation(t *testing.T) {
	requests := make(chan string, 4)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		requests <- string(raw)
		textAnswer(w, "模拟回答")
	}))
	defer s.Close()
	e := NewEngine(context.Background(), NewRegistry(nil, nil))
	defer e.Close()
	p := preset(s, "openai")
	p.Mask = false
	send := func(turn Turn) string {
		if err := e.Start(p, "", turn, nil); err != nil {
			t.Fatal(err)
		}
		e.wg.Wait()
		if v := e.View(); v.State != "done" {
			t.Fatal(v)
		}
		return <-requests
	}
	send(Turn{Mode: "teach", Prompt: "模拟旧现场-RAW-A"})
	body := send(Turn{Handoff: true, Mode: "teach", Prompt: "只交接摘要-METRIC-7", Scope: []string{"UNRELATED-HOST"}, Evidence: "PRIVATE-PACKET"})
	if !strings.Contains(body, "METRIC-7") || strings.Contains(body, "RAW-A") || strings.Contains(body, "UNRELATED-HOST") || strings.Contains(body, "PRIVATE-PACKET") || len(e.View().Previous) != 0 {
		t.Log("随独立请求发送历史", strings.Contains(body, "RAW-A"), "未选范围", strings.Contains(body, "UNRELATED-HOST"), "未选附件", strings.Contains(body, "PRIVATE-PACKET"))
		t.Error("独立交接带入了旧会话或未选择的附件")
	}
	body = send(Turn{Mode: "teach", Prompt: "继续原对话"})
	if !strings.Contains(body, "RAW-A") || strings.Contains(body, "METRIC-7") {
		t.Error("交接污染了原对话，或原对话的历史意外丢失")
	}
}
