import { useState } from "react";
import type { Hop, Session } from "./types";
export type MTRFrame = {round:number; time:string; hops:Hop[]};
type RouteChange = {round:number;ttl:number;from:string;to:string;time:string};
const time=(s:string)=>new Date(s).toLocaleTimeString("zh-CN");
export function Playback({session,round,changed,onRound,onChanged}:{session?:Session;round?:number;changed:number[];onRound:(v:number|undefined)=>void;onChanged:(v:number[])=>void}){
 const [range,setRange]=useState<[number,number]>();
 const [anchor,setAnchor]=useState<number>();
 const [records,setRecords]=useState<RouteChange[]>([]);
 const frames=session?.playback||[];
 const width=1000, height=102;
 const clock=frames.map(f=>Date.parse(f.time));
 const firstTime=clock[0]||0;
 const duration=Math.max(1,(clock[clock.length-1]||firstTime)-firstTime);
 const x=(i:number)=>20+(width-40)*Math.max(0,Math.min(1,((clock[i]||firstTime)-firstTime)/duration));
 const idx=(round:number|undefined)=>Math.max(0,frames.findIndex(f=>f.round===round));
 const latest=frames[frames.length-1];
 const changes=(session?.routeChanges||[]).slice(-100).reverse();
 function point(e:React.PointerEvent<SVGSVGElement>){
  const box=e.currentTarget.getBoundingClientRect();
  const p=((e.clientX-box.left)/box.width*width-20)/(width-40);
  const at=firstTime+Math.max(0,Math.min(1,p))*duration;
  return clock.reduce((best,t,i)=>Math.abs(t-at)<Math.abs(clock[best]-at)?i:best,0);
 }
 function select(i:number,j:number){
  const a=Math.min(i,j),b=Math.max(i,j);
  setRange([frames[a].round,frames[b].round]);onRound(frames[b].round);
 }
 function pick(c:RouteChange){
  const has=(r:RouteChange)=>r.round===c.round&&r.ttl===c.ttl&&r.time===c.time;
  const next=records.some(has)?records.filter(r=>!has(r)):[...records.slice(-1),c];
  setRecords(next);
  if(next.length!==2){onChanged([]);return}
  const [a,b]=[...next].sort((a,b)=>a.round-b.round);
  const one=frames.find(f=>f.round===a.round),two=frames.find(f=>f.round===b.round);
  const differences=new Set<number>();
  if(one&&two){
   const old=new Map(one.hops.map(h=>[h.ttl,h.address]));
   const fresh=new Map(two.hops.map(h=>[h.ttl,h.address]));
   for(const ttl of new Set([...old.keys(),...fresh.keys()]))if(old.get(ttl)!==fresh.get(ttl))differences.add(ttl);
   onRound(two.round);setRange([one.round,two.round]);
  }else{differences.add(a.ttl);differences.add(b.ttl)}
  onChanged([...differences].sort((a,b)=>a-b));
 }
 return <div className="alpha-stack">
  <section className="panel alpha-panel">
   <div className="alpha-controls"><h2 className="panel-title">逐轮时间轴回放</h2><button onClick={()=>{onRound(undefined);setRange(undefined);onChanged([]);setRecords([])}}>返回实时</button></div>
   {latest?<><p className="subtle">拖动框选异常时段。上方节点表跟随选区末轮，也可拖动下方滑块查看区间内任意一轮。保留最近 360 个完整轮次。</p>
   <svg className="alpha-chart alpha-playback" viewBox={"0 0 "+width+" "+height} preserveAspectRatio="none" aria-label="按轮次排列的 MTR 时间轴" onPointerDown={e=>{
    e.currentTarget.setPointerCapture(e.pointerId);const j=point(e);setAnchor(j);select(j,j);
   }} onPointerMove={e=>{if(anchor!==undefined)select(Math.min(anchor,frames.length-1),point(e))}} onPointerUp={()=>setAnchor(undefined)} onPointerCancel={()=>setAnchor(undefined)}>
    <line x1="20" x2="980" y1="75" y2="75" stroke="var(--line)"/>
    {range&&<rect x={x(idx(range[0]))-3} y="8" width={Math.max(6,x(idx(range[1]))-x(idx(range[0]))+6)} height="76" fill="var(--hover)" stroke="var(--muted)"/>}
    {frames.map((f,i)=>{
     const end=f.hops.find(h=>h.reached)||f.hops[f.hops.length-1];
     const loss=end?.lossPercent||0;
     return <line key={f.round} x1={x(i)} x2={x(i)} y1="75" y2={loss?14:48} stroke={loss?"var(--danger)":"var(--accent)"} strokeWidth={round===f.round?4:2}><title>第 {f.round} 轮 · {time(f.time)} · {loss}%</title></line>;
    })}
    {round!==undefined&&<circle cx={x(idx(round))} cy="85" r="4" fill="var(--warning)"/>}
   </svg>
   <div className="alpha-axis"><span>{time(frames[0].time)}</span><span>{time(latest.time)}</span></div>
   <label className="alpha-block">当前 {round===undefined?"实时":"回放第 "+round+" 轮"}{range&&" · 选区 "+range[0]+"–"+range[1]+" 轮"}
    <input type="range" min={range?idx(range[0]):0} max={range?idx(range[1]):frames.length-1} value={round===undefined?frames.length-1:idx(round)} onChange={e=>onRound(frames[+e.target.value].round)} aria-label="回放轮次"/>
   </label>
   </>:<p className="subtle">完成第一轮追踪后可回放。旧版历史报告仍可查看最后一次跃点表。</p>}
  </section>
  {!!changes.length&&<section className="panel alpha-panel"><h2 className="panel-title">比较两条路由变化记录</h2>
   {changed.length>0&&<p className="text-amber">差异跳点 {changed.join("、")}。较早的轮次超出保留范围时，比较以两条事件的变更跳点为准。</p>}
   {records.length===2&&changed.length===0&&<p className="subtle">所选两轮的响应地址一致。</p>}
   <div className="table-scroll"><table><thead><tr><th>比较</th><th>时间</th><th>轮 / 跳</th><th>变化</th></tr></thead><tbody>
    {changes.map((c,i)=><tr key={i} className={changed.includes(c.ttl)?"alpha-warn-row":""}>
     <td><input type="checkbox" aria-label={"比较第 "+c.round+" 轮第 "+c.ttl+" 跳"} checked={records.some(r=>r.time===c.time&&r.ttl===c.ttl)} onChange={()=>pick(c)}/></td>
     <td>{time(c.time)}</td><td>{c.round} / {c.ttl}</td><td>{c.from} → {c.to}</td>
    </tr>)}
   </tbody></table></div>
  </section>}
 </div>;
}

