import {useEffect, useRef, useState} from "react";
import * as api from "../wailsjs/go/main/App";
import {main} from "../wailsjs/go/models";
import {useDecision} from "./Dialog";
import {validHikResetPassword} from "./HikReceiptList";

export default function HikReceiptReset({device, nic}: {device:main.RecoveryCandidate; nic:number}) {
  const [sdk,setSDK]=useState<boolean>();
  const [receipt,setReceipt]=useState<{name:string;payload:string;format:string}>();
  const [password,setPassword]=useState("");
  const [status,setStatus]=useState("");
  const [busy,setBusy]=useState(false);
  const live=useRef(true), submitting=useRef(false), decide=useDecision();
  useEffect(()=>{
    live.current=true;
    api.CameraSADPReceiptSDKAvailable().then(result=>{if(live.current)setSDK(result);})
      .catch(()=>{if(live.current)setSDK(false);});
    return ()=>{live.current=false;};
  },[]);
  async function load(file:File) {
    setReceipt(undefined);setStatus("");setBusy(true);
    try {
      if(!file.size||file.size>128*1024)throw Error("请选择不超过 128 KiB 的非空回执文件。");
      const bytes=new Uint8Array(await file.arrayBuffer());
      let binary="";
      for(const byte of bytes)binary+=String.fromCharCode(byte);
      const payload=btoa(binary);
      const format=await api.CameraSADPReceiptFormat(new main.CameraRecoveryFile({ip:device.ip,serial:device.serial,payload,source:"operator-selected"}));
      if(live.current)setReceipt({name:file.name,payload,format});
    }catch(e){if(live.current)setStatus(String(e));}
    finally{if(live.current)setBusy(false);}
  }
  async function submit(useSDK = false) {
    if(busy || submitting.current || !receipt || !validHikResetPassword(password) || (useSDK && sdk !== true)) return;
    submitting.current=true;
    try {
      const route=useSDK ? "使用本机海康官方 SDK 提交这份回执。" : "使用内置通道提交这份官方回执。";
      const ok=await decide(route + " 目标设备 "+device.ip+"，MAC "+device.mac+"，序列号 "+device.serial+"。");
      if(!ok || !live.current)return;
      setBusy(true);setStatus("正在核对设备并提交回执…");setPassword("");setReceipt(undefined);
      const args=[nic,device.mac,device.ip,device.serial,receipt.payload,password] as const;
      const note=!useSDK && receipt.format==="hikvision-receipt"
        ? await api.CameraSADPPlainReceiptReset(...args,true)
        : await api.CameraSADPReceiptReset(...args,useSDK,true);
      if(live.current)setStatus("成功：设备已确认重置。" + (note || ""));
    }catch(e){if(live.current)setStatus(String(e));}
    finally {
      submitting.current=false;
      if(live.current)setBusy(false);
    }
  }
  const enabled=!!receipt&&!busy&&nic>0&&validHikResetPassword(password);
  return <section>
    <h4>导入官方回执文件（Encrypt.xml）重置</h4>
    <label>选择官方回执文件
      <input type="file" accept=".xml,application/xml,text/xml,text/plain" disabled={busy} onChange={e=>{
        const file=e.target.files?.[0];e.target.value="";
        if(file)void load(file);
      }}/>
    </label>
    {receipt&&<p>已选择 {receipt.name} · {device.ip} · {device.serial}</p>}
    <label>新管理员密码（8–16 字节）
      <input type="password" autoComplete="new-password" value={password} disabled={busy} onChange={e=>setPassword(e.target.value)}/>
    </label>
    <button className="primary" disabled={!enabled} onClick={()=>void submit()}>用官方回执重置</button>
    {sdk === true && <details>
      <summary>高级选项 · 海康官方 SDK</summary>
      <button disabled={!enabled} onClick={()=>void submit(true)}>用海康官方 SDK 重置</button>
    </details>}
    <p role="status">{status}</p>
  </section>;
}
