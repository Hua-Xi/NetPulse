import { AskAIButton, recoveryOutcomeSummary } from "./aiHandoff";
import {consumeDropCode} from "./dropCode";
import {passwordHint} from "./passwordHint";
import {useEffect,useRef,useState} from "react";
import {native,request} from "./api";
import Confirmation from "./Confirmation";
import {sadpBody,validSADPCode,validSADPPassword} from "./sadpRecovery";
import {bytesFrom64,identityFromXML,xmlCandidates} from "./xmlPreview";
import {Field,Notice,useJob} from "./ui";
import type {Adapter,Device} from "./types";
import type {SharedXML} from "./SharedRecoveryXML";

export default function SADPReceiptReset({device,adapter,shared}:{
  device:Device;adapter:Adapter;shared?:SharedXML
}) {
  const [file,setFile]=useState<{name:string;data:string;format:"hikvision-receipt"|"experimental"}>();
  const [code,setCode]=useState(consumeDropCode);
  const sequence=useRef(0);
  const [password,setPassword]=useState("");
  const [confirm,setConfirm]=useState(false);
  const [status,setStatus]=useState("");
  const waiting=useRef(false),active=useRef(true),xhr=useRef<XMLHttpRequest>();
  const job=useJob();
  const serial=device.serial || "";
  async function load(name:string,data:string,fromShare=false) {
    const revision=++sequence.current;
    setConfirm(false);setFile(undefined);setCode("");setStatus("");
    const bytes=bytesFrom64(data);
    const {format}=await request<{format:"hikvision-receipt"|"experimental"}>(
      "link/recovery/check-receipt?serial="+encodeURIComponent(serial),bytes.buffer);
    if (format==="experimental" && fromShare && !/^Encrypt(?:[._-].*)?\.xml$/i.test(name)) {
      throw Error("请在设备上选择对应的海康官方回执。");
    }
    if (format==="experimental" && Array.prototype.indexOf.call(bytes,60)>=0) {
      const fields=identityFromXML(bytes);
      if ((fields.mac.length || fields.serial.length) && !xmlCandidates(fields,[device]).length)
        throw Error("回执中的序列号或 MAC 与所选设备不匹配。");
    }
    if(active.current && sequence.current===revision){
      if(format==="hikvision-receipt")setCode(atob(data));
      setFile({name,data,format});
    }
  }
  useEffect(()=>{
    active.current=true;
    const picked=(event:Event)=>{
      if(!waiting.current)return;
      waiting.current=false;
      void job.run(async()=>{
        const result=JSON.parse(String((event as CustomEvent).detail)) as SharedXML;
        if(result.error)throw Error(result.error);
        if(result.data)await load(result.name||"Encrypt.xml",result.data);
      });
    };
    window.addEventListener("netpulse-recovery-xml",picked);
    return ()=>{active.current=false;waiting.current=false;xhr.current?.abort();window.removeEventListener("netpulse-recovery-xml",picked);};
  },[serial]);
  useEffect(()=>{
    let alive=true;
    if(shared?.data && serial) load(shared.name||"",shared.data,true).catch(()=>{
      if(alive && active.current)setStatus("分享文件不能用于所选设备的密码重置。");
    });
    return ()=>{alive=false;sequence.current++;};
  },[shared?.id,serial]);
  async function submit() {
    setConfirm(false);
    if(!validSADPPassword(password) || (!file && !validSADPCode(code)))return;
    if(!file){
      const body={...sadpBody(adapter,device),password,code};
      setCode("");setPassword("");setStatus("");
      native().enableDiscovery?.();
      await request("cctv/sadp-reset",body,req=>{xhr.current=req;});
      if(active.current)setStatus("设备已受理。请使用新密码核对登录状态。");
      return;
    }
    const path=file.format==="hikvision-receipt"?"cctv/sadp-receipt-reset":"cctv/sadp-experimental-receipt-reset";
    const body={...sadpBody(adapter,device),serial,password,receipt:file.data,confirmed:true};
    setStatus("正在核对设备并提交回执…");setPassword("");setCode("");setFile(undefined);
    native().enableDiscovery?.();
    const result=await request<{status:"success"|"rejected"|"unconfirmed";detail?:string}>(path,body,request=>{xhr.current=request;});
    if(!active.current)return;
    setStatus(result.status==="success"?"设备已受理。请使用新密码核对登录状态。":result.detail || (result.status==="rejected"?
      "拒绝：设备未接受本次回执。":"结果待核对：未收到设备明确结果，请先核对登录状态。"));
  }
  const experimental=file?.format==="experimental";
  return <section className="entry">
    <Field label="官方安全码或长口令"><input autoComplete="off" disabled={job.busy} maxLength={2048}
      value={code} onChange={e=>{sequence.current++;setFile(undefined);setCode(e.target.value);setStatus("");}}/></Field>
    <p>所选设备 {device.ip} · {device.mac} · {serial}</p>
    <div className="buttons">
      <button disabled={job.busy||!serial} onClick={()=>{
        const bridge=native();
        if(!bridge.pickRecoveryXml){setStatus("本机未提供文件选择器。");return;}
        waiting.current=true;bridge.pickRecoveryXml();
      }}>选择回执 XML</button>

    </div>
    {file&&<p>已选择 {file.name} · {experimental?"实验性 XML 通道":"海康官方单行回执"}</p>}
    <Field label="新管理员密码（8–16 位字母/数字/符号）"><input type="password" autoComplete="new-password" maxLength={16}
      disabled={job.busy} value={password} onChange={e=>setPassword(e.target.value)}/></Field>
    <small>{passwordHint(password)}</small>
    <button disabled={job.busy||(!file&&!validSADPCode(code))||!validSADPPassword(password)} onClick={()=>setConfirm(true)}>重置所选设备密码</button>
    <Notice>{job.error||status}</Notice>
    {!job.busy && <AskAIButton moduleName="单台找回结果" summaryText={recoveryOutcomeSummary([job.error||status])}/>}
    {confirm&&<Confirmation title={experimental?"确认实验性回执重置":"确认重置所选设备密码"} cancel={()=>setConfirm(false)} submit={()=>void job.run(submit)}>
      {experimental?<p>实验性功能：尚未针对这种回执格式完成实机抓包验证，将单次提交回执。失败后请先核对设备。</p>:
        <p>确认使用本轮官方找回凭证为这台设备设置新密码。若 2 秒内完全无回包，同一报文最多补发一次。结果待核对时，请先检查设备状态。</p>}
      <p>目标 {device.ip} · {device.mac} · {serial}</p>
    </Confirmation>}
  </section>;
}
