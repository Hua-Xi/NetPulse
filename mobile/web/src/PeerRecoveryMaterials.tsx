import {useEffect,useRef,useState} from "react";
import {native,request} from "./api";
import {Plain400Preview} from "./Plain400Preview";
import {describeMaterial,materialMismatch,type RecoveryBrand,type RecoveryItem} from "./recoveryBrands";
import type {Adapter,Device} from "./types";
import {Notice,useJob} from "./ui";
import {readRecoveryXML,type RecoveryXML} from "./xmlPreview";

type MaterialFile = {item:RecoveryItem; data:string; xml?:RecoveryXML};
export default function PeerRecoveryMaterials({adapter,brand,device}: {adapter?:Adapter;brand:RecoveryBrand|"";device?:Device}) {
  const [documents,setDocuments]=useState<RecoveryItem[]>([]);
  const [session,setSession]=useState("");
  const [file,setFile]=useState<MaterialFile>();
  const [note,setNote]=useState("");
  const live=useRef(true), saving=useRef(false);
  const job=useJob();
  const peer={adapter:adapter?.name,source:adapter?.ip};
  useEffect(()=>{
    live.current=true;
    const saved=(event:Event)=>{
      if(!saving.current)return;
      saving.current=false;
      const result=JSON.parse(String((event as CustomEvent).detail));
      setNote(result.error || (result.cancelled?"已取消保存。":"材料已保存到所选位置。"));
    };
    window.addEventListener("netpulse-document",saved);
    return ()=>{live.current=false;window.removeEventListener("netpulse-document",saved);};
  },[]);
  async function refresh(){
    setDocuments([]);setSession("");setFile(undefined);setNote("");
    const result=await request<{documents:RecoveryItem[];session:string}>("link/recovery/list",peer);
    if(!live.current)return;
    setDocuments(result.documents);setSession(result.session);
    if(!result.documents.length)setNote("电脑当前没有共享材料；如已撤销，请在电脑重新选择。");
  }
  async function fetchItem(item:RecoveryItem){
    setFile(undefined);setNote("");
    const mismatch=materialMismatch(item,brand,device);
    if(mismatch)throw Error(mismatch);
    try{
      const result=await request<{data:string;mediaType:string}>("link/recovery/"+item.kind,{...peer,session,item});
      if(result.mediaType!==item.mediaType || atob(result.data).length!==item.size)throw Error("电脑所选材料已变化，请重新读取目录。");
      const xml=item.kind==="xml"?(await readRecoveryXML(result.data,item.serial)).xml:undefined;
      if(live.current)setFile({item,data:result.data,xml});
    }catch(error){
      if(live.current){setDocuments([]);setSession("");}
      throw error;
    }
  }
  function save(){
    if(!file)return;
    const bridge=native();
    if(!bridge.saveRecoveryFile){setNote("此设备缺少文档保存入口。");return;}
    saving.current=true;
    bridge.saveRecoveryFile(file.item.kind==="xml"?"recovery-xml":file.item.mediaType==="image/jpeg"?"recovery-jpeg":"recovery-png",file.data,file.item.name);
  }
  return <details className="entry"><summary>更多找回方式 · 从配对电脑取回材料</summary>
    <p>先在「同网段直传」配对，再在电脑选择共享的 XML 或二维码。</p>
    <button disabled={!adapter||job.busy} onClick={()=>void job.run(refresh)}>读取材料目录</button>
    {documents.map(item=>{
      const mismatch=materialMismatch(item,brand,device);
      return <div className="entry" key={item.kind+item.etag}>
        <p>{describeMaterial(item)}</p>{mismatch&&<p>{mismatch}</p>}
        <button disabled={job.busy||!!mismatch} onClick={()=>void job.run(()=>fetchItem(item))}>取回 {item.name}</button>
      </div>;
    })}
    {file&&<section className="entry">
      <strong>{file.item.name}</strong><p>{describeMaterial(file.item)} · {file.item.size} 字节</p>
      {file.xml?.format==="hikvision-400"
        ? <Plain400Preview xml={file.xml} data={file.data} name={file.item.name} size={file.item.size}/>
        : file.xml ? <p>{file.xml.format==="hikvision-receipt"?"海康官方回执":"XML 根元素 "+file.xml.root}</p>
        : <img className="field-share-qr" alt="电脑共享的找回二维码" src={"data:"+file.item.mediaType+";base64,"+file.data}/>}
      <details><summary>查看已核对的 SHA-256</summary><code style={{wordBreak:"break-all"}}>{file.item.sha256}</code></details>
      <div className="buttons"><button onClick={save}>选择位置并保存</button>
        <button onClick={()=>{setFile(undefined);setNote("");}}>清除本次材料</button></div>
    </section>}
    <Notice>{job.error||note}</Notice>
  </details>;
}
