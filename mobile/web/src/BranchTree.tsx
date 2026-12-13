import { AskAIButton } from "./aiHandoff";
import { normalizeNetworkInput, networkTextInput } from "./networkInput";
import { apipaTreeName, dhcpObservation } from "./apipaModel";
import {actionNames,escapeKeyword,labels,needsTarget,numeric,paramKeys,readKeyword,rootActions,snmpActions} from "./playbookCards";
import type {Params} from "./playbookCards";
import "./playbook-cards.css";
import {currentOriginTrees, loadLibrary, mergeLibrary, migratePlaybooks, playbookKey as cacheKey} from "./playbookLibrary";
import {makeResume,readResume,parseResumeJSON,safeEvidence} from "./playbookResume";
import type {ResumeStep,ResumeCard,ResumeDevice} from "./playbookResume";
import type { Adapter, Device, Wifi } from "./types";
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import Confirmation from "./Confirmation";
import { TreeMap } from "./TreeMap";
import { message, native, request } from "./api";
import { Field, Notice, useJob } from "./ui";

type Route = { status?: string; match?: string; next: string };
type Choice = { label: string; next: string };
export type Node = { id: string; type: "probe" | "choice" | "ending"; title: string; action?: string; routes?: Route[]; choices?: Choice[]; steps?: string[];params?:Params;instructions?:string;ai_handoff?:boolean };
export type Tree = { schema: "netpulse.playbook/1" | "netpulse.playbook/2"; name: string; start: string; nodes: Node[] };
type Step = ResumeStep;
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
type RunState = { name?: string; pendingAt?:string; observation?:string; device?:ResumeDevice|null; selected: number; history: Step[]; evidence: string; status: string; target: string };
function readRun(siteId: string): RunState {
  try {
    const raw=sessionStorage.getItem(cacheKey+"."+siteId);
    if(raw)return JSON.parse(raw) as RunState;
  } catch { /* The workbench can still run without browser storage. */ }
  return {selected:0,history:[],evidence:"",status:"yellow",target:""};
}
export default function BranchTree({selectedDevice,initialTreeName,apipaStale=false,maskInterface=false, onComputer, onRoot, adapter, siteId, onEditingChange}: {selectedDevice?:Device; initialTreeName?:string; apipaStale?:boolean; maskInterface?:boolean; onEditingChange?: (active:boolean)=>void; siteId: string; onRoot?:()=>void; adapter?: Adapter; onAI?: (text: string) => void; onComputer: (json:string) => void}) {
  const [builtins,setBuiltins] = useState<Tree[]>([]);
  const [custom,setCustom] = useState<Tree[]>([]);
  const [initial] = useState(()=>readRun(siteId));
  const [selected,choose] = useState(initial.selected);
  const library = [...builtins,...custom];
  const [treeReady,setTreeReady] = useState(false);
  const [loadingLibrary,setLoadingLibrary] = useState(true);
  const [libraryError,setLibraryError] = useState("");
  const retryLibrary = useRef<() => void>(()=>{});
  const tree = treeReady ? library[selected] : undefined;
  const on169 = tree?.name === apipaTreeName;
  const entryChosen = useRef(false);
  const [history,setHistory] = useState<Step[]>(initial.history);
  const [evidence,setEvidence] = useState(initial.evidence);
  const [status,setStatus] = useState(initial.status);
  const [target,setTarget] = useState(initial.target);
  const [pendingAt,setPendingAt] = useState(initial.pendingAt||"");
  const [observation,setObservation] = useState(initial.observation||"");
  const [recordedDevice,setRecordedDevice] = useState<ResumeDevice|null>(initial.device||null);
  const [incoming,setIncoming] = useState<ResumeCard|null>(null);
  function snapshot():ResumeDevice|null {
    if(selectedDevice) return {ip:selectedDevice.ip,mac:selectedDevice.mac||"",serial:selectedDevice.serial||"",
      model:selectedDevice.name||"",adapter:adapter?.name||""};
    const ip=target.trim();
    return /^\d{1,3}(\.\d{1,3}){3}$/.test(ip) && ip.split(".").every(o=>+o<=255)
      ? {ip,mac:"",serial:"",model:"",adapter:adapter?.name||""} : null;
  }
  const [libraryNote,setLibraryNote] = useState("");
  const [port,setPort] = useState("443");
  const [community,setCommunity] = useState("");
  const [user,setUser]=useState(""),[password,setPassword]=useState(""),[vendor,setVendor]=useState("hikvision");
  const [scope,setScope]=useState("");
  const runID=useRef(0);
  useEffect(()=>()=>{runID.current++;},[]);
  const [editing,setEditing] = useState<{tree: Tree; isNew: boolean; original?:Tree} | null>(null);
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
  useEffect(()=>{
    if(!initialTreeName || !builtins.length || entryChosen.current)return;
    entryChosen.current=true;
    const index=builtins.map(t=>t.name).indexOf(initialTreeName);
    if(index>=0){select(index);setTarget("");}
    else setNote("此版本未安装指定的排障树，请重新选择。");
  },[initialTreeName,builtins]);
  useEffect(()=>{if(apipaStale)runID.current++;},[apipaStale]);
  function beginEditing(tree: Tree,isNew: boolean) {
    runScroll.current = window.pageYOffset || 0;
    setEditing({tree,isNew,original:isNew?undefined:custom.filter(t=>t.name===tree.name)[0]});
  }
  const [raw,setRaw] = useState("");
  const [note,setNote] = useState("");
  const job = useJob();
  useEffect(()=>{
    if (!tree) return;
    try { sessionStorage.setItem(cacheKey+"."+siteId,JSON.stringify({selected,name:tree.name,history,evidence:safeEvidence(evidence,[password,community]),status,target,pendingAt,observation:safeEvidence(observation,[password,community]),device:recordedDevice})); } catch { /* Keep the current run in memory. */ }
  },[siteId,tree,selected,history,evidence,status,target,pendingAt,observation,recordedDevice]);
  useEffect(()=>{
    let live=true, first=true, queue=Promise.resolve();
    let timer=0, retryDelay=2000;
    let pendingRead: XMLHttpRequest | undefined;
    async function refresh(){
      if(!live)return;
      window.clearTimeout(timer);
      setLoadingLibrary(true);
      const list=await request<Tree[]>("trees",undefined,xhr=>{pendingRead=xhr;});
      pendingRead=undefined;
      if(!live)return;
      let previous:Tree[]=[];
      try{previous=currentOriginTrees();}catch{/* Migration reports the damaged source. */}
      let saved:Tree[]=[];
      try{
        const result=await migratePlaybooks();
        saved=result.trees;
        if(live)setLibraryNote(result.issues.join("\n"));
      }catch(error){
        if(live)setLibraryNote(message(error));
        try{saved=await loadLibrary();}catch{/* Built-in guides are still available. */}
      }
      if(!live)return;
      if(first && !initialTreeName){
        // In 1.2.5 three built-ins preceded the user's own trees.
        const name=initial.name || (initial.selected>=3 ? previous[initial.selected-3]?.name : "");
        const idx=name ? list.concat(saved).map(t=>t.name).indexOf(name) : initial.selected;
        if(idx<0||idx>=list.length+saved.length || (!name&&initial.selected>=3))select(0);else choose(idx);
      }
      first=false;retryDelay=2000;setLibraryError("");
      setCustom(saved);setBuiltins(list);setTreeReady(true);
    }
    const refreshLater=()=>{
      window.clearTimeout(timer);
      queue=queue.then(refresh).catch(error=>{
        if(!live)return;
        setLibraryError(message(error));
        if(first){
          timer=window.setTimeout(refreshLater,retryDelay);
          retryDelay=Math.min(30000,retryDelay*2);
        }
      }).finally(()=>{pendingRead=undefined;if(live)setLoadingLibrary(false);});
    };
    retryLibrary.current=refreshLater;
    window.addEventListener("netpulse-legacy-playbooks",refreshLater);
    refreshLater();
    return ()=>{
      live=false;
      window.clearTimeout(timer);
      pendingRead?.abort();
      window.removeEventListener("netpulse-legacy-playbooks",refreshLater);
    };
  },[]);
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
      const saved=await mergeLibrary(result.trees||[],builtins);
      if(!active)return;
      setCustom(saved.trees);
      if(saved.names.length)select(builtins.length+saved.trees.map(t=>t.name).indexOf(saved.names[0]));
      const issues=(result.issues||[]).concat(saved.issues);
      if(saved.duplicates)issues.push("已有同名剧本且内容一致，已跳过 "+saved.duplicates+" 个");
      setNote(["已导入 "+saved.names.length+" 个剧本。",...issues].join("\n"));
    });
    window.addEventListener("netpulse-playbook-files",receive);
    return ()=>{active=false;window.removeEventListener("netpulse-playbook-files",receive);};
  },[builtins,siteId]);
  function select(index: number) {
    runID.current++;choose(index); setHistory([]); setEvidence(""); setStatus("yellow");
    setPendingAt(""); setRecordedDevice(null); setObservation(""); setIncoming(null);
  }
  async function save(candidate: unknown, original?:Tree) {
    const validated = await request<Tree>("trees/validate",candidate);
    const saved=await mergeLibrary([validated],builtins,original?.name===validated.name ? original : undefined);
    if(saved.issues.length)throw Error(saved.issues.join("\n"));
    const name=saved.names[0]||saved.matches[0]||validated.name;
    const idx=builtins.concat(saved.trees).map(t=>t.name).indexOf(name);
    if(idx<0)throw Error("未能从剧本库回读此剧本，请重新打开核对");
    setCustom(saved.trees);select(idx);setEditing(null);setRaw("");
    setNote(saved.duplicates?"剧本库已有相同内容。":(name===validated.name?"排障树已保存。":"同名剧本已保留，新内容已保存为「"+name+"」。"));
  }
  const trail = tree ? [tree.start,...history.map(h=>h.next)] : [];
  const node = tree?.nodes.filter(n=>n.id===trail[trail.length-1])[0];
  const byID = (id: string) => tree?.nodes.find(n=>n.id===id)?.title || "节点不可用";
  function follow(step: Step, at=new Date().toISOString()) {
    if (!recordedDevice) setRecordedDevice(snapshot());
    setPendingAt("");setObservation("");
    setHistory(previous => previous.concat({...step,at,evidence:safeEvidence(step.evidence,[password,community])})); setEvidence(""); setStatus("yellow"); setCommunity(""); setPassword(""); setScope("");
  }
  async function followEvidence(observedStatus: string, observedEvidence: string) {
    follow(await request<Step>("trees/follow", {tree, node:node!.id, status:observedStatus, evidence:observedEvidence}), pendingAt || new Date().toISOString());
  }
  async function exportResume() {
    if (!tree||!node) return;
    const digest=await request<string>("trees/digest",tree);
    const card=makeResume(tree,digest,history,recordedDevice||snapshot(),{status,evidence,at:pendingAt},
      observation||node.instructions||node.title,[password,community]);
    const bridge=native();
    if (!bridge.exportResume) throw Error("当前安装包缺少续查卡文件接口");
    bridge.exportResume(JSON.stringify(card));
  }
  function applyResume(card:ResumeCard) {
    const idx=library.map(t=>t.name).indexOf(card.name);
    if(idx<0){setIncoming(null);setNote("此剧本已不可用，请重新导入对应版本。");return;}
    runID.current++;
    choose(idx);setHistory(card.path);setEvidence(card.pending.evidence);setStatus(card.pending.status);
    setPendingAt(card.pending.at);setObservation(card.observation);setRecordedDevice(card.device);
    setTarget("");setPassword("");setUser("");setCommunity("");setScope("");setPort("443");
    setIncoming(null);setNote("已恢复续查记录，请核对当前网卡与设备后继续。");
  }
  const picker = useRef(false);
  useEffect(()=>{
    let live=true;
    const receive=(event:Event)=>{
      if(!picker.current) return;
      picker.current=false;
      void job.run(async()=>{
        const data=parseResumeJSON(String((event as CustomEvent).detail));
        const name=(data as {name?:unknown}|null)?.name;
        const source=library.find(t=>t.name===name);
        if(!source) throw Error("本机没有续查卡对应的剧本，请先导入同名同版本剧本。");
        const digest=await request<string>("trees/digest",source);
        if(live)setIncoming(readResume(data,source,digest));
      });
    };
    window.addEventListener("netpulse-resume-file",receive);
    return ()=>{live=false;window.removeEventListener("netpulse-resume-file",receive);};
  },[siteId,builtins,custom]);
  function cardTarget(n:Node){return n.params?.target||target.trim();}
  async function measure(n: Node, first: boolean, trial?: TrialInputs): Promise<Observation> {
    const action = n.action || "";
    const destination = trial ? n.params?.target || "" : cardTarget(n);
    const inputs = trial || { community, user, password, vendor, scope };
    const blocked = (evidence:string)=>({status:"yellow",evidence,blocked:true});
    if(on169 && !trial && (apipaStale || !adapter))return blocked("所选网卡已变化，请返回现场诊断重新选择接口。");
    if(on169 && !trial && n.id==="local" && action==="health"){
      const links=await request<{interfaces:Adapter[]}>("interfaces");
      const live=links.interfaces.find(a=>a.name===adapter?.name && a.ip===adapter.ip && a.networkId===adapter.networkId);
      if(!live)return blocked("未获取入口网卡，请重新选择当前接口。");
      const networkFacts=maskInterface ? "接口及地址已打码" : live.name+" · "+live.ip+"/"+live.prefix+" · 网关 "+(live.gateway||"未获取");
      return {status:"yellow", evidence:"已回读当前接口 · "+networkFacts+"。链路灯与 DHCP Offer 需单独核对。"};
    }
    if(needsTarget(action)&&!destination&&!n.params?.url)return blocked("请填写这个检查的目标后继续。");
    if(snmpActions.includes(action)&&(!first||!inputs.community))return blocked("请输入当前设备的 SNMP 只读团体名后继续。");
    if(action==="nvr_check"&&(!first||!inputs.user||!inputs.password))return blocked("请输入录像机的只读账号后继续。");
    if(action==="scan"&&destination.includes("/")&&(!first||inputs.scope!==destination))
      return blocked("请在本卡确认扫描网段后继续。");
    if(rootActions.includes(action)){
      try {
      const root=await request<{enabled:boolean}>("root/status");
      if(!root.enabled && adapter && (action==="radar" || action==="dhcp_rogue")){
        const link = {adapter:adapter.name,source:adapter.ip};
        const peer=await request<{paired:boolean;probe?:boolean;actions?:string[]}>("link",{...link,direction:"status"});
        if(!peer.paired || !peer.probe || !peer.actions?.includes(action)) {
          const evidence="未测 · 请到「跨端直传」配对已开放只读探针的电脑，或人工核对。";
          return on169 ? {status:"yellow",evidence} : blocked(evidence);
        }
        const result=await request<{observation:{status:string;evidence:string}}>("link",{
          ...link,direction:"probe",action,seconds:Math.max(1,Math.min(n.params?.timeoutSec||5,10))
        });
        return {status:result.observation.status,evidence:result.observation.evidence};
      }
      if(!root.enabled||!adapter)return blocked("请启用 Root 并选择现场网卡，或转交电脑、人工核对。");
      const result=await request<{state?:string;detail?:string;alerts?:string[];offers?:{server:string}[];frames?:number}|{ttl:number;address:string;received:number}[]>("root/run",
        {action:action==="dhcp_rogue"?"dhcp":action,adapter:adapter.name,source:adapter.ip,target:destination,seconds:Math.min(n.params?.timeoutSec||5,25),sweeps:1,maxHops:16});
      if(Array.isArray(result)){
        const hits=result.filter(h=>h.received>0);
        return {status:hits.some(h=>h.address===destination)?"green":"yellow",evidence:result.map(h=>h.ttl+" "+(h.address||"*")).join(" → ")};
      }
      if(action==="dhcp_rogue" && on169)return dhcpObservation(result);
      const offers=result.offers||[],alerts=result.alerts||[];
      const measured=action==="radar"?result.frames:offers.length;
      const summary=action==="radar"?"观察帧："+(measured||0):(offers.length>1?"多 DHCP · ":"")+"发现 DHCP Offer："+offers.length;
      return {status:alerts.length||offers.length>1?"red":measured?"green":"yellow",evidence:[summary,...offers.map(o=>o.server),...alerts,result.detail].filter(Boolean).join(" / ")};
      } catch(e) {
        if(on169 && action==="dhcp_rogue")return {status:"yellow",evidence:"本轮 DHCP 未完成 · "+message(e)};
        throw e;
      }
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
      if(/权限|授权|认证|请输入|请填写|请选择|密钥|团体[字名]|账号|锁定/.test(evidence))return blocked(evidence);
      return {status:"yellow",evidence};
    }
  }
  async function runChecks(start:Node) {
    if(!tree)return;
    const run=++runID.current;
    let current:Node|undefined=start, first=true;
    setNote("");
    for(let i=0;current?.type==="probe"&&i<tree.nodes.length;i++) {
      setNote("正在检查 · "+current.title);
      const observed=await measure(current,first);
      if(run!==runID.current)return;
      const measuredAt=new Date().toISOString();
      setPendingAt(measuredAt);setStatus(observed.status);setEvidence(safeEvidence(observed.evidence,[password,community]));
      if(observed.blocked){setNote(observed.evidence);return;}
      const step:Step=await request<Step>("trees/follow",{tree,node:current.id,status:observed.status,evidence:observed.evidence});
      if(run!==runID.current)return;
      follow(step,measuredAt);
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
      onSave={candidate=>save(candidate,editing.original)} measure={measure}/>;
  }
  return <section className="card tree-run">
    <div className="tree-run-heading">
      <h2>{tree?.name || "分支排障树"}</h2>
      <details className="tree-manage"><summary>管理剧本{libraryNote && " · 有提示"}</summary>
    {libraryNote && <Notice><span style={{whiteSpace:"pre-line"}}>{libraryNote}</span></Notice>}
    <Field label="剧本"><select value={selected} disabled={job.busy} onChange={e=>select(Number(e.target.value))}>
      {[...builtins,...custom].map((t,i)=><option key={i} value={i}>{t.name}</option>)}
    </select></Field>
    <div className="buttons playbook-library-actions">
      <button disabled={job.busy} onClick={()=>beginEditing(firstTree,true)}>新建</button>
      <button disabled={!tree||job.busy} onClick={()=>tree && beginEditing(
        {...editTree(tree),name:selected<builtins.length?tree.name.slice(0,30)+"（副本）":tree.name},false)}>编辑</button>
      <button disabled={!tree} onClick={()=>native().exportPlaybook?.(JSON.stringify(tree,null,2))}>导出剧本</button>
      <button disabled={!tree} onClick={()=>native().sharePlaybook?.(JSON.stringify(tree,null,2))}>分享剧本</button>
      <button disabled={job.busy||!builtins.length} onClick={()=>native().importPlaybook?.()}>导入剧本</button>
    </div>
    <p className="playbook-file-hint">可多选 JSON 或 ZIP。找不到下载的文件时，打开文件选择器的侧栏，选「内部存储 → Download」。</p>
    <details><summary>手工粘贴剧本 JSON</summary><textarea aria-label="剧本 JSON" value={raw} onChange={e=>setRaw(e.target.value)}/>
      <button disabled={job.busy||!raw.trim()} onClick={()=>void job.run(()=>save(JSON.parse(raw.replace(/^\uFEFF/,""))))}>校验并保存</button>
    </details>
      </details>
    </div>
    {loadingLibrary && !treeReady && <p role="status">正在从本机核心读取排障剧本…</p>}
    {libraryError && <Notice>
      <span>未能读取本机排障剧本。{libraryError}</span>
      <button disabled={loadingLibrary} onClick={()=>retryLibrary.current()}>重新读取剧本</button>
    </Notice>}
    {on169 && <p>{apipaStale ? "入口网卡已变化，请返回重新选择。" :
      "排查接口 · "+(adapter?(maskInterface?"已打码":adapter.name+" · "+adapter.ip):"未获取")}</p>}
    <Notice>{(job.error||note) && <span style={{whiteSpace:"pre-line"}}>{job.error||note}</span>}</Notice>
    {node&&<>
      <h3>第 {history.length+1} 步 · {node.title}</h3>
      {node.type==="probe"&&<>
        <p>{say(node.action||"")}</p>
        {(needsTarget(node.action||"") && !(on169 && node.id==="local")||node.action==="dns_race")&&<Field label="检查目标">
          <input {...networkTextInput} disabled={job.busy||!!node.params?.target} value={cardTarget(node)} onChange={e=>{setTarget(normalizeNetworkInput(e.target.value));setScope("");}}
            placeholder={node.action==="dns_race"?"www.baidu.com":"网址或设备地址"}/>
        </Field>}
        {node.action==="port_check"&&!node.params?.port&&<Field label="TCP 端口"><input {...networkTextInput} value={port} onChange={e=>setPort(normalizeNetworkInput(e.target.value))}/></Field>}
        {snmpActions.includes(node.action||"")&&<Field label="只读团体名（问网管要的 SNMP 只读密码，默认一般填 public）"><input {...networkTextInput} type="password" value={community} onChange={e=>setCommunity(e.target.value)}/></Field>}
        {["nvr_check","cctv_check"].includes(node.action||"")&&<>
          {node.action==="nvr_check"&&<Field label="录像机厂商"><select value={vendor} onChange={e=>setVendor(e.target.value)}><option value="hikvision">海康</option><option value="dahua">大华</option></select></Field>}
          <Field label="设备账号"><input {...networkTextInput} value={user} onChange={e=>setUser(e.target.value)}/></Field>
          <Field label="设备密码"><input type="password" value={password} onChange={e=>setPassword(e.target.value)}/></Field>
        </>}
        {node.action==="scan"&&cardTarget(node).includes("/")&&<label className="check">
          <input type="checkbox" checked={scope===cardTarget(node)} onChange={e=>setScope(e.target.checked?cardTarget(node):"")}/>确认扫描这个内网网段
        </label>}
        <button disabled={job.busy} onClick={()=>void job.run(()=>runChecks(node))}>{job.busy?"正在自动检查…":"开始查这一步"}</button>
        {job.busy&&<button onClick={()=>{runID.current++;setNote("将在当前检查回执后停止。");}}>停止连续检查</button>}
        {rootActions.includes(node.action||"")&&onRoot&&<button disabled={job.busy} onClick={onRoot}>前往 Root 设置</button>}
        <button onClick={()=>onComputer(JSON.stringify(tree))}>转交电脑</button>
        <Field label="观测状态"><select value={status} disabled={job.busy} onChange={e=>setStatus(e.target.value)}>
          <option value="green">正常</option><option value="yellow">待核对</option><option value="red">异常</option>
        </select></Field>
        <Field label="现场证据"><textarea value={evidence} disabled={job.busy} onChange={e=>{setEvidence(e.target.value);setPendingAt(e.target.value ? new Date().toISOString() : "");}} placeholder="记录实测结果，或说明为什么暂未检测"/></Field>
        <button disabled={job.busy||!evidence.trim()} onClick={()=>void job.run(()=>followEvidence(status,evidence))}>按证据进入分支</button>
      </>}
      {node.instructions&&<p className="assist-text">{node.instructions}</p>}
      {node.choices?.map(c=><button key={c.label} onClick={()=>follow({next:c.next,status:"",evidence:c.label})}>{c.label}</button>)}
      {node.steps&&<ol>{node.steps.filter(s=>s!==aiHandoff).map((s,i)=><li key={i}>{s}</li>)}</ol>}
      <AskAIButton moduleName="分支排障树" summaryText={history.map((h,i)=>byID(trail[i])+" · "+safeEvidence(h.evidence,[password,community])).concat(safeEvidence(evidence,[password,community])).filter(Boolean).join("\n")}
        privateValues={[target,recordedDevice?.serial||"",selectedDevice?.name||""]}/>
      <details className="run-resume">
        <summary>排障续查卡</summary>
        {recordedDevice && <p>记录中的设备 · {maskInterface?"已打码":[recordedDevice.ip,recordedDevice.mac,recordedDevice.serial,recordedDevice.model,recordedDevice.adapter].filter(Boolean).join(" · ")}</p>}
        {history.length>0 && <ol>{history.map((h,i)=><li key={i}>{byID(trail[i])} · {h.at ? new Date(h.at).toLocaleString() : "时间未获取"} · {h.evidence}</li>)}</ol>}
        <Field label="下一步观察项"><textarea maxLength={1000} value={observation} placeholder={node.instructions||node.title} onChange={e=>setObservation(e.target.value)}/></Field>
        <div className="buttons">
          <button disabled={job.busy} onClick={()=>void job.run(exportResume)}>导出续查卡 JSON</button>
          <button disabled={job.busy} onClick={()=>{
            const bridge=native();
            if(!bridge.importResume){setNote("当前安装包缺少续查卡文件接口");return;}
            picker.current=true;bridge.importResume();
          }}>导入续查卡</button>
        </div>
      </details>
      {incoming && <Confirmation title="恢复续查记录" cancel={()=>setIncoming(null)} submit={()=>applyResume(incoming)} submitLabel="恢复记录">
        <p>{incoming.name} · 已走 {incoming.path.length} 步。恢复后停在「{library.find(t=>t.name===incoming.name)?.nodes.find(n=>n.id===incoming.current)?.title}」，由你决定何时继续检查。</p>
      </Confirmation>}
      <h3>已走路径</h3>
      <div className="buttons">{trail.map((id,i)=><button key={i} disabled={i===history.length||job.busy} onClick={()=>{
        setHistory(history.slice(0,i));setEvidence("");setStatus("yellow");setPendingAt("");setObservation("");
      }}>{i+1} · {byID(id)}</button>)}</div>
      <details><summary>完整路径图</summary><TreeMap mode="run" tree={tree} current={node.id} visited={trail.slice(0,-1)} busy={job.busy}
        onRewind={id=>{setHistory(history.slice(0,trail.indexOf(id)));setEvidence("");setStatus("yellow");setPendingAt("");setObservation("");}}/></details>
      {history.length>0&&<p>上一节点 · {history[history.length-1].evidence}</p>}
    </>}

  </section>;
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
              <input {...networkTextInput} type={numeric.includes(key)&&key!=="port"?"number":"text"} inputMode={key==="port"?"numeric":undefined} value={draft.params?.[key]??""} onChange={e=>{
                const value = key==="port" || key==="target" ? normalizeNetworkInput(e.target.value) : e.target.value;
                if (key==="port" && !/^\d*$/.test(value)) return;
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
    {snmpActions.includes(action) && <Field label="试跑用只读团体名（问网管要的 SNMP 只读密码，默认一般填 public）"><input type="password"
      value={inputs.community} onChange={e=>setInputs({...inputs,community:e.target.value})}/></Field>}
    {(action==="cctv_check" || action==="nvr_check") && <>
      {action==="nvr_check" && <Field label="录像机厂商"><select value={inputs.vendor}
        onChange={e=>setInputs({...inputs,vendor:e.target.value})}><option value="hikvision">海康</option><option value="dahua">大华</option></select></Field>}
      <Field label="试跑用设备账号"><input {...networkTextInput} value={inputs.user}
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
