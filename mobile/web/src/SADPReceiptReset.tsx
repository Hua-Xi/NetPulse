import {useEffect,useRef,useState} from "react";
import {native,request} from "./api";
import Confirmation from "./Confirmation";
import {sadpBody,validSADPPassword} from "./sadpRecovery";
import {bytesFrom64} from "./xmlPreview";
import {Field,Notice,useJob} from "./ui";
import type {Adapter,Device} from "./types";
import type {SharedXML} from "./SharedRecoveryXML";

export default function SADPReceiptReset({device,adapter,shared}:{
  device:Device;adapter:Adapter;shared?:SharedXML
}) {
  const [file,setFile]=useState<{name:string;data:string;format:"hikvision-receipt"|"experimental"}>();
  const [password,setPassword]=useState("");
  const [confirm,setConfirm]=useState(false);
  const [status,setStatus]=useState("");
  const waiting=useRef(false),active=useRef(true),xhr=useRef<XMLHttpRequest>();
  const job=useJob();
  const serial=device.serial || "";
  async function load(name:string,data:string) {
    setFile(undefined);setStatus("");
    const bytes=bytesFrom64(data);
    const {format}=await request<{format:"hikvision-receipt"|"experimental"}>(
      "link/recovery/check-receipt?serial="+encodeURIComponent(serial),bytes.buffer);
    if(active.current)setFile({name,data,format});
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
  async function submit() {
    setConfirm(false);
    if(!file||!validSADPPassword(password))return;
    const path=file.format==="hikvision-receipt"?"cctv/sadp-receipt-reset":"cctv/sadp-experimental-receipt-reset";
    const body={...sadpBody(adapter,device),serial,password,receipt:file.data,confirmed:true};
    setStatus("正在核对设备并提交回执…");setPassword("");setFile(undefined);
    native().enableDiscovery?.();
    const result=await request<{status:"success"|"rejected"|"unconfirmed";detail?:string}>(path,body,request=>{xhr.current=request;});
    if(!active.current)return;
    setStatus(result.status==="success"?"成功：设备已确认重置。":result.detail || (result.status==="rejected"?
      "拒绝：设备未接受本次回执。":"结果待核对：未收到设备明确结果，请先核对登录状态。"));
  }
  const experimental=file?.format==="experimental";
  return <details className="entry">
    <summary>导入海康官方回执（Encrypt_*.xml）</summary>
    <p>所选设备 {device.ip} · {device.mac} · {serial}</p>
    <div className="buttons">
      <button disabled={job.busy||!serial} onClick={()=>{
        const bridge=native();
        if(!bridge.pickRecoveryXml){setStatus("本机未提供文件选择器。");return;}
        waiting.current=true;bridge.pickRecoveryXml();
      }}>选择回执文件</button>
      {shared?.data&&<button disabled={job.busy||!serial} onClick={()=>void job.run(()=>load(shared.name||"Encrypt.xml",shared.data!))}>使用刚分享的文件</button>}
    </div>
    {file&&<p>已选择 {file.name} · {experimental?"实验性 XML 通道":"海康官方单行回执"}</p>}
    <Field label="回执重置的新密码（8–16 字节）"><input type="password" autoComplete="new-password" maxLength={16}
      disabled={job.busy} value={password} onChange={e=>setPassword(e.target.value)}/></Field>
    <button disabled={job.busy||!file||!validSADPPassword(password)} onClick={()=>setConfirm(true)}>{experimental?"实验性提交回执":"提交回执重置"}</button>
    <Notice>{job.error||status}</Notice>
    {confirm&&<Confirmation title={experimental?"确认实验性回执重置":"确认海康官方回执重置"} cancel={()=>setConfirm(false)} submit={()=>void job.run(submit)}>
      {experimental?<p>实验性功能：尚未针对这种回执格式完成实机抓包验证，将单次提交回执。失败后请先核对设备。</p>:
        <p>确认用海康官方回执为这台设备设置新密码。若 2 秒内完全无回包，同一报文最多补发一次。结果待核对时，请先检查设备状态。</p>}
      <p>目标 {device.ip} · {device.mac} · {serial}</p>
    </Confirmation>}
  </details>;
}
