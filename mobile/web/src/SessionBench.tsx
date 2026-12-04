import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import {useEffect, useRef, useState} from "react";
import type {Adapter} from "./types";
import {native, message, request} from "./api";
import {Card, Field, Notice, Tabs, useJob} from "./ui";
import Confirmation from "./Confirmation";

type Sink = {running:boolean;listen:string;basePort:number;ports:number;active:number};
type Probe = {phase:string;running:boolean;samples:number;total:number;rttMillis:number;baselineMillis:number;failures:number;active:number;reason:string;gatewayMillis?:number;gatewayState?:string};
type Status = {sink:Sink;probe:Probe;token?:string};
type Capacity = {used:number;remaining:number;baseline:number;percent:number;risk:string};
type Model = {peak:number;steps:number;elapsedSeconds:number;fused:boolean;reason:string};
type Saved = {capacity:number;source:string};
const phases:Record<string,string>={idle:"待开始",preflight:"核验接收端",probing:"采样中",completed:"已完成",tripped:"已熔断",stopped:"已停止"};
const call=<T,>(route:string,body:unknown)=>request<T>("sessionbench/"+route,body);
function NumberField({label,value,set}:{label:string;value:string;set:(s:string)=>void}) {
  return <Field label={label}><input inputMode="numeric" value={value} onChange={e=>set(normalizeNetworkInput(e.target.value))}/></Field>;
}
function validInt(s:string){
  if(!/^\d+$/.test(s.trim()) || !Number.isSafeInteger(Number(s))) throw Error("请输入有效的非负整数");
  return Number(s);
}

export default function SessionBench({adapter,site,masked,entry}:{entry?:{tab:number};adapter?:Adapter;site:string;masked:boolean}) {
  if(masked)return <Notice>关闭外发打码可查看会话诊断。</Notice>;
  return <Bench key={JSON.stringify([site,adapter?.name,adapter?.ip,adapter?.networkId])} entry={entry} adapter={adapter} site={site}/>;
}

