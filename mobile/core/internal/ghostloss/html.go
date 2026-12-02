package ghostloss

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"strings"
)

// The capsule is rebuilt from typed measurements. Arbitrary notes, command lines,
// route descriptions and caller-supplied event text never enter the exported file.
func Project(r Report, masked bool) (Report, error) {
	c, e := Normalize(r.Config)
	if e != nil {
		return Report{}, e
	}
	if len(r.Frames) == 0 || len(r.Frames) > 3601 {
		return Report{}, errors.New("请先完成一段不超过 30 分钟的采样")
	}
	out := Report{Config: c, Frames: make([]Frame, 0, len(r.Frames))}
	if masked {
		for i, s := range out.Config.Targets {
			if s != "" {
				out.Config.Targets[i] = fmt.Sprintf("靶点 %d", i+1)
			}
		}
		for i := range out.Config.Route {
			out.Config.Route[i] = fmt.Sprintf("网关 %d", i+1)
		}
	}
	var prev int64 = -1
	for _, f := range r.Frames {
		if len(f.Points) != len(c.Targets) || f.ElapsedMS < prev || f.ElapsedMS < 0 || f.ElapsedMS > 1800000 {
			return Report{}, errors.New("波形时间或点数有误")
		}
		f.Points = append([]Point(nil), f.Points...)
		for i, p := range f.Points {
			f.Points[i].Method = method(p.Method)
			if p.RTT < 0 || math.IsNaN(p.RTT) || math.IsInf(p.RTT, 0) {
				return Report{}, errors.New("延迟读数无效")
			}
		}
		prev = f.ElapsedMS
		f.Event = classify(c, f.Points)
		out.Frames = append(out.Frames, f)
	}
	return out, nil
}

func HTML(r Report, masked bool) ([]byte, error) {
	out, e := Project(r, masked)
	if e != nil {
		return nil, e
	}
	data, e := json.Marshal(out)
	if e != nil {
		return nil, e
	}
	hash := sha256.Sum256([]byte(player))
	var b bytes.Buffer
	b.WriteString(strings.Replace(page, "HASH", base64.StdEncoding.EncodeToString(hash[:]), 1))
	writeSummary(&b, out)
	writeWave(&b, out)
	b.WriteString(controls)
	b.Write(data)
	b.WriteString("</script><script>")
	b.WriteString(player)
	b.WriteString("</script></main></body></html>")
	return b.Bytes(), nil
}

// A script-disabled mobile preview must retain the evidence visible in a browser.
// r is the validated projection with the same privacy settings as the interactive view.
func writeSummary(b *bytes.Buffer, r Report) {
	roles := [...]string{"默认网关", "核心或汇聚", "运营商跳点", "业务目标"}
	anomalous := 0
	for _, frame := range r.Frames {
		if frame.Event != "" {
			anomalous++
		}
	}
	fmt.Fprintf(b, "<section id=\"summary\"><h2>采样摘要</h2><p>共 %d 轮，异常 %d 轮</p><ul>", len(r.Frames), anomalous)
	for i, target := range r.Config.Targets {
		if target == "" {
			continue
		}
		ok, timeout, unknown := 0, 0, 0
		average := 0.0
		for _, f := range r.Frames {
			p := f.Points[i]
			switch {
			case p.Unknown:
				unknown++
			case p.OK:
				ok++
				average += (p.RTT - average) / float64(ok)
			default:
				timeout++
			}
		}
		latency := "未取得延迟"
		if ok > 0 {
			latency = fmt.Sprintf("平均延迟 %.2f ms", average)
		}
		fmt.Fprintf(b, "<li><strong style=\"color:%s\">%s · %s</strong>：收到 %d，超时 %d，未测到 %d，%s</li>", traceColors[i], roles[i], html.EscapeString(target), ok, timeout, unknown, latency)
	}
	b.WriteString("</ul></section>")
}

// A fixed viewBox keeps the original time and latency axes on small screens.
// Missing observations split the path. A short stroke makes an isolated sample visible.
const waveLeft, waveRight = 38., 626.
const waveTop, waveBottom = 26., 180.

var traceColors = [...]string{"#5ee6be", "#89bfff", "#efcf75", "#efa5e9"}

