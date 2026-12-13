import { networkTextInput } from "./networkInput";
import { useEffect,useState } from "react";
import { native,request } from "./api";
import {mergeLibrary} from "./playbookLibrary";
import type {Tree} from "./BranchTree";
import type { Adapter,Project } from "./types";
import { Card,Field,Notice,Tabs,useJob } from "./ui";
type Peer = {paired:boolean; origin?:string;probe?:boolean;actions?:string[]};
type ProbeReply = {observation:{evidence:string}; report:{state:string;frames:number}};
import Confirmation from "./Confirmation";

import MobileDrop from "./MobileDrop";
import FieldTools from "./FieldTools";
type Props={adapter?:Adapter;onSite:(site:Project)=>void;playbook?:string;openRecovery?:()=>void};
export default function LanLink({section,onSection,...props}:Props&{section:number;onSection:(section:number)=>void}){
 return <><Tabs labels={["局域网快传（传文字/文件）","现场包与图纸同步"]} value={section} onChange={onSection}/>
 {section===1 ? <Sync {...props}/> : <><MobileDrop ip={props.adapter?.ip} openRecovery={()=>props.openRecovery?.()}/>
   <div id="web-file-share" data-task-controls="share"><FieldTools mode="share" adapter={props.adapter} masked={false}/></div>
 </>}</>
}
function Sync({adapter,onSite,playbook}:Props) {
  const [origin,setOrigin]=useState(""),[pin,setPin]=useState(""),[kind,setKind]=useState("site");
  const [data,setData]=useState(""),[pending,setPending]=useState(""),[note,setNote]=useState("");
  const [receivedTree,setReceivedTree]=useState("");
  const job=useJob();
  const [peer,setPeer]=useState<Peer>({paired:false});
  const link={adapter:adapter?.name,source:adapter?.ip};
  useEffect(()=>{
    let live=true;setPeer({paired:false});
    if(adapter)void request<Peer>("link",{...link,direction:"status"}).then(v=>{if(live)setPeer(v)}).catch(()=>{});
    return ()=>{live=false};
  },[adapter?.name,adapter?.ip,adapter?.networkId]);
  useEffect(()=>{
    function readCode(e:Event){
      try{
        const result=JSON.parse(String((e as CustomEvent).detail)) as {error?:string;text?:string};
        if(result.error)throw Error(result.error);
        const url=new URL(result.text||"");
        if(url.protocol!=="http:" || url.username || url.password || url.search || url.pathname!=="/handset/" || !/^#\d{6}$/.test(url.hash))throw Error("请使用电脑「跨端直传」里「同步现场包与图纸」的配对二维码");
        setOrigin(url.origin);setPin(url.hash.slice(1));setNote("已识别配对地址，请点击连接电脑。");
      }catch(err){setNote(err instanceof Error?err.message:"未识别配对二维码")}
    }
    window.addEventListener("netpulse-qr-image",readCode);
    return ()=>window.removeEventListener("netpulse-qr-image",readCode);
  },[]);
  async function connect(){
    const v=await request<Peer>("link",{...link,direction:"pair",origin,pin});
    setPeer(v);setPin("");setNote(v.probe?"已配对，可以返回排障树执行 DHCP 或雷达。":"已配对，当前电脑开放文档交换。");
  }
  async function runProbe(action:string){
    const reply=await request<ProbeReply>("link",{...link,direction:"probe",action,seconds:5});
    setNote(reply.observation.evidence+(reply.report.state==="complete"?" · 观测已写入当前现场拓扑。":""));
  }
  useEffect(()=>{
    const fn=(ev:Event)=>{setData(String((ev as CustomEvent).detail));setNote("文件已读取，可发送。");};
    window.addEventListener("netpulse-link-pick",fn);
    if(playbook){setKind("playbook");setData(btoa(encodeURIComponent(playbook).replace(/%([0-9a-f]{2})/gi,(_,h)=>String.fromCharCode(parseInt(h,16)))));}
    return ()=>window.removeEventListener("netpulse-link-pick",fn);
  },[playbook]);
  async function exchange(direction: "push"|"pull"){
    if(!adapter) throw Error("请先选择现场网卡");
    const reply=await request<{data?:string}>("link",{origin:peer.paired?"":origin,pin:peer.paired?"":pin,kind,direction,adapter:adapter.name,source:adapter.ip,data:direction==="push"?data:""});
    if(direction==="push"){setNote("电脑端已经收到文档。");return;}
    if(!reply.data)throw Error("电脑返回了空文档");
    if(kind==="site"){setPending(reply.data);return;}
    if(kind==="playbook"){
      setReceivedTree(reply.data);
      const parsed=await request<{trees:Tree[]|null;issues:string[]|null}>("trees/import-files",[{name:"电脑剧本.json",data:reply.data}]);
      if(!parsed.trees?.length || parsed.issues?.length)throw Error(parsed.issues?.join("\n")||"电脑端传回的剧本无法校验");
      const saved=await mergeLibrary(parsed.trees,await request<Tree[]>("trees"));
      if(saved.issues.length)throw Error(saved.issues.join("\n"));
      setNote(saved.names.length?"已加入本机剧本库："+saved.names.join("、"):"本机剧本库已有相同内容。");return;
    }
    native().saveFieldDocument?.(kind,reply.data,false);
    setNote("已收到并校验文档，请选择保存位置。");
  }
  return <Card title="同步现场包与图纸">
    {peer.paired ? <>
      <p>已连接 {peer.origin}</p>
      <div className="buttons">{peer.probe && (peer.actions||[]).filter(a=>a==="radar"||a==="dhcp_rogue").map(a=><button key={a} disabled={job.busy} onClick={()=>void job.run(()=>runProbe(a))}>{a==="radar"?"委托二层雷达":"委托双 DHCP 检查"}</button>)}
      <button disabled={job.busy} onClick={()=>void job.run(async()=>{await request("link",{direction:"disconnect"});setPeer({paired:false});setNote("已断开电脑。")})}>断开电脑</button></div>
    </> : <>
      <p>在电脑「跨端直传」的「同步现场包与图纸」中开启配对，识别配对码图片或输入地址和六位码。</p>
      <button disabled={job.busy} onClick={()=>{const bridge=native();if(bridge.scanPairQr)bridge.scanPairQr();else setNote("当前应用未提供相机入口，请从图片识别。")}}>拍摄配对二维码</button>
      <button disabled={job.busy} onClick={()=>{const bridge=native();if(bridge.pickQrImage)bridge.pickQrImage();else setNote("此系统没有提供选图入口。")}}>从图片识别配对二维码</button>
      <Field label="电脑 HTTP 地址"><input {...networkTextInput} value={origin} onChange={e=>setOrigin(e.target.value)} placeholder="http://192.168.1.10:8080"/></Field>
      <Field label="配对码"><input type="password" inputMode="numeric" maxLength={6} value={pin} onChange={e=>setPin(e.target.value)}/></Field>
      <button disabled={job.busy||!adapter||!origin||pin.length!==6} onClick={()=>void job.run(connect)}>连接电脑</button>
    </>}
    <Field label="文档"><select value={kind} onChange={e=>{setKind(e.target.value);setData("");setReceivedTree("");}}>
      <option value="site">当前现场</option><option value="playbook">排障树</option><option value="dxf">DXF 图纸</option>
    </select></Field>
    {kind!=="site"&&<button onClick={()=>native().pickLinkDocument?.()}>选择本机文件</button>}
    <div className="buttons">
      <button disabled={job.busy||(!peer.paired&&(!origin||pin.length!==6))||(kind!=="site"&&!data)} onClick={()=>void job.run(()=>exchange("push"))}>推送到电脑</button>
      <button disabled={job.busy||(!peer.paired&&(!origin||pin.length!==6))} onClick={()=>void job.run(()=>exchange("pull"))}>从电脑取回</button>
    </div>
    {kind==="playbook" && receivedTree && <button onClick={()=>native().saveFieldDocument?.("playbook",receivedTree,false)}>将收到的剧本另存为 JSON</button>}
    {pending&&<Confirmation title="用收到的现场包替换当前现场？" cancel={()=>setPending("")} submit={()=>{
      const transfer=pending;setPending("");
      void job.run(async()=>{onSite(await request<Project>("link",{direction:"restore",data:transfer}));setNote("已恢复收到的现场。");});
    }}><p>收到的资料将替换当前工作区。手机只保留一个旧现场，可在「交接与整改」中切回。</p></Confirmation>}
    <Notice>{job.error||note}</Notice>
  </Card>;
}
