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
func HTML(r Report, masked bool) ([]byte, error) {
	c, e := Normalize(r.Config)
	if e != nil {
		return nil, e
	}
	if len(r.Frames) == 0 || len(r.Frames) > 3601 {
		return nil, errors.New("请先完成一段不超过 30 分钟的采样")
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
			return nil, errors.New("波形时间或点数有误")
		}
		for _, p := range f.Points {
			if p.RTT < 0 || math.IsNaN(p.RTT) || math.IsInf(p.RTT, 0) {
				return nil, errors.New("延迟读数无效")
			}
		}
		prev = f.ElapsedMS
		f.Event = classify(c, f.Points)
		out.Frames = append(out.Frames, f)
	}
	data, e := json.Marshal(out)
	if e != nil {
		return nil, e
	}
	hash := sha256.Sum256([]byte(player))
	var b bytes.Buffer
	header, controls, _ := strings.Cut(page, "<canvas")
	b.WriteString(strings.Replace(header, "HASH", base64.StdEncoding.EncodeToString(hash[:]), 1))
	writeSummary(&b, out)
	b.WriteString("<canvas")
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
		fmt.Fprintf(b, "<li><strong>%s · %s</strong>：收到 %d，超时 %d，未测到 %d，%s</li>", roles[i], html.EscapeString(target), ok, timeout, unknown, latency)
	}
	b.WriteString("</ul></section>")
}

const page = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-HASH'"><title>NetPulse 故障时间胶囊</title><style>*{box-sizing:border-box}body{background:#102027;color:#eaf6f7;font:16px/1.5 system-ui,sans-serif}main{max-width:1100px;margin:auto;padding:1em}canvas,input{width:100%}canvas{background:#192f39}b{color:#ffd192}.event{color:#ffafa7}button{padding:.5em;margin:.25em}li{overflow-wrap:anywhere}</style><main><h1>故障时间胶囊</h1><p id="route"></p><canvas width="960" height="270" aria-label="各靶点同轴延迟，底部红点标记异常"></canvas><label>拖动回放 <input type="range" id="slider" min="0" value="0"></label><button id="prev">上一个异常</button><button id="next">下一个异常</button><p id="time"></p><p class="event" id="event"></p><ul id="readings"></ul><noscript>请用支持 JavaScript 的浏览器打开此文件以回放。</noscript><script type="application/json" id="data">`
const player = `"use strict";
const report=JSON.parse(document.getElementById("data").textContent),frames=report.frames,config=report.config;
const by=id=>document.getElementById(id),canvas=document.querySelector("canvas"),g=canvas.getContext("2d"),slider=by("slider");
const labels=["默认网关","核心或汇聚","运营商跳点","业务目标"],colors=["#5ee6be","#89bfff","#efcf75","#efa5e9"];
slider.max=frames.length-1;
by("route").textContent="采集时的默认路由下一跳："+(config.route.join("、")||"未记录");
const width=canvas.width,height=canvas.height,max=Math.max(config.thresholdMs,...frames.map(f=>Math.max(0,...f.points.map(p=>p.ok?p.rtt:0))));
const x=f=>14+(width-28)*f.elapsedMs/Math.max(frames[frames.length-1].elapsedMs,1);
function render(){
 const i=Number(slider.value),f=frames[i];g.clearRect(0,0,width,height);
 g.fillStyle="#becdd2";g.fillText(max.toFixed(1)+" ms",5,13);
 config.targets.forEach((target,k)=>{if(!target)return;g.strokeStyle=colors[k];g.beginPath();let join=false;
 frames.forEach(t=>{const p=t.points[k];if(!p.ok){join=false;return}const y=height-22-(height-48)*p.rtt/max;if(join)g.lineTo(x(t),y);else{g.moveTo(x(t),y);g.fillStyle=colors[k];g.fillRect(x(t),y,2,2)}join=true});g.stroke()});
 g.fillStyle="#ff8077";for(const t of frames){if(t.event)g.fillRect(x(t),height-10,2,6)}
 g.strokeStyle="#fff";g.beginPath();g.moveTo(x(f),0);g.lineTo(x(f),height);g.stroke();
 by("time").textContent=new Date(f.at).toLocaleString()+" · 开始后 "+(f.elapsedMs/1000).toFixed(3)+" 秒";
 by("event").textContent=f.event||"当前采样无异常提示";
 const list=by("readings");list.replaceChildren();config.targets.forEach((s,k)=>{if(!s)return;const p=f.points[k],li=document.createElement("li");li.style.color=colors[k];li.textContent=labels[k]+" · "+s+" · "+(p.unknown?"未测到":p.ok?p.rtt.toFixed(2)+" ms":"超时");list.appendChild(li)})}
function step(dir){for(let i=Number(slider.value)+dir;i>=0&&i<frames.length;i+=dir)if(frames[i].event){slider.value=i;render();return}}
by("prev").onclick=()=>step(-1);by("next").onclick=()=>step(1);slider.oninput=render;render();
`
