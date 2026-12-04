package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

const testKey = "PRIVATE_TEST_SECRET_aZ912345"

type recorder struct{ reads, probes atomic.Int32 }

func (r *recorder) Read(ctx context.Context, n string) (any, error) {
	r.reads.Add(1)
	return Object{"gateway": "192.168.1.1"}, nil
}
func (r *recorder) Measure(ctx context.Context, n string, a Object) (Result, error) {
	r.probes.Add(1)
	return Result{Data: a, SessionID: "measurement"}, nil
}
func preset(srv *httptest.Server, proto string) Preset {
	return Preset{Name: "fixture", BaseURL: srv.URL, Protocol: proto, Model: "fixture", Mask: true, Timeout: 3, MaxSteps: 8}
}
func newTestEngine(t *testing.T) (*Engine, *recorder) {
	t.Helper()
	spy := new(recorder)
	e := NewEngine(context.Background(), NewRegistry(spy, spy))
	t.Cleanup(e.Close)
	return e, spy
}
func until(t *testing.T, e *Engine, test func(View) bool) View {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		v := e.View()
		if test(v) {
			return v
		}
		time.Sleep(time.Millisecond * 4)
	}
	t.Fatalf("unexpected state %+v", e.View())
	return View{}
}
func final(t *testing.T, e *Engine) View {
	return until(t, e, func(v View) bool { return v.State == "done" || v.State == "failed" || v.State == "stopped" })
}
func launch(t *testing.T, e *Engine, p Preset) {
	t.Helper()
	if err := e.Start(p, testKey, Turn{Prompt: "诊断 192.168.1.1", Mode: "agent", AllRead: true, Scope: []string{"192.168.1.1"}}, []string{"192.168.1.1"}); err != nil {
		t.Fatal(err)
	}
}
func sse(w http.ResponseWriter, obj any) {
	b, _ := json.Marshal(obj)
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprintf(w, "data: %s\n\n", b)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}
func open(w http.ResponseWriter, delta Object, finish string) {
	sse(w, Object{"choices": []Object{{"delta": delta, "finish_reason": finish}}})
}
func textAnswer(w http.ResponseWriter, s string) { open(w, Object{"content": s}, "stop") }
func toolAnswer(w http.ResponseWriter, n, args string) {
	mid := len(args) / 2
	for mid > 0 && !utf8.RuneStart(args[mid]) {
		mid--
	}
	open(w, Object{"tool_calls": []Object{{"index": 0, "id": "call_1", "function": Object{"name": n, "arguments": args[:mid]}}}}, "")
	open(w, Object{"tool_calls": []Object{{"index": 0, "function": Object{"arguments": args[mid:]}}}}, "tool_calls")
}
func TestStreamingNativeMultiStep(t *testing.T) {
	for _, protocol := range []string{"openai", "gemini"} {
		t.Run(protocol, func(t *testing.T) {
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				body := string(b)
				n := requests.Add(1)
				if strings.Contains(body, "192.168.1.1") || strings.Contains(body, testKey) || !strings.Contains(body, "GATEWAY") {
					t.Error("private data on wire")
				}
				if protocol == "openai" {
					if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+testKey {
						t.Error("wrong authorization/URL")
					}
					if n > 1 && !strings.Contains(body, `"tool_call_id":"call_1"`) {
						t.Error("missing native result")
					}
					switch n {
					case 1:
						toolAnswer(w, "get_env_and_nics", "{}")
					case 2:
						toolAnswer(w, "run_ping", `{"target":"GATEWAY"}`)
					default:
						open(w, Object{"content": "实测 "}, "")
						textAnswer(w, "GATEWAY 正常")
					}
				} else {
					if r.URL.Path != "/v1beta/models/fixture:streamGenerateContent" || r.URL.Query().Get("alt") != "sse" || r.Header.Get("x-goog-api-key") != testKey {
						t.Error("wrong Gemini authorization/URL")
					}
					if n > 1 && (!strings.Contains(body, "functionResponse") || !strings.Contains(body, "signature-local")) {
						t.Error("native Gemini result/signature missing")
					}
					var part Object
					switch n {
					case 1:
						part = Object{"functionCall": Object{"id": "g1", "name": "get_env_and_nics", "args": Object{}}, "thoughtSignature": "signature-local"}
					case 2:
						part = Object{"functionCall": Object{"id": "g2", "name": "run_ping", "args": Object{"target": "GATEWAY"}}, "thoughtSignature": "signature-local"}
					default:
						part = Object{"text": "GATEWAY 正常"}
					}
					sse(w, Object{"candidates": []Object{{"content": Object{"parts": []Object{part}}, "finishReason": "STOP"}}})
				}
			}))
			defer srv.Close()
			e, spy := newTestEngine(t)
			launch(t, e, preset(srv, protocol))
			v := final(t, e)
			if v.State != "done" || !strings.Contains(v.Text, "192.168.1.1") || requests.Load() != 3 || spy.probes.Load() != 1 || spy.reads.Load() != 1 || len(v.Cards) != 2 {
				t.Fatalf("%+v", v)
			}
		})
	}
}
func TestHighLoadCannotInheritConsentAndMutationsNeverExecute(t *testing.T) {
	for _, tool := range []string{"run_burst_ping", "run_ip_sweep", "run_size_sweep", "propose_nic_ip_or_metric_change", "arbitrary_shell", "run_tcping", "run_switch_command"} {
		t.Run(tool, func(t *testing.T) {
			args := `{"target":"GATEWAY"}`
			if strings.HasPrefix(tool, "propose") {
				args = `{"plan":"调整指定网卡 Metric"}`
			}
			if tool == "run_switch_command" {
				// A 30-line proposal with multibyte descriptions exceeds the old
				// 4 KiB card limit. The approver must see the last line too.
				commands := "configure terminal\ninterface GigabitEthernet1/0/1\n" + strings.Repeat("description "+strings.Repeat("甲", 55)+"\n", 27) + "end"
				payload, err := json.Marshal(Object{"session": "fixture", "device": "COM3", "vendor": "cisco", "commands": commands})
				if err != nil {
					t.Fatal(err)
				}
				args = string(payload)
			}
			if tool == "run_tcping" {
				args = `{"target":"GATEWAY","port":3812}`
			}
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if hits.Add(1) == 1 {
					toolAnswer(w, tool, args)
				} else {
					textAnswer(w, "完成")
				}
			}))
			defer srv.Close()
			e, spy := newTestEngine(t)
			launch(t, e, preset(srv, "openai"))
			if strings.HasPrefix(tool, "run_") {
				v := until(t, e, func(v View) bool { return v.State == "approval" })
				if tool == "run_switch_command" && (len(v.Cards) != 1 || v.Cards[0].Args != args) {
					t.Fatal("incomplete configuration preview")
				}
				if spy.probes.Load() != 0 {
					t.Fatal("executed before approval")
				}
				if e.Decide(v.TurnID+1, 1, true) == nil || e.Decide(v.TurnID, 2, true) == nil {
					t.Fatal("stale approval accepted")
				}
				allow := tool != "run_tcping"
				if err := e.Decide(v.TurnID, 1, allow); err != nil {
					t.Fatal(err)
				}
				v = final(t, e)
				if (allow && spy.probes.Load() != 1) || (!allow && spy.probes.Load() != 0) || e.Decide(v.TurnID, 1, true) == nil {
					t.Fatal(v)
				}
			} else {
				v := final(t, e)
				want := "blocked"
				if strings.HasPrefix(tool, "propose") {
					want = "proposal"
				}
				if len(v.Cards) != 1 || v.Cards[0].Status != want || spy.probes.Load() != 0 {
					t.Fatal(v)
				}
			}
		})
	}
}
func TestFallbackAndStepBudget(t *testing.T) {
	for _, protocol := range []string{"openai", "gemini"} {
		for _, again := range []bool{true, false} {
			t.Run(fmt.Sprint(protocol, again), func(t *testing.T) {
				var hits atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					b, _ := io.ReadAll(r.Body)
					n := hits.Add(1)
					if n == 1 {
						http.Error(w, "function calling not supported", 400)
						return
					}
					if strings.Contains(string(b), `"tools":`) {
						t.Error("native tools in JSON mode")
					}
					text := `{"tool":"get_env_and_nics","arguments":{}}`
					if !again && n == 3 {
						text = `{"answer":"完成"}`
					}
					if protocol == "openai" {
						textAnswer(w, text)
					} else {
						sse(w, Object{"candidates": []Object{{"content": Object{"parts": []Object{{"text": text}}}, "finishReason": "STOP"}}})
					}
				}))
				defer srv.Close()
				e, spy := newTestEngine(t)
				p := preset(srv, protocol)
				p.MaxSteps = 1
				launch(t, e, p)
				v := final(t, e)
				if spy.reads.Load() != 1 || hits.Load() != 3 || (again && v.State != "failed") || (!again && v.Text != "完成") {
					t.Fatal(v)
				}
			})
		}
	}
}
func TestMalformedStoppedAndHTTPFailures(t *testing.T) {
	for _, protocol := range []string{"openai", "gemini"} {
		for _, mode := range []string{"bad", "truncated", "json", "429", "500", "timeout", "cancel"} {
			t.Run(protocol+"/"+mode, func(t *testing.T) {
				entered, exited := make(chan struct{}), make(chan struct{})
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					close(entered)
					defer close(exited)
					switch mode {
					case "429":
						http.Error(w, testKey, 429)
					case "500":
						http.Error(w, testKey, 500)
					case "bad":
						fmt.Fprint(w, "{broken")
					case "json":
						if protocol == "openai" {
							textAnswer(w, "{broken")
						} else {
							sse(w, Object{"candidates": []Object{{"content": Object{"parts": []Object{{"text": "{broken"}}}, "finishReason": "STOP"}}})
						}
					case "truncated":
						open(w, Object{"tool_calls": []Object{{"index": 0, "function": Object{"name": "run_ping", "arguments": "{}"}}}}, "")
					default:
						<-r.Context().Done()
					}
				}))
				defer srv.Close()
				e, spy := newTestEngine(t)
				p := preset(srv, protocol)
				p.Timeout = 1
				launch(t, e, p)
				if mode == "cancel" {
					select {
					case <-entered:
					case <-time.After(time.Second * 3):
						t.Fatal("not started")
					}
					if err := e.Control(e.View().TurnID, "stop", ""); err != nil {
						t.Fatal(err)
					}
				}
				v := final(t, e)
				select {
				case <-exited:
				case <-time.After(time.Second):
					t.Fatal("request leaked")
				}
				data, _ := json.Marshal(v)
				if strings.Contains(string(data), testKey) || v.State == "done" || spy.probes.Load() != 0 {
					t.Fatal("invalid outcome")
				}
			})
		}
	}
}
func TestPauseSteerAndStreamKeyRedaction(t *testing.T) {
	var hits atomic.Int32
	partial := make(chan struct{})
	leave := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch hits.Add(1) {
		case 1:
			open(w, Object{"content": "进度 " + testKey[:9]}, "")
			close(partial)
			<-r.Context().Done()
			close(leave)
		default:
			if !strings.Contains(string(b), "新线索") {
				t.Error("steering lost")
			}
			textAnswer(w, "结果 "+testKey)
		}
	}))
	defer srv.Close()
	e, _ := newTestEngine(t)
	launch(t, e, preset(srv, "openai"))
	<-partial
	v := until(t, e, func(v View) bool { return strings.Contains(v.Text, "进度") })
	if strings.Contains(v.Text, testKey[:9]) {
		t.Fatal("partial secret visible")
	}
	if err := e.Control(v.TurnID, "pause", ""); err != nil {
		t.Fatal(err)
	}
	<-leave
	if !e.View().Paused {
		t.Fatal("pause lost")
	}
	if err := e.Control(v.TurnID, "steer", "新线索"); err != nil {
		t.Fatal(err)
	}
	v = final(t, e)
	if v.State != "done" || strings.Contains(v.Text, testKey) || !strings.Contains(v.Text, "已隐藏") {
		t.Fatal(v)
	}
}
func TestRegistryValidationAndScope(t *testing.T) {
	r := NewRegistry(nil, nil)
	if tdef, _, err := r.check("run_blame", `{"target":"http://127.0.0.1/"}`); err != nil || tdef.Risk != ReadOnly {
		t.Fatal(tdef, err)
	}
	if tdef, _, err := r.check("run_packet_capture", `{"interface":1}`); err != nil || tdef.Risk != ReadOnly {
		t.Fatal("capture registration", err)
	}
	if tdef, _, err := r.check("get_lan_measurements", `{}`); err != nil || tdef.Risk != ReadOnly {
		t.Fatal("内网测速证据必须只读", err)
	}
	if len(r.List()) != 45 {
		t.Fatal(len(r.List()))
	}
	for _, tc := range [][2]string{{"run_ip_sweep", `{"target":"10.0.0.0/8"}`}, {"run_tcping", `{"target":"x","port":65536}`}, {"run_ping", `{"target":"x","count":999999}`}, {"run_mtr", `null`}, {"run_ping", `{}`}, {"unknown", `{}`}} {
		if _, _, e := r.check(tc[0], tc[1]); e == nil {
			t.Fatal(tc)
		}
	}
	if inScope("run_tcping", Object{"target": "127.0.0.1", "port": float64(80)}, []string{"127.0.0.1"}) {
		t.Fatal("port expansion")
	}
}
