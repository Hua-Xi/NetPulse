import { useEffect, useRef, useState } from "react";
import {describeMaterial,materialMismatch,type RecoveryItem} from "./recoveryBrands";
import {recoveryBrands,recoveryDocumentLabel,type RecoveryBrand} from "./recoveryBrands";
import { native, request } from "./api";
import {readRecoveryXML, type RecoveryXML} from "./xmlPreview";
import {Plain400Preview} from "./Plain400Preview";
import { discoveredOrigin } from "./cctvWall";
import { Field, Notice, useJob } from "./ui";
import type { Adapter, Device } from "./types";

import {sadpBody,sadpMAC,verifySADP400,type SADPReply} from "./sadpRecovery";
export type { SADPReply } from "./sadpRecovery";

export function SADPRecoveryRequest({device, adapter, current, ambiguous, begin, show}: {
  device: Device; adapter?: Adapter; current?: SADPReply; ambiguous?:boolean;
  begin: () => number; show: (requestId: number, reply: SADPReply) => boolean;
}) {
  const job=useJob();
  const inflight=useRef<XMLHttpRequest|null>(null);
  const live=useRef(true);
  const saving=useRef(false);
  const [saveNote, say]=useState("");
  useEffect(()=>{
    live.current=true;
    const finished=(e:Event)=>{
      if (!saving.current) return;
      saving.current=false;
      try {
        const event=JSON.parse(String((e as CustomEvent).detail));
        say(event.error || (event.cancelled ? "已取消保存。" : "申请文件已保存。"));
      } catch { say(""); }
    };
    window.addEventListener("netpulse-document",finished);
    return ()=>{
      live.current=false;
      inflight.current?.abort();
      window.removeEventListener("netpulse-document",finished);
    };
  },[]);
  const hasMAC=!!sadpMAC(device);
  async function getMaterial(exportXML:boolean) {
    if (!adapter || !hasMAC || ambiguous || saving.current) return;
    say("");
    let reply=current;
    if (!reply || !exportXML) {
      const id=begin();
      native().enableDiscovery?.();
      try {
        reply=await request<SADPReply>("cctv/sadp-recovery",{...sadpBody(adapter,device),serial:device.serial,model:device.name},xhr=>{inflight.current=xhr});
      } finally { inflight.current=null; }
      if (!live.current) return;
      if (!reply.qrText) throw Error("设备未返回可生成二维码的申请串。");
      if (!show(id,reply)) return;
    }
    if (!exportXML) return;
    const serial=device.serial || "";
    verifySADP400(reply,serial);
    const bridge=native();
    if(!bridge.exportHikvision400) throw Error("本机未提供申请文件保存入口。");
    saving.current=true;
    try {bridge.exportHikvision400(reply.challenge || reply.qrText,serial,false);}
    catch(e) {saving.current=false;throw e;}
  }
  const disabled=!adapter || !hasMAC || ambiguous || job.busy;
  return <div>
    <div className="buttons">
      <button className="primary" disabled={disabled} onClick={()=>void job.run(()=>getMaterial(false))}>一键获取重置二维码</button>
      <button disabled={disabled} onClick={()=>void job.run(()=>getMaterial(true))}>一键导出 400 XML</button>
    </div>
    {!adapter && <p>请先选择连接摄像头的现场网卡。</p>}
    {!hasMAC && <p>尚未取得设备 MAC，请在当前网卡重新发现摄像头。</p>}
    <Notice>{job.busy?"正在读取设备材料…":job.error || saveNote}</Notice>
  </div>;
}

