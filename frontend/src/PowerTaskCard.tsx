import {useEffect,useState} from "react";
import * as api from "../wailsjs/go/main/App";
import type {Device,Login} from "./CameraConsole";

export function PowerTaskCard({device,login}:{device?:Device;login:Login}){
 const [state,setState]=useState<Awaited<ReturnType<typeof api.PowerTaskStatus>>>();
 const [error,setError]=useState("");
 useEffect(()=>{
   let active=true,timer=0;
   async function poll(){try{
     const value=await api.PowerTaskStatus();if(active)setState(value);
   }catch(e){if(active)setError(String(e));}
    if(active)timer=window.setTimeout(poll,900);
   }
   void poll();return ()=>{active=false;clearTimeout(timer);};
 },[]);
 return <details data-task-controls="power"><summary>设备上电计时</summary>
   <p>勾选一台设备，接通电源时开始。最多观察 2 分钟。</p>
   <button disabled={!device||state?.active} onClick={()=>{setError("");if(device)void api.StartPowerTask(device,login).catch(e=>setError(String(e)));}}>开始上电计时</button>
   {state?.active&&<button onClick={()=>void api.StopFieldAudit("power")}>停止计时</button>}
   {state?.ip&&<p>{state.ip} · {state.status}<br/>首次应答　{state.response}<br/>管理端口　{state.management}<br/>首个视频帧　{state.media}</p>}
   {error&&<p role="status">{error}</p>}
 </details>;
}