function Bench({adapter,site,entry}:{entry?:{tab:number};adapter?:Adapter;site:string}) {
  const [tab,setTab]=useState(entry?.tab||0),[port,setPort]=useState("19100"),[ports,setPorts]=useState("4");
  const [target,setTarget]=useState(""),[token,setToken]=useState(""),[temporary,setTemporary]=useState("");
  const [pending,setPending]=useState<"sink"|"probe"|"">(""),[status,setStatus]=useState<Status>();
  const [view,setView]=useState(""),[cycle,setCycle]=useState(0),[error,setError]=useState("");
  const epoch=useRef(0),job=useJob();
  useEffect(()=>{if(entry)setTab(entry.tab);},[entry]);
  useEffect(()=>{
    setView("");setStatus(undefined);setTemporary("");setError("");
    if(tab>=2)return;
    let alive=true, ticket="",serial=0, polling=false;
    function leave(){
      serial++;epoch.current++;
      ticket="";
      if(alive){setView("");setTemporary("");setStatus(undefined);setPending("");}
    }
    async function enter(){
      if(document.hidden || !alive || ticket)return;
      const turn=++serial;
      try{
        const r=await call<{view:string}>("open",{});
        if(!alive||turn!==serial)return;
        ticket=r.view;setView(ticket);setError("");void refresh();
      }catch(e){if(alive&&turn===serial)setError(message(e));}
    }
    async function refresh(){
      if(!ticket||!alive||polling)return;
      const id=ticket, revision=epoch.current;
      polling=true;
      try{
        const r=await call<Status>("status",{view:id});
        if(alive&&id===ticket&&revision===epoch.current){setStatus(r);if(r.token)setTemporary(r.token);}
      }catch(e){if(alive&&id===ticket){leave();setError(message(e));}}
      finally{polling=false;}
    }
    function visibility(){if(!document.hidden)void enter();}
    const timer=window.setInterval(refresh,700);
    document.addEventListener("visibilitychange",visibility);
    void enter();
    return ()=>{alive=false;leave();clearInterval(timer);document.removeEventListener("visibilitychange",visibility);};
  },[cycle,tab]);
  async function start(action:"sink"|"probe"){
    const turn=++epoch.current;
    const payload={view,adapter:adapter?.name,source:adapter?.ip,basePort:validInt(port),ports:validInt(ports)};
    if(action==="sink"){
      const r=await call<{sink:Sink;token:string}>("sink",payload);
      if(epoch.current===turn){epoch.current++;setTemporary(r.token);setStatus(s=>({probe:s?.probe||{} as Probe,sink:r.sink}));}
    }else{
      const address=target.trim(), withPort=/^([^:\s]+):(\d+)$/.exec(address);
      const basePort=withPort ? validInt(withPort[2]) : payload.basePort;
      const p=await call<Probe>("probe",{...payload,basePort,target:withPort ? withPort[1] : address,token});
      if(epoch.current===turn && withPort)setPort(String(basePort));
      if(epoch.current===turn){epoch.current++;setStatus(s=>({sink:s?.sink||{} as Sink,probe:p}));}
    }
  }
  function stop(){
    // Rotate ownership so a delayed start from this page cannot outlive stop.
    epoch.current++;
    if(view)void call("close",{view}).then(()=>setCycle(c=>c+1)).catch(e=>setError(message(e)));
    else setCycle(c=>c+1);
  }
  const p=status?.probe,s=status?.sink;
  return <>
    <Card title="NAT / 宽带会话">
      <Tabs value={tab} labels={["配对诊断","本机接收端","容量估算","离线模拟"]} onChange={setTab}/>
      {tab<2 && <>
        <p>{adapter ? "现场网卡 "+adapter.name+" · "+adapter.ip : "请先选择现场网卡。"}</p>
        {tab===0 && <>
          <Field label="接收端地址（可带端口）"><input {...networkTextInput} value={target} onChange={e=>setTarget(normalizeNetworkInput(e.target.value))}/></Field>
          <Field label="接收端口令"><input type="password" autoComplete="off" value={token} onChange={e=>setToken(e.target.value)}/></Field>
        </>}
        <NumberField label="TCP 起始端口" value={port} set={setPort}/>
        <NumberField label="连续端口数（1–16）" value={ports} set={setPorts}/>
        <div className="buttons"><button className="primary" disabled={!adapter||!view||job.busy||(tab===0 ? !target.trim()||!token||p?.running : s?.running)}
          onClick={()=>setPending(tab===0?"probe":"sink")}>{tab===0?"开始配对诊断":"开启本机接收端"}</button>
          <button data-task-controls={tab===0?"bench":"sink"} disabled={!view} onClick={stop}>紧急停止</button>
          {!view && error && <button onClick={stop}>重新连接本机核心</button>}
        </div>
        {tab===0 && p?.phase && <div aria-live="polite">
          <p>{phases[p.phase]||p.phase} · 样本 {p.samples}/{p.total} · 当前探针连接 {p.active} · 失败 {p.failures}</p>
          {p.samples>0 && <p>配对往返 {p.rttMillis.toFixed(1)} ms · 基线 {p.baselineMillis.toFixed(1)} ms</p>}
          <p>网关 {adapter?.gateway||"未知"} · {p.gatewayState==="reachable" ? (p.gatewayMillis||0).toFixed(1)+" ms" : p.gatewayState==="unreachable" ? "未响应" : "暂无测量"}</p>
          {p.reason && <p>{p.reason}</p>}
        </div>}
        {tab===1 && s?.running && <div>
          <p>监听 {s.listen}:{s.basePort}–{s.basePort+s.ports-1} · 活跃握手 {s.active}</p>
          <p>临时口令 <strong>{temporary}</strong></p>
          <div className="buttons"><button onClick={()=>void job.run(async()=>{native().copyText(s.listen+":"+s.basePort);})}>复制地址</button>
            <button disabled={!temporary} onClick={()=>void job.run(async()=>{native().copyText(temporary);})}>复制口令</button></div>
        </div>}
        <Notice>{job.error||error}</Notice>
      </>}
    </Card>
    {tab===2 && <CapacityPanel site={site}/>}
    {tab===3 && <SimulationPanel/>}
    {pending && <Confirmation title={pending==="sink"?"在所选网卡开启接收端？":"开始低频 TCP 配对诊断？"} cancel={()=>setPending("")} submit={()=>{
      const action=pending;setPending("");void job.run(()=>start(action));
    }}><p>{pending==="sink"?"接收端仅接受配对握手。切页后继续接收，可随时在运行中任务条停止。":"要经过路由器 NAT，请把接收端接到上联口并跨路由连接。同一交换机直连通常不经过 NAT。探针逐次建连，发现异常会自动停止并释放连接。"}</p></Confirmation>}
  </>;
}

