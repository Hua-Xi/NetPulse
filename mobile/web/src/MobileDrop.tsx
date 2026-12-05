import DropPanel,{type Peer,type Snapshot} from "./DropPanel";
import {makeQR} from "./recoveryQR";
import {setDropCode} from "./dropCode";
import {native,request} from "./api";
import {useEffect,useRef,useState} from "react";
export default function MobileDrop({ip,openRecovery}:{ip?:string;openRecovery:()=>void}){
 const target=useRef("");const [note,setNote]=useState("");
 useEffect(()=>{let mounted=true;
 function picked(e:Event){const address=target.current;target.current="";if(!address)return;
 try{const d=JSON.parse((e as CustomEvent).detail);if(d.error)throw Error(d.error);if(d.cancelled)return;
 void request("drop/files",{address,files:d.files||[{id:d.id,name:d.name}]}).catch(err=>{if(mounted)setNote(String(err))})}catch(err){setNote(String(err))}}
 window.addEventListener("netpulse-drop-file",picked);return()=>{mounted=false;window.removeEventListener("netpulse-drop-file",picked)}},[]);
 const bridge=native();
 return <><DropPanel api={{status:()=>request<Snapshot>("drop/status",{}),discoveryActive:active=>bridge.setDropDiscovery?.(active),
 start:async()=>{bridge.enableDiscovery?.();await request("drop/start",{ip});bridge.setDropDiscovery?.(true)},
 stop:async()=>{await request("drop/stop",{});bridge.setDropDiscovery?.(false)},connect:address=>request<Peer>("drop/connect",{address}),forget:address=>request("drop/forget",{address}),
 text:(address,text)=>request("drop/text",{address,text}),file:async address=>{if(target.current)throw Error("请等待当前文件读取完成");if(!bridge.pickDropFile)throw Error("未提供系统文件选择器");target.current=address;try{bridge.pickDropFile()}catch(e){target.current="";throw e}},
 decide:(id,accept)=>request("drop/decide",{id,accept}),auto:enabled=>request("drop/auto",{enabled}),cancel:id=>request("drop/cancel",{id}),copy:async t=>bridge.copyText(t),
 save:async(id,name)=>bridge.dropAction?.(id,name,"save"),install:(id,name)=>bridge.dropAction?.(id,name,"install"),xml:(id,name)=>bridge.dropAction?.(id,name,"recovery"),
 qr:url=><img src={makeQR(url)} alt="本机快传接收码" className="field-share-qr"/>,scan:()=>{bridge.enableDiscovery?.();bridge.scanPairQr?.()},link:url=>bridge.openDropURL?.(url),
 recover:t=>{setDropCode(t);openRecovery()}}}/>{note&&<p role="status">{note}</p>}</>
}
