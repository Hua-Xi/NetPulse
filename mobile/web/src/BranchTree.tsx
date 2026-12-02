import {actionNames,escapeKeyword,labels,needsTarget,numeric,paramKeys,readKeyword,rootActions,snmpActions} from "./playbookCards";
import type {Params} from "./playbookCards";
import "./playbook-cards.css";
import type { Adapter, Wifi } from "./types";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import Confirmation from "./Confirmation";
import { TreeMap } from "./TreeMap";
import { message, native, request } from "./api";
import { Card, Field, Notice, useJob } from "./ui";

type Route = { status?: string; match?: string; next: string };
type Choice = { label: string; next: string };
export type Node = { id: string; type: "probe" | "choice" | "ending"; title: string; action?: string; routes?: Route[]; choices?: Choice[]; steps?: string[];params?:Params;instructions?:string;ai_handoff?:boolean };
export type Tree = { schema: "netpulse.playbook/1" | "netpulse.playbook/2"; name: string; start: string; nodes: Node[] };
type Step = { next: string; status: string; evidence: string };
type TrialInputs = { community: string; user: string; password: string; vendor: string; scope: string };
type Observation = Omit<Step, "next"> & {blocked?: boolean};
type Measure = (node: Node, first: boolean, trial?: TrialInputs) => Promise<Observation>;
const actions=Object.keys(actionNames);
const say=(action: string)=>actionNames[action]||"自动检查";
const firstTree: Tree = { schema: "netpulse.playbook/2", name: "新排障卡", start: "check", nodes: [
  {id:"check", type:"probe", title:"检查网络", action:"health", routes:[{next:"result"}]},
  {id:"result", type:"ending", title:"核对检查结果", steps:["根据检查结果确认下一步"]},
] };
const aiHandoff = "ai_handoff";
const nodeTypeLabels = {
  probe: "自动检查",
  choice: "人工观察",
  ending: "结论",
  [aiHandoff]: "AI 会诊",
};
function editorType(node: Node) {
  return node.type === "ending" && (node.ai_handoff || node.steps?.[0] === aiHandoff) ? aiHandoff : node.type;
}
function nodeOptionLabel(node: Node, index: number) {
  return `${index + 1} · [${nodeTypeLabels[editorType(node)]}] ${node.title || "未命名节点"}`;
}
const cacheKey = "netpulse.branch-trees";
type RunState = { selected: number; history: Step[]; evidence: string; status: string; target: string };
function readRun(siteId: string): RunState {
  try {
    const raw=sessionStorage.getItem(cacheKey+"."+siteId);
    if(raw)return JSON.parse(raw) as RunState;
  } catch { /* The workbench can still run without browser storage. */ }
  return {selected:0,history:[],evidence:"",status:"yellow",target:""};
}
function stored(): Tree[] {
  try { return JSON.parse(localStorage.getItem(cacheKey) || "[]"); } catch { return []; }
}
export default function BranchTree({onAI, onComputer, onRoot, adapter, siteId, onEditingChange}: {onEditingChange?: (active:boolean)=>void; siteId: string; onRoot?:()=>void; adapter?: Adapter; onAI: (text: string) => void; onComputer: (json:string) => void}) {
  const [builtins,setBuiltins] = useState<Tree[]>([]);
  const [custom,setCustom] = useState(stored);
  const [initial] = useState(()=>readRun(siteId));
  const [selected,choose] = useState(initial.selected);
  const tree = [...builtins,...custom][selected];
  const [history,setHistory] = useState<Step[]>(initial.history);
  const [evidence,setEvidence] = useState(initial.evidence);
  const [status,setStatus] = useState(initial.status);
  const [target,setTarget] = useState(initial.target);
  const [port,setPort] = useState("443");
  const [community,setCommunity] = useState("");
  const [user,setUser]=useState(""),[password,setPassword]=useState(""),[vendor,setVendor]=useState("hikvision");
  const [scope,setScope]=useState("");
  const runID=useRef(0);
  useEffect(()=>()=>{runID.current++;},[]);
  const [editing,setEditing] = useState<{tree: Tree; isNew: boolean} | null>(null);
  const isEditing = editing !== null;
  const runScroll = useRef<number|null>(null);
  useLayoutEffect(()=>{
    if (isEditing) {
      onEditingChange?.(true);
      window.scrollTo?.(0,0);
      return ()=>onEditingChange?.(false);
    }
    if (runScroll.current !== null) {
      const offset = runScroll.current;
      runScroll.current = null;
      const frame = window.requestAnimationFrame(()=>window.scrollTo?.(0,offset));
      return ()=>window.cancelAnimationFrame(frame);
    }
  },[isEditing,onEditingChange]);
  function beginEditing(tree: Tree,isNew: boolean) {
    runScroll.current = window.pageYOffset || 0;
    setEditing({tree,isNew});
  }
  const [raw,setRaw] = useState("");
  const [note,setNote] = useState("");
  const job = useJob();
  useEffect(()=>{
    try { sessionStorage.setItem(cacheKey+"."+siteId,JSON.stringify({selected,history,evidence,status,target})); } catch { /* Keep the current run in memory. */ }
  },[siteId,selected,history,evidence,status,target]);
  useEffect(()=> { void job.run(async()=>setBuiltins(await request<Tree[]>("trees"))); },[]);
  useEffect(()=>{
    const fn = (event: Event) => setRaw(String((event as CustomEvent).detail));
    window.addEventListener("netpulse-playbook",fn);
    return ()=>window.removeEventListener("netpulse-playbook",fn);
  },[]);
  useEffect(()=>{
    let active=true;
    const receive=(event:Event)=>void job.run(async()=>{
      const files=JSON.parse(String((event as CustomEvent).detail));
      const result=await request<{trees:Tree[]|null;issues:string[]|null}>("trees/import-files",files);
      if (!active) return;
      const next=stored(), issues=result.issues||[];
      const names=new Set(builtins.concat(next).map(t=>t.name));
      const first=next.length;
      for(const tree of result.trees||[]) {
        if(names.has(tree.name)) { issues.push(tree.name+"：已有同名剧本，已跳过");continue; }
        names.add(tree.name);next.push(tree);
      }
      const count=next.length-first;
      if(count) {
        localStorage.setItem(cacheKey,JSON.stringify(next));
        setCustom(next);select(builtins.length+first);
      }
      setNote(["已导入 "+count+" 个剧本。",...issues].join("\n"));
    });
    window.addEventListener("netpulse-playbook-files",receive);
    return ()=>{active=false;window.removeEventListener("netpulse-playbook-files",receive);};
  },[builtins,siteId]);
  function select(index: number) {
    choose(index); setHistory([]); setEvidence(""); setStatus("yellow");
  }
  async function save(candidate: unknown) {
    const validated = await request<Tree>("trees/validate",candidate);
    if (builtins.some(t=>t.name===validated.name)) throw Error("请为内置剧本的副本改名");
    const next = custom.filter(t=>t.name!==validated.name).concat(validated);
    localStorage.setItem(cacheKey,JSON.stringify(next));
    setCustom(next); select(builtins.length+next.length-1); setEditing(null); setRaw(""); setNote("排障树已保存。");
  }
  const trail = tree ? [tree.start,...history.map(h=>h.next)] : [];
  const node = tree?.nodes.filter(n=>n.id===trail[trail.length-1])[0];
  const byID = (id: string) => tree?.nodes.find(n=>n.id===id)?.title || "节点不可用";
  function follow(step: Step) {
    setHistory(previous => previous.concat(step)); setEvidence(""); setStatus("yellow"); setCommunity(""); setPassword(""); setScope("");
  }
  async function followEvidence(observedStatus: string, observedEvidence: string) {
    follow(await request<Step>("trees/follow", {tree, node:node.id, status:observedStatus, evidence:observedEvidence}));
  }
  function cardTarget(n:Node){return n.params?.target||target.trim();}
  async function measure(n: Node, first: boolean, trial?: TrialInputs): Promise<Observation> {
    const action = n.action || "";
    const destination = trial ? n.params?.target || "" : cardTarget(n);
    const inputs = trial || { community, user, password, vendor, scope };
    const blocked = (evidence:string)=>({status:"yellow",evidence,blocked:true});
    if(needsTarget(action)&&!destination&&!n.params?.url)return blocked("请填写这个检查的目标后继续。");
    if(snmpActions.includes(action)&&(!first||!inputs.community))return blocked("请输入当前设备的 SNMP 只读团体字后继续。");
    if(action==="nvr_check"&&(!first||!inputs.user||!inputs.password))return blocked("请输入录像机的只读账号后继续。");
    if(action==="scan"&&destination.includes("/")&&(!first||inputs.scope!==destination))
      return blocked("请在本卡确认扫描网段后继续。");
    if(rootActions.includes(action)){
      const root=await request<{enabled:boolean}>("root/status");
      if(!root.enabled && adapter && (action==="radar" || action==="dhcp_rogue")){
        const link = {adapter:adapter.name,source:adapter.ip};
        const peer=await request<{paired:boolean;probe?:boolean;actions?:string[]}>("link",{...link,direction:"status"});
        if(!peer.paired || !peer.probe || !peer.actions?.includes(action)) {
          return blocked("请到「同网段直传」配对已开放只读探针的电脑，然后返回此卡。");
        }
        const result=await request<{observation:{status:string;evidence:string}}>("link",{
          ...link,direction:"probe",action,seconds:Math.max(1,Math.min(n.params?.timeoutSec||5,10))
        });
        return {status:result.observation.status,evidence:result.observation.evidence};
      }
      if(!root.enabled||!adapter)return blocked("请启用 Root 并选择现场网卡，或转交电脑、人工核对。");
      const result=await request<{detail?:string;alerts?:string[];offers?:{server:string}[];frames?:number}|{ttl:number;address:string;received:number}[]>("root/run",
        {action:action==="dhcp_rogue"?"dhcp":action,adapter:adapter.name,source:adapter.ip,target:destination,seconds:Math.min(n.params?.timeoutSec||5,25),sweeps:1,maxHops:16});
      if(Array.isArray(result)){
        const hits=result.filter(h=>h.received>0);
        return {status:hits.some(h=>h.address===destination)?"green":"yellow",evidence:result.map(h=>h.ttl+" "+(h.address||"*")).join(" → ")};
      }
      const offers=result.offers||[],alerts=result.alerts||[];
      const measured=action==="radar"?result.frames:offers.length;
      const summary=action==="radar"?"观察帧："+(measured||0):(offers.length>1?"多 DHCP · ":"")+"发现 DHCP Offer："+offers.length;
      return {status:alerts.length||offers.length>1?"red":measured?"green":"yellow",evidence:[summary,...offers.map(o=>o.server),...alerts,result.detail].filter(Boolean).join(" / ")};
    }
    if(action==="wifi_check"){
      const wifi=JSON.parse(native().getWifi()) as Wifi;
      if(!wifi.permission||!wifi.locationEnabled)return blocked("请授权 Wi-Fi 扫描并开启定位，或人工核对。");
      return wifi.current ? {status:wifi.current.rssi>=-70?"green":"yellow",evidence:"当前信号 "+wifi.current.rssi+" dBm · "+wifi.current.frequency+" MHz"} :
        {status:"yellow",evidence:"未读取到 Wi-Fi 连接"};
    }
    try {
      return await request<Step>("trees/check",{action,target:destination,params:n.params,port:trial ? 443 : Number(port),
        adapter:adapter?.name,source:adapter?.ip,community:first&&snmpActions.includes(action)?inputs.community:undefined,
        vendor:action==="nvr_check"?inputs.vendor:undefined,user:first&&["nvr_check","cctv_check"].includes(action)?inputs.user:undefined,
        password:first&&["nvr_check","cctv_check"].includes(action)?inputs.password:undefined,confirmed:inputs.scope===destination});
    } catch(err) {
      const evidence=err instanceof Error ? err.message : "这一步没有完成，请核对输入后重试。";
      if(/权限|授权|认证|请输入|请填写|请选择|密钥|团体字|账号|锁定/.test(evidence))return blocked(evidence);
      return {status:"yellow",evidence};
    }
  }
  async function runChecks(start:Node) {
    const run=++runID.current;
    let current:Node|undefined=start, first=true;
    setNote("");
    for(let i=0;current?.type==="probe"&&i<tree.nodes.length;i++) {
      setNote("正在检查 · "+current.title);
      const observed=await measure(current,first);
      if(run!==runID.current)return;
      setStatus(observed.status);setEvidence(observed.evidence);
      if(observed.blocked){setNote(observed.evidence);return;}
      const step:Step=await request<Step>("trees/follow",{tree,node:current.id,status:observed.status,evidence:observed.evidence});
      if(run!==runID.current)return;
      follow(step);
      first=false;
      current=tree.nodes.find(n=>n.id===step.next);
    }
    setNote(current?.type==="choice"?"请完成现场观察后继续。":"自动检查已完成。");
  }
  function editTree(t:Tree){
    return {...t,schema:"netpulse.playbook/2" as const,nodes:t.nodes.map(n=>
      n.type==="ending"&&n.steps?.[0]===aiHandoff ? {...n,ai_handoff:true,steps:n.steps.slice(1).length?n.steps.slice(1):["将证据带入 AI 会诊"]} : n
    )};
  }
  if (editing !== null) {
    return <TreeEditor initial={editing.tree} isNew={editing.isNew} onCancel={()=>setEditing(null)}
      onSave={save} measure={measure}/>;
  }
  return <Card title="选择剧本">
    <Field label="剧本"><select value={selected} disabled={job.busy} onChange={e=>select(Number(e.target.value))}>
      {[...builtins,...custom].map((t,i)=><option key={i} value={i}>{t.name}</option>)}
    </select></Field>
    <div className="buttons playbook-library-actions">
      <button disabled={job.busy} onClick={()=>beginEditing(firstTree,true)}>新建</button>
      <button disabled={!tree||job.busy} onClick={()=>beginEditing(
        {...editTree(tree),name:selected<builtins.length?tree.name.slice(0,30)+"（副本）":tree.name},false)}>编辑</button>
      <button disabled={!tree} onClick={()=>native().exportPlaybook?.(JSON.stringify(tree,null,2))}>导出剧本</button>
      <button disabled={!tree} onClick={()=>native().sharePlaybook?.(JSON.stringify(tree,null,2))}>分享剧本</button>
      <button disabled={job.busy||!builtins.length} onClick={()=>native().importPlaybook?.()}>导入剧本</button>
    </div>
    <p className="playbook-file-hint">可多选 JSON 或 ZIP。找不到下载的文件时，打开文件选择器的侧栏，选「内部存储 → Download」。</p>
    <details><summary>手工粘贴剧本 JSON</summary><textarea aria-label="剧本 JSON" value={raw} onChange={e=>setRaw(e.target.value)}/>
      <button disabled={job.busy||!raw.trim()} onClick={()=>void job.run(()=>save(JSON.parse(raw.replace(/^\uFEFF/,""))))}>校验并保存</button>
    </details>
    <Notice>{(job.error||note) && <span style={{whiteSpace:"pre-line"}}>{job.error||note}</span>}</Notice>
    {node&&<>
      <h3>已走路径</h3>
      <div className="buttons">{trail.map((id,i)=><button key={i} disabled={i===history.length||job.busy} onClick={()=>{
        setHistory(history.slice(0,i));setEvidence("");setStatus("yellow");
      }}>{i+1} · {byID(id)}</button>)}</div>
      <details><summary>完整路径图</summary><TreeMap mode="run" tree={tree} current={node.id} visited={trail.slice(0,-1)} busy={job.busy}
        onRewind={id=>{setHistory(history.slice(0,trail.indexOf(id)));setEvidence("");setStatus("yellow");}}/></details>
      {history.length>0&&<p>上一节点 · {history[history.length-1].evidence}</p>}
      <h3>{node.title}</h3>
      {node.type==="probe"&&<>
        <p>{say(node.action||"")}</p>
        {(needsTarget(node.action||"")||node.action==="dns_race")&&<Field label="检查目标">
          <input disabled={job.busy||!!node.params?.target} value={cardTarget(node)} onChange={e=>{setTarget(e.target.value);setScope("");}}
            placeholder={node.action==="dns_race"?"www.baidu.com":"网址或设备地址"}/>
        </Field>}
        {node.action==="port_check"&&!node.params?.port&&<Field label="TCP 端口"><input value={port} onChange={e=>setPort(e.target.value)}/></Field>}
        {snmpActions.includes(node.action||"")&&<Field label="SNMP 只读团体字"><input type="password" value={community} onChange={e=>setCommunity(e.target.value)}/></Field>}
        {["nvr_check","cctv_check"].includes(node.action||"")&&<>
          {node.action==="nvr_check"&&<Field label="录像机厂商"><select value={vendor} onChange={e=>setVendor(e.target.value)}><option value="hikvision">海康</option><option value="dahua">大华</option></select></Field>}
          <Field label="设备账号"><input value={user} onChange={e=>setUser(e.target.value)}/></Field>
          <Field label="设备密码"><input type="password" value={password} onChange={e=>setPassword(e.target.value)}/></Field>
        </>}
        {node.action==="scan"&&cardTarget(node).includes("/")&&<label className="check">
          <input type="checkbox" checked={scope===cardTarget(node)} onChange={e=>setScope(e.target.checked?cardTarget(node):"")}/>确认扫描这个内网网段
        </label>}
        <button disabled={job.busy} onClick={()=>void job.run(()=>runChecks(node))}>{job.busy?"正在自动检查…":"运行检查"}</button>
        {job.busy&&<button onClick={()=>{runID.current++;setNote("将在当前检查回执后停止。");}}>停止连续检查</button>}
        {rootActions.includes(node.action||"")&&onRoot&&<button disabled={job.busy} onClick={onRoot}>前往 Root 设置</button>}
        <button onClick={()=>onComputer(JSON.stringify(tree))}>转交电脑</button>
        <Field label="观测状态"><select value={status} disabled={job.busy} onChange={e=>setStatus(e.target.value)}>
          <option value="green">正常</option><option value="yellow">待核对</option><option value="red">异常</option>
        </select></Field>
        <Field label="现场证据"><textarea value={evidence} disabled={job.busy} onChange={e=>setEvidence(e.target.value)} placeholder="记录实测结果，或说明为什么暂未检测"/></Field>
        <button disabled={job.busy||!evidence.trim()} onClick={()=>void job.run(()=>followEvidence(status,evidence))}>按证据进入分支</button>
      </>}
      {node.instructions&&<p className="assist-text">{node.instructions}</p>}
      {node.choices?.map(c=><button key={c.label} onClick={()=>follow({next:c.next,status:"",evidence:c.label})}>{c.label}</button>)}
      {node.steps&&<ol>{node.steps.filter(s=>s!==aiHandoff).map((s,i)=><li key={i}>{s}</li>)}</ol>}
      <button disabled={!history.length&&!evidence} onClick={()=>onAI([tree.name,...history.map((h,i)=>byID(trail[i])+" · "+h.evidence),evidence].filter(Boolean).join("\n").slice(0,2400))}>带实测证据进入 AI 会诊</button>
    </>}

  </Card>;
}
type EditorType = keyof typeof nodeTypeLabels;
const editorTypes: EditorType[] = ["probe", "choice", "ending", aiHandoff];

