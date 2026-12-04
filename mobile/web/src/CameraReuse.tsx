import { networkTextInput } from "./networkInput";
import { useState } from "react";
import { request } from "./api";
import Confirmation from "./Confirmation";
import { Card,Field,Notice,useJob } from "./ui";
import {cameraURL} from "./cctvWall";
import type {Camera,EditField,Slot} from "./cctvWall";

type Config = {name:string;osd:string};
type Plan = {id:string; changes:{target:string;field:EditField;before:string;after:string}[]};
export default function CameraReuse({siteId,slots,replace,onBlock,blocked}: {siteId:string;slots:Slot[];replace:(id:number,next:Camera)=>void;onBlock:(url:string)=>void;blocked:string[]}) {
 const key="netpulse.camera-template."+siteId;
 const [config,setConfig]=useState<Config>(()=>{
  try{return JSON.parse(localStorage.getItem(key)||'{"name":"","osd":""}');}catch{return {name:"",osd:""};}
 });
 const configKey=(slot:Slot)=>key+".saved."+slot.device.url+"/"+slot.device.channel;
 const [selected,setSelected]=useState<number[]>([]);
 const [old,setOld]=useState(0),[url,setURL]=useState(""),[user,setUser]=useState(""),[password,setPassword]=useState("");
 const [prepared,prepare]=useState<{plan:Plan; old?:Slot; next?:Camera; devices:Camera[]}|null>(null);
 const [note,setNote]=useState("");
 const job=useJob();
 const fields=(device:Camera, values:Config=config)=> (["name","osd"] as const)
  .filter(field=>values[field].trim()).map(field=>({device,field,value:values[field].trim()}));
 async function rememberOld(){
  const slot=slots.find(s=>s.id===old);
  if(!slot||slot.needsLogin)throw Error("请选择仍能访问且已登录的旧点位");
  const current=await request<Config>("cctv/config",{device:slot.device});
  localStorage.setItem(configKey(slot),JSON.stringify(current));
  setNote("已备份该点位的名称和 OSD。");
 }
 async function preview(replacement:boolean){
  prepare(null);setNote("");
  if(replacement){
   const slot=slots.find(s=>s.id===old);
   if(!slot||slot.device.vendor==="onvif")throw Error("请选择支持改 IP 的旧点位");
   const next={...slot.device,url:cameraURL(url),user:user.trim(),password};
   if(new URL(next.url).hostname===new URL(slot.device.url).hostname||!next.user||!password)throw Error("填写新机临时地址及账号，旧机请先断开");
   if(blocked.indexOf(new URL(next.url).hostname)>=0)throw Error("该设备的请求已暂停，请先核对账号");
   const backup=localStorage.getItem(configKey(slot));
   const changes=[...fields(next,backup?JSON.parse(backup):config),{device:next,field:"ip",value:new URL(slot.device.url).hostname}];
   prepare({plan:await request<Plan>("cctv/preview",{changes,replacement:true}),old:slot,next,devices:[next]});
   return;
  }
  const devices=slots.filter(s=>selected.indexOf(s.id)>=0&&!s.needsLogin&&s.device.vendor!=="onvif"&&blocked.indexOf(new URL(s.device.url).hostname)<0).map(s=>s.device);
  if(!devices.length||!fields(devices[0]).length)throw Error("请选择支持写入且已登录的点位并填写模板");
  const names=new Set<string>();
  const changes=devices.reduce<ReturnType<typeof fields>>((all,d)=>all.concat(fields(d).filter(edit=>{
    if(edit.field!=="name")return true;
    const host=new URL(d.url).hostname;
    if(names.has(host))return false;
    names.add(host);
    return true;
  })),[]);
  prepare({plan:await request<Plan>("cctv/preview",{changes}),devices});
 }
 return <Card title="配置模板与坏机顶替">
  <Field label="模板设备名称"><input value={config.name} onChange={e=>setConfig({...config,name:e.target.value})}/></Field>
  <Field label="模板 OSD"><input value={config.osd} onChange={e=>setConfig({...config,osd:e.target.value})}/></Field>
  <button onClick={()=>{localStorage.setItem(key,JSON.stringify(config));setNote("模板已保存到当前现场。");}}>存为模板</button>
  <details><summary>批量套用模板</summary>
   {slots.filter(s=>s.device.vendor!=="onvif").map(s=><label key={s.id} className="check"><input type="checkbox" checked={selected.indexOf(s.id)>=0} onChange={e=>setSelected(e.target.checked?selected.concat(s.id):selected.filter(id=>id!==s.id))}/>{s.device.url} · {s.device.channel}</label>)}
   <button disabled={job.busy} onClick={()=>void job.run(()=>preview(false))}>预览批量套用</button>
  </details>
  <details><summary>旧机损坏，新机顶替</summary>
   <p>替换前先断开旧机。优先用该点位的配置备份，否则用当前模板。新机须支持相同厂商接口。</p>
   <Field label="旧点位"><select value={old} onChange={e=>setOld(Number(e.target.value))}>
    <option value={0}>请选择</option>{slots.filter(s=>s.device.vendor!=="onvif").map(s=><option key={s.id} value={s.id}>{s.device.url} · {s.device.channel}</option>)}</select></Field>
   <button disabled={!old||job.busy} onClick={()=>void job.run(rememberOld)}>从仍在线的旧机备份配置</button>
   <Field label="新机临时地址"><input {...networkTextInput} value={url} onChange={e=>setURL(e.target.value)}/></Field>
   <Field label="新机账号"><input value={user} onChange={e=>setUser(e.target.value)}/></Field>
   <Field label="新机密码"><input type="password" value={password} onChange={e=>setPassword(e.target.value)}/></Field>
   <button disabled={job.busy||!old} onClick={()=>void job.run(()=>preview(true))}>预览顶替</button>
  </details>
  {prepared&&<Confirmation title="写入以下设备配置？" cancel={()=>prepare(null)} submit={()=>{
   prepare(null);void job.run(async()=>{
    const result=await request<{results:{target:string;ok:boolean;field:EditField;error?:string}[]}>("cctv/apply",{id:prepared.plan.id,confirmed:true});
    for(const item of result.results)if(item.error&&/认证|锁定/.test(item.error)){
     const d=prepared.devices.find(d=>new URL(d.url).host===item.target);if(d)onBlock(d.url);
    }
    const completed=result.results.filter(r=>r.ok);
    if(prepared.old&&prepared.next&&completed.some(r=>r.field==="ip")){
     const endpoint=new URL(prepared.next.url);
     endpoint.hostname=new URL(prepared.old.device.url).hostname;
     replace(prepared.old.id,{...prepared.next,url:endpoint.origin});
     setPassword("");
    }
    setNote("设备确认成功 "+completed.length+"/"+result.results.length+" 项。"+result.results.filter(r=>!r.ok).map(r=>r.field+" · "+(r.error||"写入失败")).join(" / "));
   });
  }}><ul>{prepared.plan.changes.map((c,i)=><li key={i}>{c.target} · {c.field} · {c.before} → {c.after}</li>)}</ul></Confirmation>}
  <Notice>{job.error||note}</Notice>
 </Card>;
}
