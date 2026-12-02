import {useEffect, useRef, useState} from "react";
import {native, request, message} from "./api";
import {Field, Notice} from "./ui";
import {confirmedMedia, online, type Observation} from "./scanObservation";
import {reviewSummary, type PointResult} from "./pointReview";
import {rememberRosterIssues} from "./handoverImage";

type Cached = { text:string; result?:PointResult };
const saved = new WeakMap<Observation,Cached>();
const reasons=["未发现","身份冲突","额外发现","媒体未确认"];

export function ScanRoster({observation,current,masked}:{observation:Observation;current:boolean;masked:boolean}) {
  const [text,edit]=useState(()=>saved.get(observation)?.text || "");
  const [result,setResult]=useState<PointResult|undefined>(()=>saved.get(observation)?.result);
  const [status,say]=useState("");
  const [busy,work]=useState(false);
  const ticket=useRef(0);
  const currentScope=useRef(current);
  currentScope.current=current;
  useEffect(()=>()=>{ticket.current++},[]);
  const devices=observation.devices.filter(online);
  const confirmed=devices.map(d=>confirmedMedia(observation,d));
  const summary=result ? reviewSummary(result,devices,confirmed,masked) : undefined;
  useEffect(()=>{
    if(result && current) rememberRosterIssues(observation,reviewSummary(result,devices,confirmed,false).issues);
  },[result,current,observation,confirmed.join(",")]);
  async function compare() {
    const run=++ticket.current;
    work(true);say("");
    try {
      const data=await request<PointResult>("survey/roster",{receipt:observation.receipt,text});
      if(run!==ticket.current || !currentScope.current) return;
      setResult(data);saved.set(observation,{text,result:data});
    } catch(e) {if(run===ticket.current) say(message(e))}
    finally {if(run===ticket.current) work(false)}
  }
  return <details className="scan-roster"><summary>按清单验收</summary>
    {!masked && <Field label="施工清单（可从 Excel 粘贴）">
      <textarea value={text} rows={3} disabled={busy || !current} placeholder={"IP\t序列号\t点位名"} onChange={e=>{
        const value=e.target.value;
        edit(value);setResult(undefined);saved.set(observation,{text:value});say("");
        rememberRosterIssues(observation,undefined);
      }}/>
    </Field>}
    {!current && <small>当前显示上次结果，完整复扫后可核对清单。</small>}
    {masked && !result && <small>关闭隐私打码后可粘贴点位清单。</small>}
    <div className="buttons">
      {!masked && <button disabled={!current || busy || !text.trim()} onClick={()=>void compare()}>{busy?"正在核对…":"核对本轮"}</button>}
      {summary && <button disabled={!current} onClick={()=>{
        try {native().copyText(summary.copy);say("已复制待处理摘要。")} catch(e){say(message(e))}
      }}>复制待处理摘要</button>}
    </div>
    {summary && <><p>{summary.counts}</p>
      {reasons.map(reason=>{
        const items=summary.issues.filter(v=>v.reason===reason);
        return items.length>0 && <details open key={reason}><summary>{reason}（{items.length}）</summary>
          <ul>{items.map((v,i)=><li key={i}>{v.label}</li>)}</ul></details>;
      })}
      {summary.issues.length===0 && <p>本轮清单没有待处理项。</p>}
    </>}
    <Notice>{status}</Notice>
  </details>;
}
