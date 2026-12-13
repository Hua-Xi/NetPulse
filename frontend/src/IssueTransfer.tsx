// SPDX-License-Identifier: GPL-3.0-only
import { useEffect, useRef, useState } from "react";
import { stageLabel, type FieldIssue, type IssueBoard, type IssueEdit } from "./followUp";
import { pickIssues, previewIssues, exportIssues } from "./issueFiles";

export type IssuePreview = {
  site:string; added:FieldIssue[]; repeated:number;
  conflicts:{local:FieldIssue;incoming:FieldIssue}[];
};
type Pending = {data:string; revision:string; preview:IssuePreview};
function itemLabel(i: FieldIssue) {
  return [i.place,i.issue,stageLabel(i.stage),i.owner,i.proof].filter(Boolean).join(" · ");
}
export function IssueTransfer({board,site,save,locked}:{
  board:IssueBoard;site:string;save:(change:IssueEdit)=>Promise<void>;locked?:boolean;
}) {
  const [pending,stage]=useState<Pending>();
  const [replace,select]=useState<string[]>([]);
  const [info,say]=useState("");
  const [busy,setBusy]=useState(false);
  const active=useRef(false);
  const mounted=useRef(true);
  useEffect(()=>{mounted.current=true;return ()=>{mounted.current=false;};},[]);
  const plan=pending?.revision===board.revision ? pending.preview : undefined;
  function clear(){stage(undefined);select([]);}
  async function run(fn:()=>Promise<void>){
    if(locked||active.current) return;
    active.current=true;
    setBusy(true);say("");
    try { await fn(); } catch(e){if(mounted.current)say(e instanceof Error?e.message:String(e));}
    finally {active.current=false;if(mounted.current)setBusy(false);}
  }
  async function pick(){
    clear();
    const data=await pickIssues();
    if(!data || !mounted.current) return;
    const preview=await previewIssues(board.revision,data);
    if(mounted.current) stage({data,revision:board.revision,preview});
  }
  async function merge(){
    if (!pending || !plan) return;
    await save({revision:pending.revision,transfer:pending.data,replace,remove:false});
    say("已新增 "+plan.added.length+" 条，更新 "+replace.length+" 条，保留本机版本 "+(plan.conflicts.length-replace.length)+" 条。");
    clear();
  }
  return <details className="np-issue-transfer">
    <summary>手机与电脑互传整改单</summary>
    <small>导出后用「跨端直传」发送文件，在另一台网脉导入。文件含现场名称、点位、负责人和处理说明，仅交给本项目同事。</small>
    <div className="np-issue-full">
      <button type="button" disabled={locked || busy || !board.items.length || !!plan} onClick={()=>void run(async()=>say(await exportIssues(board.revision)))}>导出整改单</button>
      <button type="button" disabled={locked || busy} onClick={()=>void run(pick)}>导入整改单</button>
    </div>
    {plan && <div className="np-import-preview">
      <strong>从「{plan.site}」导入到「{site}」？</strong>
      <p>新增 {plan.added.length} 条 · 重复跳过 {plan.repeated} 条 · 版本不同 {plan.conflicts.length} 条</p>
      {!!plan.added.length && <details><summary>查看新增记录</summary>
        {plan.added.map(i=><small key={i.id}>{itemLabel(i)}</small>)}</details>}
      {!!plan.conflicts.length && <small>勾选后才会用文件里的版本替换本机记录。未勾选的保留本机版本。</small>}
      {plan.conflicts.map(({local,incoming})=><div key={local.id} className="np-import-change">
        <small>本机　{itemLabel(local)}</small>
        <small>文件　{itemLabel(incoming)}</small>
        <label><input type="checkbox" disabled={busy || locked} checked={replace.indexOf(local.id)>=0}
          onChange={e=>select(e.target.checked?[...replace,local.id]:replace.filter(id=>id!==local.id))}/>
          用文件版本替换这条记录</label>
      </div>)}
      <div className="np-issue-full">
        <button type="button" className="primary" disabled={busy||locked||(!plan.added.length&&!replace.length)} onClick={()=>void run(merge)}>确认合并</button>
        <button type="button" disabled={busy} onClick={clear}>取消导入</button>
      </div>
    </div>}
    {pending && !plan && !busy && <small>清单已变化，请重新选择文件。</small>}
    {(busy||info) && <p role="status">{busy?"正在处理整改单…":info}</p>}
  </details>;
}