function probeNode(id: string, title: string): Node {
  return {id, title, type: "probe", action: "health", routes: [{next: ""}]};
}

function replaceDestination(node: Node, index: number, next: string): Node {
  if (node.type === "choice") {
    return {...node, choices: node.choices?.map((entry,i)=>i===index ? {...entry,next} : entry)};
  }
  return {...node, routes: node.routes?.map((entry,i)=>i===index ? {...entry,next} : entry)};
}

function TreeEditor({initial,isNew,onSave,onCancel,measure}: {
  initial: Tree; isNew: boolean; onSave: (tree: Tree)=>Promise<void>; onCancel: ()=>void; measure: Measure;
}) {
  const [editing,setEditing] = useState(initial);
  const [selectedId,setSelectedId] = useState(initial.start || initial.nodes[0]?.id || "");
  const saving = useJob();
  const [confirmDiscard,setConfirmDiscard] = useState(false);
  const requestExit = useCallback(()=>{
    if (saving.busy) return;
    if (JSON.stringify(editing)===JSON.stringify(initial)) onCancel();
    else setConfirmDiscard(true);
  },[editing,initial,onCancel,saving.busy]);
  useLayoutEffect(()=>{
    function back(event: Event) {
      event.preventDefault();
      if (confirmDiscard) setConfirmDiscard(false);
      else requestExit();
    }
    window.addEventListener("netpulse-leave-playbook",back);
    return ()=>window.removeEventListener("netpulse-leave-playbook",back);
  },[confirmDiscard,requestExit]);
  const nodeIndex = editing.nodes.map(node=>node.id).indexOf(selectedId);
  const draft = editing.nodes[nodeIndex];
  const full = editing.nodes.length >= 48;

  function updateNodes(nodes: Node[]) {
    // Only a probe can be a start node. A draft may temporarily have none.
    const probes = nodes.filter(node=>node.type==="probe");
    const start = probes.some(node=>node.id===editing.start) ? editing.start : probes[0]?.id || "";
    setEditing({...editing,nodes,start});
  }

  function change(updated: Node) {
    updateNodes(editing.nodes.map(node=>node.id===updated.id ? updated : node));
  }

  function addNode(edgeIndex?: number) {
    if (full) return;
    let suffix = editing.nodes.length + 1;
    while (editing.nodes.some(node=>node.id==="node"+suffix)) suffix++;
    const added = probeNode("node"+suffix,"新节点");
    const nodes = edgeIndex===undefined ? editing.nodes : editing.nodes.map(node=>
      node.id===selectedId ? replaceDestination(node,edgeIndex,added.id) : node
    );
    updateNodes(nodes.concat(added));
    setSelectedId(added.id);
  }

  function deleteNode() {
    if (!draft || editing.nodes.length<=1) return;
    const nodes = editing.nodes.filter(node=>node.id!==draft.id).map(node=>{
      if (node.routes?.some(route=>route.next===draft.id)) {
        return {...node, routes: node.routes.map(route=>route.next===draft.id ? {...route,next:""} : route)};
      }
      if (node.choices?.some(option=>option.next===draft.id)) {
        return {...node, choices: node.choices.map(option=>option.next===draft.id ? {...option,next:""} : option)};
      }
      return node;
    });
    updateNodes(nodes);
    setSelectedId(nodes[Math.min(nodeIndex,nodes.length-1)].id);
  }

  function changeType(kind: EditorType) {
    if (!draft || kind === editorType(draft)) return;
    const common = {id:draft.id,title:draft.title};
    if (kind === "probe") change(probeNode(common.id,common.title));
    else if (kind === "choice") change({...common,type:"choice",choices:[{label:"是",next:""},{label:"否",next:""}]});
    else {
      const steps = draft.type==="ending" ? draft.steps : undefined;
      change({...common,type:"ending",ai_handoff:kind===aiHandoff,
        steps:steps?.length ? steps : [kind===aiHandoff ? "将已记录的证据带入 AI 会诊" : "核对现场"]});
    }
  }

  function destination(index: number, next: string) {
    return <div className="tree-destination">
      <Field label="跳到"><select value={next} onChange={e=>change(replaceDestination(draft,index,e.target.value))}>
        <option value="">请选择目标节点</option>
        {editing.nodes.map((node,i)=>node.id!==draft.id &&
          <option key={node.id} value={node.id}>{nodeOptionLabel(node,i)}</option>)}
      </select></Field>
      <button type="button" disabled={full} onClick={()=>addNode(index)}>+ 新建下游节点并连上</button>
    </div>;
  }

  return <section className="card tree-editor">
    <header className="tree-editor-header">
      <h2>编辑排障树</h2>
      <div className="tree-editor-actions">
        <button type="button" className="tree-save" disabled={saving.busy}
          onClick={()=>void saving.run(()=>onSave(editing))}>保存剧本</button>
        <button type="button" disabled={saving.busy} onClick={requestExit}>取消</button>
      </div>
    </header>
    {confirmDiscard && <Confirmation title="放弃未保存的修改？" cancelLabel="继续编辑" submitLabel="放弃修改"
      cancel={()=>setConfirmDiscard(false)} submit={onCancel}>
      <p>退出会丢失这次修改。要保存，请继续编辑，再点「保存剧本」。</p>
    </Confirmation>}
    <Notice>{saving.error}</Notice>
    <fieldset className="tree-editor-body" disabled={saving.busy}>
      <div className="tree-editor-panels">
        <details className="tree-editor-meta" open={isNew}>
          <summary>剧本名称与起点</summary>
          <Field label="剧本名称"><input value={editing.name} onChange={e=>setEditing({...editing,name:e.target.value})}/></Field>
          <Field label="起点"><select value={editing.start} onChange={e=>setEditing({...editing,start:e.target.value})}>
            {!editing.start && <option value="" disabled>请先设置一个自动检查节点</option>}
            {editing.nodes.map((node,i)=>node.type==="probe" &&
              <option key={node.id} value={node.id}>{nodeOptionLabel(node,i)}</option>)}
          </select></Field>
        </details>
        <TreeMap mode="edit" tree={editing} selectedId={selectedId} onSelect={setSelectedId}/>
        <div className="tree-edit-tools">
          <button type="button" disabled={full} onClick={()=>addNode()}>+ 添加节点</button>
          <button type="button" className="tree-delete" disabled={!draft || editing.nodes.length<=1}
            onClick={deleteNode}>删除当前节点</button>
        </div>
        {draft && <div className="tree-properties" key={draft.id}>
          <h3>当前卡片：第 {nodeIndex+1} 步</h3>
          <Field label="节点标题"><input value={draft.title} onChange={e=>change({...draft,title:e.target.value})}/></Field>
          <div className="tree-type-switch" role="group" aria-label="节点类型">
            {editorTypes.map(kind=><button key={kind} type="button" data-type={kind}
              aria-pressed={kind===editorType(draft)} onClick={()=>changeType(kind)}>{nodeTypeLabels[kind]}</button>)}
          </div>
          {draft.type==="probe" && <>
            <Field label="积木"><select value={draft.action} onChange={e=>change({...draft,action:e.target.value,params:undefined})}>
              {actions.map(action=><option key={action} value={action}>{say(action)}</option>)}
            </select></Field>
            {paramKeys(draft.action||"").map(key=><Field key={key} label={labels[key]}>
              <input type={numeric.includes(key)?"number":"text"} value={draft.params?.[key]??""} onChange={e=>{
                const value = e.target.value;
                change({...draft,params:{...draft.params,[key]:numeric.includes(key) ? (value==="" ? undefined : Number(value)) : value}});
              }}/>
            </Field>)}
            <Trial key={draft.id+"-"+draft.action} node={draft} measure={measure}/>
          </>}
          {draft.type==="choice" && <Field label="观察说明"><textarea value={draft.instructions||""}
            onChange={e=>change({...draft,instructions:e.target.value})}/></Field>}
          <div className="tree-logic">
            <h3>{draft.type==="ending" ? "处置建议" : "下一步去哪"}</h3>
            {draft.type==="probe" && <ProbeRules node={draft} change={change} destination={destination}/>}
            {draft.type==="choice" && <ChoiceOptions node={draft} change={change} destination={destination}/>}
            {draft.type==="ending" && <Advice node={draft} change={change}/>}
          </div>
        </div>}
      </div>
    </fieldset>
  </section>;
}

