// SPDX-License-Identifier: GPL-3.0-only
import { normalizeNetworkInput, normalizeCIDRInput, networkTextInput } from "./networkInput";
import { WatchField,type FieldAPI } from "./WatchField";
import { DeviceIdentity, type Identity } from "./DeviceIdentityView";
import { useEffect, useState } from "react";
import { AskAIButton } from "./aiHandoff";
import { NVRStreams, type StreamSummary } from "./NVRStreams";
import "./lanbench.css";

export type Interface = { index: number; name: string; source: string };
type Target = { ip: string; group: string };
type Address = { ip: string; vendor: string };
type Candidate = Identity & Address & { saved: boolean; cross?:boolean; unverified?:boolean };
type Credential = { user: string; password: string };
type RecorderInput = Address & Credential & { discovered: boolean };
type RecorderDraft = Candidate & Credential & { discovered: boolean; checked: boolean };
type Survey = { recorders: Candidate[]; findings: string[]; candidates?:string[]; notes?:string[] };
export type WatchInput = {
  adapter: number; source: string; critical: string; remember: boolean; targets: Target[]; recorders: RecorderInput[];
  cross:boolean; extraScope:string; snmpCommunity:string; disableSample:boolean; sampleIP:string; sampleChannel:string;
};
type Segment = {
  rounds: number; verdict: string; groups?: { name: string; attempts: number; replies: number; loss: number; p95: number }[];
};
type AuditDevice = Identity & {ip:string};
type Reconciliation = {
  repeated:{ip:string; mounts:{nvr:string;channel:string}[]}[];
  unlisted:AuditDevice[];
  missing:{device:AuditDevice;at:string}[];
  covered:boolean;
};
type Report = {
  reconciliation?:Reconciliation;
  verdict: string; tone: string; devices: number; checked: number; online: number; offline: number;
  disksBad: number; highStreams: number; liveMbps: number; configMbps: number; segment: Segment;
  passive: string; actions?: string[]; observations?: (Identity & {ip:string})[];
  recorders?: { ip: string; vendor: string; online: number; streams: StreamSummary; error?: string; notice?: string; sampleNotice?:string }[];
};
type Status = { running: boolean; mode: string; stage: string; report?: Report; error?: string };
export type WatchAPI = {
  field?:FieldAPI;
  adapters(): Promise<Interface[]>;
  status(): Promise<Status>;
  start(input: WatchInput): Promise<void | {notice?:string}>;
  stop(): Promise<unknown>;
  copy(text: string): Promise<unknown>;
  save(text: string): Promise<unknown>;
  discover(input: WatchInput): Promise<Survey>;
  hasSaved(device: Address): Promise<boolean>;
};

const groups = ["本侧接入", "汇聚 / 平台", "对侧核心"];
const brand = (vendor: string) => vendor === "dahua" ? "大华" : "海康威视";
const isPrivateIPv4 = (raw: string) => {
  const parts = raw.split(".");
  if (parts.length !== 4 || parts.some(part => !/^(0|[1-9][0-9]{0,2})$/.test(part) || Number(part) > 255)) return false;
  const [a, b] = parts.map(Number);
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254);
};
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
  if (!segment) {
    lines.push(r.verdict, counts(r), r.passive, ...(r.actions || []));
    if (r.reconciliation) {
      const a=r.reconciliation;
      lines.push("摄像头对账 · 重复 "+a.repeated.length+" · "+(a.covered?"疑似漏录 "+a.unlisted.length:"源地址证据不足")+" · 历史在线本轮未复见 "+a.missing.length);
    }
    const measured=(r.recorders||[]).reduce((n,recorder)=>n+(recorder.streams?.streams||[]).filter(stream=>!!stream.sampleKbps).length,0);
    if(measured)lines.push("RTSP 短时实测 "+measured+" 路，实测独立于设备报送值。");
  }
  return lines.concat(r.segment.verdict, metrics(r.segment)).filter(Boolean).join("\n");
}

