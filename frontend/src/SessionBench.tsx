import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { ClipboardSetText } from "../wailsjs/runtime/runtime";
import { useDecision } from "./Dialog";
import { useOptions } from "./FieldPages";

type Status = Awaited<ReturnType<typeof api.SessionBenchStatus>>;
type Baseline = Awaited<ReturnType<typeof api.SessionBaseline>>;
type Estimate = Awaited<ReturnType<typeof api.SessionCapacity>>;
type Simulation = Awaited<ReturnType<typeof api.SessionSimulation>>;

const phases: Record<string,string> = {
  idle:"待开始", preflight:"验证接收端", probing:"配对采样中", completed:"采样完成", tripped:"自动熔断", stopped:"已停止",
};
function validCount(text:string,min:number,max=Number.MAX_SAFE_INTEGER) {
  const n=Number(text);
  return /^\d+$/.test(text) && Number.isSafeInteger(n) && n>=min && n<=max;
}
function PortRange({base,setBase,ports,setPorts}:{base:string;setBase:(s:string)=>void;ports:string;setPorts:(s:string)=>void}) {
  return <>
    <label>起始端口<input type="number" min="1" max="65535" value={base} onChange={e=>setBase(e.target.value)}/></label>
    <label>连续端口数<input type="number" min="1" max="16" value={ports} onChange={e=>setPorts(e.target.value)}/></label>
  </>;
}

function CapacityCard(){
  const [scene,setScene]=useState("办公网"), [scenes,setScenes]=useState<string[]>([]);
  const [saved,setSaved]=useState<Baseline>(), [limit,setLimit]=useState(""), [source,setSource]=useState("idle");
  const [count,setCount]=useState(""), [mode,setMode]=useState("remaining"), [result,setResult]=useState<Estimate>();
  const [error,setError]=useState(""), [calcError,setCalcError]=useState(""), [loading,setLoading]=useState(true);
  const [saving,setSaving]=useState(false);
  useEffect(()=>{void api.SessionBaselineScenes().then(v=>setScenes(v||[])).catch(e=>setError(String(e)));},[]);
  useEffect(()=>{
    let current=true;
    setSaved(undefined);setLimit("");setCount("");setSource("idle");setError("");setLoading(true);
    if(!scene.trim()){setLoading(false);return;}
    void api.SessionBaseline(scene).then(b=>{
      if(!current)return;
      if(b.limit){setSaved(b);setSource(b.source);setLimit(String(b.limit));}
    }).catch(e=>{if(current)setError(String(e));}).finally(()=>{if(current)setLoading(false);});
    return ()=>{current=false};
  },[scene]);
  const clean=!!saved && saved.scene===scene.trim() && saved.limit===Number(limit) && saved.source===source;
  useEffect(()=>{
    let current=true;setResult(undefined);setCalcError("");
    if(clean && validCount(count,0)){
      void api.SessionCapacity(scene,mode,Number(count)).then(r=>{if(current)setResult(r);})
        .catch(e=>{if(current)setCalcError(String(e));});
    }
    return ()=>{current=false};
  },[clean,scene,saved,mode,count]);
  async function save(){
    setSaving(true);setError("");
    try{
      const b=await api.SaveSessionBaseline(scene,source,Number(limit));
      setSaved(b);setScenes(list=>list.includes(b.scene)?list:list.concat(b.scene));
    }catch(e){setError(String(e));}finally{setSaving(false);}
  }
  return <section>
    <h3>会话余量估算</h3>
    <p>从同一台设备的会话表抄录读数。基准保存在当前现场，忙时选择相同场景复算；云端链路的 RTT 不能给出运营商 CGNAT 的会话数。</p>
    <fieldset disabled={saving}>
      <label>场景<input list="session-scenes" value={scene} maxLength={40} onChange={e=>setScene(e.target.value)}/></label>
      <datalist id="session-scenes">{scenes.map(s=><option key={s} value={s}/>)}</datalist>
      <label>基准来源<select value={source} onChange={e=>setSource(e.target.value)}><option value="idle">设备空载记录</option><option value="rated">设备标称上限</option></select></label>
      <label>基准上限（条）<input type="number" min="1" value={limit} onChange={e=>setLimit(e.target.value)}/></label>
      <button disabled={loading||!scene.trim()||!validCount(limit,1)} onClick={()=>void save()}>{source==="idle"?"保存为空载基准上限":"保存标称上限"}</button>
    </fieldset>
    {clean && <p>本场景已保存 {saved.limit} 条 · {new Date(saved.saved).toLocaleString()}</p>}
    <fieldset disabled={!clean||loading||saving}>
      <label>当前设备读数<select value={mode} onChange={e=>{setMode(e.target.value);setCount("");}}>
        <option value="remaining">剩余可用会话数</option><option value="used">已占用会话数</option>
      </select></label>
      <label>会话数（条）<input type="number" min="0" max={saved?.limit} value={count} onChange={e=>setCount(e.target.value)}/></label>
    </fieldset>
    {clean && result && <div className="audit-badges" aria-live="polite"><span>基准上限 {result.baseline}</span><span>剩余可用 {result.remaining}</span>
      <span>估算已占用 {result.used}</span><span>剩余 {result.percent.toFixed(1)}% · {result.risk}</span></div>}
    {(error||calcError) && <p role="status">{error||calcError}</p>}
  </section>;
}

