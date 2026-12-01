package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Call struct{ ID, Name, Args string }
type message struct {
	Role, Text string
	Calls      []Call
	ReplyTo    *Call
	Parts      []json.RawMessage
	Reasoning  string
}
type answer struct {
	Text      string
	Calls     []Call
	Parts     []json.RawMessage
	Reasoning string
}

const maxWire = 2 << 20

var errWire = errors.New("服务返回了损坏、不完整或过大的响应")
var errNoTools = errors.New("模型不支持原生工具调用")

func endpoint(p Preset, stream bool) string {
	base := strings.TrimRight(p.BaseURL, "/")
	if p.Protocol == "openai" {
		if strings.HasSuffix(base, "/chat/completions") {
			return base
		}
		u, _ := url.Parse(base)
		if u.Path == "" {
			base += "/v1"
		}
		return base + "/chat/completions"
	}
	u, _ := url.Parse(base)
	if u.Path == "" {
		base += "/v1beta"
	}
	suffix := ":generateContent"
	if stream {
		suffix = ":streamGenerateContent?alt=sse"
	}
	return base + "/models/" + url.PathEscape(p.Model) + suffix
}
func requestBody(p Preset, system string, history []message, tools []Tool, stream bool) Object {
	declarations := []Object{}
	for _, t := range tools {
		schema := t.Schema
		if p.Protocol == "gemini" {
			schema = Object{"type": "OBJECT", "properties": t.Schema["properties"]}
			if len(t.Schema["required"].([]string)) > 0 {
				schema["required"] = t.Schema["required"]
			}
		}
		decl := Object{"name": t.Name, "description": t.Description, "parameters": schema}
		if p.Protocol == "openai" {
			decl = Object{"type": "function", "function": decl}
		}
		declarations = append(declarations, decl)
	}
	if p.Protocol == "openai" {
		rows := []Object{{"role": "system", "content": system}}
		for _, m := range history {
			row := Object{"role": m.Role, "content": m.Text}
			if m.Reasoning != "" {
				row["reasoning_content"] = m.Reasoning
			}
			if m.ReplyTo != nil {
				row["tool_call_id"] = m.ReplyTo.ID
			}
			if len(m.Calls) > 0 {
				var calls []Object
				for _, c := range m.Calls {
					calls = append(calls, Object{"id": c.ID, "type": "function", "function": Object{"name": c.Name, "arguments": c.Args}})
				}
				row["tool_calls"] = calls
			}
			rows = append(rows, row)
		}
		b := Object{"model": p.Model, "stream": stream, "messages": rows}
		if len(declarations) > 0 {
			b["tools"] = declarations
		}
		return b
	}
	parts := func(s string) []Object { return []Object{{"text": s}} }
	rows := []Object{}
	for i := 0; i < len(history); i++ {
		m := history[i]
		role := "user"
		var ps any = parts(m.Text)
		if m.Role == "assistant" {
			role = "model"
			if len(m.Parts) > 0 {
				ps = m.Parts
			}
		}
		if m.ReplyTo != nil {
			var results []Object
			for ; i < len(history) && history[i].ReplyTo != nil; i++ {
				item := history[i]
				v := Object{"name": item.ReplyTo.Name, "response": Object{"result": item.Text}}
				if item.ReplyTo.ID != "" {
					v["id"] = item.ReplyTo.ID
				}
				results = append(results, Object{"functionResponse": v})
			}
			i--
			ps = results
		}
		rows = append(rows, Object{"role": role, "parts": ps})
	}
	b := Object{"systemInstruction": Object{"parts": parts(system)}, "contents": rows}
	if len(declarations) > 0 {
		b["tools"] = []Object{{"functionDeclarations": declarations}}
	}
	return b
}

type openChunk struct {
	Choices []struct {
		Index   int
		Delta   openDelta
		Message openDelta
		Finish  string `json:"finish_reason"`
	}
	Error json.RawMessage
}
type openDelta struct {
	Content   string
	Reasoning string `json:"reasoning_content"`
	Calls     []struct {
		Index    int
		ID       string
		Function struct{ Name, Arguments string }
	} `json:"tool_calls"`
}
type gemChunk struct {
	Candidates []struct {
		Content struct{ Parts []json.RawMessage }
		Finish  string `json:"finishReason"`
	}
	Error json.RawMessage
}

