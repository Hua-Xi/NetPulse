// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useState } from "react";
import { request, message } from "./api";
import { Field, Notice } from "./ui";
import Confirmation from "./Confirmation";
import type { Project } from "./types";

type Previous = { revision:string; available:boolean; name?:string; assets:number; snapshots:number };
export function ProjectSwitch({site,save,disabled,lock}:{
  site: Project; save:(p: Project, imported: boolean)=>void; disabled:boolean;
  lock:(busy:boolean)=>void;
}) {
  const [info,setInfo] = useState<Previous>();
  const [busy,setBusy] = useState(false);
  const [error,say] = useState("");
  const [creating,create] = useState(false);
  const [title,setTitle] = useState("");
  const [pending,confirm] = useState<"new"|"restore">();
  const [tryAgain,retry] = useState(0);
  useEffect(()=>{
    let live=true;
    setInfo(undefined);
    say("");
    request<Previous>("project/previous").then(v=>{
      if (live && v.revision) setInfo(v);
    },e=>{if (live) say(message(e));});
    return ()=>{live=false;};
  },[site,tryAgain]);
  async function apply(){
    if (!pending || !info || busy) return;
    const action=pending;
    confirm(undefined);
    setBusy(true);
    lock(true);
    say("");
    try {
      const next=await request<Project>("project/previous",{revision:info.revision,action,name:title.trim()});
      save(next,true);
      window.scrollTo(0,0);
    } catch(e){say(message(e));}
    finally {lock(false);setBusy(false);}
  }
  const blocked=disabled || busy || !info;
  return <div className="np-project-change">
    <div className="buttons">
      <button disabled={blocked} onClick={()=>create(!creating)}>{creating?"收起新建":"开始新现场"}</button>
      {info?.available && <button disabled={blocked} onClick={()=>confirm("restore")}>恢复上个现场</button>}
    </div>
    {creating && <div>
      <Field label="新现场名称"><input value={title} maxLength={80} placeholder="如 东区仓库" onChange={e=>setTitle(e.target.value)}/></Field>
      <button disabled={blocked || !title.trim()} onClick={()=>confirm("new")}>新建空白现场</button>
    </div>}
    {info?.available && <small>上个现场　{info.name} · {info.assets} 条资产</small>}
    {creating && <small>编辑名称会保留原台账。新建时只保留上一份现场，长期存档请导出交接包。</small>}
    {pending && info && <Confirmation title={pending==="new"?"新建空白现场？":"恢复上个现场？"}
      cancel={()=>confirm(undefined)} submit={()=>void apply()} submitLabel={pending==="new"?"确认新建":"确认恢复"}>
      <p>{pending==="new"?"打开空白现场「"+title.trim()+"」。":"将恢复「"+info.name+"」，含 "+info.assets+" 条资产、"+info.snapshots+" 份扫描快照。"}</p>
      <p>当前「{site.name}」会成为唯一的上一个现场。{info.available && pending==="new"?"将覆盖「"+info.name+"」的备份。":""}临时检查记录和未保存内容不会保留。</p>
    </Confirmation>}
    {error && <Notice>{error} <button disabled={busy} onClick={()=>retry(x=>x+1)}>刷新备份</button></Notice>}
  </div>;
}
