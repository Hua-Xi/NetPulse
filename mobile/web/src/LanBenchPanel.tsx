// SPDX-License-Identifier: GPL-3.0-only
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import { useEffect, useState } from "react";
import "./lanbench.css";
import { AskAIButton } from "./aiHandoff";

export type BenchConfig = {
  target: string; source: string; pin: string; mode: string; direction: string;
  seconds: number; flows: number; mbps: number; limitMbps: number; guards: string[];
};
type Reading = { average: number; peak: number; minimum: number; seconds: number; bytes: number };
type UDP = Reading & { sent: number; received: number; loss: number; jitter: number; reordered: number };
type Ping = { attempts:number; replies:number; average:number; peak:number; jitter:number; loss:number };
type Result = {
  timing?: { idle:Ping; load:Ping; congested:boolean };
  download?: Reading; upload?: Reading; udp?: UDP;
  protection?: string; limitMbps?: number; weakMbps: number; cameras4: number; cameras8: number; fastEthernet: boolean;
};
type BenchStatus = {
  addresses: string[];
  listener?: { address: string; port: number; pin: string; busy: boolean };
  client: {
    running: boolean; target: string; progress: { phase: string; mbps: number; elapsed: number; total: number; ping?: Ping };
    result?: Result; error?: string;
  };
};
type Peer = { name: string; address?: string };
type Peers = { peers?: Peer[]; recent?: Peer[] };
export type BenchAPI = {
  status(): Promise<BenchStatus>;
  peers(): Promise<Peers>;
  receive(ip: string): Promise<unknown>;
  stopReceiver(): Promise<unknown>;
  start(config: BenchConfig): Promise<unknown>;
  stop(): Promise<unknown>;
  copy(text: string): Promise<unknown>;
};
const phases: Record<string,string> = { baseline: "正在测量业务空载基线", download: "TCP 下载", upload: "TCP 上传", udp: "UDP 稳定性" };
const rate = (value: number) => value.toFixed(1) + " Mbps";
const udpSummary = (r: UDP) =>
  "UDP 实收 " + rate(r.average) + "，丢包 " + r.loss.toFixed(2) + "%，抖动 " + r.jitter.toFixed(2) + " ms，乱序 " + r.reordered + " 包";

const pingText = (ping: Ping) => ping.replies ?
  ping.average.toFixed(1)+" ms（峰值 "+ping.peak.toFixed(1)+" ms，抖动 "+ping.jitter.toFixed(1)+" ms，探活失败 "+ping.loss.toFixed(1)+"%）" :
  ping.attempts ? "未收到探活回应" : "未采样";
function summary(r: Result, target: string) {
  const lines = ["NetPulse 内网测速 · 对端 " + target];
  if (r.download) lines.push("TCP 下行 " + rate(r.download.average));
  if (r.upload) lines.push("TCP 上行 " + rate(r.upload.average));
  if (r.udp) lines.push(udpSummary(r.udp));
  else if (r.download || r.upload) lines.push("摄像头路数估算（预留 25%） · 400 万 H.265 " + r.cameras4 + " 路 / 800 万 H.265 " + r.cameras8 + " 路");
  if (r.timing) lines.push("空载 "+pingText(r.timing.idle)+" → 满载 "+pingText(r.timing.load));
  if (r.protection) lines.push(r.protection);
  if (r.limitMbps) lines.push("本轮柔和限速 " + r.limitMbps + " Mbps");
  if (r.fastEthernet && !r.limitMbps) lines.push("实测接近百兆上限，请核对链路协商速率");
  return lines.join("\n");
}

function TCPReading({ label, value }: { label: string; value?: Reading }) {
  if (!value) return null;
  return <p><strong>{label} {rate(value.average)}</strong><br />
    峰值 {rate(value.peak)} · 最低 {rate(value.minimum)} · {(value.bytes / 1048576).toFixed(2)} MiB · {value.seconds.toFixed(2)} 秒
  </p>;
}

