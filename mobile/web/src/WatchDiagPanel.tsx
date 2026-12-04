// SPDX-License-Identifier: GPL-3.0-only
import { DeviceIdentity, type Identity } from "./DeviceIdentity";
import { useEffect, useState } from "react";
import { askDiagnosticAI } from "./diagnosticAI";
import { NVRStreams, type StreamSummary } from "./NVRStreams";
import "./lanbench.css";

export type Interface = { index: number; name: string; source: string };
type Target = { ip: string; group: string };
export type WatchInput = {
  adapter: number; source: string; user: string; password: string; critical: string;
  additional: string; remember: boolean; targets: Target[];
};
type Segment = {
  rounds: number; verdict: string; groups?: { name: string; attempts: number; replies: number; loss: number; p95: number }[];
};
type Report = {
  verdict: string; tone: string; devices: number; checked: number; online: number; offline: number;
  disksBad: number; highStreams: number; liveMbps: number; configMbps: number; segment: Segment;
  passive: string; actions?: string[]; observations?: (Identity & {ip:string})[];
  recorders?: { ip: string; vendor: string; online: number; streams: StreamSummary; error?: string }[];
};
type Status = { running: boolean; mode: string; stage: string; report?: Report; error?: string };
export type WatchAPI = {
  adapters(): Promise<Interface[]>;
  status(): Promise<Status>;
  start(input: WatchInput): Promise<unknown>;
  stop(): Promise<unknown>;
  copy(text: string): Promise<unknown>;
  save(text: string): Promise<unknown>;
  onSaved?(input: WatchInput): void;
  useSaved?(): {user:string;password:string} | undefined;
};

const groups = ["本侧接入", "汇聚 / 平台", "对侧核心"];
const init = { user:"",password:"",critical:"",additional:"",remember:false };
function metrics(segment: Segment) {
  return (segment.groups || []).map(g => g.name + " · " + (g.attempts
    ? "丢包 " + g.loss.toFixed(1) + "% · P95 " + (g.replies ? g.p95.toFixed(1) + " ms" : "无回应") + " · " + g.attempts + " 次"
    : "未采样"));
}
function counts(r: Report) {
  return "发现 " + r.devices + " 台 · 已体检 " + r.checked + " 台 NVR · 在线 " + r.online + " 路 · 离线 " + r.offline + " 路 · 异常硬盘 " + r.disksBad + " 块 · 可复核码流 " + r.highStreams + " 路";
}
function reportText(r: Report, segment: boolean) {
  const lines = [segment ? "NetPulse 分段丢包诊断" : "NetPulse 整网监控诊断"];
  if (!segment) lines.push(r.verdict, counts(r), r.passive, ...(r.actions || []));
  return lines.concat(r.segment.verdict, metrics(r.segment)).filter(Boolean).join("\n");
}

