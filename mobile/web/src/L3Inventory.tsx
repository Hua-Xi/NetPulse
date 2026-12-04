import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, normalizeCIDRInput, networkTextInput } from "./networkInput";
import {useEffect,useState} from "react";
import {captureRoutes} from "./captureRoutingHints";

import { DeviceIdentity } from "./DeviceIdentityView";
export type L3Device = {model?:string;serial?:string;linkIPv6?:string;services?:string[];badges?:string[];vlan?:string;tls?:{cn?:string;organization?:string[];dnsNames?:string[];notBefore:string;notAfter:string;validity:string};smb?:{computer?:string;domain?:string;dnsHost?:string;version?:string};ip:string;mac:string;name:string;vendor:string;kind:string;segment:string;interface:string;port:string;open:number[]|null;evidence:string[];urls:string[]|null;rtt:number};
type Config = {gatewayFirst:boolean;scope:string;switch:string;community:string;ports:boolean;confirmed:boolean;source:string};
type Status = {skipped?:string[];running:boolean;started:string;done:number;total:number;devices:L3Device[];routes:string[];error:string;report:string};
export type L3API = { candidates:()=>Promise<string[]|null>;start:(config:Config)=>Promise<unknown>;status:()=>Promise<Status>;stop:()=>Promise<unknown> };
export function L3Inventory({api, source="",actions,openReport,exportRows}:{api:L3API;source?:string;actions?:(device:L3Device)=>React.ReactNode;openReport?:(id:string)=>void;exportRows?:(rows:L3Device[])=>void}){
 const [gateways,setGateways]=useState(false);
 const [scope,setScope]=useState(""),[target,setTarget]=useState(""),[community,setCommunity]=useState(""),[ports,setPorts]=useState(false);
 const [candidates,setCandidates]=useState<string[]>(captureRoutes),[status,setStatus]=useState<Status>(),[note,setNote]=useState(""),[busy,setBusy]=useState(false),[group,setGroup]=useState(""),[filter,setFilter]=useState("");
 useEffect(()=>{
  let live=true, timer:ReturnType<typeof setTimeout>;
  async function poll(){try{const next=await api.status();if(live)setStatus(next)}catch(e){if(live)setNote(String(e))}
    finally{if(live)timer=setTimeout(()=>void poll(),1200)}}
  void poll();return ()=>{live=false;clearTimeout(timer)};
 },[api]);
 useEffect(()=>{
  function add(event:Event) {
   const value=(event as CustomEvent<string>).detail;
   if(value) setCandidates(list=>list.indexOf(value)<0?list.concat(value):list);
  }
  window.addEventListener("netpulse-l3-routing-hint",add);
  return ()=>window.removeEventListener("netpulse-l3-routing-hint",add);
 },[]);
 const run=async(op:()=>Promise<unknown>)=>{setBusy(true);setNote("");try{await op();setStatus(await api.status())}catch(e){setNote(String(e))}finally{setBusy(false)}};
 const toggle=(net:string)=>{const list=scope.split(/[,，;\s]+/).filter(Boolean);setScope((list.indexOf(net)>=0?list.filter(p=>p!==net):list.concat(net)).join(", "))};
 const devices=status?.devices||[], groups:string[]=[];
 for(const d of devices){const k=d.segment||d.interface||"未分组";if(groups.indexOf(k)<0)groups.push(k)}
 const visible=devices.filter(d=>(!group||group===(d.segment||d.interface||"未分组")) &&
    (filter==="alerts"?!!d.badges?.length:filter==="cctv"?/监控|摄像|录像|门禁|对讲|视频/.test(d.kind) || d.evidence.some(source=>/SADP|ONVIF|DHIP/.test(source)):true));
 return <section data-task-controls="l3" className="panel" aria-label="三层跨网段透视">
 <h3>三层跨网段透视</h3>
 <fieldset disabled={busy||status?.running}>
 <label>本次授权网段或 IP<input {...networkTextInput} value={scope} onChange={e=>setScope(normalizeNetworkInput(e.target.value))} placeholder="10.10.1.0/24, 10.10.2.8"/></label>
 <button type="button" onClick={()=>void run(async()=>{const v=await api.candidates()||[];setCandidates(v.concat(captureRoutes()));if(!v.length)setNote("未发现可用候选，请手工填写现场网段。")})}>读取本机候选网段</button>
 {(candidates.concat(status?.routes||[])).filter((x,i,a)=>a.indexOf(x)===i).map(net=><button type="button" key={net} aria-pressed={scope.split(/[,，;\s]+/).indexOf(net)>=0} onClick={()=>toggle(net)}>{net}</button>)}
 <label className="l3-gateway-first"><input type="checkbox" checked={gateways} onChange={e=>setGateways(e.target.checked)}/><span>先探通网关再扫网段（推荐，省时间）</span></label>
 <details><summary>核心交换机 SNMP 全网透视</summary>
 <label>管理地址<input {...networkTextInput} value={target} onChange={e=>setTarget(normalizeNetworkInput(e.target.value))} placeholder="核心交换机 IPv4"/></label>
 <label>只读团体名（填写管理员提供的团体名）<input type="password" autoComplete="off" value={community} onChange={e=>setCommunity(e.target.value)}/></label>
 <label><input type="checkbox" checked={ports} onChange={e=>setPorts(e.target.checked)}/>关联交换机端口与 LLDP 邻居</label></details>
 <button type="button" disabled={!scope.trim()&&!target.trim()||!!target&&!community} onClick={()=>void run(async()=>{await api.start({scope:normalizeCIDRInput(scope),gatewayFirst:gateways,switch:target.trim(),community,ports,confirmed:true,source});setCommunity("");setGroup("")})}>开始盘点所选现场</button>
 </fieldset>
 {status?.running&&<button type="button" onClick={()=>void run(api.stop)}>停止三层盘点</button>}
 {status?.started && !status.running && <AskAIButton moduleName="三层透视" summaryText={[
   "探测 "+status.done+"/"+status.total+" 个地址，形成 "+devices.length+" 条设备证据",
   "扫描网段 "+(status.routes||[]).length+" 个 · 跳过未确认网段 "+(status.skipped||[]).length+" 个",
   ...devices.slice(0, 12).map((d,i)=>
     "设备 "+(i+1)+" · "+d.rtt+" ms · 开放端口 "+(d.open||[]).join("/")+" · "+(d.tls?"有 TLS 证书 · ":"")+(d.smb?"有 SMB 指纹":"")).filter(Boolean),
 ].join("\n")}/>}
 {status?.started&&<p role="status">{status.running?"正在盘点":"已结束"} · {status.done}/{status.total} 个地址 · {devices.length} 条设备证据</p>}
 {(note||status?.error)&&<p role="status">{note||status?.error}</p>}
 {status?.skipped?.length?<p>候选网关未回应，本轮跳过 {status.skipped.join("、")}。可关闭网关筛选再查。</p>:null}
 {devices.length>0&&<>
 <label>设备筛选<select aria-label="设备筛选" value={filter} onChange={e=>setFilter(e.target.value)}><option value="">全部</option><option value="cctv">仅安防监控</option><option value="alerts">仅带安全提示</option></select></label>
 <label>按网段筛选<select aria-label="按网段筛选" value={group} onChange={e=>setGroup(e.target.value)}><option value="">全部网段</option>{groups.sort().map(g=><option key={g}>{g}</option>)}</select></label>
 <p>SNMP 邻居表可能包含缓存记录。TCP 连接成功或明确被拒绝时会记录响应时间。</p>
 {visible.map((d,i)=><article key={d.ip+"/"+d.mac+"/"+i}><strong>{d.ip} {d.name}</strong>
 <DeviceIdentity device={d}/>
 <small>{[d.segment,d.interface,d.port,d.vlan].filter(Boolean).join(" · ")}</small>
 {d.linkIPv6&&<p>IPv6 链路本地 · {d.linkIPv6}{d.ip===d.linkIPv6?" · IPv4 可能不在当前网段，已通过 IPv6 链路本地发现":""}</p>}
 {d.badges?.map(b=><strong className="audit-warn" key={b} title={badgeHint(b)}> {b} </strong>)}
 {d.tls&&<p>证书 · {[d.tls.cn,...(d.tls.organization||[]),...(d.tls.dnsNames||[]),d.tls.validity].filter(Boolean).join(" · ")} · {d.tls.notBefore.slice(0,10)} 至 {d.tls.notAfter.slice(0,10)}</p>}
 {d.smb&&<p>计算机名 {d.smb.computer||d.smb.dnsHost||"未报告"}{d.smb.domain?" · 域或工作组 "+d.smb.domain:""}{d.smb.dnsHost&&d.smb.computer?" · "+d.smb.dnsHost:""}{d.smb.version?" · 协商版本 "+d.smb.version:""}</p>}
 <small>{d.evidence.join(" / ")}{d.rtt>0?" · "+d.rtt+" ms":""}{d.open?.length?" · TCP "+d.open.join(", "):""}</small>
 {d.services?.length?<p>{d.services.join(" · ")}</p>:null}
 {d.urls?.map(u=><small key={u}>{u} </small>)}
 {actions?.(d)}</article>)}</>}
 {exportRows&&visible.length>0&&<button type="button" onClick={()=>{try{exportRows(visible)}catch(e){setNote(String(e))}}}>导出当前筛选清单</button>}
 {openReport&&status?.report&&<button type="button" onClick={()=>openReport(status.report)}>在扫描主表中查看与导出</button>}
 </section>;
}

function badgeHint(badge:string) {
 switch(badge){
  case "明文 Telnet 开放":return "检测到 TCP 23 可以连接，管理时可优先使用 SSH";
  case "SNMP public 可读":return "本轮使用手工输入的团体名读取到了设备描述";
  case "未激活设备":return "设备的发现回包标明尚未激活";
  case "证书已过期":return "证书有效期已结束，可核对设备证书与本机时间";
  default:return badge;
 }
}