export function DeviceRecoveryQR({device, begin, show}: {device: Device; begin: () => number; show: (requestId: number, code: string) => void}) {
  const [user, setUser] = useState("admin"), [password, setPassword] = useState("");
  const job = useJob(), active = useRef(true);
  useEffect(() => { active.current = true; return () => { active.current = false; }; }, []);
  let origin: string;
  try {
    origin = discoveredOrigin(device.ip, device.managementUrl || (device.httpPort ? "http://" + device.ip + ":" + device.httpPort : undefined));
  } catch {
    return <details><summary>从设备读取恢复邮箱二维码</summary>
      <p>读取恢复邮箱二维码需要可用的局域网管理地址。当前可通过设备 MAC 申请 SADP 重置二维码。</p>
    </details>;
  }
  return <details><summary>从设备读取恢复邮箱二维码</summary>
    <p>设备需已配置恢复邮箱，且你仍有可用的管理员凭据。也可使用本机 SADP 找回申请或导入原厂材料。</p>
    <p>设备管理地址 · {origin}</p>
    <Field label="管理员账号"><input autoComplete="off" value={user} onChange={e => setUser(e.target.value)} /></Field>
    <Field label="管理员原密码"><input type="password" autoComplete="off" value={password} onChange={e => setPassword(e.target.value)} /></Field>
    <button disabled={job.busy || !user.trim() || !password} onClick={() => void job.run(async () => {
      const requestId = begin();
      const body = { device: { url: origin, vendor: "hikvision", user: user.trim(), password } };
      setPassword("");
      const r = await request<{code:string}>("cctv/recovery-qr",body);
      if (active.current) show(requestId, r.code);
    })}>{job.busy ? "正在读取…" : "认证并读取设备二维码"}</button>
    <Notice>{job.error}</Notice>
  </details>;
}

