import {useEffect,useRef,useState} from "react";
import {native,message,request} from "./api";
import type {Camera} from "./cctvWall";
import {Card,Notice} from "./ui";

type Status={active:boolean; id?:string; rtsp?:string; mode?:"fMP4"|"MJPEG";codec?:string;fallback?:boolean;width?:number;height?:number;fps:number;mbps:number;error?:string};
const endpoint="cctv/live/";
const canStream=()=>typeof MediaSource!=="undefined" && typeof window.fetch==="function" && typeof ReadableStream!=="undefined" && typeof AbortController!=="undefined";
function Player({state,onFail}:{state:Status;onFail:()=>void}){
 const video=useRef<HTMLVideoElement>(null);
 const fail=useRef(onFail);fail.current=onFail;
 const path="/api/"+endpoint+"media/"+state.id;
 useEffect(()=>{
  if(state.mode!=="fMP4"||!video.current)return;
  const el=video.current,mime='video/mp4; codecs="'+state.codec+'"';
  if(!canStream()||!MediaSource.isTypeSupported(mime)){fail.current();return}
  const src=new MediaSource(),url=URL.createObjectURL(src),cancel=new AbortController();let alive=true;
  el.src=url;
  async function open(){
    try{
      const buf=src.addSourceBuffer(mime);
      const res=await fetch(path,{signal:cancel.signal});
      if(!res.ok||!res.body)throw Error();
      const reader=res.body.getReader();
      function update(action:()=>void){return new Promise<void>((resolve,reject)=>{
        function end(){clean();resolve()}function error(){clean();reject(Error())}
        function clean(){buf.removeEventListener("updateend",end);buf.removeEventListener("error",error);cancel.signal.removeEventListener("abort",error)}
        buf.addEventListener("updateend",end);buf.addEventListener("error",error);cancel.signal.addEventListener("abort",error);
        try{action()}catch(e){clean();reject(e)}
      })}
      while(alive){
        const part=await reader.read();if(part.done)break;
        await update(()=>buf.appendBuffer(part.value as BufferSource));
        if(buf.buffered.length){
          const end=buf.buffered.end(buf.buffered.length-1);
          if(end-el.currentTime>1.1)el.currentTime=Math.max(0,end-0.25);
          if(el.paused)void el.play().catch(()=>{});
          if(el.currentTime-buf.buffered.start(0)>15)await update(()=>buf.remove(0,el.currentTime-5));
        }
      }
      if(alive)fail.current();
    }catch{if(alive)fail.current()}
  }
  src.addEventListener("sourceopen",open);
  return ()=>{alive=false;cancel.abort();src.removeEventListener("sourceopen",open);el.removeAttribute("src");el.load();URL.revokeObjectURL(url)};
 },[state.id,state.codec,state.mode]);
 return state.mode==="MJPEG"?<img alt="实时兼容画面" style={{maxWidth:"100%"}} src={path}/>:<video ref={video} muted autoPlay playsInline controls style={{width:"100%"}}/>;
}

export default function LiveVideo({devices,site}:{devices:Camera[];site:string}){
 const [index,setIndex]=useState(0),[main,setMain]=useState(false),[compat,setCompat]=useState(false),[busy,setBusy]=useState(false);
 const [state,setState]=useState<Status>({active:false,fps:0,mbps:0}),[note,setNote]=useState("");
 const active=useRef(true);
 useEffect(()=>{
  active.current=true;let timer=0,live=true;
  async function poll(){try{const s=await request<Status>(endpoint+"status");if(live)setState(s)}catch{}if(live)timer=window.setTimeout(poll,700)}
  void poll();
  const photo=(e:Event)=>setNote(String((e as CustomEvent).detail));
  window.addEventListener("netpulse-camera-saved",photo);
  return()=>{live=false;active.current=false;clearTimeout(timer);window.removeEventListener("netpulse-camera-saved",photo)};
 },[]);
 async function start(forceCompat=compat){
   const d=devices[index];if(!d)return;
   setBusy(true);setNote("");
   try{
     const scope=JSON.stringify([site,d.url,d.vendor,d.channel]);
     const stored=!d.password&&native().readManagedSecret?.("camera",scope);
     const cred=stored?JSON.parse(stored):d;
     const s=await request<Status>(endpoint+"start",{device:{...d,user:cred.user,password:cred.password},main,h264:!forceCompat&&canStream()});if(active.current)setState(s);
   }catch(e){if(active.current)setNote(message(e))}finally{if(active.current)setBusy(false)}
 }
 const touch=()=>{if(state.active)void request(endpoint+"touch",{id:state.id}).catch(()=>{})};
 async function capture(){try{const res=await request<{image:string}>(endpoint+"capture",{id:state.id});if(!native().saveCameraImage)throw Error("未找到系统相册入口");native().saveCameraImage!(res.image)}catch(e){setNote(message(e))}}
 return <Card title="实时视频"><section data-task-controls="video" onClick={touch}>
 <p>单路连续预览，支持高清抓拍</p>
 <label>监控点位 <select value={index} onChange={e=>setIndex(Number(e.target.value))}>{devices.map((d,i)=><option key={d.url+":"+d.channel} value={i}>{d.url} · 通道 {d.channel}</option>)}</select></label>
 <label>码流 <select value={main?"main":"sub"} onChange={e=>setMain(e.target.value==="main")}><option value="sub">子码流</option><option value="main">主码流</option></select></label>
 <label>播放模式 <select value={compat?"compat":"auto"} onChange={e=>setCompat(e.target.value==="compat")}><option value="auto">自动 · 优先流畅模式</option><option value="compat">兼容模式</option></select></label>
 <button disabled={!devices[index]||busy} onClick={()=>void start()}>{state.active?"应用选择并重新预览":"开始预览"}</button>
 {!devices.length&&<small>先在点位设置中添加摄像头。</small>}
 {state.active&&<button onClick={()=>void request<Status>(endpoint+"stop",{}).then(setState,e=>setNote(message(e)))}>停止预览</button>}
 {state.active&&state.mode&&<Player state={state} onFail={()=>{setNote("当前 WebView 无法播放该视频，正在切换兼容模式");void request<Status>(endpoint+"compat",{id:state.id}).then(setState,e=>setNote(message(e)))}}/>}
 {state.active&&<p>{state.mode?(state.mode==="fMP4"?"高清流畅流 (fMP4)":"通用兼容流 (MJPEG)")+" · "+state.width+"×"+state.height+" · "+state.fps.toFixed(1)+" fps · "+state.mbps.toFixed(2)+" Mbps":"正在连接摄像头…"}</p>}
 {state.active&&state.mode==="MJPEG"&&!compat&&(state.fallback||!canStream())&&<p>手机不支持直接硬解该画面，已自动切换兼容画面</p>}
 {state.rtsp&&<button onClick={()=>native().copyText(state.rtsp!)}>复制 RTSP 地址</button>}
 {state.active&&<button onClick={()=>void capture()}>高清抓拍存相册</button>}
 <Notice>{state.error||note}</Notice>
 </section></Card>
}
