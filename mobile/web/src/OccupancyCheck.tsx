// SPDX-License-Identifier: GPL-3.0-only
import {useEffect,useRef,useState} from "react";
import {message,native,request} from "./api";
import {pinContext} from "./pinnedDevice";
import {Notice} from "./ui";
import type {Adapter} from "./types";

type Evidence = {ip:string;adapter:string;at:string;state:"observed"|"recorded"|"quiet"|"incomplete";current:string[];neighbor:string;history:string;reservation:string;detail:string};
const labels = {observed:"本轮观测到占用",recorded:"有缓存、历史或预留记录，当前在线状态待核对",quiet:"本轮未发现占用",incomplete:"检测未完成"};

export default function OccupancyCheck({target,adapter,site,masked=false}:{target:string;adapter?:Adapter;site?:string;masked?:boolean}) {
  // Old results and in-flight probes belong to exactly one address and link.
  return <Check key={JSON.stringify([pinContext(site||"",adapter),target,masked])} target={target} adapter={adapter} site={site} masked={masked}/>;
}
function Check({target,adapter,site,masked}:{target:string;adapter?:Adapter;site?:string;masked:boolean}) {
  const [e,setEvidence]=useState<Evidence>();
  const [error,setError]=useState(""),[busy,setBusy]=useState(false);
  const xhr=useRef<XMLHttpRequest>();
  const alive=useRef(true);
  useEffect(()=>{alive.current=true;return ()=>{alive.current=false;xhr.current?.abort()};},[]);
  async function run() {
    if(busy || !adapter || !site || !target.trim())return;
    setBusy(true);setError("");
    try {
      native().enableDiscovery?.();
      const result=await request<Evidence>("ipam/occupancy",{target:target.trim(), adapter:adapter.name,ip:adapter.ip,networkID:adapter.networkId||"",site},req=>xhr.current=req);
      if(alive.current)setEvidence(result);
    } catch(err) {
      if(alive.current)setError("检测未完成 · "+(masked?"请检查现场网卡":message(err)));
    } finally { if(alive.current)setBusy(false); }
  }
  return <div className="entry">
    <button type="button" disabled={busy||!adapter?.ip||!site||!target.trim()} onClick={()=>void run()}>{busy?"正在查占用…":"查占用"}</button>
    {error && <Notice>{error}</Notice>}
    {e && <div aria-live="polite"><b>{error?"上次结果 · ":""}{labels[e.state]}</b>
      <small> · {masked?"已打码":e.adapter+" · "+e.ip} · {new Date(e.at).toLocaleString()}</small>
      {!masked && <dl className="camera-fields">{[
        ["本轮应答",e.current.join(" / ") || (e.state==="incomplete"?"未获取":"未收到应答")],
        ["邻居缓存",e.neighbor],["同网络历史",e.history || "无记录"],["当前现场 IPAM",e.reservation || "无记录"]
      ].map(([k,v])=><div key={k}><dt>{k}</dt><dd>{v}</dd></div>)}</dl>}
      {e.detail && <small>{masked?"部分检测未完成":e.detail}</small>}
    </div>}
  </div>;
}