function SimulationCard(){
  const [target,setTarget]=useState("5000"), [limit,setLimit]=useState("2000"), [step,setStep]=useState("100");
  const [result,setResult]=useState<Simulation>(), [error,setError]=useState("");
  const version=useRef(0);
  function changed(set:(v:string)=>void,v:string){version.current++;set(v);setResult(undefined);setError("");}
  async function simulate(){
    const key=++version.current;
    try{
      const r=await api.SessionSimulation(Number(limit),Number(target),Number(step));
      if(key===version.current){setResult(r);setError("");}
    }catch(e){if(key===version.current)setError(String(e));}
  }
  return <details>
    <summary>离线阶梯模拟</summary>
    <p>每两秒增加一个台阶，在模型中预留一个金丝雀会话槽。</p>
    <fieldset>
      <label>模拟可用槽位<input type="number" min="0" value={limit} onChange={e=>changed(setLimit,e.target.value)}/></label>
      <label>模拟目标<input type="number" list="session-presets" value={target} onChange={e=>changed(setTarget,e.target.value)}/></label>
      <datalist id="session-presets">{[500,2000,5000,10000].map(n=><option key={n} value={n}/>)}</datalist>
      <label>每步增加（条）<input type="number" min="1" value={step} onChange={e=>changed(setStep,e.target.value)}/></label>
      <button disabled={!validCount(limit,0,1e6)||!validCount(target,1,1e6)||!validCount(step,1,1e6)} onClick={()=>void simulate()}>计算模拟台阶</button>
    </fieldset>
    {result && <p role="status">模拟稳定峰值 {result.peak} 条 · 第 {result.steps} 阶 · 模拟耗时 {result.elapsedSeconds} 秒。{result.reason}</p>}
    {error && <p role="status">{error}</p>}
  </details>;
}

