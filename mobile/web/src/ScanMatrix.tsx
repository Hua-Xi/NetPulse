import { normalizedMAC } from "./deviceIdentity";
import { useState } from "react";

type Device = { IP: string; MAC: string; Name: string; State: string };
export type Snapshot = { Scope: string; Devices: Device[] | null };
type Difference = { kind: string; before: string; after: string; ip?: string };
const labels = { online:"在线", added:"新增", offline:"离线", changed:"待核对或变更", unknown:"未观察" };
function prefix(ip: string) {
  return /^\d{1,3}\.\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(ip) ? ip.split(".").slice(0,3).join(".") : "";
}
function byAddress(rows: Device[] | null) {
  const devices = new Map<string,Device[]>();
  for (const d of rows || []) {
    const group=devices.get(d.IP) || [];
    group.push(d);
    devices.set(d.IP,group);
  }
  return devices;
}
export default function ScanMatrix({before,after,changes,masked}: {before:Snapshot;after:Snapshot;changes:Difference[];masked:boolean}) {
  const old = byAddress(before.Devices);
  const current = byAddress(after.Devices);
  const segments = Array.from(new Set([before.Scope.split("/")[0],after.Scope.split("/")[0],...old.keys(),...current.keys()].map(prefix).filter(Boolean))).sort();
  const [selected,setSelected] = useState("");
  const [picked,setPicked] = useState(0);
  const segment = segments.indexOf(selected)>=0?selected:segments[0];
  if(!segment) return <p>当前对比没有可显示的 IPv4 网段。</p>;
  const indexed = new Map<string,Difference>();
  for(const d of changes) {
    const ips = [d.ip,d.before.split(" ")[0],d.after.split(" ")[0]];
    for(const ip of ips) if(ip&&prefix(ip)) indexed.set(ip,d);
  }
  function state(ip:string): keyof typeof labels {
    const change=indexed.get(ip)?.kind;
    const rows=current.get(ip) || [];
    if (new Set(rows.map(d=>normalizedMAC(d.MAC)).filter(Boolean)).size>1) return "changed";
    const observed=rows[0]?.State.toLowerCase()||"";
    if(change==="新增") return "added";
    if(change==="离线" || ["offline","down","离线"].indexOf(observed)>=0) return "offline";
    if(change && change!=="恢复在线" || observed==="flapping") return "changed";
    if(["online","up","在线"].indexOf(observed)>=0) return "online";
    return "unknown";
  }
  const ip=segment+"."+picked, delta=indexed.get(ip);
  return <section className="scan-matrix">
    <h3>地址变化 · 254 格</h3>
    <select aria-label="对比网段" value={segment} onChange={e=>{setSelected(e.target.value);setPicked(0);}}>
      {segments.map((v,i)=><option value={v} key={v}>{masked?"网段 "+(i+1):v+".0/24"}</option>)}
    </select>
    <p>{(Object.keys(labels) as (keyof typeof labels)[]).map((k)=><span key={k} className={"scan-legend scan-"+k}>{labels[k]}</span>)}</p>
    <div className="scan-cells">{Array.from({length:254},(_,i)=>{
      const octet=i+1, value=segment+"."+octet, visual=state(value);
      return <button className={"scan-"+visual} type="button" key={octet} aria-pressed={picked===octet} aria-label={(masked?"地址 "+octet:value)+" · "+labels[visual]} onClick={()=>setPicked(octet)}>{octet}</button>;
    })}</div>
    {picked>0&&<p aria-live="polite">{masked?"地址 "+picked:ip} · {labels[state(ip)]}
      {!masked&&<span> · {delta?.kind||""} {delta ? (delta.before||"无记录")+" → "+(delta.after||"无记录") : (current.get(ip)?.[0]?.Name||old.get(ip)?.[0]?.Name||"")}</span>}
      {(current.get(ip)?.length||0)>1 && <span> · 本次记录 {current.get(ip)!.length} 条
        {!masked && current.get(ip)!.map((d,i)=><small key={i}>{[d.Name,d.MAC].filter(Boolean).join(" · ") || "身份未获取"}</small>)}
      </span>}
    </p>}
  </section>;
}
