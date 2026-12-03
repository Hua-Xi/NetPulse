import {useEffect,useRef,useState} from "react";

export type DropNotice={id:string;peer:string;kind:string;status:string;size:number};
const seen:string[]=[];
export function markTextSeen(id:string){
 if(seen.indexOf(id)<0){seen.push(id);if(seen.length>64)seen.shift()}
}
type Props={read:()=>Promise<DropNotice[]|null>;decide:(id:string,yes:boolean)=>Promise<unknown>;open:()=>void};
export default function DropNotices(props:Props){
 const current=useRef(props);current.current=props;
 const [rows,setRows]=useState<DropNotice[]>([]),[busy,setBusy]=useState(""),[note,setNote]=useState("");
 const alive=useRef(true),action=useRef("");
 const revision=useRef(0);
 useEffect(()=>{
   alive.current=true;let closed=false;let timer:ReturnType<typeof setTimeout>;
   async function poll(){
     const stamp=revision.current;
     try{const r=await current.current.read();if(!closed&&stamp===revision.current)setRows(r||[])}
     catch{if(!closed)setRows([])}
     finally{if(!closed)timer=setTimeout(poll,800)}
   }
   void poll();return()=>{closed=true;alive.current=false;clearTimeout(timer)};
 },[]);
 async function choose(id:string,yes:boolean){
   if(action.current)return;action.current=id;setBusy(id);setNote("");
   try{await current.current.decide(id,yes);if(alive.current){revision.current++;setRows(r=>r.filter(t=>t.id!==id))}}
   catch(e){if(alive.current)setNote(String(e))}
   finally{action.current="";if(alive.current)setBusy("")}
 }
 const pending=rows.filter(t=>t.status==="pending"),texts=rows.filter(t=>t.kind==="text"&&t.status==="done"&&seen.indexOf(t.id)<0);
 if(!pending.length&&!texts.length&&!note)return null;
 function dismiss(){for(const t of texts)markTextSeen(t.id);setRows(r=>r.slice())}
 return <aside aria-label="局域网快传收件" className="drop-incoming">
 {pending.map(t=><div key={t.id}><span><b>{t.peer}</b> 请求发送{t.kind==="text"?"文字":"文件"} · {size(t.size)}</span>
 <button disabled={!!busy} onClick={()=>void choose(t.id,true)}>接收</button><button disabled={!!busy} onClick={()=>void choose(t.id,false)}>拒绝</button></div>)}
 {!!texts.length&&<div><span role="status">局域网快传收到 {texts.length} 条文字</span>
 <button onClick={()=>{dismiss();current.current.open()}}>查看文字</button><button onClick={dismiss}>忽略提示</button></div>}
 {note&&<small role="status">{note}</small>}</aside>
}
function size(n:number){return n<1024?n+" B":n<1048576?Math.round(n/1024)+" KiB":(n/1048576).toFixed(1)+" MiB"}
