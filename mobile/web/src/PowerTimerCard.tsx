import { useEffect, useRef, useState } from "react";
import { request } from "./api";
import { beginPowerTimer, type PowerReply, type PowerStage, type PowerView } from "./powerTimer";
import { Field, Notice } from "./ui";
import type { Device } from "./types";

export default function PowerTimerCard({ device, receipt, adapter, conflict }: { device: Device; receipt: string; adapter: string; conflict: boolean }) {
  const [view,setView] = useState<PowerView>();
  const [user,setUser] = useState(""), [password,setPassword] = useState("");
  const [port,setPort] = useState("554"), [path,setPath] = useState("/");
  const [error,setError] = useState("");
  const stop = useRef<()=>void>(()=>{}), alive = useRef(true), active = useRef(false);
  useEffect(()=>{ alive.current=true; return ()=>{alive.current=false; stop.current();}; },[]);
  const labels: [PowerStage,string][] = [["discovery","首次发现或应答"],["management","管理端口连通"],["media","收到首个视频帧"]];
  function start() {
    if (active.current || conflict) return;
    if ((!!user !== !!password) || user && (!/^\d+$/.test(port) || +port<1 || +port>65535 || !/^\/(?!\/)/.test(path))) {
      setError("请同时填写授权账号、密码和有效的 RTSP 端口及路径，或清空凭据跳过视频。");return;
    }
    setError(""); active.current=true;
    stop.current = beginPowerTimer((stage,track) => request<PowerReply>("power/"+stage,{
      receipt,ip:device.ip,mac:device.mac||"",serial:device.serial||"",
      ...(stage==="media"? {user,password,port:+port,path}: {})
    }, xhr => track(()=>xhr.abort())), !!user && !!password, v=>{active.current=v.active;if(alive.current)setView(v);});
  }
  return <details className="scan-evidence"><summary>单台上电计时</summary>
    <p>{adapter} · {device.ip}　{device.mac || "MAC 未获取"}。接通电源时按下开始，最多观察 2 分钟。</p>
    <details><summary>授权视频取样（选填）</summary>
      <Field label="视频账号"><input autoComplete="off" value={user} disabled={view?.active} onChange={e=>setUser(e.target.value)}/></Field>
      <Field label="视频密码"><input autoComplete="off" type="password" value={password} disabled={view?.active} onChange={e=>setPassword(e.target.value)}/></Field>
      <Field label="RTSP 端口"><input type="number" value={port} disabled={view?.active} onChange={e=>setPort(e.target.value)}/></Field>
      <Field label="设备视频路径"><input value={path} disabled={view?.active} onChange={e=>setPath(e.target.value)}/></Field>
    </details>
    <div className="buttons"><button className="primary" disabled={conflict||view?.active} onClick={start}>开始上电计时</button>
      {view?.active && <button onClick={()=>stop.current()}>停止计时</button>}</div>
    {conflict && <Notice>所选设备身份冲突，地址应答归属待核对。请处理冲突后重新扫描。</Notice>}
    <Notice>{error || view?.status}</Notice>
    {view && <dl className="camera-fields">{labels.map(([key,label])=><div key={key}><dt>{label}</dt><dd>{typeof view[key].ms==="number" ? (view[key].ms!/1000).toFixed(2)+" 秒 · " : ""}{view[key].detail}</dd></div>)}</dl>}
  </details>;
}