type LogicProps = {
  node: Node; change: (node: Node)=>void;
  destination: (index: number, next: string)=>JSX.Element;
};

function ProbeRules({node,change,destination}: LogicProps) {
  const routes = node.routes || [];
  function update(index: number, values: Partial<Route>) {
    change({...node,routes:routes.map((route,i)=>i===index ? {...route,...values} : route)});
  }
  function add() {
    const updated = routes.slice();
    updated.splice(Math.max(0,updated.length-1),0,{status:"red",next:""});
    change({...node,routes:updated});
  }
  return <>
    {routes.map((route,i)=>{
      const fallback = i===routes.length-1;
      return <div key={i} className="tree-rule">
        <div className="tree-rule-head">
          <strong>{fallback ? "以上都不符合时（兜底去向）" : "条件 "+(i+1)}</strong>
          {!fallback && <button type="button" onClick={()=>change({...node,routes:routes.filter((_,j)=>j!==i)})}>删除</button>}
        </div>
        {!fallback && <div className="tree-rule-fields">
          <Field label="如果状态为"><select value={route.status||""} onChange={e=>update(i,{status:e.target.value})}>
            <option value="">任意</option><option value="green">正常</option><option value="yellow">待核对</option><option value="red">异常</option>
          </select></Field>
          <Field label="结果包含"><input placeholder="关键词选填" value={readKeyword(route.match||"")}
            onChange={e=>update(i,{match:escapeKeyword(e.target.value)})}/></Field>
        </div>}
        {destination(i,route.next)}
      </div>;
    })}
    <button type="button" disabled={routes.length>=8} onClick={add}>添加匹配分支</button>
  </>;
}