type Item = RecoveryItem;
type Payload = { name: string; data: string; mediaType: string; size: number; xml?: RecoveryXML; sha256?:string };
export function RecoveryMaterials({brand,adapter,device, qrImage}: {brand:RecoveryBrand;adapter?: Adapter;device?:Device; qrImage: (text:string) => string}) {
  const [available,setAvailable] = useState<Item[]>([]);
  const [session,setSession] = useState("");
  const [file,setFile] = useState<Payload>();
  const [note,setNote] = useState("");
  const [source,setSource] = useState("");
  const waiting = useRef<"xml" | "image" | "save" | "">("");
  const live = useRef(true);
  const job = useJob();
  const peer = {adapter: adapter?.name, source: adapter?.ip};

  async function readXML(name:string, data:string, origin:string, item?:Item) {
    const {xml, size} = await readRecoveryXML(data, item?.serial);
    if (!live.current) return;
    setFile({name, data, mediaType:"application/xml", size, xml, sha256:item?.sha256});
    setSource(origin); setNote("");
  }
  useEffect(() => {
    live.current = true;
    const receiveXML = (e:Event) => {
      if (waiting.current !== "xml") return;
      waiting.current = "";
      void job.run(async () => {
        const r = JSON.parse(String((e as CustomEvent).detail));
        if (r.error) throw Error(r.error);
        if (r.data) await readXML(r.name || "设备找回申请.xml", r.data, "系统文件选择器");
      });
    };
    const receiveImage = (e:Event) => {
      if (waiting.current !== "image") return;
      waiting.current = "";
      void job.run(async () => {
        const r = JSON.parse(String((e as CustomEvent).detail));
        if (r.error) throw Error(r.error);
        if (typeof r.text !== "string" || !r.text || r.text.length > 2048 || /[^\x20-\x7e]/.test(r.text))
          throw Error("未识别到可原样重绘的单行原厂请求串。请核对所选图片。");
        const data = qrImage(r.text).split(",")[1];
        setFile({name:"原厂二维码-重绘.png",data,mediaType:"image/png",size:atob(data).length});
        setSource("所选图片中的二维码原文（重新绘制）"); setNote("");
      });
    };
    const saved = (e:Event) => {
      if (waiting.current !== "save") return;
      waiting.current = "";
      const r = JSON.parse(String((e as CustomEvent).detail));
      setNote(r.error || (r.cancelled ? "已取消保存。" : "材料已保存到所选位置。"));
    };
    window.addEventListener("netpulse-recovery-xml",receiveXML);
    window.addEventListener("netpulse-qr-image",receiveImage);
    window.addEventListener("netpulse-document",saved);
    return () => {
      live.current = false;
      window.removeEventListener("netpulse-recovery-xml",receiveXML);
      window.removeEventListener("netpulse-qr-image",receiveImage);
      window.removeEventListener("netpulse-document",saved);
    };
  },[]);
  function pick(kind:"xml" | "image") {
    const bridge=native(), action=kind==="xml"?bridge.pickRecoveryXml:bridge.pickQrImage;
    if (!action) {setNote("本机未提供该文件选择器。");return}
    waiting.current=kind;
    setFile(undefined);setSource("");setNote("");
    if(kind==="xml")bridge.pickRecoveryXml!();else bridge.pickQrImage!();
  }
  async function fetchItem(item:Item) {
    setFile(undefined);setSource("");setNote("");
    const mismatch=materialMismatch(item,brand,device);
    if(mismatch)throw Error(mismatch);
    try {
      const result = await request<{data:string;mediaType:string}>("link/recovery/"+item.kind,{...peer,session,item});
      if (!live.current) return;
      if(result.mediaType!==item.mediaType || atob(result.data).length!==item.size)throw Error("电脑所选材料已变化，请重新读取目录。");
      const origin="已配对电脑 · "+describeMaterial(item);
      if (item.kind==="xml"){await readXML(item.name,result.data,origin,item);return}
      setFile({name:item.name,data:result.data,mediaType:result.mediaType,size:item.size,sha256:item.sha256});
      setSource(origin+" · 手机已离线识别出二维码"); setNote("");
    } catch(e) {
      setAvailable([]);setSession("");throw e;
    }
  }
  return <section aria-label="找回材料">
    <p>{recoveryBrands[brand].xml ? "可读取原厂忘记密码窗口导出的 XML 或二维码。" : recoveryBrands[brand].qr ? "可从相册识别原厂忘记密码窗口给出的二维码。" : "可取回电脑本次选定的材料。"}请核对设备型号、机身序列号和材料来源。</p>
    <div className="buttons">
      {recoveryBrands[brand].xml && <button disabled={job.busy} onClick={()=>pick("xml")}>从文件导入 XML</button>}
      {recoveryBrands[brand].qr && <button disabled={job.busy} onClick={()=>pick("image")}>识别原厂二维码图片</button>}
    </div>
    <details><summary>取回电脑已选的材料</summary>
      <p>先在「同网段直传」配对，并在电脑版选择要共享的材料。请核对电脑所选的品牌、设备和申请轮次。</p>
      <button disabled={!adapter || job.busy} onClick={()=>void job.run(async()=>{
        setAvailable([]);
        const r=await request<{documents:Item[];session:string}>("link/recovery/list",peer);
        if(!live.current)return;
        setSession(r.session);setAvailable(r.documents);setNote(r.documents.length?"":"电脑尚未选定要共享的材料。");
      })}>读取材料目录</button>
      {available.map(item=><div className="entry" key={item.etag}>
        <p>{describeMaterial(item)}</p>
        {materialMismatch(item,brand,device) && <p>{materialMismatch(item,brand,device)}</p>}
        <button disabled={job.busy || !!materialMismatch(item,brand,device)} onClick={()=>void job.run(()=>fetchItem(item))}>取回 {item.name}（{Math.ceil(item.size/1024)} KiB）</button></div>)}
    </details>
    {file&&<section className="entry">
      <strong>{file.name}</strong><p>{source}{file.xml?.format !== "hikvision-400" && " · " + file.size + " 字节"}</p>
      {file.sha256 && <details><summary>查看已核对的 SHA-256</summary><code style={{overflowWrap:"anywhere"}}>{file.sha256}</code></details>}
      {file.xml?.format === "hikvision-400" ? <Plain400Preview key={file.data} xml={file.xml} data={file.data} name={file.name} size={file.size}/> :
        file.xml?.format === "hikvision-receipt" ? <p>海康官方回执（单行 Base64）。请到「设置新密码」选择对应设备并提交。</p> :
        file.xml ? <p>{recoveryDocumentLabel(brand,file.name)}，根元素 {file.xml.root}。原件的来源和有效期以设备与原厂反馈为准。</p> :
        <img alt="所选恢复材料的二维码" className="field-share-qr" src={"data:"+file.mediaType+";base64,"+file.data} />}
      <div className="buttons">
        <button disabled={job.busy} onClick={()=>{
          const bridge=native();
          if(!bridge.saveRecoveryFile){setNote("此设备缺少文档保存入口。");return}
          waiting.current="save";
          bridge.saveRecoveryFile(file.mediaType==="application/xml"?"recovery-xml":file.mediaType==="image/jpeg"?"recovery-jpeg":"recovery-png",file.data,file.name);
        }}>选择位置并保存</button>
        <button disabled={job.busy} onClick={()=>{setFile(undefined);setSource("");setNote("");}}>清除本次材料</button>
      </div>
    </section>}
    <Notice>{job.error||note}</Notice>
  </section>;
}