export function LanBenchPanel({ api, preferred = "" }: { api: BenchAPI; preferred?: string }) {
  const [view, setView] = useState<BenchStatus>();
  const [peers, setPeers] = useState<Peers>();
  const [ip, setIP] = useState("");
  const [config, update] = useState<BenchConfig>({ target:"",source:"",pin:"",mode:"tcp",direction:"both",seconds:10,flows:4,mbps:50,limitMbps:0,guards:[] });
  const [watch, setWatch] = useState(["",""]);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    let live = true, timer = 0;
    async function poll() {
      try {
        const snapshot = await api.status();
        if (live) setView(snapshot);
      } catch (err) {
        if (live) setError(String(err));
      } finally {
        if (live) timer = window.setTimeout(poll, 500);
      }
    }
    void poll();
    return () => { live = false; clearTimeout(timer); };
  }, [api]);
  useEffect(() => {
    let live = true;
    const refresh = () => void api.peers().then(next => { if (live) setPeers(next); }).catch(() => {});
    refresh();
    const timer = window.setInterval(refresh, 5000);
    return () => { live = false; clearInterval(timer); };
  }, [api]);
  function setField<K extends keyof BenchConfig>(key: K, value: BenchConfig[K]) {
    update(previous => ({ ...previous, [key]: value }));
  }
  async function run(action: () => Promise<unknown>, done?: string) {
    setPending(true);
    setNotice("");
    setError("");
    try {
      await action();
      setView(await api.status());
      if (done) setNotice(done);
    } catch (err) {
      setError(String(err));
    } finally {
      setPending(false);
    }
  }
  const addresses = view?.addresses || [];
  const selected = addresses.indexOf(ip) >= 0 ? ip : addresses.indexOf(preferred) >= 0 ? preferred : addresses[0] || "";
  const guards = watch.map(text => text.trim()).filter(Boolean);
  const source = guards.length > 0 ? selected : addresses.indexOf(preferred) >= 0 ? preferred : "";
  const client = view?.client;
  const p = client?.progress;
  const listener = view?.listener;
  const result = client?.result;
  const nearby = (peers?.peers || []).concat(peers?.recent || []);
  const picks = nearby.reduce<{ label: string; target: string }[]>((out, peer) => {
    const raw = (peer.address || "").match(/^(?:https?:\/\/)?((?:[0-9]+\.){3}[0-9]+)(?::[0-9]+)?(?:\/|$)/);
    if (raw) {
      const target = raw[1] + ":37931";
      if (!out.some(choice => choice.target === target)) out.push({ label:peer.name, target });
    }
    return out;
  }, []);
  const ready = !pending && !client?.running;
  return <section className="lanbench-panel" aria-label="内网对打测速" data-task-controls="lanbench lanbench-rx">
    <section className="lanbench-card" aria-label="测速接收端">
      <h3>测速接收端</h3>
      {listener ? <>
        <p><strong>{listener.address}</strong> · 校验码 <strong>{listener.pin}</strong> · {listener.busy ? "正在测速" : "等待对端"}</p>
        <div className="lanbench-actions">
          <button disabled={pending} onClick={() => void run(() => api.copy(listener.address + "  校验码 " + listener.pin), "已复制接收地址和校验码")}>复制地址与校验码</button>
          <button disabled={pending} onClick={() => void run(api.stopReceiver)}>停止接收端</button>
        </div>
      </> : <>
        <div className="lanbench-actions">
          <label>监听地址<select value={selected} onChange={e => setIP(e.currentTarget.value)}>
            {!addresses.length && <option value="">未找到局域网 IPv4</option>}
            {addresses.map(address => <option key={address}>{address}</option>)}
          </select></label>
          <button className="primary" disabled={pending || !selected} onClick={() => void run(() => api.receive(selected))}>开启测速接收端</button>
        </div>
        <small>在一台设备开启接收端，再到另一台输入这里显示的地址和校验码。接收端切页继续工作，空闲 30 分钟自动停止。</small>
      </>}
    </section>
    <form className="lanbench-card" aria-label="发起测速" onSubmit={e => { e.preventDefault(); if (ready) void run(() => api.start({ ...config, source, guards, limitMbps:config.mode === "tcp" ? config.limitMbps : 0 })); }}>
      <div className="lanbench-actions lanbench-mode" aria-label="内网测速模式">
        <button type="button" aria-pressed={config.mode === "tcp"} disabled={!ready} onClick={() => setField("mode", "tcp")}>TCP 带宽</button>
        <button type="button" aria-pressed={config.mode === "udp"} disabled={!ready} onClick={() => setField("mode", "udp")}>UDP 稳定性</button>
      </div>
      <div className="lanbench-fields">
        <label>对端 IP:端口<input {...networkTextInput} required type="text" placeholder="192.168.1.20:37931" disabled={!ready} value={config.target} onChange={e => setField("target", normalizeNetworkInput(e.currentTarget.value))} /></label>
        <label>四位校验码<input required type="text" inputMode="numeric" pattern="[0-9]{4}" maxLength={4} autoComplete="off" disabled={!ready} value={config.pin} onChange={e => setField("pin", e.currentTarget.value)} /></label>
        {!!picks.length && <label>附近 / 常用设备<select disabled={!ready} value={picks.some(choice => choice.target === config.target) ? config.target : ""} onChange={e => {
          if (e.currentTarget.value) { setField("target", normalizeNetworkInput(e.currentTarget.value)); setField("pin", ""); }
        }}><option value="">从局域网快传选择</option>{picks.map(choice => <option key={choice.target} value={choice.target}>{choice.label} · {choice.target}</option>)}</select></label>}
        {config.mode === "tcp" ? <>
          <label>方向<select disabled={!ready} value={config.direction} onChange={e => setField("direction", e.currentTarget.value)}>
            <option value="both">先下载再上传</option><option value="download">仅下载</option><option value="upload">仅上传</option>
          </select></label>
          <label>并发流数<select disabled={!ready} value={config.flows} onChange={e => setField("flows", Number(e.currentTarget.value))}>
            {[1,4,8].map(n => <option key={n} value={n}>{n} 流</option>)}
          </select></label>
        </> : <label>目标发送速率<select disabled={!ready} value={config.mbps} onChange={e => setField("mbps", Number(e.currentTarget.value))}>
          {[10,50,100].map(n => <option key={n} value={n}>{n} Mbps</option>)}
        </select></label>}
        <label>每方向时长<select disabled={!ready} value={config.seconds} onChange={e => setField("seconds", Number(e.currentTarget.value))}>
          {[5,10,30].map(n => <option key={n} value={n}>{n} 秒</option>)}
        </select></label>
      </div>
      {config.mode === "tcp" && <label className="lanbench-limit">柔和限速 <select disabled={!ready} value={config.limitMbps} onChange={e => setField("limitMbps", Number(e.currentTarget.value))}>
        <option value={0}>不限速</option><option value={50}>50 Mbps</option><option value={100}>100 Mbps</option>
      </select></label>}
      <details>
        <summary>业务保护 · 盯防电视墙或平台（选填）</summary>
        <div className="lanbench-fields">{watch.map((ip,i) => <label key={i}>盯防 IP {i+1}<input {...networkTextInput} disabled={!ready} value={ip} onChange={e => {
          const copy = watch.slice(); copy[i] = normalizeNetworkInput(e.currentTarget.value); setWatch(copy);
        }} /></label>)}</div>
        <small>使用所选监听地址对应的网卡发起测量。先核对 2 秒空载基线，再开始测速。</small>
      </details>
      <div className="lanbench-actions">
        {client?.running ? <button type="button" disabled={pending} onClick={() => void run(api.stop)}>停止测速</button> :
          <button className="primary" type="submit" disabled={!ready || !config.target.trim() || !/^[0-9]{4}$/.test(config.pin)}>开始内网测速</button>}
      </div>
    </form>
    {client?.running && p && <section className="lanbench-card" aria-label="测速进度">
      <div>{phases[p.phase]} · {p.elapsed.toFixed(1)} / {p.total} 秒</div>
      <strong className="lanbench-live">{rate(p.mbps)}</strong>
      {p.ping && <small>满载 RTT {pingText(p.ping)}</small>}
      {p.phase === "udp" && <small>当前发送速率，实收吞吐在结束后显示。</small>}
      <div className="lanbench-progress" role="progressbar" aria-label="当前方向进度" aria-valuenow={Math.min(100, Math.round(100*p.elapsed/p.total))}>
        <span style={{ width: Math.min(100, 100*p.elapsed/p.total) + "%" }} />
      </div>
    </section>}
    {(error || client?.error) && <p role="status">{error || client?.error}</p>}
    {notice && <p role="status">{notice}</p>}
    {result && client && <section className="lanbench-card" aria-label="内网测速结果">
      <h3>测速结果 · {client.target}</h3>
      {result.protection && <p className="lanbench-warning" role="status">{result.protection}</p>}
      {result.limitMbps ? <p>本轮柔和限速 {result.limitMbps} Mbps</p> : null}
      {result.timing && <>
        <p>空载 {pingText(result.timing.idle)} → 满载 {pingText(result.timing.load)}</p>
        {result.timing.congested && <p className="lanbench-warning">带载延迟明显升高或探活出现丢失，链路或交换机缓冲可能接近饱和，监控易卡顿。</p>}
      </>}
      <TCPReading label="TCP 下行" value={result.download} />
      <TCPReading label="TCP 上行" value={result.upload} />
      {result.udp ? <>
        <p>{udpSummary(result.udp)}</p><small>发送 {result.udp.sent} 包 · 实收 {result.udp.received} 包</small>
      </> : (result.download || result.upload) && <>
        <h4>监控主干可挂路数估算</h4>
        <p>400 万像素 H.265（4 Mbps/路）约 <strong>{result.cameras4} 路</strong><br />
           800 万像素 H.265（8 Mbps/路）约 <strong>{result.cameras8} 路</strong></p>
        <small>按实测较弱方向带宽预留 25% 余量估算，单向测试仅参考该方向。已有业务占用、编码和画面复杂度会影响实际可挂路数。</small>
        {result.fastEthernet && !result.limitMbps && <p className="lanbench-warning">实测接近百兆上限（典型约 94 Mbps）。若本链路应为千兆，请检查网线是否缺芯（仅通 4 芯）或交换机端口是否协商为 100M。</p>}
      </>}
      <div className="lanbench-actions"><button onClick={() => void run(() => api.copy(summary(result, client.target)), "已复制测速结果")}>复制测速结果</button><AskAIButton moduleName="内网测速" summaryText={summary(result, "")}/></div>
    </section>}
  </section>;
}