export function WatchDiagPanel({ api, segment=false, masked=false, current }: {
  api: WatchAPI; segment?: boolean; masked?: boolean; current?: Interface;
}) {
  const [critical, setCritical] = useState("");
  const [cross, setCross] = useState(false);
  const [extraScope, setExtraScope] = useState("");
  const [community, setCommunity] = useState("");
  const [disableSample, setDisableSample] = useState(false);
  const [candidates, setCandidates] = useState<{scope:string;items:string[]}>({scope:"",items:[]});
  const [remember, setRemember] = useState(false);
  const [batch, setBatch] = useState<Credential>({user:"",password:""});
  const [manual, setManual] = useState<Address>({ip:"",vendor:"hikvision"});
  const [draft, setDraft] = useState<{scope:string; rows:RecorderDraft[]}>({scope:"",rows:[]});
  const [findings, setFindings] = useState<{scope:string; items:string[]}>({scope:"",items:[]});
  const [scanning, setScanning] = useState(false);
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
  const scope = nic ? nic.index + "/" + nic.source : "";
  const rows = draft.scope === scope ? draft.rows : [];
  const findingsForScope = findings.scope === scope ? findings.items : [];
  const busy = scanning || pending || !!view?.running;
  function updateRows(next: RecorderDraft[]) { setDraft({scope, rows:next}); }
  function changeRow(ip: string, values: Partial<RecorderDraft>) {
    updateRows(rows.map(row => row.ip === ip ? {...row,...values} : row));
  }
  function input(): WatchInput {
    return {adapter:nic?.index || 0,source:nic?.source || "",critical:critical.trim(),remember,targets:[],recorders:[],cross:false,extraScope:"",snmpCommunity:"",disableSample,sampleIP:"",sampleChannel:""};
  }
  async function scan() {
    if (!nic || busy) return;
    setScanning(true);
    setNote("");
    try {
      const report = await api.discover({...input(),cross,extraScope:cross?normalizeCIDRInput(extraScope):"",snmpCommunity:cross?community:""});
      const found = report.recorders || [];
      const next: RecorderDraft[] = found.map(device => {
        const previous = rows.find(row => row.ip === device.ip && row.vendor === device.vendor && row.mac === device.mac && row.serial === device.serial);
        return {...device, user:previous?.user || "", password:previous?.password || "", checked:previous?.checked ?? !device.unverified, discovered:true};
      });
      updateRows(next.concat(rows.filter(row => !row.discovered && !found.some(device => device.ip === row.ip))));
      setFindings({scope,items:(report.findings || []).concat(report.notes || [])});
      setCandidates({scope,items:report.candidates || []});
      setNote(found.length ? "发现 " + found.length + " 台 NVR，请逐台核对凭据。" : "没有发现支持的 NVR，可以手动添加跨网段设备。");
    } catch (err) { setNote(String(err)); }
    finally { setScanning(false); setCommunity(""); }
  }
  async function addManual() {
    const ip = manual.ip.trim();
    if (!nic || busy) return;
    if (!isPrivateIPv4(ip) || ip === nic.source) { setNote("请填写录像机的局域网 IPv4 地址"); return; }
    if (rows.some(row => row.ip === ip)) { setNote("该 IP 已在列表中"); return; }
    if (rows.length >= 32) { setNote("每轮最多体检 32 台 NVR"); return; }
    setPending(true);
    try {
      const saved = await api.hasSaved({ip,vendor:manual.vendor});
      updateRows(rows.concat({ip, vendor:manual.vendor, kind:"录像机", user:"", password:"", saved, checked:true, discovered:false}));
      setManual({...manual,ip:""});
      setNote("");
    } catch (err) { setNote(String(err)); }
    finally { setPending(false); }
  }
  function applyBatch() {
    if (!batch.password) { setNote("请先填写要套用的密码"); return; }
    const pendingRows = rows.filter(row => row.checked && !row.password && !row.saved);
    if (!pendingRows.length) { setNote("勾选的设备均已填写密码或已有保存凭据"); return; }
    updateRows(rows.map(row => pendingRows.indexOf(row) >= 0 ? {...row,user:row.user || batch.user,password:batch.password} : row));
    setBatch({user:"",password:""});
    setNote("已填入 " + pendingRows.length + " 台 NVR");
  }
  async function start(sampleIP="",sampleChannel="") {
    if (!nic || busy) return;
    const q = input();
    if (segment) {
      q.critical = "";
      q.remember = false;
      q.targets = groups.reduce<Target[]>((list,group,i) =>
        list.concat(watch[i].trim().split(/[\s,，]+/).filter(Boolean).map(ip => ({group,ip}))),[]);
      if (!q.targets.length) { setNote("请至少填一个分段目标"); return; }
    } else {
      q.sampleIP=sampleIP;
      q.sampleChannel=sampleChannel;
      const selectedRows = rows.filter(row => sampleIP ? row.ip===sampleIP : row.checked);
      if (!selectedRows.length || selectedRows.length > 32) { setNote("请勾选 1 至 32 台录像机"); return; }
      const missing = selectedRows.find(row => !row.password && (!row.saved || !!row.user.trim()));
      if (missing) { setNote("请填写 " + missing.ip + " 的密码。沿用保存凭据时，账号和密码都留空。"); return; }
      q.recorders = selectedRows.map(({ip,vendor,user,password,discovered}) => ({ip,vendor,user:password ? user.trim() || "admin" : "",password,discovered}));
    }
    setPending(true);
    setNote("");
    try {
      const started = await api.start(q);
      if (started?.notice) setNote(started.notice);
      if (!segment) updateRows(rows.map(row => !sampleIP || row.ip===sampleIP ? {...row,user:"",password:""} : row));
      setView(await api.status());
    } catch (err) { setNote(String(err)); }
    finally { setPending(false); }
  }
  const own = view?.mode === (segment ? "segment" : "network");
  const report = own ? view?.report : undefined;
  const text = report ? reportText(report,segment) : "";
  const shareText = masked ? text.replace(/\b(?:\d{1,3}\.){3}\d{1,3}\b/g,"设备") : text;
  return <section className="lanbench-card" data-task-controls={own ? segment ? "watchdiag-segment" : "watchdiag" : undefined} aria-label={segment ? "分段丢包诊断" : "一键整网监控诊断"}>
    <h3>{segment ? "分段丢包诊断" : "一键整网监控诊断"}</h3>
    {!masked && <form onSubmit={e => { e.preventDefault(); void start(); }}>
      <fieldset disabled={busy}>
        {!current && <label>现场网卡 <select value={nic?.source || ""} onChange={e => pick(e.currentTarget.value)}>
          {!nic && <option value="">未获得局域网 IPv4</option>}
          {choices.map(a => <option key={a.index + "/" + a.source} value={a.source}>{a.name} · {a.source}</option>)}
        </select></label>}
        {segment ? <div className="lanbench-fields">{groups.map((group,i) => <label key={group}>{group}<input {...networkTextInput} value={watch[i]} onChange={e => {
          const next=watch.slice(); next[i]=normalizeNetworkInput(e.currentTarget.value); setWatch(next);
        }} placeholder="多个 IP 用空格隔开" /></label>)}</div> : <>
          <h4>第 1 步 · 发现录像机</h4>
          <div className="lanbench-actions">
            <button className={rows.length ? undefined : "primary"} type="button" disabled={!nic} onClick={() => void scan()}>
              {scanning ? "正在免密扫描 NVR…" : "先扫描现场 NVR"}
            </button>
          </div>
          <label className="lanbench-limit"><input type="checkbox" checked={cross} onChange={e => setCross(e.currentTarget.checked)} /> 同时跨网段查找 NVR</label>
          {cross && <>
            <div className="lanbench-fields">
              <label>指定补充网段（选填）<input {...networkTextInput} value={extraScope} onChange={e=>setExtraScope(normalizeNetworkInput(e.currentTarget.value))} placeholder="留空时只复核本机已连接的设备" /></label>
            </div>
            <details className="watchdiag-options"><summary>网关 SNMP（选填）</summary>
              <div className="lanbench-fields">
                <label>网关只读团体名<input type="password" autoComplete="new-password" value={community} maxLength={128} onChange={e=>setCommunity(e.currentTarget.value)} /></label>
              </div>
            </details>
            {candidates.scope===scope && !!candidates.items.length && <div className="lanbench-actions" aria-label="候选网段">
              {candidates.items.map(network=><button type="button" key={network} onClick={()=>setExtraScope(network)}>{network}</button>)}
            </div>}
          </>}
          <details className="watchdiag-options">
            <summary>+ 手动添加跨网段 NVR</summary>
            <div className="lanbench-fields">
              <label>录像机 IPv4<input {...networkTextInput} value={manual.ip} onChange={e => setManual({...manual,ip:normalizeNetworkInput(e.currentTarget.value)})} placeholder="192.168.10.168" onKeyDown={e => { if (e.key === "Enter") { e.preventDefault(); void addManual(); } }} /></label>
              <label>品牌<select value={manual.vendor} onChange={e => setManual({...manual,vendor:e.currentTarget.value})}>
                <option value="hikvision">海康威视</option><option value="dahua">大华</option>
              </select></label>
            </div>
            <button type="button" onClick={() => void addManual()} disabled={!nic || !manual.ip.trim()}>加入体检列表</button>
          </details>
          {findingsForScope.map(finding => <p key={finding}>{finding}</p>)}
          {!!rows.length && <>
            <h4>第 2 步 · 为每台 NVR 设置凭据</h4>
            <details className="watchdiag-options">
              <summary>统一填入账号密码并应用到未填项</summary>
              <div className="lanbench-fields">
                <label>统一账号<input value={batch.user} maxLength={128} placeholder="admin" autoComplete="off" onChange={e => setBatch({...batch,user:e.currentTarget.value})} /></label>
                <label>统一密码<input type="password" value={batch.password} maxLength={512} autoComplete="new-password" onChange={e => setBatch({...batch,password:e.currentTarget.value})} onKeyDown={e => { if (e.key === "Enter") { e.preventDefault(); applyBatch(); } }} /></label>
              </div>
              <button type="button" onClick={applyBatch}>应用到未填项</button>
            </details>
            <div className="watchdiag-recorders">
              {rows.map(row => <div className="watchdiag-recorder" key={row.ip}>
                <div className="lanbench-actions">
                  <label className="lanbench-limit"><input type="checkbox" checked={row.checked} onChange={e => changeRow(row.ip,{checked:e.currentTarget.checked})} /> {row.ip} · {brand(row.vendor)}</label>
                  {row.cross && <small>跨网段</small>}
                  {row.unverified && <small>录像机待核对</small>}
                  {row.saved && <small>已保存凭据</small>}
                  {!row.discovered && <button type="button" onClick={() => updateRows(rows.filter(value => value.ip !== row.ip))}>移除</button>}
                </div>
                <DeviceIdentity device={{...row,vendor:brand(row.vendor)}} />
                <div className="lanbench-fields">
                  <label>账号<input aria-label={row.ip+" 的账号"} value={row.user} maxLength={128} placeholder={row.saved ? "留空沿用已保存账号" : "admin"} disabled={!row.checked} onChange={e => changeRow(row.ip,{user:e.currentTarget.value})} autoComplete="off" /></label>
                  <label>密码<input aria-label={row.ip+" 的密码"} type="password" value={row.password} maxLength={512} placeholder={row.saved ? "已使用已保存凭据，留空沿用" : "该台 NVR 的密码"} disabled={!row.checked} onChange={e => changeRow(row.ip,{password:e.currentTarget.value})} autoComplete="new-password" /></label>
                </div>
              </div>)}
            </div>
            <div className="lanbench-fields">
              <label>关键业务 IP（选填）<input {...networkTextInput} value={critical} onChange={e => setCritical(normalizeNetworkInput(e.currentTarget.value))} placeholder="电视墙解码器 / 平台" /></label>
            </div>
            <label className="lanbench-limit"><input type="checkbox" checked={remember} onChange={e => setRemember(e.currentTarget.checked)} /> 加密保存本次各台 NVR 凭据</label>
            <label className="lanbench-limit"><input type="checkbox" checked={!disableSample} onChange={e=>setDisableSample(!e.currentTarget.checked)} /> 小型 NVR 自动 RTSP 短时取样</label>
          </>}
        </>}
        <div className="lanbench-actions">
          {segment ? <button className="primary" type="submit" disabled={!nic}>开始 30 轮采样</button> :
            !!rows.length && <button className="primary" type="submit" disabled={!nic || !rows.some(row => row.checked)}>开始整网体检与判断</button>}
        </div>
      </fieldset>
    </form>}
    {api.field && <WatchField key={scope} api={api.field} source={nic?.source||""} adapter={nic?.index||0} segment={segment} masked={masked} network={!!report&&!busy}
      targets={groups.reduce<Target[]>((list,group,i)=>list.concat(watch[i].trim().split(/[\s,，]+/).filter(Boolean).map(ip=>({ip,group}))),[])}/>}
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
          {!masked && recorder.notice && <p>{recorder.notice}</p>}
          {!masked && recorder.sampleNotice && <p>{recorder.sampleNotice}</p>}
          {recorder.error ? <p>{masked ? "未完成体检" : recorder.error}</p> : <NVRStreams summary={recorder.streams} masked={masked}
            onSample={!masked && !busy && rows.some(row=>row.ip===recorder.ip) ? channel=>void start(recorder.ip,channel) : undefined} />}
        </details>)}
      </>}
      {!segment && report.reconciliation && <ReconciliationCard audit={report.reconciliation} masked={masked} />}
      <h4>分段采样 · {report.segment.rounds} 轮</h4>
      <p>{report.segment.verdict}</p>
      {metrics(report.segment).map(line => <p key={line}>{line}</p>)}
      <div className="lanbench-actions">
        <button onClick={() => void api.copy(shareText).then(() => setNote("已复制诊断单")).catch(e => setNote(String(e)))}>复制诊断单</button>
        <button onClick={() => void api.save(shareText).catch(e => setNote(String(e)))}>导出诊断单</button>
        <AskAIButton moduleName={segment ? "分段丢包" : "整网监控诊断"} summaryText={text} privateValues={rows.map(row => row.ip)}/>
      </div>
    </>}
  </section>;
}