func writeWave(b *bytes.Buffer, r Report) {
	maximum := 0.0
	count := 0
	for _, f := range r.Frames {
		for i, p := range f.Points {
			if r.Config.Targets[i] != "" && p.OK && !p.Unknown {
				maximum = math.Max(maximum, p.RTT)
				count++
			}
		}
	}
	maximum = math.Max(0.1, maximum)
	duration := math.Max(1, float64(r.Frames[len(r.Frames)-1].ElapsedMS))
	x := func(ms int64) float64 { return waveLeft + float64(ms)/duration*(waveRight-waveLeft) }
	b.WriteString(`<svg id="wave" xmlns="http://www.w3.org/2000/svg" width="640" height="210" viewBox="0 0 640 210" role="img" aria-labelledby="wave-title"><title id="wave-title">各靶点延迟。缺测处断开，底部红线标记异常。</title><rect width="640" height="210" fill="#192f39"/>`)
	fmt.Fprintf(b, `<text x="4" y="17" fill="#eaf6f7" font-size="14">%.2f ms</text><text x="6" y="184" fill="#eaf6f7" font-size="13">0</text><line id="axis" x1="%.0f" x2="%.0f" y1="180" y2="180" stroke="#74858c"/>`, maximum, waveLeft, waveRight)
	for i, target := range r.Config.Targets {
		if target == "" {
			continue
		}
		fmt.Fprintf(b, `<path id="trace-%d" stroke="%s" fill="none" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round" d="`, i, traceColors[i])
		connected := false
		for _, f := range r.Frames {
			p := f.Points[i]
			if !p.OK || p.Unknown {
				connected = false
				continue
			}
			y := waveBottom - p.RTT/maximum*(waveBottom-waveTop)
			if connected {
				fmt.Fprintf(b, "L%.2f %.2f", x(f.ElapsedMS), y)
			} else {
				fmt.Fprintf(b, "M%.2f %.2fh.1", x(f.ElapsedMS), y)
			}
			connected = true
		}
		b.WriteString(`"/>`)
	}
	b.WriteString(`<path id="events" fill="none" stroke="#ff8077" stroke-width="2.5" d="`)
	for _, f := range r.Frames {
		if f.Event != "" {
			fmt.Fprintf(b, "M%.2f 191v8", x(f.ElapsedMS))
		}
	}
	b.WriteString(`"/>`)
	if count == 0 {
		b.WriteString(`<text x="55" y="100" fill="#eaf6f7" font-size="18">本段没有可绘制的延迟读数</text>`)
	}
	start := x(r.Frames[0].ElapsedMS)
	fmt.Fprintf(b, `<line id="cursor" x1="%.2f" x2="%.2f" y1="23" y2="201" stroke="#fff" stroke-dasharray="4 4"/></svg>`, start, start)
}

const page = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-HASH'"><title>NetPulse 故障时间胶囊</title><style>*{box-sizing:border-box}body{background:#102027;color:#eaf6f7;font:16px/1.5 system-ui,sans-serif}main{max-width:1100px;margin:auto;padding:1em}svg{display:block;width:100%;height:auto}input{display:block;width:100%;min-height:44px}b{color:#ffd192}.event{color:#ffafa7}button{padding:.5em;margin:.25em;min-height:44px;min-width:44px}li{overflow-wrap:break-word}</style><main><h1>故障时间胶囊</h1><p id="route"></p>`
const controls = `<div id="controls" hidden><label>拖动回放 <input type="range" id="slider" min="0" value="0"></label><button id="prev">上一个异常</button><button id="next">下一个异常</button><p id="time"></p><p class="event" id="event"></p><ul id="readings"></ul></div><noscript>开启 JavaScript 可逐轮回放。</noscript><script type="application/json" id="data">`
const player = `"use strict";
const by = id => document.getElementById(id);
const report = JSON.parse(by("data").textContent);
const frames = report.frames, config = report.config;
const labels = ["默认网关", "核心或汇聚", "运营商跳点", "业务目标"];
const slider = by("slider"), axis = by("axis"), cursor = by("cursor");
const left = Number(axis.getAttribute("x1")), right = Number(axis.getAttribute("x2"));
const duration = Math.max(frames[frames.length - 1].elapsedMs, 1);
slider.max = frames.length - 1;
by("route").textContent = "采集时的默认路由下一跳：" + (config.route.join("、") || "未记录");

function render() {
  const f = frames[Number(slider.value)];
  const x = left + (right - left) * f.elapsedMs / duration;
  cursor.setAttribute("x1", x);
  cursor.setAttribute("x2", x);
  by("time").textContent = new Date(f.at).toLocaleString() + " · 开始后 " + (f.elapsedMs/1000).toFixed(3) + " 秒";
  by("event").textContent = f.event || "当前采样无异常提示";
  const list = by("readings");
  while(list.firstChild) list.removeChild(list.firstChild);
  config.targets.forEach((target, k) => {
    if (!target) return;
    const p = f.points[k], li = document.createElement("li");
    li.style.color = by("trace-" + k).getAttribute("stroke");
    const value = p.unknown ? "未测到" : p.ok ? p.rtt.toFixed(2) + " ms" + (p.method ? " · " + p.method : "") : "超时";
    li.textContent = labels[k] + " · " + target + " · " + value;
    list.appendChild(li);
  });
}
function step(direction) {
  for(let i = Number(slider.value) + direction; i >= 0 && i < frames.length; i += direction) {
    if (frames[i].event) {
      slider.value = i;
      render();
      return;
    }
  }
}
by("prev").onclick = () => step(-1);
by("next").onclick = () => step(1);
slider.oninput = render;
render();
by("controls").hidden = false;
`