function ChoiceOptions({node,change,destination}: LogicProps) {
  const options = node.choices || [];
  return <>
    {options.map((option,i)=><div className="tree-rule" key={i}>
      <div className="tree-rule-head">
        <strong>选项 {i+1}</strong>
        <button type="button" disabled={options.length<=2}
          onClick={()=>change({...node,choices:options.filter((_,j)=>j!==i)})}>删除</button>
      </div>
      <Field label="选项文字"><input value={option.label} onChange={e=>change({...node,choices:options.map((item,j)=>
        i===j ? {...item,label:e.target.value} : item)})}/></Field>
      {destination(i,option.next)}
    </div>)}
    <button type="button" disabled={options.length>=6}
      onClick={()=>change({...node,choices:options.concat({label:"待核对",next:""})})}>新增选项</button>
  </>;
}

function Advice({node,change}: Pick<LogicProps,"node"|"change">) {
  const steps = node.steps || [""];
  return <div className="tree-advice">
    {steps.map((value,i)=><div className="tree-advice-row" key={i}>
      <Field label={"建议 "+(i+1)}><input value={value}
        onChange={e=>change({...node,steps:steps.map((step,j)=>i===j ? e.target.value : step)})}/></Field>
      <button type="button" disabled={steps.length<=1} aria-label={"删除建议 "+(i+1)}
        onClick={()=>change({...node,steps:steps.filter((_,j)=>j!==i)})}>删除</button>
    </div>)}
    <button type="button" disabled={steps.length>=8}
      onClick={()=>change({...node,steps:steps.concat("")})}>添加建议</button>
  </div>;
}

