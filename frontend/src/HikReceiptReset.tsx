import {useEffect, useRef, useState} from "react";
import * as api from "../wailsjs/go/main/App";
import {main} from "../wailsjs/go/models";
import {useDecision} from "./Dialog";
import {validHikResetPassword} from "./HikReceiptList";

const experimental = "实验性功能：尚未针对回执文件完成实机抓包验证，将尝试通过 exchangecode + reset（<Code> 字段承载回执内容）单次提交，失败不自动重试，以免消耗回执。";

export default function HikReceiptReset({device, nic}: {device:main.RecoveryCandidate; nic:number}) {
  const [sdk,setSDK]=useState<boolean>();
  const [receipt,setReceipt]=useState<{name:string;payload:string;format:string}>();
  const [password,setPassword]=useState("");
  const [status,setStatus]=useState("");
  const [busy,setBusy]=useState(false);
  const live=useRef(true),decide=useDecision();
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
  async function submit(channel:"go"|"sdk"|"experimental") {
    if(busy||!receipt||!validHikResetPassword(password))return;
    const ok=await decide((channel==="experimental"?experimental:
      channel==="sdk"?"使用本机海康官方 SDK 提交这份回执。":"使用选中设备的官方 Base64 回执设置新密码，提交一次。")+
      " 目标设备 "+device.ip+"，MAC "+device.mac+"，序列号 "+device.serial+"。");
    if(!ok||!live.current)return;
    setBusy(true);setStatus("正在核对设备并提交回执…");setPassword("");setReceipt(undefined);
    try {
      const args=[nic,device.mac,device.ip,device.serial,receipt.payload,password] as const;
      const note=channel==="go"?await api.CameraSADPPlainReceiptReset(...args,true):
        await api.CameraSADPReceiptReset(...args,channel==="sdk",true);
      if(live.current)setStatus("成功：设备已确认重置。" + (note || ""));
    }catch(e){if(live.current)setStatus(String(e));}
    finally{if(live.current)setBusy(false);}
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
    <button disabled={!enabled||sdk!==true} onClick={()=>void submit("sdk")}>用海康官方 SDK 重置</button>
    <button disabled={!enabled||receipt?.format!=="hikvision-receipt"} onClick={()=>void submit("go")}>用官方回执重置</button>
    {receipt?.format==="xml"&&<p>标准 XML 可用官方 SDK 或下方实验通道。正式纯 Go 通道读取单行 Base64 回执。</p>}
    {sdk===false&&<p>未检测到自备 Win64 Sadp.dll。将官方 SDK 和依赖放入 <code>%ProgramFiles%\NetPulse\HikvisionSADP</code> 后重新打开此页，或单独选择下方实验通道。</p>}
    <details><summary>导入回执文件提交重置（实验性）</summary>
      <p>使用上方选中的回执和新密码。提交前会再次确认。</p>
      <button disabled={!enabled} onClick={()=>void submit("experimental")}>尝试单次提交</button>
    </details>
    <p role="status">{status}</p>
  </section>;
}