function CapacityPanel({site}:{site:string}){
  const [scenario,setScenario]=useState("现场宽带");
  const scope=JSON.stringify([site,scenario.trim()]);
  return <Card title="会话容量估算">
    <Field label="当前站点内的场景"><input value={scenario} maxLength={80} onChange={e=>setScenario(e.target.value)}/></Field>
    {scenario.trim() && <Counters key={scope} scope={scope}/>}
  </Card>;
}

function Counters({scope}:{scope:string}){
  const key="netpulse.sessionbench."+scope;
  const [saved]=useState<Saved|undefined>(()=>{try{return JSON.parse(localStorage.getItem(key)||"null")||undefined;}catch{return undefined;}});
  const [baseline,setBaseline]=useState(saved?String(saved.capacity):""),[source,setSource]=useState(saved?.source||"空载设备计数");
  const [value,setValue]=useState(""),[mode,setMode]=useState("remaining"),[note,setNote]=useState("");
  const [result,setResult]=useState<Capacity>(),job=useJob();
  const rev=useRef(0);
  const invalidate=()=>{rev.current++;setResult(undefined);setNote("");};
  return <>
    <Field label="基准来源"><select value={source} onChange={e=>{invalidate();setSource(e.target.value);}}><option>空载设备计数</option><option>路由器标称上限</option></select></Field>
    <NumberField label="基准上限（条）" value={baseline} set={s=>{invalidate();setBaseline(s);}}/>
    <button onClick={()=>void job.run(async()=>{
      const b=validInt(baseline);if(!b)throw Error("基准上限必须大于零");
      localStorage.setItem(key,JSON.stringify({capacity:b,source}));setNote("已保存当前站点和场景的基准。");
    })}>{source==="空载设备计数"?"保存为空载基准上限":"保存标称上限"}</button>
    <Field label="设备当前计数"><select value={mode} onChange={e=>{invalidate();setMode(e.target.value);}}>
      <option value="remaining">剩余可用会话</option><option value="used">当前已占用会话</option></select></Field>
    <NumberField label="同一设备和场景的读数（条）" value={value} set={s=>{invalidate();setValue(s);}}/>
    <button onClick={()=>void job.run(async()=>{
      const turn=rev.current,r=await call<Capacity>("estimate",{baseline:validInt(baseline),value:validInt(value),mode,scope,baselineScope:scope});
      if(turn===rev.current)setResult(r);
    })}>计算剩余余量</button>
    {result && <div aria-live="polite"><p>{source} {result.baseline} 条 · 剩余 {result.remaining} 条</p>
      <p>估算已占用 {result.used} 条 · 剩余 {result.percent.toFixed(1)}% · {result.risk}</p></div>}
    <Notice>{job.error||note}</Notice>
  </>;
}

function SimulationPanel(){
  const [target,setTarget]=useState("2000"),[limit,setLimit]=useState("1500"),[step,setStep]=useState("100");
  const [result,setResult]=useState<Model>(),job=useJob();
  const rev=useRef(0);
  const change=(setter:(s:string)=>void)=>(s:string)=>{rev.current++;setResult(undefined);setter(s);};
  return <Card title="离线阶梯模拟">
    <p>使用设定的剩余容量模拟阶梯和熔断，不发送网络流量。</p>
    <div className="buttons">{[500,2000,5000,10000].map(n=><button key={n} onClick={()=>change(setTarget)(String(n))}>{n}</button>)}</div>
    <NumberField label="目标会话数" value={target} set={change(setTarget)}/>
    <NumberField label="模拟剩余容量" value={limit} set={change(setLimit)}/>
    <NumberField label="每 2 秒新增" value={step} set={change(setStep)}/>
    <button disabled={job.busy} onClick={()=>void job.run(async()=>{
      const turn=rev.current,r=await call<Model>("simulate",{target:validInt(target),limit:validInt(limit),step:validInt(step)});
      if(rev.current===turn)setResult(r);
    })}>计算离线阶梯</button>
    {result && <p>模拟稳定峰值 {result.peak} 条 · {result.steps} 次阶梯 · 模拟耗时 {result.elapsedSeconds} 秒 · {result.reason}</p>}
    <Notice>{job.error}</Notice>
  </Card>;
}
