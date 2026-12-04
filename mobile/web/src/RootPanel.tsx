import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import {DiagnosisCards,type CaptureDiagnosis,type LinkNeighbor} from "./CaptureDiagnosis";
import { RootAliases, ROOT_ALIAS_CHANGE } from "./RootAliases";
import { useEffect, useState } from "react";
import { native, request } from "./api";
import type { Adapter } from "./types";
import { Card, Field, Notice, useJob } from "./ui";

type FrameRow={number:number;at:number;protocol:string;source:string;destination:string;length:number};
type CaptureView={frames:number;bytes:number;rows:FrameRow[];diagnosis?:CaptureDiagnosis};
type Status = { available: boolean; enabled: boolean };
type Hop = { ttl: number; address: string; sent: number; received: number; averageMs: number };
type Report = {
  detail?: string; data?: string; clipped?: boolean; frames?: number; bytes?: number;
  offers?: { server: string; address: string }[];
  neighbors?: { ip: string; mac: string; vlan: number }[];
  alerts?: string[];
};

export default function RootPanel({adapter, masked}: {adapter?: Adapter; masked: boolean}) {
  const [state, setState] = useState<Status>();
  const [action, setAction] = useState("dhcp");
  const [target, setTarget] = useState("");
  const [file, setFile] = useState("");
  const [name, setName] = useState("");
  const [mode, setMode] = useState("download");
  const [capture, setCapture] = useState(false);
  const [report, setReport] = useState<Report>();
  const [hops, setHops] = useState<Hop[]>();
  const statusJob = useJob();
  const probeJob = useJob();

  useEffect(() => {
    void statusJob.run(async () => setState(await request<Status>("root/status")));
    const pick = (ev: Event) => setFile(String((ev as CustomEvent).detail));
    window.addEventListener("netpulse-link-pick", pick);
    return () => window.removeEventListener("netpulse-link-pick", pick);
  }, []);

  const [capturing,setCapturing]=useState(false);
  const [diagnostic,setDiagnostic]=useState<CaptureDiagnosis>();
  const [summary,setSummary]=useState<CaptureView>();
  const [archive,setArchive]=useState(0),[page,setPage]=useState(0);
  useEffect(()=>{
    let live=true,timer=0,completed=0,revision=0,after=0;
    let rows:FrameRow[]=[];
    setReport(undefined);setSummary(undefined);setDiagnostic(undefined);setArchive(0);setPage(0);
    async function poll(){
      try{
        const v=await request<{running:boolean;key:string;revision:number;error?:string;result:CaptureView}>(
          "root/capture-status?revision="+revision+"&after="+after);
        if(!live)return;
        setCapturing(v.running);
        if(v.key===adapter?.name&&v.revision>0){
          if(v.revision!==revision){revision=v.revision;after=0;rows=[];setDiagnostic(undefined);setArchive(0);setPage(0);}
          const delta=v.result;
          if(delta){rows=rows.concat(delta.rows||[]).slice(-2000);after=delta.frames;setSummary({...delta,rows});}
          if(!v.running&&completed!==v.revision){
            const r=await request<{revision:number;result?:Report;error?:string}>("root/capture-result");
            if(live&&r.revision===revision){completed=revision;setReport(r.result||{detail:r.error});setArchive(delta?.bytes>=48?revision:0); void request<Status>("root/status").then(value=>{if(live)setState(value)},()=>{});}
          }
        }else{setSummary(undefined);setArchive(0);}
      } catch{/* Local core is restarting. */}
      if(live)timer=window.setTimeout(poll,750);
    }
    void poll();return ()=>{live=false;clearTimeout(timer);};
  },[adapter?.name]);
  const pages=Math.ceil((summary?.rows.length||0)/20);
  const visiblePage=Math.min(page,Math.max(0,pages-1));
  const visibleRows=summary?.rows.slice().reverse().slice(visiblePage*20,(visiblePage+1)*20)||[];
  async function run() {
    if (!adapter) throw Error("请先选择现场网卡。");
    setReport(undefined);
    setHops(undefined);
    const options = {
      action, adapter: adapter.name, source: adapter.ip, target: target.trim(), seconds: action === "tftp" ? 120 : 6,
      sweeps: 3, maxHops: 20, capture: capture && !masked && (action === "radar" || action === "l2scan"), name: name.trim(),
      data: action === "tftp" && mode === "download" ? file : undefined
    };
    if(options.capture){await request("root/capture-start",options);setCapturing(true);return;}
    const result=await request<Report|Hop[]>("root/run",options);
    if (Array.isArray(result)) setHops(result);
    else setReport(result);
  }

  const startListening=(continuous:boolean)=>void probeJob.run(async()=>{
    if(!adapter)throw Error("请先选择现场网卡。");
    await request("root/capture-start",{action:"radar",adapter:adapter.name,source:adapter.ip,seconds:15,capture:true,continuous});
    setCapturing(true);
    setDiagnostic(undefined);
  });
  const storeNeighbor=(n:LinkNeighbor)=>void probeJob.run(async()=>{
    await request("root/capture-ledger",{revision:archive,mac:n.mac,port:n.port,protocol:n.protocol});
    setReport(old=>({...old,detail:"已写入当前现场台账。"}));
  });
  return <Card title="设置 · Root 增强">
    <p>默认关闭；每次启动由你开启。已 Root 的设备会弹出 su 授权请求。</p>
    <button aria-pressed={!!state?.enabled} disabled={!state?.available || statusJob.busy}
      onClick={() => void statusJob.run(async () => {
        const next = await request<Status>("root/toggle", {enabled: !state?.enabled});
        setState(next);
        window.dispatchEvent(new Event(ROOT_ALIAS_CHANGE));
        if (!next.enabled) { setReport(undefined); setHops(undefined); }
      })}>{state?.enabled ? "关闭 Root 增强" : "开启 Root 增强"}</button>
    {state?.enabled && <RootAliases adapter={adapter} masked={masked}/> }
    {state && !state.available && <Notice>当前设备没有可用的 su。普通诊断照常使用。</Notice>}
    <Notice>{statusJob.error}</Notice>
    <div className="buttons">
      <button type="button" disabled={!state?.enabled||!adapter||capturing||probeJob.busy} onClick={()=>startListening(false)}>插线静听 · 15 秒</button>
      <button type="button" disabled={!state?.enabled||!adapter||capturing||probeJob.busy} onClick={()=>startListening(true)}>持续监听</button>
    </div>
    <p>{state?.enabled?"静听不发送探测报文，到达 2 MiB 时自动结束。":"插线静听需要 Root 授权，普通设备发现可以继续使用。"}</p>
    {capturing&&<button data-task-controls="capture" onClick={()=>void probeJob.run(()=>request("activities/stop",{kind:"capture"}))}>停止抓包</button>}
    {archive>0&&(summary?.frames||0)>0&&<button type="button" onClick={()=>void probeJob.run(async()=>setDiagnostic(await request<CaptureDiagnosis>("root/capture-diagnose",{revision:archive})))}>提炼病灶</button>}
    {(diagnostic||summary?.diagnosis)&&<DiagnosisCards report={(diagnostic||summary?.diagnosis)!} masked={masked}
      onCopy={text=>native().copyText(text)} onLedger={archive>0?storeNeighbor:undefined}/>}
    {summary&&<details><summary>抓包摘要 · {summary.frames} 帧 · {summary.bytes} 字节</summary>
      {visibleRows.map(row=><p key={row.number}><b>#{row.number} · {row.protocol}</b> · {row.length} 字节 · {new Date(row.at).toLocaleTimeString()}
        {!masked&&<><br/>{row.source} → {row.destination}</>}</p>)}
      {pages>1&&<div className="buttons"><button disabled={visiblePage===0} onClick={()=>setPage(visiblePage-1)}>较新摘要</button>
        <small>{visiblePage+1} / {pages}</small><button disabled={visiblePage+1>=pages} onClick={()=>setPage(visiblePage+1)}>较早摘要</button></div>}
    </details>}
    {!masked&&archive>0&&!capturing&&<button disabled={probeJob.busy} onClick={()=>void probeJob.run(async()=>{
      const data=await request<string>("root/capture-file",{revision:archive});
      if(!native().saveFieldDocument)throw Error("此设备缺少保存文件入口");
      native().saveFieldDocument!("pcapng",data,false);
    })}>保存本次 PCAPNG</button>}
    {state?.enabled && <>
      <Field label="现场网卡"><input readOnly value={adapter ? adapter.name + " · " + (masked ? "已打码" : adapter.ip) : "请在快诊选择网卡"}/></Field>
      <Field label="增强工具"><select value={action} onChange={event => { setAction(event.target.value); setReport(undefined); setHops(undefined); }} disabled={probeJob.busy}>
        <option value="dhcp">DHCP 服务器核对 · UDP 68</option>
        <option value="radar">二层雷达 · ARP 与环路</option>
        <option value="l2scan">二层盲扫 · 现场 ARP</option>
        <option value="mtr">IPv4 ICMP MTR</option>
        <option value="tftp">交换机 TFTP · UDP 69</option>
      </select></Field>
      {(action === "mtr" || action === "tftp") && <Field label={action === "tftp" ? "指定交换机 IPv4" : "目的 IPv4"}>
        <input {...networkTextInput} value={target} onChange={event => setTarget(normalizeNetworkInput(event.target.value))} />
      </Field>}
      {!masked && (action === "radar" || action === "l2scan") && <label><input type="checkbox" checked={capture}
        onChange={event => setCapture(event.target.checked)}/> 同时保留本次 PCAPNG</label>}
      {action === "tftp" && <>
        <Field label="传输方向"><select value={mode} onChange={event => setMode(event.target.value)}>
          <option value="download">给交换机下发文件</option><option value="upload">收取交换机导出的文件</option>
        </select></Field>
        <Field label="交换机请求使用的文件名"><input value={name} onChange={event => setName(event.target.value)} placeholder="firmware.bin"/></Field>
        {mode === "download" && <button disabled={masked || probeJob.busy} onClick={() => native().pickLinkDocument?.()}>
          {file ? "文件已选 · 重新选择" : "选择要提供的文件"}</button>}
      </>}
      <button disabled={capturing || probeJob.busy || !adapter || (action === "tftp" && (masked || !target || !name || (mode === "download" && !file)))}
        onClick={() => void probeJob.run(run)}>{probeJob.busy ? "等待现场结果…" : action === "tftp" ? "监听一次 TFTP 传输" : "开始检测"}</button>
      {!!hops?.length && <AskAIButton moduleName="IPv4 路由追踪" summaryText={hops.map(hop=>
        "第 "+hop.ttl+" 跳 · "+hop.received+"/"+hop.sent+" 次应答 · 平均 "+hop.averageMs.toFixed(1)+" ms"
      ).join("\n")}/>}
      {hops && <ol>{hops.map(hop => <li key={hop.ttl}>{masked ? "已打码" : hop.address || "*"} · {hop.received}/{hop.sent}
        {hop.received > 0 && " · " + hop.averageMs.toFixed(1) + " ms"}</li>)}</ol>}
      {report && <>
        {(action==="dhcp" || action==="radar" || action==="l2scan") && !probeJob.busy &&
          <AskAIButton moduleName={action==="dhcp"?"DHCP 响应与冲突核对":"二层雷达与盲扫"}
            summaryText={action==="dhcp"
              ? report.offers ? "收到 "+report.offers.length+" 条去重 DHCP Offer · "+(report.offers.length>1?"疑似多台 DHCP 服务器":"可结合网关配置复核")
                : "本次未取得 DHCP Offer 证据"
              : "已观察 "+(report.frames||0)+" 帧 · 邻居 "+(report.neighbors?.length||0)+" 个 · 告警 "+(report.alerts?.length||0)+" 条"}/>}
        <p>{report.detail}{report.frames != null && "观察到 " + report.frames + " 帧。"}{report.bytes != null && "TFTP 已传输 " + report.bytes + " 字节。"}</p>
        {report.offers && <p>收到 {report.offers.length} 条去重 Offer{!masked && report.offers.map(offer => " · " + offer.server).join("")}</p>}
        {report.alerts?.length ? <ul>{report.alerts.map((alert,i) => <li key={i}>{masked ? "已打码的二层告警" : alert}</li>)}</ul> : null}
        {report.neighbors?.length ? <details><summary>发现 {report.neighbors.length} 个二层地址</summary>
          {!masked && <ul>{report.neighbors.map(n => <li key={n.ip + "/" + n.vlan}>{n.ip} · {n.mac} · VLAN {n.vlan}</li>)}</ul>}</details> : null}
        {report.clipped && <Notice>抓包达到 2 MiB，已保留开头数据包。</Notice>}
        {!masked && report.data && <button onClick={() => native().saveFieldDocument?.(action === "tftp" ? "tftp" : "pcapng", report.data!, false)}>
          {action === "tftp" ? "保存收到的文件" : "保存 PCAPNG"}</button>}
      </>}
    </>}
    <Notice>{statusJob.error || probeJob.error}</Notice>
  </Card>;
}
