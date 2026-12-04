import { normalizeNetworkInput } from "./networkInput";
import { useEffect, useState } from "react";
import { request } from "./api";
import { type PowerStage, type PowerView } from "./powerTimer";
import { Field, Notice } from "./ui";
import type { Device } from "./types";

export default function PowerTimerCard({ device, receipt, adapter, conflict }: { device: Device; receipt: string; adapter: string; conflict: boolean }) {
  const [view,setView] = useState<PowerView>();
  const [user,setUser] = useState(""), [password,setPassword] = useState("");
  const [port,setPort] = useState("554"), [path,setPath] = useState("/");
  const [error,setError] = useState("");
  const [starting,setStarting]=useState(false);
  type Snapshot={key:string;running:boolean;started:number;error?:string;result?:Pick<PowerView,"discovery"|"management"|"media">};
  useEffect(()=>{
    let live=true,timer=0;
    async function poll(){
      try{
        const s=await request<Snapshot>("power/status",{});
        if(live&&s.key===receipt+"/"+device.ip&&s.result){
          setView({...s.result,started:s.started,active:s.running,status:s.error||(s.running?"计时中":"计时结束")});
        }else if(live)setView(undefined);
      }catch(e){if(live)setError(String(e));}
      if(live)timer=window.setTimeout(poll,900);
    }
    void poll();return ()=>{live=false;clearTimeout(timer);};
  },[receipt,device.ip]);
  const labels: [PowerStage,string][] = [["discovery","首次发现或应答"],["management","管理端口连通"],["media","收到首个视频帧"]];
  function start() {
    if (starting || view?.active || conflict) return;
    if ((!!user !== !!password) || user && (!/^\d+$/.test(port) || +port<1 || +port>65535 || !/^\/(?!\/)/.test(path))) {
      setError("请同时填写授权账号、密码和有效的 RTSP 端口及路径，或清空凭据跳过视频。");return;
    }
    setStarting(true);setError("");
    void request("power/start",{receipt,ip:device.ip,mac:device.mac||"",serial:device.serial||"",user,password,port:+port,path})
      .catch(e=>setError(String(e))).finally(()=>setStarting(false));
  }
  return <details data-task-controls="power" className="scan-evidence"><summary>单台上电计时</summary>
    <p>{adapter} · {device.ip}　{device.mac || "MAC 未获取"}。接通电源时按下开始，最多观察 2 分钟。</p>
    <details><summary>授权视频取样（选填）</summary>
      <Field label="视频账号"><input autoComplete="off" value={user} disabled={view?.active} onChange={e=>setUser(e.target.value)}/></Field>
      <Field label="视频密码"><input autoComplete="off" type="password" value={password} disabled={view?.active} onChange={e=>setPassword(e.target.value)}/></Field>
      <Field label="RTSP 端口"><input inputMode="numeric" value={port} disabled={view?.active} onChange={e=>setPort(normalizeNetworkInput(e.target.value))}/></Field>
      <Field label="设备视频路径"><input value={path} disabled={view?.active} onChange={e=>setPath(e.target.value)}/></Field>
    </details>
    <div className="buttons"><button className="primary" disabled={starting||conflict||view?.active} onClick={start}>开始上电计时</button>
      {view?.active && <button onClick={()=>void request("power/stop",{}).catch(e=>setError(String(e)))}>停止计时</button>}</div>
    {conflict && <Notice>所选设备身份冲突，地址应答归属待核对。请处理冲突后重新扫描。</Notice>}
    <Notice>{error || view?.status}</Notice>
    {view && <dl className="camera-fields">{labels.map(([key,label])=><div key={key}><dt>{label}</dt><dd>{typeof view[key].ms==="number" ? (view[key].ms!/1000).toFixed(2)+" 秒 · " : ""}{view[key].detail}</dd></div>)}</dl>}
  </details>;
}
