import {useEffect,useRef,useState} from "react";
import {markTextSeen} from "./DropNotices";
import type {ReactNode} from "react";
export type Peer={name:string;address:string;os:string;pinHint:string;id:string};
type Item={id:string;direction:string;peer:string;name:string;kind:string;size:number;bytes:number;rate:number;status:string;text?:string;detail?:string;partialFile?:string};
type RecentPeer={name:string;address:string;os:string};
export type Snapshot={recent?:RecentPeer[];queue?:{active:boolean;current:number;total:number;name:string;problems?:string[]};active:boolean;addresses:string[];self:Peer;peers:Peer[];items:Item[];autoUntil:number;discovery?:string};
export type DropAPI={
  status():Promise<Snapshot>;start():Promise<unknown>;stop():Promise<unknown>;connect(a:string):Promise<Peer>;
  text(a:string,t:string):Promise<unknown>;file(a:string):Promise<unknown>;forget(a:string):Promise<unknown>;decide(id:string,yes:boolean):Promise<unknown>;
  cancel(id:string):Promise<unknown>;auto(enabled:boolean):Promise<unknown>;
  openInbox?():Promise<void>;
  save(id:string,name:string):Promise<unknown>;copy(t:string):Promise<unknown>;link(url:string):void;
  recover(t:string):void;qr(url:string):ReactNode;scan?():void;install?(id:string,name:string):void;xml?(id:string,name:string):void;
};
const labels:Record<string,string>={preparing:"校验文件中",pending:"等待接收确认",approved:"已同意",transferring:"正在传输",done:"已校验完成",cancelled:"已取消",failed:"失败",rejected:"已拒绝"};
function bytes(n:number){return n<1024?n+" B":n<1048576?Math.round(n/1024)+" KiB":(n/1048576).toFixed(1)+" MiB"}
function running(s:string){return ["preparing","pending","approved","transferring"].indexOf(s)>=0}
let background=true;
export default function DropPanel({api}:{api:DropAPI}){
 const [view,setView]=useState<Snapshot>(),[addr,setAddr]=useState(""),[note,setNote]=useState(""),[msg,setMsg]=useState(""),[bg,setBG]=useState(background),[qr,setQR]=useState("");
 const refs=useRef(api);refs.current=api;
 const live=useRef(true), scan=useRef(false);
 async function refresh(){const next=await refs.current.status();if(live.current){setView(next);for(const t of next.items||[]){if(t.direction==="in"&&t.kind==="text"&&t.status==="done")markTextSeen(t.id)}}}
 useEffect(()=>{
   live.current=true;let timer:ReturnType<typeof setTimeout>;let disposed=false;
   async function poll(){try{await refresh()}catch(e){if(!disposed)setNote(String(e))}finally{if(!disposed)timer=setTimeout(poll,700)}}
   void refs.current.start().catch(e=>{if(!disposed)setNote(String(e))}).then(()=>{if(!disposed)void poll()});
   function read(e:Event){if(!scan.current)return;scan.current=false;try{const value=JSON.parse((e as CustomEvent).detail);if(value.error)throw Error(value.error);const m=/^npdrop:\/\/([\d.]+:\d+)\/(\d{4})$/.exec(value.text);if(!m)throw Error("请选择局域网快传接收码");setAddr(m[1]);setNote("已读取接收地址，请核对接收码 "+m[2]+" 后发送。")}catch(err){setNote(String(err))}}
   function nativeResult(e:Event){try{const v=JSON.parse((e as CustomEvent).detail);if(v.error)setNote(v.error);else if(v.ok)setNote("操作已提交。")}catch(_){}}
   window.addEventListener("netpulse-qr-image",read);window.addEventListener("netpulse-drop-action",nativeResult);
   return ()=>{live.current=false;disposed=true;clearTimeout(timer);window.removeEventListener("netpulse-qr-image",read);window.removeEventListener("netpulse-drop-action",nativeResult);if(!background)void refs.current.stop().catch(()=>{})};
 },[]);
 async function run(action:()=>Promise<unknown>){try{setNote("");await action();await refresh()}catch(e){if(live.current)setNote(String(e))}}
 const items=view?.items||[];
 const received=items.filter(item=>item.direction==="in");
 const sent=items.filter(item=>item.direction==="out");
 const renderItem=(t:Item)=><article key={t.id} className="entry"><strong>{t.direction==="in"?"收件":"发件"} · {t.name}</strong><p>{t.peer} · {labels[t.status]} · {t.status==="failed"||t.status==="cancelled"||t.status==="transferring"
   ? (t.direction==="in"?"已接收 ":"本机已提交 ")+bytes(t.bytes)+" / 共 "+bytes(t.size)
   : bytes(t.size)}</p>
 {t.detail&&<p>{t.detail}</p>}
 {t.direction==="in"&&t.partialFile==="removed"&&<p>本次接收的临时文件已清理。</p>}
 {t.direction==="in"&&t.partialFile==="cleanupFailed"&&<p>临时文件清理失败，请检查接收目录。</p>}
 {(t.status==="failed"||t.status==="cancelled")&&<p>{t.direction==="in"?"请发送方重新发送。":"请先核对接收端记录，若未收到，请重新发送。"}</p>}
 {t.status==="transferring"&&<p>{Math.floor(t.bytes*100/Math.max(1,t.size))}% · {bytes(t.rate)}/s</p>}
 {t.status==="pending"&&t.direction==="in"?<div className="buttons"><button className="btn button secondary" onClick={()=>void run(()=>api.decide(t.id,true))}>接收</button><button className="btn button secondary" onClick={()=>void run(()=>api.decide(t.id,false))}>拒绝</button></div>:running(t.status)&&<button className="btn button secondary" onClick={()=>void run(()=>api.cancel(t.id))}>取消传输</button>}
 {t.status==="done"&&t.direction==="in"&&(t.kind==="text"?<><pre style={{whiteSpace:"pre-wrap",wordBreak:"break-all"}}>{t.text}</pre><button className="btn button secondary" onClick={()=>void run(()=>api.copy(t.text||""))}>一键复制</button>
 {/^https?:\/\/[^\s]+$/i.test(t.text||"")&&<button className="btn button secondary" onClick={()=>api.link(t.text!)}>打开链接</button>}{/^(?:[A-Za-z0-9]{8}|[A-Za-z0-9+/=]{172})$/.test(t.text||"")&&<button className="btn button secondary" onClick={()=>api.recover(t.text!)}>直接去忘记密码</button>}</>:
 <div className="buttons"><button className="btn button secondary" onClick={()=>void run(()=>api.save(t.id,t.name))}>另存文件</button>
 {api.install&&/\.apk$/i.test(t.name)&&<button className="btn button secondary" onClick={()=>api.install!(t.id,t.name)}>安装更新</button>}
 {api.xml&&/\.xml$/i.test(t.name)&&<button className="btn button secondary" onClick={()=>api.xml!(t.id,t.name)}>送去忘记密码</button>}</div>)}</article>;
 return <section className="drop-panel" data-task-controls="drop" aria-label="局域网快传"><h3>局域网快传（传文字/文件）</h3>
 <div className="buttons"><button className="btn button secondary" onClick={()=>void run(()=>view?.active?api.stop():api.start())}>{view?.active?"关闭快传监听":"开启快传监听"}</button>
 <label><input type="checkbox" checked={bg} onChange={e=>{background=e.target.checked;setBG(background)}}/>切页后继续监听</label></div>
 {view?.active&&<>
 {view.discovery&&<p>{view.discovery}</p>}
 <details><summary>本机接收码 · {view.self.pinHint}</summary>{(view.addresses||[]).map(a=><div key={a}><button className="btn button secondary" onClick={()=>setQR(qr===a?"":a)}>{a} · 接收二维码</button>{qr===a&&api.qr("npdrop://"+a+"/"+view.self.pinHint)}</div>)}</details>
 <h4>附近设备</h4>{!(view.peers||[]).length&&<p>等待附近设备。也可扫码或手填对端接收地址。</p>}
 {(view.peers||[]).map(p=><button className="btn button secondary" key={p.id} aria-pressed={addr===p.address} onClick={()=>setAddr(p.address)}>{p.name} · {p.os} · {p.address} · {p.pinHint}</button>)}
 {(view.recent||[]).length>0&&<section aria-label="常用设备"><h4>常用设备</h4><div className="buttons">
 {(view.recent||[]).map(p=><span key={p.address}><button className="btn button secondary" aria-pressed={addr===p.address} onClick={()=>{setAddr(p.address);void run(async()=>{const peer=await api.connect(p.address);setNote("已连接 "+peer.name+"，接收码 "+peer.pinHint)})}}>{p.name} · {p.os} · {p.address}</button>{' '}
 <button className="btn button secondary" aria-label={"删除常用设备 "+p.name} onClick={()=>void run(()=>api.forget(p.address))}>删除</button></span>)}
 </div></section>}
 <div><label>接收地址 <input value={addr} onChange={e=>setAddr(e.target.value)} placeholder="192.168.1.10:37921"/></label>
 <button className="btn button secondary" disabled={!addr} onClick={()=>void run(async()=>{const p=await api.connect(addr);setNote("已连接 "+p.name+"，接收码 "+p.pinHint)})}>验证直连</button>
 {api.scan&&<button className="btn button secondary" onClick={()=>{scan.current=true;api.scan!()}}>扫描接收二维码</button>}</div>
 <label>发送文字或链接<textarea value={msg} maxLength={65536} onChange={e=>setMsg(e.target.value)}/></label>
 <div className="buttons"><button className="btn button primary" disabled={!addr||!msg} onClick={()=>void run(async()=>{await api.text(addr,msg);setMsg("")})}>发送文字</button>
 <button className="btn button primary" disabled={!addr||view.queue?.active} onClick={()=>void run(()=>api.file(addr))}>选择并发送文件</button></div>
 <label><input type="checkbox" checked={view.autoUntil>Date.now()/1000} onChange={e=>{const yes=e.target.checked;void run(()=>api.auto(yes))}}/>同一发送方本次确认后，10 分钟内自动接收</label></>}
 {view?.queue?.total ? <section aria-label="发送队列">
 <p role="status">{view.queue.active ? "第 "+view.queue.current+" / "+view.queue.total+" 个文件 · "+view.queue.name : "本批队列已结束 · 共 "+view.queue.total+" 个文件"}</p>
 {view.queue.problems?.map((error,i)=><p key={i}>{error}</p>)}
 </section> : null}
 {!!view?.items?.length&&<p>最近 32 条传输记录。需要长期保留的文件请另存。</p>}
 <section className="drop-inbox" aria-label="收件箱">
   <h4>收件箱（收到的文字与文件）</h4>
   {api.openInbox&&<button className="btn button secondary" onClick={()=>void run(()=>api.openInbox!())}>打开接收文件夹</button>}
   {received.length ? received.map(renderItem) : <p>对方发来的文字、链接、APK 或海康回执 XML 会显示在这里，收到后可点击接收、一键复制或另存。</p>}
 </section>
 {sent.length>0&&<section aria-label="发件记录"><h4>发件记录</h4>{sent.map(renderItem)}</section>}
 {note&&<p role="status">{note}</p>}</section>
}