function ReconciliationCard({audit,masked}:{audit:Reconciliation;masked:boolean}) {
  return <section className="lanbench-card" aria-label="摄像头台账对账">
    <h4>摄像头台账对账</h4>
    <details open={audit.repeated.length ? true : undefined}>
      <summary>重复添加 · {audit.repeated.length} 台</summary>
      {audit.repeated.map((row,i)=><p className="audit-warn" key={row.ip}>
        {masked ? "设备 "+(i+1)+" · "+row.mounts.length+" 个通道" :
          row.ip+" · "+row.mounts.map(m=>m.nvr+" 通道 "+m.channel).join("、")}
      </p>)}
    </details>
    <details>
      <summary>在线但未收录 · {audit.unlisted.length} 台</summary>
      <p>{audit.covered ? "仅相对本轮已体检的 NVR 核对，若现场另有未参与体检的 NVR 请一并复核。" : "本轮未读到通道源地址，无法判断漏录。"} </p>
      {!masked && audit.unlisted.map(d=><div key={d.ip}><strong>{d.ip}</strong><DeviceIdentity device={d}/></div>)}
    </details>
    <details>
      <summary>历史在线，本轮未复见 · {audit.missing.length} 台</summary>
      <p>对比当前网卡同网段的历史快照。设备可能仍在线，请核对供电、链路和通道。</p>
      {!masked && audit.missing.map(({device:d,at})=><div key={d.ip}><strong>{d.ip}</strong><p>上次观察 {at}</p><DeviceIdentity device={d}/></div>)}
    </details>
  </section>;
}