export function SessionBench(){
  const {o,error:nicError}=useOptions();
  const nics=(o?.adapters||[]).flatMap(n=>(n.prefixes||[]).filter(p=>/^\d+\./.test(p)).map(prefix=>({index:n.index,prefix,label:n.name+" · "+prefix})));
  const [choice,choose]=useState("");
  const nic=nics.find(n=>n.label===choice)||nics[0];
  const [id,setID]=useState(0), [state,setState]=useState<Status>(), [working,setWorking]=useState(false);
  const [target,setTarget]=useState(""), [token,setToken]=useState(""), [key,setKey]=useState("");
  const [base,setBase]=useState("19100"), [ports,setPorts]=useState("4"), [listen,setListen]=useState("19100"), [width,setWidth]=useState("4");
  const [notice,setNotice]=useState("");
  const ask=useDecision(), page=useRef(0);
  useEffect(()=>{
    let current=true, owned=0;
    let timer: ReturnType<typeof setTimeout>;
    async function poll(){
      try{const next=await api.SessionBenchStatus(owned);if(current)setState(next);}
      catch(e){if(current)setNotice(String(e));}
      finally{if(current)timer=setTimeout(()=>void poll(),500);}
    }
    void api.OpenSessionBench().then(n=>{
      if(!current){void api.CloseSessionBench(n);return;}
      owned=n;page.current=n;setID(n);void poll();
    }).catch(e=>{if(current)setNotice(String(e));});
    return ()=>{current=false;page.current=0;clearTimeout(timer);if(owned)void api.CloseSessionBench(owned);};
  },[]);
  async function action(fn:()=>Promise<void>){
    if(working||!id||page.current!==id)return;
    setWorking(true);setNotice("");
    try{await fn();if(page.current===id)setState(await api.SessionBenchStatus(id));}
    catch(e){if(page.current===id)setNotice(String(e));}
    finally{if(page.current===id)setWorking(false);}
  }
  const validPorts=(start:string,n:string)=>validCount(start,1,65535)&&validCount(n,1,16)&&Number(start)+Number(n)-1<=65535;
  const sink=state?.sink, probe=state?.probe;
  return <>
    <h3>NAT / 宽带会话诊断</h3>
    <p>两端配对后逐条建立短 TCP 连接，检查所选端口的建连延迟与失败情况。</p>
    <label>现场网卡<select value={nic?.label||""} disabled={working||sink?.running||probe?.running} onChange={e=>choose(e.target.value)}>
      {!nics.length&&<option value="">未发现可用 IPv4 网卡</option>}{nics.map(n=><option key={n.index+":"+n.prefix} value={n.label}>{n.label}</option>)}
    </select></label>
    <h4>配对接收端</h4>
    <fieldset disabled={working||sink?.running}><PortRange base={listen} ports={width} setBase={setListen} setPorts={setWidth}/>
      <button disabled={!id||!nic||!validPorts(listen,width)} onClick={()=>void action(async()=>{
        const k=await api.StartSessionSink(id,nic.index,nic.prefix,Number(listen),Number(width));if(page.current===id)setKey(k);
      })}>开启本机接收端</button>
    </fieldset>
    {sink?.running && <div className="audit-badges">
      <span>{sink.listen}:{sink.basePort}–{sink.basePort+sink.ports-1} · 临时口令 {key}</span>
      <span>当前连接 {sink.active}</span>
      <button onClick={()=>void action(async()=>{
        if(!await ClipboardSetText(sink.listen+":"+sink.basePort))throw Error("地址复制失败");
        setNotice("已复制接收端地址。");
      })}>复制地址</button>
      <button onClick={()=>void action(async()=>{await api.StopSessionSink(id);setKey("");})}>停止接收端</button>
    </div>}
    <h4>对端连通诊断</h4>
    <fieldset disabled={working||probe?.running}>
      <label>接收端地址<input value={target} placeholder="主机名或 IPv4 地址" onChange={e=>{
        const text=e.target.value, address=/^([^\s/:]+):(\d{1,5})$/.exec(text.trim());
        if(address && validCount(address[2],1,65535)){setTarget(address[1]);setBase(address[2]);}
        else setTarget(text);
      }}/></label>
      <PortRange base={base} ports={ports} setBase={setBase} setPorts={setPorts}/>
      <label>共享口令<input type="password" autoComplete="off" value={token} onChange={e=>setToken(e.target.value)}/></label>
      <button className="primary" disabled={!id||!nic||!target.trim()||!token||!validPorts(base,ports)} onClick={()=>void action(async()=>{
        if(!await ask("开始配对 TCP 诊断？检查本地路由器或光猫时，请让两端跨路由或接上联口。同二层交换机直连通常不会经过 NAT 表。异常会自动熔断并释放连接。"))return;
        if(page.current!==id)return;
        await api.StartSessionProbe(id,nic.index,nic.prefix,target,Number(base),Number(ports),token);
      })}>开始诊断</button>
    </fieldset>
    {probe?.running && <button className="danger" onClick={()=>void api.StopSessionProbe(id).catch(e=>setNotice(String(e)))}>紧急停止</button>}
    {probe && probe.phase!=="idle" && <div className="audit-badges" aria-live="polite">
      <span>{phases[probe.phase]||probe.phase}</span><span>已采样 {probe.samples} / {probe.total}</span>
      <span>当前连接 {probe.active}</span><span>金丝雀 RTT {probe.samples ? probe.rttMillis.toFixed(1)+" ms" : "待测"}</span>
      <span>基线 {probe.baselineMillis>0?probe.baselineMillis.toFixed(1)+" ms":"待测"}</span><span>失败 {probe.failures}</span>
      <span>网关 {probe.gatewayState==="reachable"?probe.gatewayMillis.toFixed(1)+" ms":probe.gatewayState==="unreachable"?"未回应":"状态未知"}</span>
      {probe.reason&&<span>{probe.reason}</span>}
    </div>}
    {(notice||nicError)&&<p role="status">{notice||nicError}</p>}
    <CapacityCard/><SimulationCard/>
  </>;
}
