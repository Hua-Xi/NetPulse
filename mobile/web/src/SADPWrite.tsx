import {useEffect,useRef,useState} from "react";
import {message,native,request} from "./api";
import Confirmation from "./Confirmation";
import {Field,Notice,useJob} from "./ui";
import type {Adapter,Device} from "./types";
import {inactiveSADP,matchSADPCodes,sadpBody,sadpMAC,verifySADP400,validSADPCode,validSADPPassword,type SADPReply} from "./sadpRecovery";

export function SADP400Buttons({reply, serial, shareOnly=false}: {reply:SADPReply; serial?:string; shareOnly?:boolean}) {
  const [note,say]=useState("");
  const file=reply.xml400;
  if(!file) return <small>{reply.xml400Error || "导出 400 XML 需要设备回报匹配格式的申请串和完整序列号。"}</small>;
  function send(share:boolean) {
    try {
      verifySADP400(reply,serial||"");
      const bridge=native();
      if(!bridge.exportHikvision400) throw Error("本机未提供申请文件保存入口。");
      bridge.exportHikvision400(reply.challenge || reply.qrText,serial!,share);
    } catch(e) {say(message(e));}
  }
  return <div className="buttons">
    {!shareOnly && <button onClick={()=>send(false)}>导出 400 XML</button>}
    <button onClick={()=>send(true)}>分享 {file.name}</button>
    <Notice>{note}</Notice>
  </div>;
}

function useSADPRequest() {
  const xhr=useRef<XMLHttpRequest>();
  const live=useRef(true);
  useEffect(()=>{
    live.current=true;
    return ()=>{live.current=false;xhr.current?.abort();};
  },[]);
  async function send<T>(path:string,body:unknown) {
    try {
      return await request<T>("cctv/sadp-"+path,body,request=>{xhr.current=request;});
    } finally {
      xhr.current=undefined;
    }
  }
  return {send,live};
}

export function SADPSingleReset({device,adapter}: {device:Device;adapter:Adapter}) {
  const [password,setPassword]=useState(""), [code,setCode]=useState(""), [note,setNote]=useState("");
  const job=useJob(), {send,live}=useSADPRequest();
  const [confirm,setConfirm]=useState(false);
  const securityCode=code;
  return <div className="entry">
    <Field label="海康官方 8 位安全码"><input autoComplete="off" maxLength={2048} disabled={job.busy} value={code} onChange={e=>setCode(e.target.value)}/></Field>
    <p>8 位安全码或长串重置口令均可直接粘贴。</p>
    <Field label="新密码（8–16 字节）"><input type="password" autoComplete="new-password" maxLength={16} disabled={job.busy} value={password} onChange={e=>setPassword(e.target.value)}/></Field>
    <button className="primary" disabled={job.busy || !validSADPPassword(password) || !validSADPCode(securityCode)}
      onClick={()=>setConfirm(true)}>{job.busy?"正在重置…":"一键重置摄像头密码"}</button>
    {confirm&&<Confirmation title="确认单台重置摄像头密码" cancel={()=>setConfirm(false)} submit={()=>void job.run(async()=>{
      setConfirm(false);
      setNote("");
      const body={...sadpBody(adapter,device),password,code:securityCode};
      setPassword("");setCode("");
      native().enableDiscovery?.();
      await send("reset",body);
      if(live.current)setNote("设备已确认密码重置。");
    })}><p>确认用官方重置口令为 {device.ip} · {device.mac} · {device.serial} 设置新密码。</p></Confirmation>}
    <Notice>{job.error||note}</Notice>
  </div>;
}

