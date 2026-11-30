import { useEffect, useRef, useState } from "react";
import * as api from "../wailsjs/go/main/App";
import { TreeMap } from "./TreeMap";
import { presentedText } from "./sharePrivacy";


type Tree = Awaited<ReturnType<typeof api.BranchTrees>>[number];

type Visit = { id: string; title: string; at: string; status: string; evidence: string; target: string; index: number };
const statusText: Record<string, string> = {green:"通过",yellow:"留意",red:"异常",choice:"现场观察",ending:"结论"};


export function CommunityTree({target,index}:{target:string;index:number}) {
  const [trees,setTrees]=useState<Tree[]>([]);
  const [selected,select]=useState("");
  const [history,setHistory]=useState<Visit[]>([]);
  const [current,setCurrent]=useState("");
  const [busy,setBusy]=useState(false);
  const [message,setMessage]=useState("");
  const token=useRef(0), running=useRef(false);
  const tree=trees.find(t=>t.name===selected);
  const node=tree?.nodes.find(n=>n.id===current);
  useEffect(()=>{
    let alive=true;
    (async()=>{try {const list=await api.BranchTrees();if(alive){setTrees(list||[]);select(list?.[0]?.name||"")}}catch(e){if(alive)setMessage(String(e))}})();
    return ()=>{alive=false;++token.current;if(running.current)void api.StopFieldAudit("branch-playbook").catch(()=>{})};
  },[]);
  function reset(name:string){
    ++token.current;select(name);setCurrent("");setHistory([]);setMessage("");
  }
  async function stop(){
    ++token.current;
    try{await api.StopFieldAudit("branch-playbook");setMessage("已停止，点已走过的节点可以重测。")}
    catch(e){setMessage(String(e))}
    finally{running.current=false;setBusy(false)}
  }
  async function walk(first:string,prior:Visit[]){
    if(!tree||running.current)return;
    const generation=++token.current;
    running.current=true;setBusy(true);setMessage("");setHistory(prior);
    let id=first;
    try{
      // All edges are validated as an acyclic graph before the backend returns it.
      for(let i=0;i<tree.nodes.length;i++){
        const step=tree.nodes.find(n=>n.id===id);if(!step)throw Error("找不到下一步，请重新导入剧本");
        setCurrent(id);
        if(step.type==="choice")break;
        const at=new Date().toISOString();
        if(step.type==="ending"){
          setHistory([...prior,{id,title:step.title,at,target,index,status:"ending",evidence:(step.steps||[]).join("；")}]);break;
        }
        const obs=await api.RunBranchProbe(tree.name,id,target,index);
        if(generation!==token.current)return;
        prior=[...prior,{id,title:step.title,at,target,index,status:obs.status,evidence:obs.evidence}];setHistory(prior);
        id=obs.next;
      }
    }catch(e){if(generation===token.current)setMessage(String(e))}
    finally{if(generation===token.current){running.current=false;setBusy(false)}}
  }
  async function importTree(){
    try{const name=await api.ImportBranchTree();if(!name)return;setTrees(await api.BranchTrees());reset(name);setMessage("已保存到当前现场。")}catch(e){setMessage(String(e))}
  }
  async function saveEvidence(){
    try{await api.ExportBranchEvidence(JSON.stringify({name:presentedText(selected),path:history.map(v=>({...v,target:presentedText(v.target),title:presentedText(v.title),evidence:presentedText(v.evidence)}))},null,2))}catch(e){setMessage(String(e))}
  }
  return <section className="community-tree" aria-label="社区排障树">
    <h3>选症状，自动往下查</h3>
    <label>社区剧本<select disabled={busy} value={selected} onChange={e=>reset(e.target.value)}>{trees.map(t=><option key={t.name}>{t.name}</option>)}</select></label>
    <div className="tree-actions">
      <button className="primary" disabled={busy||!tree} onClick={()=>tree&&void walk(tree.start,[])}>开始自动排查</button>
      {busy&&<button onClick={()=>void stop()}>停止检查</button>}
      <button disabled={busy} onClick={()=>void importTree()}>导入社区剧本</button>
      <button disabled={!tree||busy} onClick={()=>api.ExportBranchTree(selected).catch(e=>setMessage(String(e)))}>导出剧本</button>
      <button disabled={!history.length||busy} onClick={()=>void saveEvidence()}>导出路径与实测记录</button>
    </div>
    {tree&&<TreeMap tree={tree} current={current} visited={history.map(v=>v.id)} busy={busy} onRewind={id=>void walk(id,history.slice(0,history.findIndex(v=>v.id===id)))}/>}
    {node?.type==="choice"&&!busy&&<fieldset><legend>{node.title}</legend><div className="tree-actions">{node.choices?.map(c=><button key={c.label} onClick={()=>void walk(c.next,[...history,{id:node.id,title:node.title,target,index,at:new Date().toISOString(),status:"choice",evidence:c.label}])}>{c.label}</button>)}</div></fieldset>}
    {busy&&node&&<p role="status">正在查 · {node.title}</p>}
    {history.length>0&&<ol className="tree-evidence">{history.map(v=><li key={v.id}><b>{statusText[v.status]} · {v.title}</b><div>{presentedText(v.evidence)}</div></li>)}</ol>}
    {message&&<p role="status">{message}</p>}
  </section>;
}
