import {DeviceRecoveryQR,RecoveryMaterials,SADPRecoveryRequest,type SADPReply} from "./HikRecovery";
import {SADP400Buttons,SADPBatch,SADPSingleReset} from "./SADPWrite";
import {deviceKey,hasIPConflict,ambiguousIdentity,normalizedMAC} from "./deviceIdentity";
import {SharedXMLPreview,type SharedXML} from "./SharedRecoveryXML";
import {sadpMAC} from "./sadpRecovery";
import {useEffect,useRef,useState} from "react";
import qrCode from "qrcode-generator";
import {native,request} from "./api";
import {Card,Field,Notice,useJob} from "./ui";
import type {Adapter,Device,Discovery} from "./types";

import {recoveryBrand,recoveryBrands,type RecoveryBrand} from "./recoveryBrands";
export function CameraFields({d}:{d:Device}) {
  const fields = [["MAC",d.mac],["序列号",d.serial],["固件",d.firmware],["子网掩码",d.mask],["默认网关",d.defaultGateway],
    ["DHCP",d.dhcp],["启动时间",d.bootTime],["激活状态",d.activated],["重置能力",d.resetAbility]];
  if(!fields.some(row=>row[1])) return null;
  return <dl className="camera-fields">{fields.filter(row=>row[1]).map(([label,value])=><div key={label}>
    <dt>{label}</dt><dd>{value}</dd></div>)}</dl>;
}
function makeQR(text:string) {
  const utf8=qrCode.stringToBytesFuncs["UTF-8"];
  if(utf8)qrCode.stringToBytes=utf8;
  const qr=qrCode(0,"M");qr.addData(text);qr.make();
  const cvs=document.createElement("canvas"),size=qr.getModuleCount(),px=8;
  cvs.width=cvs.height=(size+8)*px;
  const ctx=cvs.getContext("2d");
  if(!ctx) throw Error("当前 WebView 无法生成二维码图片");
  ctx.fillStyle="#fff";ctx.fillRect(0,0,cvs.width,cvs.height);
  ctx.fillStyle="#111";
  for(let y=0;y<size;y++)for(let x=0;x<size;x++)if(qr.isDark(y,x))ctx.fillRect((x+4)*px,(y+4)*px,px,px);
  return cvs.toDataURL("image/png");
}
function recoveryDevices(all:Device[]) {
  const rows:Device[]=[], seen=new Set<string>();
  for(const d of all) {
    const key=deviceKey(d);
    if(seen.has(key)) continue;
    seen.add(key);
    rows.push({...d,mac:normalizedMAC(d.mac)||d.mac,ipConflict:hasIPConflict(d,all),identityAmbiguous:ambiguousIdentity(d,all)});
  }
  return rows;
}
export function recoveryNetworkKey(adapter?:Adapter) {
  return JSON.stringify([adapter?.name,adapter?.ip,adapter?.networkId,adapter?.prefix,adapter?.gateway,adapter?.transport]);
}
type RecoveryProps = {adapter?:Adapter;incoming:Device[];masked:boolean;sharedXML?:SharedXML;dismissSharedXML?:()=>void};
export default function CameraRecovery({adapter,incoming,masked,sharedXML,dismissSharedXML}:RecoveryProps) {
  if (masked) return <Notice>关闭外发打码后可查看设备恢复指引。</Notice>;
  return <RecoverySession key={JSON.stringify([recoveryNetworkKey(adapter),incoming.map(d=>[deviceKey(d),d.serial,d.ipConflict,d.identityAmbiguous])])}
    adapter={adapter} incoming={incoming} sharedXML={sharedXML} dismissSharedXML={dismissSharedXML}/>;
}
function RecoverySession({adapter,incoming,sharedXML,dismissSharedXML}: Omit<RecoveryProps,"masked">) {
  const [devices,setDevices]=useState(()=>recoveryDevices(incoming));
  const [selected,setSelected]=useState(incoming.length===1 ? deviceKey(incoming[0]) : "");
  const [manualBrand,setManualBrand]=useState<RecoveryBrand | "">("");
  const [discoveryNote,setDiscoveryNote]=useState("");
  const [verified,setVerified]=useState(true);
  const target=devices.find(d=>deviceKey(d)===selected);
  const detected=recoveryBrand(target), vendor=manualBrand || detected;
  const hikvision=devices.filter((device,i)=>recoveryBrand(device)==="hikvision" && !device.identityAmbiguous && !!sadpMAC(device) &&
    devices.findIndex(other=>recoveryBrand(other)==="hikvision" && sadpMAC(other)===sadpMAC(device))===i);
  const job=useJob();
  return <>
    {sharedXML && dismissSharedXML && <SharedXMLPreview file={sharedXML} devices={verified?devices:[]} onSelect={d=>{setSelected(deviceKey(d));setManualBrand("");}} onDismiss={dismissSharedXML}/>}
    <Card title="第 1 步 · 选设备">
      <button disabled={!adapter||job.busy} onClick={()=>void job.run(async()=>{
        setVerified(false);setManualBrand("");setDiscoveryNote("");
        native().enableDiscovery?.();
        const result=await request<Discovery>("discover",{ip:adapter?.ip,adapter:adapter?.name});
        const list=recoveryDevices(result.devices||[]).filter(d=>d.method.includes("SADP")||d.method.includes("DHIP")||d.method.includes("ONVIF") || (!!recoveryBrand(d) && /IPC|NVR|DVRIP|Xiongmai|Uniview|摄像|录像|camera/i.test(d.method+" "+d.name)));
        if(!list.length && devices.length) {
          setDiscoveryNote("本轮未收到摄像头应答，保留上次结果供核对。请重新发现后再操作设备。");
          return;
        }
        setDevices(list);setVerified(true);
        setSelected(previous=>list.some(d=>deviceKey(d)===previous) ? previous : list.length===1 ? deviceKey(list[0]) : "");
        if(!list.length)setDiscoveryNote("当前网卡未收到可选摄像头的应答。");
        else if(list.length>1)setDiscoveryNote("请按型号、MAC 和机身序列号核对要找回的设备。");
      })}>发现摄像头</button>
      {adapter && <small> {adapter.name} · {adapter.ip}</small>}
      <Field label="设备"><select value={selected} onChange={e=>{setSelected(e.target.value);setManualBrand("");}}>
        <option value="">请选择</option>{devices.map(d=><option key={deviceKey(d)} value={deviceKey(d)}>{d.ip} · {d.name||d.vendor}{d.mac && " · "+d.mac}{d.serial && " · "+d.serial}</option>)}
      </select></Field>
      {target && <dl className="camera-fields">
        {[["型号",target.name],["IP",target.ip],["MAC",target.mac],["序列号",target.serial],
          ["识别品牌",detected ? recoveryBrands[detected].name : "未识别"]].map(([label,value])=>
            <div key={label}><dt style={{width:"5em"}}>{label}</dt><dd style={{flex:"1",minWidth:0}}>{value || "未提供"}</dd></div>)}
      </dl>}
      {!detected && <Field label="机身品牌"><select value={manualBrand} onChange={e=>setManualBrand(e.target.value as RecoveryBrand|"")}>
        <option value="">请选择品牌</option>{(Object.keys(recoveryBrands) as RecoveryBrand[]).map(key=><option key={key} value={key}>{recoveryBrands[key].name}</option>)}
      </select></Field>}
      {target?.ipConflict && <Notice>发现相同 IP 的设备，请核对上方 MAC 和完整序列号。使用 IP 登录的功能已暂停。</Notice>}
      {target?.identityAmbiguous && <Notice>设备身份尚未确认，请在当前网卡重新发现并核对机身标识后再操作。</Notice>}
      {!verified && devices.length>0 && <Notice>上次发现的设备仅供核对，等待本次发现确认。</Notice>}
      <Notice>{job.error||discoveryNote}</Notice>
    </Card>
    {adapter && verified && <SADPBatch key={JSON.stringify(hikvision.map(deviceKey))} adapter={adapter} devices={hikvision} qrImage={makeQR}
      onChanged={device=>setDevices(previous=>previous.map(d=>deviceKey(d)===deviceKey(device)?{...d,activated:"true"}:d))}/>}
    {verified && vendor && <RecoveryActions key={JSON.stringify([selected,vendor])} adapter={adapter} target={target} vendor={vendor}/>}
  </>;
}
type QRResult = {label:string; image:string; wire?:SADPReply};
function RecoveryActions({adapter,target,vendor}: {
  adapter?:Adapter;target?:Device;vendor:RecoveryBrand
}) {
  const brand=recoveryBrands[vendor];
  const textCode=vendor==="mercury" || vendor==="tplink";
  const [qr,setQR]=useState<QRResult>(), [note,setNote]=useState(""), [officialCode,setOfficialCode]=useState("");
  const job=useJob();
  const generation=useRef(0), saving=useRef(false);
  const wireResult=useRef<HTMLDivElement>(null);
  useEffect(()=>{
    if(qr?.wire && wireResult.current) wireResult.current.scrollIntoView(true);
  },[qr]);
  function begin() {
    setQR(undefined);setNote("");
    return ++generation.current;
  }
  function show(requestId:number, label:string, text:string, wire?:SADPReply) {
    if (requestId !== generation.current) return false;
    setQR({label,image:makeQR(text),wire});
    setNote("");return true;
  }
  useEffect(()=>{
    const saved=(e:Event)=>{
      if (saving.current) setNote(String((e as CustomEvent).detail));
      saving.current=false;
    };
    window.addEventListener("netpulse-qr-saved",saved);
    return ()=>window.removeEventListener("netpulse-qr-saved",saved);
  },[]);
  function resultView(result:QRResult) {
    const wire=result.wire;
    return <>
      <img className="field-share-qr" src={result.image} alt={result.label}/>
      {wire && <>
        <p>保存到相册后，打开微信「海康威视客户服务」选择相册扫码即可拿安全码。</p>
        <p>{wire.questionsKnown
          ? wire.enabledQuestions?.length ? "已启用的密保题号："+wire.enabledQuestions.join("、") : "设备未启用密保问题。"
          : "密保启用状态未知。"+(wire.questionError || "")}</p>
      </>}
      {!wire && <p>{result.label}</p>}
      <div className="buttons">
        <button className="primary" onClick={()=>{const bridge=native();if(bridge.saveQrImage){saving.current=true;bridge.saveQrImage(result.image);}else setNote("此设备未提供相册保存入口。");}}>一键保存到相册</button>
        {wire && <button onClick={()=>{native().copyText(wire.qrText);setNote("已复制原文。");}}>复制原文</button>}
      </div>
      <Notice>{note}</Notice>
    </>;
  }
  return <>
    <Card title={vendor==="hikvision" ? "第 2 步 · 获取重置材料" : "第 2 步 · 按品牌申请重置"}>
      {vendor==="hikvision" ? target ? <SADPRecoveryRequest device={target} adapter={adapter} current={qr?.wire} ambiguous={target.identityAmbiguous}
        begin={begin} show={(id,r)=>show(id,"设备重置二维码",r.qrText,r)}/> : <p>请先选择设备。</p>
        : <><p>{brand.guide}</p><button className="primary" onClick={()=>native().openCameraHelp?.(vendor)}>打开官方指引</button></>}
    </Card>
    {qr?.wire && <div ref={wireResult}><Card title="第 3 步 · 保存并扫码">
      {resultView(qr)}
      <SADP400Buttons reply={qr.wire} serial={target?.serial} shareOnly/>
      {adapter&&target&&!target.identityAmbiguous&&<SADPSingleReset device={target} adapter={adapter}/>}
    </Card></div>}
    <details><summary>更多找回方式（XML / 电脑直传 / 手工原文）</summary>
      <div className="buttons">
        {vendor==="hikvision" && <button onClick={()=>native().openCameraHelp?.(vendor)}>打开官方指引</button>}
        <button onClick={()=>void job.run(async()=>{show(begin(),"官方支持页面二维码",brand.url);})}>生成官方入口二维码</button>
      </div>
      {vendor==="hikvision" && target && !target.ipConflict && !target.identityAmbiguous && <DeviceRecoveryQR device={target} begin={begin} show={(id,value)=>show(id,"设备返回的恢复邮箱二维码",value)}/>}
      <Field label={textCode ? "原厂找回窗口显示的安全码" : "原厂工具提供的二维码原文（选填）"}>
        <textarea value={officialCode} maxLength={1000} onChange={e=>{setOfficialCode(e.target.value);begin();}}/>
      </Field>
      {textCode && officialCode.trim() && <button onClick={()=>{native().copyText(officialCode);setNote("已复制原厂安全码，可在官方验证窗口粘贴。");}}>复制原厂安全码</button>}
      {!textCode && officialCode.trim() && <button onClick={()=>void job.run(async()=>{show(begin(),"原厂原文二维码",officialCode);})}>生成原厂原文二维码</button>}
      {qr && !qr.wire && resultView(qr)}
      <Notice>{job.error || (!qr && note)}</Notice>
      <RecoveryMaterials device={target} brand={vendor} adapter={adapter} qrImage={makeQR}/>
    </details>
  </>;
}