func converse(ctx context.Context, p Preset, key, system string, history []message, tools []Tool, stream bool, onText func(string)) (answer, error) {
	var result answer
	body, e := json.Marshal(requestBody(p, system, history, tools, stream))
	if e != nil {
		return result, errWire
	}
	if key != "" && bytes.Contains(body, []byte(key)) {
		return result, errors.New("请求内容含有已配置的 Key，请移除后重试")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.Timeout)*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", endpoint(p, stream), bytes.NewReader(body))
	if e != nil {
		return result, errors.New("无效服务地址")
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		if p.Protocol == "gemini" {
			req.Header.Set("x-goog-api-key", key)
		} else {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	transport, e := routedTransport(req, p.EgressInterface)
	if e != nil {
		return result, e
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if p.EgressInterface != "" {
			return result, errors.New("所选网卡连不上这个 AI 接口，请核对网卡、代理和证书，或切回自动出口")
		}
		return result, errors.New("无法连接配置的 API，请检查地址、网络和证书")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 16385))
		if len(tools) > 0 && (res.StatusCode == 400 || res.StatusCode == 422 || res.StatusCode == 501 || res.StatusCode == 404) {

			s := strings.ToLower(string(b))
			if (strings.Contains(s, "tool") || strings.Contains(s, "function")) && (strings.Contains(s, "support") || strings.Contains(s, "unknown") || strings.Contains(s, "not enabled") || strings.Contains(s, "not allowed")) {
				return result, errNoTools
			}
		}
		return result, providerError(res.StatusCode, b, key)
	}
	calls := map[int]Call{}
	finished := false
	consume := func(data []byte, streamed bool) error {
		if p.Protocol == "gemini" {
			var chunk gemChunk
			if json.Unmarshal(data, &chunk) != nil || len(chunk.Error) > 0 || len(chunk.Candidates) == 0 {
				return errWire
			}
			c := chunk.Candidates[0]
			if c.Finish != "" {
				if c.Finish != "STOP" {
					return errWire
				}
				finished = true
			}
			for _, part := range c.Content.Parts {
				var v struct {
					Text         string
					Thought      bool
					FunctionCall *struct {
						ID, Name string
						Args     json.RawMessage
					}
				}
				if json.Unmarshal(part, &v) != nil {
					return errWire
				}
				result.Parts = append(result.Parts, part)
				if !v.Thought {
					result.Text += v.Text
				}
				if f := v.FunctionCall; f != nil {
					if len(result.Calls) >= 15 {
						return errWire
					}
					result.Calls = append(result.Calls, Call{f.ID, f.Name, string(f.Args)})
				}
			}
		} else {
			var chunk openChunk
			if json.Unmarshal(data, &chunk) != nil || len(chunk.Error) > 0 {
				return errWire
			}
			for _, choice := range chunk.Choices {
				if choice.Index != 0 {
					continue
				}
				d := choice.Delta
				if !streamed {
					d = choice.Message
				}
				if choice.Finish != "" {
					if choice.Finish != "stop" && choice.Finish != "tool_calls" {
						return errWire
					}
					finished = true
				}
				result.Text += d.Content
				result.Reasoning += d.Reasoning
				for i, f := range d.Calls {
					idx := f.Index
					if !streamed {
						idx = i
					}
					if idx < 0 || idx >= 15 {
						return errWire
					}
					c := calls[idx]
					c.ID += f.ID
					c.Name += f.Function.Name
					c.Args += f.Function.Arguments
					if len(c.Args) > argumentLimit(c.Name) || len(c.ID) > 256 || len(c.Name) > 128 {
						return errWire
					}
					calls[idx] = c
				}
			}
		}
		if len(result.Text) > 64000 || len(result.Reasoning) > 64000 {
			return errWire
		}
		if onText != nil {
			onText(result.Text)
		}
		return nil
	}
	limited := &io.LimitedReader{R: res.Body, N: maxWire + 1}
	if strings.Contains(strings.ToLower(res.Header.Get("Content-Type")), "text/event-stream") {
		scanner := bufio.NewScanner(limited)
		scanner.Buffer(make([]byte, 4096), 256<<10)
		var lines []string
		dispatch := func() error {
			if len(lines) == 0 {
				return nil
			}
			s := strings.Join(lines, "\n")
			lines = nil
			if s == "[DONE]" {
				return nil
			}
			return consume([]byte(s), true)
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if e = dispatch(); e != nil {
					return result, e
				}
			} else if strings.HasPrefix(line, "data:") {
				lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		if scanner.Err() != nil || dispatch() != nil || !finished {
			return result, errWire
		}
	} else {
		b, e := io.ReadAll(limited)
		if e != nil || consume(b, false) != nil || !finished {
			return result, errWire
		}
	}
	if limited.N == 0 {
		return result, errWire
	}
	indices := make([]int, 0, len(calls))
	for i := range calls {
		indices = append(indices, i)
	}
	sort.Ints(indices)
	for _, i := range indices {
		c := calls[i]
		if c.ID == "" || c.Name == "" {
			return result, errWire
		}
		result.Calls = append(result.Calls, c)
	}
	if len(result.Calls) == 0 && strings.TrimSpace(result.Text) == "" {
		return result, errWire
	}
	return result, nil
}