type Operation="activate"|"reset"|"materials";
type BatchResult={text:string;reply?:SADPReply;image?:string};
export function SADPBatch({adapter,devices,qrImage,onChanged}: {
  adapter:Adapter;devices:Device[];qrImage:(text:string)=>string;onChanged:(device:Device)=>void;
}) {
  const [picked,setPicked]=useState<string[]>([]),[password,setPassword]=useState(""),[codeText,setCodeText]=useState("");
  const [results,setResults]=useState<Record<string,BatchResult>>({});
  const [confirm,setConfirm]=useState<"activate"|"reset">();
  const job=useJob(),{send,live}=useSADPRequest();
  if(!devices.length)return null;
  const selected=devices.filter(d=>picked.includes(sadpMAC(d)));
  const canActivate=selected.some(inactiveSADP);
  const exportable=selected.filter(d=>results[sadpMAC(d)]?.reply?.xml400);
  async function exportZip() {
    const bridge=native();
    if(!bridge.saveRecoveryFile)throw Error("本机未提供申请文件保存入口。");
    const items=exportable.map(d=>{
      const reply=results[sadpMAC(d)].reply!, serial=d.serial||"";
      verifySADP400(reply,serial);
      return {serial,challenge:reply.challenge || reply.qrText};
    });
    const file=await send<{name:string;data:string}>("400-zip",items);
    if(live.current)bridge.saveRecoveryFile("recovery-zip",file.data,file.name);
  }
  async function run(operation:Operation) {
    let codes:Record<string,string>={};
    if(operation==="reset"){
      codes=matchSADPCodes(codeText,selected);
      if(selected.some(d=>!codes[sadpMAC(d)]))throw Error("请给每一台勾选设备填写一条官方安全码。");
    }
    native().enableDiscovery?.();
    setResults({});
    if(operation!=="materials"){setPassword("");setCodeText("");}
    for(const device of selected){
      if(!live.current)break;
      const mac=sadpMAC(device), body=sadpBody(adapter,device);
      if(operation==="activate"&&!inactiveSADP(device)){
        const text=device.activated?.trim().toLowerCase()==="true"?"设备已激活，本次跳过。":"设备激活状态未获取，本次跳过。";
        setResults(prev=>({...prev,[mac]:{text}}));
        continue;
      }
      setResults(prev=>({...prev,[mac]:{text:"处理中…"}}));
      let outcome:BatchResult;
      try {
        if(operation==="materials"){
          const reply=await send<SADPReply>("recovery",{...body,serial:device.serial,model:device.name});
          if(!reply.qrText)throw Error("设备未返回可生成二维码的申请串。");
          outcome={text:reply.xml400?"二维码和 400 XML 已取得。":"二维码已取得，400 XML 格式未匹配。",
            image:qrImage(reply.qrText),reply};
        }else{
          await send(operation,{...body,password,code:codes[mac]||""});
          outcome={text:operation==="activate"?"设备已确认激活。":"设备已确认密码重置。"};
          if(live.current && operation==="activate")onChanged(device);
        }
      }catch(err){
        outcome={text:message(err)};
      }
      if(live.current)setResults(prev=>({...prev,[mac]:outcome}));
    }
  }
  return <details className="entry">
    <summary>海康批量激活 / 重置</summary>
    <p>勾选要操作的设备。激活只用于未激活设备，重置前请从官方获取每台对应的安全码。</p>
    {devices.map(device=>{
      const mac=sadpMAC(device),result=results[mac];
      return <div className="entry" key={mac}>
        <label className="check"><input type="checkbox" disabled={job.busy} checked={picked.includes(mac)}
          onChange={e=>setPicked(e.target.checked?picked.concat(mac):picked.filter(key=>key!==mac))}/>
          {device.ip} · {device.name || "设备"} · {mac} · {device.serial || "未提供序列号"} {inactiveSADP(device)?"（未激活）":""}</label>
        {result&&<><p role="status">{result.text}</p>{result.image&&<details>
          <summary>查看并保存设备材料</summary>
          <img className="field-share-qr" alt={device.ip+" 的设备重置二维码"} src={result.image}/>
          <button onClick={()=>native().saveQrImage?.(result.image!)}>保存二维码到相册</button>
          {result.reply && <SADP400Buttons reply={result.reply} serial={device.serial}/>}
        </details>}</>}
      </div>;
    })}
    <div className="buttons">
      <button disabled={job.busy||!selected.length} onClick={()=>void job.run(()=>run("materials"))}>批量获取二维码和 400 XML</button>
      <button disabled={job.busy||!exportable.length||exportable.length>64} onClick={()=>void job.run(exportZip)}>批量导出 400 ZIP</button>
    </div>
    <Field label="统一密码（8–16 字节，建议含大小写和数字）">
      <input type="password" maxLength={16} autoComplete="new-password" disabled={job.busy} value={password} onChange={e=>setPassword(e.target.value)}/>
    </Field>
    <button disabled={job.busy||!canActivate||!validSADPPassword(password)} onClick={()=>setConfirm("activate")}>批量激活</button>
    <Field label="重置安全码（每行：序列号或 IP 空格 8 位安全码）">
      <textarea autoComplete="off" maxLength={8192} disabled={job.busy} value={codeText} onChange={e=>setCodeText(e.target.value)}/>
    </Field>
    <button disabled={job.busy||!selected.length||!validSADPPassword(password)||!codeText.trim()} onClick={()=>setConfirm("reset")}>批量重置</button>
    <Notice>{job.error}</Notice>
    {confirm&&<Confirmation title={confirm==="activate"?"确认批量激活":"确认批量重置摄像头密码"} cancel={()=>setConfirm(undefined)} submit={()=>{
      const action=confirm;setConfirm(undefined);void job.run(()=>run(action));
    }}>
      <ul>{selected.map(d=><li key={sadpMAC(d)}>{d.ip} · {sadpMAC(d)} · {d.serial||d.name}</li>)}</ul>
    </Confirmation>}
  </details>;
}