export function WatchDiagPanel({ api, segment=false, masked=false, current }: {
  api: WatchAPI; segment?: boolean; masked?: boolean; current?: Interface;
}) {
  const [form, update] = useState(init);
  const [choices, setChoices] = useState<Interface[]>([]);
  const [selected, pick] = useState("");
  const [watch, setWatch] = useState(["","",""]);
  const [view, setView] = useState<Status>();
  const [note, setNote] = useState("");
  const [pending, setPending] = useState(false);
  useEffect(() => {
    let live = true, timer = 0;
    if (!current) void api.adapters().then(values => { if (live) setChoices(values); }).catch(() => {});
    async function poll() {
      try { const status=await api.status(); if(live)setView(status); }
      catch { /* The host may be closing. */ }
      finally { if(live) timer=window.setTimeout(poll,650); }
    }
    void poll();
    return () => { live=false; clearTimeout(timer); };
  }, [api, current]);
  const nic = current || choices.find(a => a.source === selected) || choices[0];
  const busy = pending || !!view?.running;
  async function start(saved: boolean) {
    if (!nic || busy) return;
    let remembered: {user:string;password:string} | undefined;
    try { remembered = saved ? api.useSaved?.() : undefined; } catch (err) { setNote(String(err)); return; }
    if (saved && api.useSaved && !remembered) { setNote("当前现场没有已保存的录像机凭据"); return; }
    const q: WatchInput = {
      ...form, ...(saved ? remembered || {user:"",password:""} : {}), adapter:nic.index,source:nic.source,
      targets:segment ? groups.reduce<Target[]>((list,group,i) =>
        list.concat(watch[i].trim().split(/[\s,，]+/).filter(Boolean).map(ip => ({group,ip}))),[]) : [],
    };
    if (segment && !q.targets.length) { setNote("请至少填一个分段目标"); return; }
    setPending(true);
    setNote("");
    try {
      await api.start(q);
      if (!segment && !saved && q.remember) api.onSaved?.(q);
      setView(await api.status());
    } catch (err) { setNote(String(err)); }
    finally { setPending(false); update(old => ({ ...old, password:"" })); }
  }
  const own = view?.mode === (segment ? "segment" : "network");
  const report = own ? view?.report : undefined;
  return <section className="lanbench-card" data-task-controls={own ? segment ? "watchdiag-segment" : "watchdiag" : undefined} aria-label={segment ? "分段丢包诊断" : "一键整网监控诊断"}>
    <h3>{segment ? "分段丢包诊断" : "一键整网监控诊断"}</h3>
    {!masked && <form onSubmit={e => { e.preventDefault(); void start(false); }}>
      <fieldset disabled={busy}>
        {!current && <label>现场网卡 <select value={nic?.source || ""} onChange={e => pick(e.currentTarget.value)}>
          {!nic && <option value="">未获得局域网 IPv4</option>}
          {choices.map(a => <option key={a.index + "/" + a.source} value={a.source}>{a.name} · {a.source}</option>)}
        </select></label>}
        {segment ? <div className="lanbench-fields">{groups.map((group,i) => <label key={group}>{group}<input value={watch[i]} onChange={e => {
          const next=watch.slice(); next[i]=e.currentTarget.value; setWatch(next);
        }} placeholder="多个 IP 用空格隔开" /></label>)}</div> : <>
          <p>本轮会对所选网卡发现的海康和大华录像机使用填写的凭据进行只读体检。</p>
          <div className="lanbench-fields">
            <label>录像机账号 <input required value={form.user} onChange={e => update({...form,user:e.currentTarget.value})} autoComplete="off" /></label>
            <label>录像机密码 <input required type="password" value={form.password} onChange={e => update({...form,password:e.currentTarget.value})} autoComplete="off" /></label>
            <label>关键业务 IP（选填） <input value={form.critical} onChange={e => update({...form,critical:e.currentTarget.value.trim()})} placeholder="电视墙解码器 / 平台" /></label>
            <label>额外 NVR（选填） <input value={form.additional} onChange={e => update({...form,additional:e.currentTarget.value})} placeholder="IPv4，末尾加 dahua 指定大华" /></label>
          </div>
          <label className="lanbench-limit"><input type="checkbox" checked={form.remember} onChange={e => update({...form,remember:e.currentTarget.checked})} /> 加密保存凭据供该现场下次使用</label>
        </>}
        <div className="lanbench-actions">
          <button className="primary" type="submit" disabled={!nic}>{segment ? "开始 30 轮采样" : "开始只读诊断"}</button>
          {!segment && <button type="button" disabled={!nic} onClick={() => void start(true)}>使用已保存凭据</button>}
        </div>
      </fieldset>
    </form>}
    {own && view.running && <div className="lanbench-actions"><span role="status">{view.stage}</span><button onClick={() => void api.stop().catch(e => setNote(String(e)))}>停止诊断</button></div>}
    {note && <p role="status">{masked ? "操作未完成" : note}</p>}
    {own && view.error && <p role="status">{masked ? "诊断未完整结束" : view.error}</p>}
    {report && <>
      {!segment && <>
        <h4 className={"watch-verdict watch-"+report.tone}>{report.verdict || "诊断已中止"}</h4>
        <p>{counts(report)}</p><p>已上报实时合计 {report.liveMbps.toFixed(1)} Mbps · 配置上限合计 {report.configMbps.toFixed(1)} Mbps</p>
        <small>{report.passive}</small>
        {report.actions?.length ? <ol>{report.actions.map((action,i) => <li key={i}>{masked ? action.replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g,"设备") : action}</li>)}</ol> : null}
        {!!report.observations?.length && <details><summary>发现的设备 · {report.observations.length} 台</summary>
          {report.observations.map((device,i) => <div key={device.ip + "/" + i}>
            <strong>{masked ? "设备 " + (i+1) : device.ip}</strong>
            {!masked && <DeviceIdentity device={device}/>}
          </div>)}
        </details>}
        {report.recorders?.map((recorder,i) => <details key={recorder.ip}>
          <summary>{masked ? "录像机 "+(i+1) : recorder.ip} · {recorder.vendor} · {recorder.error ? "需核对" : recorder.online + " 路在线"}</summary>
          {recorder.error ? <p>{masked ? "未完成体检" : recorder.error}</p> : <NVRStreams summary={recorder.streams} masked={masked} />}
        </details>)}
      </>}
      <h4>分段采样 · {report.segment.rounds} 轮</h4>
      <p>{report.segment.verdict}</p>
      {metrics(report.segment).map(line => <p key={line}>{line}</p>)}
      <div className="lanbench-actions">
        <button onClick={() => void api.copy(masked ? reportText(report,segment).replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g,"设备") : reportText(report,segment)).then(() => setNote("已复制诊断单")).catch(e => setNote(String(e)))}>复制诊断单</button>
        <button onClick={() => void api.save(masked ? reportText(report,segment).replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g,"设备") : reportText(report,segment)).catch(e => setNote(String(e)))}>导出诊断单</button>
        <button onClick={() => askDiagnosticAI(segment ? "分段丢包" : "整网监控诊断", reportText(report,segment))}>交给 AI 分析</button>
      </div>
    </>}
  </section>;
}