const trialStatus: Record<string,string> = {green:"正常",yellow:"待核对",red:"异常"};

function Trial({node,measure}: {node: Node; measure: Measure}) {
  const [inputs,setInputs] = useState<TrialInputs>({community:"",user:"",password:"",vendor:"hikvision",scope:""});
  const [result,setResult] = useState("");
  const revision = useRef(0);
  const job = useJob();
  const action = node.action || "";
  const target = node.params?.target || "";

  useEffect(()=>{
    setResult("");
    return ()=>{ revision.current++; };
  },[node.params,inputs]);

  async function run() {
    const current = revision.current;
    try {
      const observed = await measure(node,true,inputs);
      if (current===revision.current) setResult((trialStatus[observed.status]||"待核对")+" · "+observed.evidence);
    } catch (err) {
      if (current===revision.current) setResult(message(err));
    }
  }

  return <div className="tree-trial">
    {snmpActions.includes(action) && <Field label="试跑用 SNMP 只读团体字"><input type="password"
      value={inputs.community} onChange={e=>setInputs({...inputs,community:e.target.value})}/></Field>}
    {(action==="cctv_check" || action==="nvr_check") && <>
      {action==="nvr_check" && <Field label="录像机厂商"><select value={inputs.vendor}
        onChange={e=>setInputs({...inputs,vendor:e.target.value})}><option value="hikvision">海康</option><option value="dahua">大华</option></select></Field>}
      <Field label="试跑用设备账号"><input value={inputs.user}
        onChange={e=>setInputs({...inputs,user:e.target.value})}/></Field>
      <Field label="试跑用设备密码"><input type="password" value={inputs.password}
        onChange={e=>setInputs({...inputs,password:e.target.value})}/></Field>
    </>}
    {action==="scan" && target.includes("/") && <label className="check">
      <input type="checkbox" checked={inputs.scope===target}
        onChange={e=>setInputs({...inputs,scope:e.target.checked ? target : ""})}/>确认试跑这个内网网段
    </label>}
    <button type="button" disabled={job.busy} onClick={()=>void job.run(run)}>
      {job.busy ? "正在试跑…" : "只试跑这一步"}
    </button>
    {result && <p className="tree-trial-result" role="status">{result}</p>}
  </div>;
}
