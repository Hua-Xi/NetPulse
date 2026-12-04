// SPDX-License-Identifier: GPL-3.0-only
import { AskAIButton } from "./aiHandoff";
import {useEffect,useState} from "react";

type Target={ip:string;group:string};
type Incident={Number:number;Start:number;Last:number;Recovered:number;Devices:string[];Groups:string[];Sync?:string[];Overlaps?:{Groups:string;First:number;Last:number;Rounds:number}[];Peak:number;PeakLoss:number};
type Stats=Target&{Attempts:number;Lost:number;Unknown:number;P95:number};
type View={Running:boolean;Started:number;Ended:number;Rounds:number;Total:number;Note:string;Stats?:Stats[];Events?:Incident[]};
type Audit={Count:number;Rows?:{IP:string;Name:string;Serial:string;Issue:string;Actual:string}[]};
export type FieldAPI={
  view(source:string):Promise<View>; start(adapter:number,source:string,config:{targets:Target[];hours:number;interval:number}):Promise<unknown>;
  stop():Promise<unknown>; sheet(source:string):Promise<Audit|undefined>; html(source:string,masked:boolean,share:boolean):Promise<unknown>; canShare?:boolean;
};
const time=(ms:number)=>new Date(ms).toLocaleString();
export function WatchField({api,source,adapter,segment,targets,masked,network}:{api:FieldAPI;source:string;adapter:number;segment:boolean;targets:Target[];masked:boolean;network:boolean}){
 const [view,setView]=useState<View>(),[hours,setHours]=useState(8),[interval,setInterval]=useState(5);
 const [excluded,setExcluded]=useState<string[]>([]),[busy,setBusy]=useState(false),[note,setNote]=useState(""),[mask,setMask]=useState(true);
 const [audit,setAudit]=useState<Audit>(),[page,setPage]=useState(0),[auditPage,setAuditPage]=useState(0);
 useEffect(()=>{if(!source||!segment)return;let live=true,id=0;
  async function poll(){try{const v=await api.view(source);if(live)setView(v)}catch(e){if(live)setNote(String(e))}finally{if(live)id=window.setTimeout(poll,5000)}}
  void poll();return()=>{live=false;clearTimeout(id)};
 },[api,source,segment]);
 const selected=targets.filter(t=>excluded.indexOf(t.ip)<0);
 async function run(fn:()=>Promise<unknown>){if(busy)return;setBusy(true);setNote("");try{await fn()}catch(e){setNote(String(e))}finally{setBusy(false)}}
 const events=(view?.Events||[]).slice().reverse(), shownPage=Math.min(page,Math.max(0,Math.ceil(events.length/30)-1));
 return <section className="lanbench-card" data-task-controls={segment&&view?.Running?"overnight":undefined}>
 {segment&&<><h4>过夜哨兵值守</h4>
 {!masked&&!view?.Running&&<><p>在上方按位置填写目标，再勾选本轮要守候的 1–12 台设备。</p>
 {targets.map(t=><label key={t.group+t.ip}><input type="checkbox" checked={excluded.indexOf(t.ip)<0} onChange={e=>setExcluded(e.target.checked?excluded.filter(ip=>ip!==t.ip):[...excluded,t.ip])}/>{t.group} · {t.ip} </label>)}
 <div className="lanbench-fields"><label>守候时长<select value={hours} onChange={e=>setHours(+e.target.value)}>{[8,12,24,0].map(n=><option key={n} value={n}>{n?n+" 小时":"手动停止"}</option>)}</select></label>
 <label>采样间隔（秒）<input type="number" min={1} max={300} value={interval} onChange={e=>setInterval(+e.target.value)}/></label></div>
 <button disabled={busy||!source||selected.length<1||selected.length>12} onClick={()=>void run(async()=>{await api.start(adapter,source,{targets:selected,hours,interval});setPage(0);setView(await api.view(source))})}>开始过夜值守</button></>}
 {!!view?.Started&&<><AskAIButton moduleName="过夜哨兵值守" summaryText={[
   "采样 "+view.Rounds+" 轮 · 记录 "+view.Total+" 条异常",
   ...(view.Stats||[]).map((s,i)=>"目标 "+(i+1)+" · 采样 "+s.Attempts+" · 丢包 "+s.Lost+" · 无法判定 "+s.Unknown+" · P95 "+s.P95.toFixed(1)+" ms")
 ].join("\n")}/><p>{view.Running?"值守中":view.Note?"值守记录":"值守已结束"} · {time(view.Started)} 起 · {view.Rounds} 轮 · {view.Total} 条异常</p>
 {view.Note&&<p>{view.Note}</p>}
 {view.Running&&<button disabled={busy} onClick={()=>void run(async()=>{await api.stop();setView(await api.view(source))})}>停止值守</button>}
 <details><summary>各设备采样统计</summary>{view.Stats?.map((s,i)=><p key={i}>{masked?"设备 "+(i+1):s.ip} · {s.group} · 有效 {s.Attempts} · 丢包 {s.Lost} · 无法判定 {s.Unknown} · P95 {s.P95.toFixed(1)} ms</p>)}</details>
 <h4>异常时间轴</h4>{!events.length&&<p>尚未记录到异常事件。</p>}
 {events.slice(shownPage*30,shownPage*30+30).map(e=><p key={e.Number}><b>{time(e.Start)} → {e.Recovered?time(e.Recovered):"尚未观察到恢复"}</b><br/>{(e.Groups||[]).join("、")} · {masked?(e.Devices||[]).length+" 台设备":(e.Devices||[]).join("、")} · 峰值 {e.Peak.toFixed(1)} ms · 峰值轮丢包 {e.PeakLoss.toFixed(1)}%{e.Overlaps?.map(o=><span key={o.Groups}><br/>同轮同步 {o.Groups} · 首次 {time(o.First)} · 最近 {time(o.Last)} · {o.Rounds} 轮</span>)}</p>)}
 {events.length>30&&<div><button disabled={!shownPage} onClick={()=>setPage(shownPage-1)}>较新事件</button> {shownPage+1} / {Math.ceil(events.length/30)} <button disabled={(shownPage+1)*30>=events.length} onClick={()=>setPage(shownPage+1)}>较早事件</button></div>}
 </>}</>}
 {!segment&&!masked&&<><h4>平台设备三表对账</h4><button disabled={!source||!network||busy} onClick={()=>void run(async()=>{const v=await api.sheet(source);if(v?.Count){setAudit(v);setAuditPage(0)}})}>导入平台 CSV / XLSX（8 MiB 以内）</button>
 {audit&&<><AskAIButton moduleName="平台设备三表对账" summaryText={"平台共 "+audit.Count+" 行记录 · 发现 "+(audit.Rows?.length||0)+" 项差异"}/><p>平台 {audit.Count} 行 · 差异 {audit.Rows?.length||0} 项</p>{audit.Rows?.slice(auditPage*30,auditPage*30+30).map((r,i)=><p key={i}>{r.IP} · {r.Name} · {r.Issue} · {r.Actual}</p>)}
 {(audit.Rows?.length||0)>30&&<><button disabled={!auditPage} onClick={()=>setAuditPage(auditPage-1)}>上一页</button><button disabled={(auditPage+1)*30>=(audit.Rows?.length||0)} onClick={()=>setAuditPage(auditPage+1)}>下一页</button></>}</>}</>}
 {(!segment||!!view?.Started)&&<><h4>离线 HTML 体检报告</h4><label><input type="checkbox" checked={masked||mask} disabled={masked} onChange={e=>setMask(e.target.checked)}/> 外发脱敏（隐藏点位备注、遮盖序列号末位）</label>
 <div className="lanbench-actions"><button disabled={!source||busy} onClick={()=>void run(()=>api.html(source,masked||mask,false))}>导出 HTML 报告（可打印 PDF）</button>{api.canShare&&<button disabled={!source||busy} onClick={()=>void run(()=>api.html(source,masked||mask,true))}>分享 HTML 报告</button>}</div></>}
 {note&&<p role="status">{note}</p>}
 </section>
}
