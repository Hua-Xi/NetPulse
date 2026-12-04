import { AskAIButton } from "./aiHandoff";
import {useEffect,useRef,useState} from "react";
import {native,message,request} from "./api";
import type {Camera} from "./cctvWall";
import {Card,Notice} from "./ui";
import {liveReconnect,maxReconnects} from "./liveReconnect";

type Status={active:boolean; id?:string; rtsp?:string; mode?:"fMP4"|"MJPEG";codec?:string;fallback?:boolean;width?:number;height?:number;fps:number;mbps:number;error?:string;retryable?:boolean};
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
 return state.mode==="MJPEG"?<img alt="实时兼容画面" style={{maxWidth:"100%"}} src={path} onError={onFail}/>:<video ref={video} muted autoPlay playsInline controls style={{width:"100%"}}/>;
}

type Selection={device:Camera;main:boolean;compat:boolean;id?:string};
const idle:Status={active:false,fps:0,mbps:0};

export default function LiveVideo({devices,site}:{devices:Camera[];site:string}){
 const [index,setIndex]=useState(0),[main,setMain]=useState(false),[compat,setCompat]=useState(false),[busy,setBusy]=useState(false);
 const [state,setState]=useState<Status>(idle),[note,setNote]=useState(""),[recovery,setRecovery]=useState("");
 const mounted=useRef(false),operation=useRef(false),revision=useRef(0);
 const selected=useRef<Selection|null>(null),retry=useRef<ReturnType<typeof liveReconnect>>();
 if (!retry.current) retry.current=liveReconnect((fn,ms)=>window.setTimeout(fn,ms),id=>window.clearTimeout(id));
 const reconnect=retry.current;
 const isCurrent=(selection:Selection)=>mounted.current&&selected.current===selection;

 function scheduleReconnect(selection:Selection) {
   if (!isCurrent(selection)) return;
   const attempt=reconnect.schedule(()=>void start(selection));
   setRecovery(attempt
     ? "连接中断，3 秒后自动重连（第 "+attempt+"/"+maxReconnects+" 次）…"
     : "自动重连已用完，请检查 Wi-Fi、摄像头供电与接线，再点「立即重连」。");
 }

 async function start(selection:Selection,manual=false) {
   if (operation.current) return;
   if (manual) {
     reconnect.reset();
     selected.current=selection;
   }
   if (!isCurrent(selection)) return;
   selection.id=undefined;
   operation.current=true;
   ++revision.current;
   setBusy(true);setNote("");setRecovery("");setState(idle);
   try {
     const d=selection.device,scope=JSON.stringify([site,d.url,d.vendor,d.channel]);
     const stored=!d.password&&native().readManagedSecret?.("camera",scope);
     const cred=stored?JSON.parse(stored):d;
     const s=await request<Status>(endpoint+"start",{device:{...d,user:cred.user,password:cred.password},main:selection.main,h264:!selection.compat&&canStream()});
     if (isCurrent(selection)) {
       selection.id=s.id;
       setState(s);
       if (!s.active&&s.retryable) scheduleReconnect(selection);
     }
   } catch(e) {
     if (isCurrent(selection)) setNote(message(e));
   } finally {
     operation.current=false;
     if (mounted.current) setBusy(false);
   }
 }

 const report=useRef((s:Status)=>{});
 report.current=(s:Status)=>{
   const selection=selected.current;
   if (selection?.id && s.id!==selection.id) {
     reconnect.reset();
     selected.current=null;
     setRecovery("");
   }
   setState(s);
   if (selection?.id && s.id===selection.id && !s.active && s.retryable) scheduleReconnect(selection);
 };

 useEffect(()=>{
   if (!state.active||!state.mode||recovery) return;
   const stable=window.setTimeout(()=>reconnect.reset(),15000);
   return()=>window.clearTimeout(stable);
 },[reconnect,state.active,state.id,state.mode,recovery]);

 useEffect(()=>{
   mounted.current=true;let timer=0,live=true;
   async function poll() {
     const current=revision.current;
     try {
       const s=await request<Status>(endpoint+"status");
       if (live&&!operation.current&&revision.current===current) report.current(s);
     } catch {}
     if(live)timer=window.setTimeout(poll,700);
   }
   void poll();
   const photo=(e:Event)=>setNote(String((e as CustomEvent).detail));
   window.addEventListener("netpulse-camera-saved",photo);
   return()=>{
     live=false;mounted.current=false;selected.current=null;reconnect.reset();
     clearTimeout(timer);window.removeEventListener("netpulse-camera-saved",photo);
   };
 },[reconnect]);

 function choose(next:number) {
   const device=devices[next];
   if (!device||operation.current) return;
   setIndex(next);
   void start({device,main,compat},true);
 }

 async function stop() {
   reconnect.reset();
   selected.current=null;
   if (operation.current) return;
   operation.current=true;
   ++revision.current;
   setBusy(true);setRecovery("");setNote("");setState(idle);
   try {
     const s=await request<Status>(endpoint+"stop",{});
     if (mounted.current) setState({...s,error:undefined});
   } catch(e) {
     if (mounted.current) setNote(message(e));
   } finally {
     operation.current=false;
     if (mounted.current) setBusy(false);
   }
 }

 async function playbackFailed(failed:Status) {
   const selection=selected.current;
   if (operation.current||!failed.id||failed.id!==state.id) return;
   if (failed.mode!=="fMP4") {
     if (selection?.id===failed.id && selection) scheduleReconnect(selection);
     return;
   }
   operation.current=true;
   ++revision.current;
   setBusy(true);setNote("当前 WebView 无法播放该视频，正在切换兼容模式");
   try {
     const s=await request<Status>(endpoint+"compat",{id:failed.id});
     if (!mounted.current) return;
     if (selection && isCurrent(selection)) {
       selection.id=s.id;
       selection.compat=true;
     }
     setState(s);
   } catch(e) {
     if (mounted.current) {
       setNote(message(e));
       if (selection) scheduleReconnect(selection);
     }
   } finally {
     operation.current=false;
     if (mounted.current) setBusy(false);
   }
 }

 const touch=()=>{if(state.active)void request(endpoint+"touch",{id:state.id}).catch(()=>{})};
 async function capture(){try{const res=await request<{image:string}>(endpoint+"capture",{id:state.id});if(!native().saveCameraImage)throw Error("未找到系统相册入口");native().saveCameraImage!(res.image)}catch(e){setNote(message(e))}}
 const playingIndex=selected.current?devices.findIndex(d=>d.url===selected.current?.device.url&&d.channel===selected.current?.device.channel):-1;
 const adjacentFrom=playingIndex>=0?playingIndex:Math.min(index,Math.max(0,devices.length-1));
 return <Card title="实时视频"><section data-task-controls="video" onClick={touch}>
 <p>单路连续预览，支持高清抓拍</p>
 <label>监控点位 <select value={index} onChange={e=>setIndex(Number(e.target.value))}>{devices.map((d,i)=><option key={d.url+":"+d.channel} value={i}>{d.url} · 通道 {d.channel}</option>)}</select></label>
 <label>码流 <select value={main?"main":"sub"} onChange={e=>setMain(e.target.value==="main")}><option value="sub">子码流</option><option value="main">主码流</option></select></label>
 <label>播放模式 <select value={compat?"compat":"auto"} onChange={e=>setCompat(e.target.value==="compat")}><option value="auto">自动 · 优先流畅模式</option><option value="compat">兼容模式</option></select></label>
 <button disabled={!devices[index]||busy} onClick={()=>choose(index)}>{state.active?"应用选择并重新预览":"开始预览"}</button>
 {!devices.length&&<small>先在点位设置中添加摄像头。</small>}
 {state.active&&state.mode&&!recovery&&<Player state={state} onFail={()=>void playbackFailed(state)}/>}
 {state.active&&!recovery&&<p>{state.mode?(state.mode==="fMP4"?"高清流畅流 (fMP4)":"通用兼容流 (MJPEG)")+" · "+state.width+"×"+state.height+" · "+state.fps.toFixed(1)+" fps · "+state.mbps.toFixed(2)+" Mbps":"正在连接摄像头…"}</p>}
 {state.active&&state.mode==="MJPEG"&&!compat&&!recovery&&(state.fallback||!canStream())&&<p>手机不支持直接硬解该画面，已自动切换兼容画面</p>}
 <div className="actions">
 {devices.length>=2&&<><button disabled={busy} onClick={()=>choose((adjacentFrom+devices.length-1)%devices.length)}>上一路</button><button disabled={busy} onClick={()=>choose((adjacentFrom+1)%devices.length)}>下一路</button></>}
 {!!recovery&&selected.current&&<button disabled={busy} onClick={()=>{if(selected.current)void start({...selected.current},true)}}>立即重连</button>}
 {(state.active||!!recovery)&&<button disabled={busy} onClick={()=>void stop()}>停止预览</button>}
 </div>
 {state.rtsp&&<button onClick={()=>native().copyText(state.rtsp!)}>复制 RTSP 地址</button>}
 {state.active&&!recovery&&<button onClick={()=>void capture()}>高清抓拍存相册</button>}
 {(recovery || state.error) && <AskAIButton moduleName="RTSP 实时预览异常" summaryText={[
   recovery?"本轮发生断流，正在等待重连或核对恢复":"本轮视频预览出现异常",
   main?"使用主码流":"使用子码流",
   state.mode==="MJPEG"?"已走 MJPEG 兼容流":state.mode==="fMP4"?"已走 fMP4 视频流":"",
   state.codec&&/^(h.?26[45]|hevc|mjpeg)$/i.test(state.codec)?"编码 "+state.codec:"",
 ].filter(Boolean).join(" · ")}/>}
 <Notice>{recovery||state.error||note}</Notice>
 </section></Card>
}
