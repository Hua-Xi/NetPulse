package ghostloss

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestStaticTracePreservesPeakAndSplitsMissingSamples(t *testing.T) {
	report := Report{Config: Config{Targets: []string{"private.example"}}, Frames: []Frame{
		{ElapsedMS: 0, Points: []Point{{OK: true, RTT: .1}}},
		{ElapsedMS: 1, Points: []Point{{OK: true, RTT: 10}}},
		{ElapsedMS: 2, Points: []Point{{Unknown: true}}},
		{ElapsedMS: 1000, Points: []Point{{OK: true, RTT: .1}}},
	}}
	html, err := HTML(report, true)
	if err != nil {
		t.Fatal(err)
	}
	page := string(html)
	start := strings.Index(page, `id="trace-0"`)
	if start < 0 {
		t.Fatal("missing SVG trace")
	}
	end := strings.Index(page[start:], `/>`)
	if end < 0 {
		t.Fatal("missing SVG trace")
	}
	trace := page[start : start+end]
	if !strings.Contains(trace, `d="M38.00 178.46h.1L38.59 26.00M626.00 178.46h.1"`) {
		t.Fatalf("static waveform lost its peak, break or isolated point: %s", trace)
	}
	if strings.Contains(page, "private.example") || strings.Contains(page, "<canvas") || !strings.Contains(page, `id="cursor"`) {
		t.Fatal("masked SVG capsule is invalid")
	}
}

// Open the exact bytes delivered to a recipient, with JavaScript disabled. Count
// colored pixels on the far side of the plot, beyond the summary's colored labels.
func TestChromiumCapsulePaintsAllFourTracesWithoutScripts(t *testing.T) {
	browser := os.Getenv("CHROME_BIN")
	if browser == "" {
		for _, name := range []string{"chromium", "google-chrome", "chrome", "msedge"} {
			if exe, err := exec.LookPath(name); err == nil {
				browser = exe
				break
			}
		}
	}
	if browser == "" {
		t.Skip("Chromium unavailable")
	}
	r := Report{Config: Config{Targets: []string{"a", "b", "c", "d"}}}
	for i := 0; i < 5; i++ {
		f := Frame{ElapsedMS: int64(i * 500)}
		for j := 1; j <= 4; j++ {
			f.Points = append(f.Points, Point{OK: true, RTT: float64(j*10 + i)})
		}
		r.Frames = append(r.Frames, f)
	}
	capsule, err := HTML(r, true)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "script-src 'none'")
		_, _ = w.Write(capsule)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	profile := filepath.Join(dir, "profile")
	cmd := exec.CommandContext(ctx, browser, "--headless", "--disable-gpu", "--disable-dev-shm-usage", "--no-sandbox", "--no-first-run", "--disable-background-networking", "--remote-allow-origins=http://127.0.0.1", "--remote-debugging-port=0", "--user-data-dir="+profile, "about:blank")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		// Give the browser and its profile writers a chance to exit together.
		timer := time.AfterFunc(2*time.Second, func() { _ = cmd.Process.Kill() })
		_ = cmd.Wait()
		timer.Stop()
	}()
	conn := debugPage(t, ctx, profile)
	defer func() {
		_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
		_ = websocket.JSON.Send(conn, map[string]any{"id": 100000, "method": "Browser.close"})
		_ = conn.Close()
	}()
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	serial := 0
	call := func(method string, params any) json.RawMessage {
		t.Helper()
		serial++
		if err := websocket.JSON.Send(conn, map[string]any{"id": serial, "method": method, "params": params}); err != nil {
			t.Fatal(err)
		}
		for {
			var msg struct {
				ID     int
				Result json.RawMessage
				Error  *struct{ Message string }
			}
			if err := websocket.JSON.Receive(conn, &msg); err != nil {
				t.Fatal(method, err)
			}
			if msg.ID != serial {
				continue
			}
			if msg.Error != nil {
				// Navigation can invalidate the document between getDocument and querySelector.
				if method == "DOM.querySelector" && msg.Error.Message == "Could not find node with given id" {
					return json.RawMessage(`{"nodeId":0}`)
				}
				t.Fatal(method, msg.Error.Message)
			}
			return msg.Result
		}
	}
	call("Emulation.setDeviceMetricsOverride", map[string]any{"width": 900, "height": 1100, "deviceScaleFactor": 1, "mobile": false})
	call("Emulation.setScriptExecutionDisabled", map[string]bool{"value": true})
	call("Page.enable", map[string]any{})
	call("Page.navigate", map[string]string{"url": server.URL})
	// Navigation events can arrive before the command response. Inspect the actual report DOM.
	for {
		var doc struct{ Root struct{ NodeID int } }
		if err := json.Unmarshal(call("DOM.getDocument", map[string]int{"depth": 0}), &doc); err != nil {
			t.Fatal(err)
		}
		var match struct{ NodeID int }
		if err := json.Unmarshal(call("DOM.querySelector", map[string]any{"nodeId": doc.Root.NodeID, "selector": "#trace-3"}), &match); err != nil {
			t.Fatal(err)
		}
		if match.NodeID != 0 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("loading report SVG:", ctx.Err())
		}
		time.Sleep(30 * time.Millisecond)
	}
	var shot struct{ Data string }
	if err := json.Unmarshal(call("Page.captureScreenshot", map[string]string{"format": "png"}), &shot); err != nil {
		t.Fatal(err)
	}
	b, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		t.Fatal(err)
	}
	canvas, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	colors := map[uint32]int{0x5ee6be: 0, 0x89bfff: 0, 0xefcf75: 0, 0xefa5e9: 0}
	bounds := canvas.Bounds()
	for y := 0; y < bounds.Max.Y; y++ {
		for x := bounds.Max.X * 2 / 3; x < bounds.Max.X; x++ {
			rr, gg, bb, _ := canvas.At(x, y).RGBA()
			key := ((rr >> 8) << 16) | ((gg >> 8) << 8) | (bb >> 8)
			if _, ok := colors[key]; ok {
				colors[key]++
			}
		}
	}
	for key, n := range colors {
		if n < 25 {
			t.Errorf("static SVG color #%06x has only %d painted pixels", key, n)
		}
	}
}

// Chromium exposes its ephemeral DevTools port in its private test profile.
func debugPage(t *testing.T, ctx context.Context, profile string) *websocket.Conn {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: time.Second}
	defer client.CloseIdleConnections()
	for ctx.Err() == nil {
		data, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		if err == nil {
			port, _, _ := strings.Cut(string(data), "\n")
			u := fmt.Sprintf("http://127.0.0.1:%s/json/list", port)
			resp, err := client.Get(u)
			if err == nil {
				var pages []struct {
					WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
				}
				err = json.NewDecoder(resp.Body).Decode(&pages)
				resp.Body.Close()
				if err == nil && len(pages) > 0 {
					conn, e := websocket.Dial(pages[0].WebSocketDebuggerURL, "", "http://127.0.0.1")
					if e == nil {
						return conn
					}
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("Chromium startup: %v", ctx.Err())
	return nil
}
